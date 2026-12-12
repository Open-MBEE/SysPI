// SPDX-License-Identifier: Apache-2.0

// Package registry serves a catalog of immutable, verified KPAR releases.
package registry

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Open-MBEE/SysPI/internal/origin"
	"github.com/Open-MBEE/SysPI/internal/project"
	"github.com/Open-MBEE/SysPI/internal/version"
)

// Release is the public catalog record. Storage paths stay on the server.
type Release struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

type Entry struct {
	Package string   `json:"package"`
	Version string   `json:"version"`
	Path    string   `json:"path"`
	SHA256  string   `json:"sha256"`
	Readers []string `json:"readers"`
}

type Principal struct {
	TokenSHA256       string `json:"tokenSha256"`
	CertificateSHA256 string `json:"certificateSha256"`
}

type Config struct {
	Namespaces map[string]Policy    `json:"namespaces,omitempty"`
	Entries    []Entry              `json:"entries"`
	Principals map[string]Principal `json:"principals"`
}

type handler struct {
	mu       sync.RWMutex
	packages map[string]map[string]Entry
	tokens   map[string][sha256.Size]byte
	certs    map[[sha256.Size]byte]string
}

// New validates the catalog and binds it to an operator-managed storage root.
func New(root string, cfg Config) (http.Handler, error) {
	h := &handler{sync.RWMutex{}, make(map[string]map[string]Entry), make(map[string][sha256.Size]byte), make(map[[sha256.Size]byte]string)}
	for user, principal := range cfg.Principals {
		if user == "" || principal == (Principal{}) {
			return nil, fmt.Errorf("each principal needs a name and a credential")
		}
		if principal.TokenSHA256 != "" {
			sum, err := parseHash(principal.TokenSHA256)
			if err != nil {
				return nil, fmt.Errorf("invalid token digest for %q", user)
			}
			for _, existing := range h.tokens {
				if sum == existing {
					return nil, fmt.Errorf("duplicate token digest")
				}
			}
			h.tokens[user] = sum
		}
		if principal.CertificateSHA256 != "" {
			sum, err := parseHash(principal.CertificateSHA256)
			if err != nil || h.certs[sum] != "" {
				return nil, fmt.Errorf("invalid or duplicate certificate digest for %q", user)
			}
			h.certs[sum] = user
		}
	}
	storage, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer storage.Close()
	for _, entry := range cfg.Entries {
		if err := validateEntry(storage, entry); err != nil {
			return nil, fmt.Errorf("%s %s: %w", entry.Package, entry.Version, err)
		}
		for _, user := range entry.Readers {
			if _, ok := cfg.Principals[user]; !ok {
				return nil, fmt.Errorf("unknown reader %q", user)
			}
		}
		releases := h.packages[entry.Package]
		if releases == nil {
			releases = make(map[string]Entry)
			h.packages[entry.Package] = releases
		}
		if _, exists := releases[entry.Version]; exists {
			return nil, fmt.Errorf("duplicate release %s %s", entry.Package, entry.Version)
		}
		releases[entry.Version] = entry
	}
	mux := http.NewServeMux()
	if err := h.registerPublishing(mux, root, cfg); err != nil {
		return nil, err
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /v1/packages", h.catalog)
	mux.HandleFunc("GET /v1/versions", h.list)
	mux.HandleFunc("GET /v1/archive", func(w http.ResponseWriter, r *http.Request) {
		h.archive(root, w, r)
	})
	return mux, nil
}

func parseHash(value string) ([sha256.Size]byte, error) {
	data, err := hex.DecodeString(value)
	if err != nil || len(data) != sha256.Size || value != strings.ToLower(value) {
		return [sha256.Size]byte{}, fmt.Errorf("expected lowercase SHA-256")
	}
	return [sha256.Size]byte(data), nil
}

func validateEntry(root *os.Root, entry Entry) error {
	if !origin.RegistryID(entry.Package) || !filepath.IsLocal(entry.Path) || !project.IsArchiveFile(entry.Path) {
		return fmt.Errorf("invalid package identity or relative KPAR path")
	}
	if _, err := version.Parse(entry.Version); err != nil {
		return err
	}
	if _, err := parseHash(entry.SHA256); err != nil {
		return err
	}
	source, err := root.Open(entry.Path)
	if err != nil {
		return err
	}
	defer source.Close()
	tmp, err := os.CreateTemp("", "syspi-registry-*.kpar")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	n, copyErr := io.Copy(tmp, io.LimitReader(source, project.MaxArchiveSize+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil || n > project.MaxArchiveSize {
		return fmt.Errorf("cannot copy KPAR or archive exceeds size limit")
	}
	a, err := project.OpenArchive(tmp.Name())
	if err != nil {
		return err
	}
	defer a.Close()
	id := "pkg:generic/" + a.Project.Publisher + "/" + a.Project.Name
	if id != entry.Package || a.Project.Version != entry.Version || a.SHA256 != entry.SHA256 {
		return fmt.Errorf("archive identity, version or digest differs from catalog")
	}
	return nil
}

func (h *handler) principal(r *http.Request) string {
	var certificateUser string
	if r.TLS != nil && len(r.TLS.VerifiedChains) != 0 {
		certificateUser = h.certs[sha256.Sum256(r.TLS.VerifiedChains[0][0].Raw)]
		if certificateUser == "" {
			return ""
		}
	}
	header := r.Header.Get("Authorization")
	if header == "" {
		return certificateUser
	}
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	var tokenUser string
	for user, expected := range h.tokens {
		if subtle.ConstantTimeCompare(sum[:], expected[:]) == 1 {
			tokenUser = user
		}
	}
	if certificateUser != "" && certificateUser != tokenUser {
		return ""
	}
	return tokenUser
}

func (h *handler) authorize(w http.ResponseWriter, r *http.Request) string {
	w.Header().Set("Cache-Control", "private, no-store")
	user := h.principal(r)
	if user == "" {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "authentication required", http.StatusUnauthorized)
	}
	return user
}

// catalog exposes only readable versions. Never serialize Entry, which
// contains storage paths and account grants.
func (h *handler) catalog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	user := h.authorize(w, r)
	if user == "" {
		return
	}
	type item struct {
		Package  string   `json:"package"`
		Versions []string `json:"versions"`
	}
	items := []item{}
	h.mu.RLock()
	for id, versions := range h.packages {
		row := item{Package: id}
		for _, entry := range versions {
			if slices.Contains(entry.Readers, user) {
				row.Versions = append(row.Versions, entry.Version)
			}
		}
		if len(row.Versions) > 0 {
			items = append(items, row)
		}
	}
	h.mu.RUnlock()
	slices.SortFunc(items, func(a, b item) int { return strings.Compare(a.Package, b.Package) })
	for _, row := range items {
		slices.SortFunc(row.Versions, func(a, b string) int {
			x, _ := version.Parse(a)
			y, _ := version.Parse(b)
			if n := y.Compare(x); n != 0 {
				return n
			}
			return strings.Compare(a, b)
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	user := h.authorize(w, r)
	if user == "" {
		return
	}
	h.mu.RLock()
	releases := []Release{}
	for _, entry := range h.packages[r.URL.Query().Get("package")] {
		if slices.Contains(entry.Readers, user) {
			releases = append(releases, Release{entry.Version, entry.SHA256})
		}
	}
	h.mu.RUnlock()
	slices.SortFunc(releases, func(a, b Release) int { return strings.Compare(a.Version, b.Version) })
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(releases)
}

func (h *handler) archive(root string, w http.ResponseWriter, r *http.Request) {
	user := h.authorize(w, r)
	if user == "" {
		return
	}
	query := r.URL.Query()
	h.mu.RLock()
	entry, ok := h.packages[query.Get("package")][query.Get("version")]
	h.mu.RUnlock()
	if !ok || !slices.Contains(entry.Readers, user) {
		http.NotFound(w, r)
		return
	}
	storage, err := os.OpenRoot(root)
	if err != nil {
		http.Error(w, "archive unavailable", http.StatusServiceUnavailable)
		return
	}
	defer storage.Close()
	f, err := storage.Open(entry.Path)
	if err != nil {
		http.Error(w, "archive unavailable", http.StatusServiceUnavailable)
		return
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, project.MaxArchiveSize+1))
	if err != nil || n > project.MaxArchiveSize || hex.EncodeToString(hash.Sum(nil)) != entry.SHA256 {
		http.Error(w, "archive unavailable", http.StatusServiceUnavailable)
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		http.Error(w, "archive unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("ETag", `"`+entry.SHA256+`"`)
	http.ServeContent(w, r, "archive.kpar", time.Time{}, f)
}
