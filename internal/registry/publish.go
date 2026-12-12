// SPDX-License-Identifier: Apache-2.0
package registry

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Open-MBEE/SysPI/internal/origin"
	"github.com/Open-MBEE/SysPI/internal/project"
	"github.com/Open-MBEE/SysPI/internal/version"
)

type Policy struct {
	Publishers []string `json:"publishers"`
	Readers    []string `json:"readers"`
}

func inspect(file string) (Entry, error) {
	a, err := project.OpenArchive(file)
	if err != nil {
		return Entry{}, err
	}
	defer a.Close()
	id := "pkg:generic/" + a.Project.Publisher + "/" + a.Project.Name
	if !origin.RegistryID(id) {
		return Entry{}, fmt.Errorf("expected registry publisher and package name")
	}
	if _, err := version.Parse(a.Project.Version); err != nil {
		return Entry{}, err
	}
	return Entry{Package: id, Version: a.Project.Version, SHA256: a.SHA256, Path: "published-" + a.SHA256 + ".kpar"}, nil
}

func (h *handler) registerPublishing(mux *http.ServeMux, root string, cfg Config) error {
	if len(cfg.Namespaces) == 0 {
		return nil
	}
	for ns, p := range cfg.Namespaces {
		if !origin.RegistryID("pkg:generic/"+ns+"/probe") || len(p.Readers) == 0 {
			return fmt.Errorf("invalid namespace or missing readers: %q", ns)
		}
		for _, user := range slices.Concat(p.Readers, p.Publishers) {
			if _, ok := cfg.Principals[user]; !ok {
				return fmt.Errorf("unknown principal %q", user)
			}
		}
	}
	// Static catalog entries retain their explicit readers even with release-shaped names.
	static := make(map[string]bool, len(cfg.Entries))
	for _, e := range cfg.Entries {
		static[filepath.Clean(e.Path)] = true
	}
	files, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, file := range files {
		if static[file.Name()] {
			continue
		}
		if !strings.HasPrefix(file.Name(), "published-") || !strings.HasSuffix(file.Name(), ".kpar") || len(file.Name()) != len("published-.kpar")+64 {
			continue
		}
		if !file.Type().IsRegular() {
			return fmt.Errorf("invalid release file %s", file.Name())
		}
		e, err := inspect(filepath.Join(root, file.Name()))
		if err != nil || e.Path != file.Name() {
			return fmt.Errorf("invalid persisted release %s", file.Name())
		}
		ns := strings.Split(e.Package, "/")[1]
		e.Readers = cfg.Namespaces[ns].Readers
		if !h.insert(e) {
			return fmt.Errorf("duplicate release %s %s", e.Package, e.Version)
		}
	}
	slots := make(chan struct{}, 4)
	// Allow parallel transfers but only one ZIP directory and metadata parse at a time.
	verify := make(chan struct{}, 1)
	mux.HandleFunc("PUT /v1/packages/{publisher}/{name}/{file}", func(w http.ResponseWriter, r *http.Request) {
		user := h.authorize(w, r)
		if user == "" {
			return
		}
		ns, name, file := r.PathValue("publisher"), r.PathValue("name"), r.PathValue("file")
		policy := cfg.Namespaces[ns]
		if !slices.Contains(policy.Publishers, user) {
			http.Error(w, "publisher denied", 403)
			return
		}
		id := "pkg:generic/" + ns + "/" + name
		v, ok := strings.CutSuffix(file, ".kpar")
		if _, err := version.Parse(v); !ok || err != nil || !origin.RegistryID(id) {
			http.Error(w, "invalid release", 400)
			return
		}
		if r.Header.Get("If-None-Match") != "*" {
			http.Error(w, "conditional create required", 428)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			http.Error(w, "busy", 503)
			return
		}
		tmp, err := os.CreateTemp(root, ".upload-*.kpar")
		if err != nil {
			http.Error(w, "storage unavailable", 503)
			return
		}
		defer os.Remove(tmp.Name())
		n, err := io.Copy(tmp, io.LimitReader(r.Body, project.MaxArchiveSize+1))
		if err == nil {
			err = tmp.Sync()
		}
		closeErr := tmp.Close()
		if n > project.MaxArchiveSize {
			http.Error(w, "too large", 413)
			return
		}
		if err != nil || closeErr != nil || r.Context().Err() != nil {
			http.Error(w, "incomplete upload", 400)
			return
		}
		select {
		case verify <- struct{}{}:
		case <-r.Context().Done():
			return
		}
		e, err := inspect(tmp.Name())
		<-verify
		if err != nil || e.Package != id || e.Version != v {
			http.Error(w, "invalid archive or identity mismatch", 422)
			return
		}
		e.Readers = policy.Readers
		h.mu.Lock()
		if _, exists := h.packages[id][v]; exists {
			h.mu.Unlock()
			http.Error(w, "release already exists", 412)
			return
		}
		err = commitRelease(tmp.Name(), filepath.Join(root, e.Path))
		if err == nil {
			h.insert(e)
		}
		h.mu.Unlock()
		if err != nil {
			http.Error(w, "cannot commit release", 503)
			return
		}
		w.Header().Set("ETag", `"`+e.SHA256+`"`)
		w.WriteHeader(http.StatusCreated)
	})
	return nil
}

func (h *handler) insert(e Entry) bool {
	if h.packages[e.Package] == nil {
		h.packages[e.Package] = map[string]Entry{}
	}
	if _, ok := h.packages[e.Package][e.Version]; ok {
		return false
	}
	h.packages[e.Package][e.Version] = e
	return true
}

func (c *Client) destination(name string) (Endpoint, error) {
	var matches []Endpoint
	for _, ep := range c.endpoints {
		if (name != "" && ep.Name == name) || (name == "" && (ep.DefaultPublish || len(c.endpoints) == 1)) {
			matches = append(matches, ep)
		}
	}
	if len(matches) != 1 {
		return Endpoint{}, fmt.Errorf("select one configured publishing registry with --registry NAME")
	}
	return matches[0], nil
}

// Publish verifies a private snapshot before preview or upload.
func (c *Client) Publish(ctx context.Context, file, name string, preview bool, expected string) (string, error) {
	ep, err := c.destination(name)
	if err != nil {
		return "", err
	}
	if !project.IsArchiveFile(file) {
		return "", fmt.Errorf("expected a .kpar file")
	}
	src, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("expected regular archive")
	}
	tmp, err := os.CreateTemp("", "syspi-publish-*.kpar")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.Copy(tmp, io.LimitReader(src, project.MaxArchiveSize+1))
	if err != nil || n > project.MaxArchiveSize {
		return "", fmt.Errorf("cannot read bounded archive")
	}
	e, err := inspect(tmp.Name())
	if err != nil {
		return "", err
	}
	target := ep.URL + "/v1/packages/" + strings.TrimPrefix(e.Package, "pkg:generic/") + "/" + url.PathEscape(e.Version) + ".kpar"
	summary := fmt.Sprintf("%s@%s to %s (SHA-256 %s)", e.Package, e.Version, ep.URL, e.SHA256)
	if preview {
		return summary, nil
	}
	if expected != "" && e.SHA256 != expected {
		return "", fmt.Errorf("archive changed after preview")
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, tmp)
	if err != nil {
		return "", err
	}
	req.ContentLength = n
	req.Header.Set("If-None-Match", "*")
	req.Header.Set("Content-Type", "application/zip")
	if ep.TokenEnv != "" {
		token := os.Getenv(ep.TokenEnv)
		if token == "" {
			return "", fmt.Errorf("missing publishing credential")
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.clients[ep.URL].Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 412 {
		return "", fmt.Errorf("release already exists")
	}
	if resp.StatusCode != 201 || resp.Header.Get("ETag") != `"`+e.SHA256+`"` {
		return "", fmt.Errorf("registry did not confirm release (HTTP %d)", resp.StatusCode)
	}
	return "published " + summary, nil
}
