// SPDX-License-Identifier: Apache-2.0

package install

import (
	"archive/zip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io/fs"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Open-MBEE/SysPI/internal/lock"
	"github.com/Open-MBEE/SysPI/internal/project"
	"github.com/Open-MBEE/SysPI/internal/registry"
)

func TestRegistryInstallAndReplay(t *testing.T) {
	storage := t.TempDir()
	entries := []registry.Entry{}
	for _, name := range []string{"power", "drive"} {
		dir := t.TempDir()
		p := project.Project{Name: name, Publisher: "example", Version: "1.2.3"}
		if name == "drive" {
			p.Usage = []project.Usage{{Resource: "pkg:generic/example/power", VersionConstraint: ">=1.0.0"}}
		}
		mustRegistry(t, p.Write(dir))
		mustRegistry(t, os.WriteFile(filepath.Join(dir, "Model.kerml"), []byte("package Model {}"), 0600))
		archive := name + ".kpar"
		full := filepath.Join(storage, archive)
		_, err := project.Bundle(dir, full, time.Unix(0, 0))
		mustRegistry(t, err)
		a, err := project.OpenArchive(full)
		mustRegistry(t, err)
		entries = append(entries, registry.Entry{Package: "pkg:generic/example/" + name, Version: p.Version, Path: archive, SHA256: a.SHA256, Readers: []string{"reader"}})
		mustRegistry(t, a.Close())
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	mustRegistry(t, err)
	now := time.Now()
	leaf := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	raw, err := x509.CreateCertificate(rand.Reader, leaf, leaf, &key.PublicKey, key)
	mustRegistry(t, err)
	cert, err := x509.ParseCertificate(raw)
	mustRegistry(t, err)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	credentials := t.TempDir()
	leafFile := filepath.Join(credentials, "leaf.pem")
	keyFile := filepath.Join(credentials, "key.pem")
	mustRegistry(t, os.WriteFile(leafFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}), 0600))
	private, err := x509.MarshalPKCS8PrivateKey(key)
	mustRegistry(t, err)
	mustRegistry(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}), 0600))
	principals := map[string]registry.Principal{
		"reader": {TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("reader-token"))), CertificateSHA256: fmt.Sprintf("%x", sha256.Sum256(raw))},
		"other":  {TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("other-token")))},
	}
	handler, err := registry.New(storage, registry.Config{Entries: entries[1:], Principals: principals})
	mustRegistry(t, err)
	server := httptest.NewTLSServer(handler)
	defer server.Close()
	second, err := registry.New(storage, registry.Config{Entries: entries[:1], Principals: principals})
	mustRegistry(t, err)
	certificateServer := httptest.NewUnstartedServer(second)
	certificateServer.TLS = &tls.Config{ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS12}
	certificateServer.StartTLS()
	defer certificateServer.Close()
	ca := filepath.Join(credentials, "ca.pem")
	mustRegistry(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600))
	config := filepath.Join(t.TempDir(), "registry.json")
	data, err := json.Marshal(map[string]any{"registries": []registry.Endpoint{{URL: server.URL, TokenEnv: "SYSPI_TEST_REGISTRY_TOKEN", CA: ca}, {URL: certificateServer.URL, Certificate: leafFile, Key: keyFile, CA: ca}}})
	mustRegistry(t, err)
	mustRegistry(t, os.WriteFile(config, data, 0600))
	t.Setenv("SYSPI_REGISTRY_CONFIG", config)
	t.Setenv("SYSPI_TEST_REGISTRY_TOKEN", "reader-token")
	root := t.TempDir()
	p := project.Project{Name: "consumer", Version: "1.0.0", Usage: []project.Usage{{Resource: "pkg:generic/example/drive"}}}
	mustRegistry(t, p.Write(root))
	_, err = Run(context.Background(), Options{Root: root})
	mustRegistry(t, err)
	installed := filepath.Join(root, project.LibDir, "example-drive_1.2.3.kpar")
	assertPrivatePackageMode(t, installed)
	if runtime.GOOS != "windows" {
		mustRegistry(t, os.Chmod(installed, 0644))
	}
	offline := Options{Root: root, Offline: true}
	for _, operation := range []func(context.Context, Options, []string) (*Result, error){Update, Outdated} {
		result, err := operation(context.Background(), offline, []string{"pkg:generic/example/drive"})
		mustRegistry(t, err)
		if len(result.Changes) != 0 {
			t.Fatal("offline operation changed locked versions")
		}
	}
	assertPrivatePackageMode(t, installed)
	validBytes, err := os.ReadFile(installed)
	mustRegistry(t, err)
	for _, corrupt := range []bool{false, true} {
		mustRegistry(t, os.Remove(installed))
		if corrupt {
			mustRegistry(t, os.WriteFile(installed, []byte("corrupt archive"), 0600))
		}
		if _, err := Outdated(context.Background(), offline, []string{"pkg:generic/example/drive"}); err == nil || !strings.Contains(err.Error(), "offline") {
			t.Fatalf("offline preview accepted missing/corrupt archive (corrupt=%t): %v", corrupt, err)
		}
		_, err := Run(context.Background(), Options{Root: root, Offline: true, LockOnly: true})
		mustRegistry(t, err)
		mustRegistry(t, os.WriteFile(installed, validBytes, 0600))
	}
	locked, err := os.ReadFile(filepath.Join(root, project.LockFile))
	mustRegistry(t, err)
	for _, name := range []string{"drive", "power"} {
		f := filepath.Join(root, project.LibDir, "example-"+name+"_1.2.3.kpar")
		mustRegistry(t, os.Remove(f))
	}
	_, err = Run(context.Background(), Options{Root: root})
	mustRegistry(t, err)
	replay, err := os.ReadFile(filepath.Join(root, project.LockFile))
	mustRegistry(t, err)
	if string(locked) != string(replay) {
		t.Fatal("lock changed during replay")
	}
	// A direct HTTPS alias and the registry identity refer to the same archive.
	alias := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(storage, "drive.kpar"))
	}))
	defer alias.Close()
	p.Usage = append(p.Usage, project.Usage{Resource: "pkg:generic/drive?download_url=" + url.QueryEscape(alias.URL+"/drive.kpar")})
	mustRegistry(t, p.Write(root))
	_, err = Run(context.Background(), Options{Root: root, HTTP: alias.Client()})
	mustRegistry(t, err)
	created := time.Unix(0, 0)
	_, err = project.Bundle(root, filepath.Join(root, p.InstallName()+project.ArchiveExt), created)
	mustRegistry(t, err)
	delivery := filepath.Join(root, "delivery.zip")
	aliasIndex := len(p.Usage) - 1
	hosted := p.Usage[aliasIndex].Resource
	p.Usage[aliasIndex].Resource += "&checksum=sha256:" + strings.Repeat("0", 64)
	mustRegistry(t, p.Write(root))
	if err := Delivery(root, delivery, "", created); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("delivery accepted changed checksum: %v", err)
	}
	p.Usage[aliasIndex].Resource = hosted
	mustRegistry(t, p.Write(root))
	mustRegistry(t, Delivery(root, delivery, "", created))
	assertPrivatePackageMode(t, delivery)
	first, err := os.ReadFile(delivery)
	mustRegistry(t, err)
	mustRegistry(t, Delivery(root, delivery, "", created))
	assertPrivatePackageMode(t, delivery)
	secondDelivery, err := os.ReadFile(delivery)
	mustRegistry(t, err)
	if string(first) != string(secondDelivery) {
		t.Fatal("repeated export changed the delivery ZIP")
	}
	archive, err := zip.OpenReader(delivery)
	mustRegistry(t, err)
	defer archive.Close()
	unpacked := t.TempDir()
	seen := make(map[string]bool)
	for _, member := range archive.File {
		if seen[member.Name] || member.Name == "delivery.zip" {
			t.Fatalf("unexpected delivery member: %s", member.Name)
		}
		seen[member.Name] = true
		if (strings.HasSuffix(member.Name, project.ArchiveExt) || member.Name == project.LockFile) && member.Mode().Perm() != 0600 {
			t.Fatalf("sensitive member %s has mode %04o", member.Name, member.Mode().Perm())
		}
		if !filepath.IsLocal(filepath.FromSlash(member.Name)) {
			t.Fatalf("unsafe delivery member: %s", member.Name)
		}
		path := filepath.Join(unpacked, filepath.FromSlash(member.Name))
		mustRegistry(t, os.MkdirAll(filepath.Dir(path), 0700))
		data, err := fs.ReadFile(archive, member.Name)
		mustRegistry(t, err)
		mustRegistry(t, os.WriteFile(path, data, 0600))
	}
	if _, err := os.Stat(filepath.Join(unpacked, "consumer_1.0.0.kpar")); err != nil {
		t.Fatal(err)
	}
	rootArchive, err := project.OpenArchive(filepath.Join(unpacked, "consumer_1.0.0.kpar"))
	mustRegistry(t, err)
	for _, name := range rootArchive.Members {
		if name == "delivery.zip" || name == "consumer_1.0.0.kpar" {
			t.Fatalf("previous output embedded in root KPAR: %s", name)
		}
	}
	mustRegistry(t, rootArchive.Close())
	issues, count, err := Verify(unpacked)
	mustRegistry(t, err)
	if count != 3 || len(issues) != 0 {
		t.Fatalf("unpacked delivery: %d releases, issues %v", count, issues)
	}
	for route, want := range map[string]int{"versions?package=pkg:generic/example/drive": 200, "archive?package=pkg:generic/example/drive&version=1.2.3": 404} {
		req, err := http.NewRequest(http.MethodGet, server.URL+"/v1/"+route, nil)
		mustRegistry(t, err)
		req.Header.Set("Authorization", "Bearer other-token")
		resp, err := server.Client().Do(req)
		mustRegistry(t, err)
		if resp.StatusCode != want {
			t.Errorf("%s: status %d, want %d", route, resp.StatusCode, want)
		}
		if want == 200 {
			var visible []registry.Release
			mustRegistry(t, json.NewDecoder(resp.Body).Decode(&visible))
			if len(visible) != 0 {
				t.Error("unauthorized user discovered private releases")
			}
		}
		mustRegistry(t, resp.Body.Close())
	}
}

func mustRegistry(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestTargetedRegistryUpdateAndPreview(t *testing.T) {
	const drive = "pkg:generic/example/drive"
	const power = "pkg:generic/example/power"
	const core = "pkg:generic/example/core"
	storage := t.TempDir()
	var entries []registry.Entry
	add := func(name, ver, dependency, constraint string) {
		dir := t.TempDir()
		p := project.Project{Name: name, Publisher: "example", Version: ver}
		if dependency != "" {
			p.Usage = []project.Usage{{Resource: dependency, VersionConstraint: constraint}}
		}
		mustRegistry(t, p.Write(dir))
		filename := name + "-" + ver + ".kpar"
		file := filepath.Join(storage, filename)
		_, err := project.Bundle(dir, file, time.Unix(0, 0))
		mustRegistry(t, err)
		archive, err := project.OpenArchive(file)
		mustRegistry(t, err)
		entries = append(entries, registry.Entry{Package: "pkg:generic/example/" + name, Version: ver, Path: filename, SHA256: archive.SHA256, Readers: []string{"reader"}})
		mustRegistry(t, archive.Close())
	}
	add("core", "1.0.0", "", "")
	add("core", "2.0.0", "", "")
	add("drive", "1.0.0", "", "")
	add("drive", "2.0.0", power, ">=1.0.0")
	add("power", "1.0.0", core, "=1.0.0")
	add("power", "2.0.0", core, "=2.0.0")
	tokens := map[string]registry.Principal{"reader": {TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("test-token")))}}
	handler, err := registry.New(storage, registry.Config{Entries: entries, Principals: tokens})
	mustRegistry(t, err)
	server := httptest.NewTLSServer(handler)
	defer server.Close()
	cfgDir := t.TempDir()
	ca := filepath.Join(cfgDir, "ca.pem")
	mustRegistry(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600))
	config := filepath.Join(cfgDir, "registry.json")
	data, err := json.Marshal(map[string]any{"registries": []registry.Endpoint{{URL: server.URL, CA: ca, TokenEnv: "SYSPI_TEST_REGISTRY_TOKEN"}}})
	mustRegistry(t, err)
	mustRegistry(t, os.WriteFile(config, data, 0600))
	t.Setenv("SYSPI_REGISTRY_CONFIG", config)
	t.Setenv("SYSPI_TEST_REGISTRY_TOKEN", "test-token")
	dir := t.TempDir()
	opts := Options{Root: dir}
	p := project.Project{Name: "consumer", Version: "1.0.0", Usage: []project.Usage{
		{Resource: drive, VersionConstraint: "=1.0.0"},
		{Resource: core, VersionConstraint: "=1.0.0"},
	}}
	mustRegistry(t, p.Write(dir))
	_, err = Run(context.Background(), opts)
	mustRegistry(t, err)
	lockPath := filepath.Join(dir, project.LockFile)
	before, err := os.ReadFile(lockPath)
	mustRegistry(t, err)
	p.Usage[0].VersionConstraint = ">=1.0.0"
	mustRegistry(t, p.Write(dir))
	preview, err := Outdated(context.Background(), opts, []string{drive})
	mustRegistry(t, err)
	after, err := os.ReadFile(lockPath)
	mustRegistry(t, err)
	if string(before) != string(after) {
		t.Fatal("outdated rewrote the installed lock")
	}
	updated, err := Update(context.Background(), opts, []string{drive})
	mustRegistry(t, err)
	for _, result := range []*Result{preview, updated} {
		got := map[string]string{}
		for _, change := range result.Changes {
			got[change.Resource] = change.To
		}
		if len(got) != 2 || got[drive] != "2.0.0" || got[power] != "1.0.0" {
			t.Fatalf("changes = %v, want drive 2.0.0 and power 1.0.0", got)
		}
	}
}

func TestDeliveryRejectsOversizedRoot(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Name: "consumer", Version: "1.0.0"}
	mustRegistry(t, p.Write(root))
	oversized := filepath.Join(root, "payload")
	mustRegistry(t, os.WriteFile(oversized, nil, 0600))
	mustRegistry(t, os.Truncate(oversized, project.MaxArchiveSize+1))
	dest := filepath.Join(root, "delivery.zip")
	mustRegistry(t, os.WriteFile(dest, []byte("previous delivery"), 0600))
	err := Delivery(root, dest, "", time.Unix(0, 0))
	if err == nil || !strings.Contains(err.Error(), "byte limit") {
		t.Fatalf("delivery error = %v, want archive size limit", err)
	}
	preserved, err := os.ReadFile(dest)
	mustRegistry(t, err)
	if string(preserved) != "previous delivery" {
		t.Fatal("failed delivery modified the previous output")
	}
}

func TestUpdateRejectsLockedVersionWithAnotherDigest(t *testing.T) {
	const power = "pkg:generic/example/power"
	cfgDir := t.TempDir()
	serve := func(model string) registry.Endpoint {
		storage, dir := t.TempDir(), t.TempDir()
		p := project.Project{Name: "power", Publisher: "example", Version: "1.0.0"}
		mustRegistry(t, p.Write(dir))
		mustRegistry(t, os.WriteFile(filepath.Join(dir, "Model.kerml"), []byte(model), 0600))
		file := filepath.Join(storage, "power.kpar")
		_, err := project.Bundle(dir, file, time.Unix(0, 0))
		mustRegistry(t, err)
		archive, err := project.OpenArchive(file)
		mustRegistry(t, err)
		entry := registry.Entry{Package: power, Version: "1.0.0", Path: "power.kpar", SHA256: archive.SHA256, Readers: []string{"reader"}}
		mustRegistry(t, archive.Close())
		tokens := map[string]registry.Principal{"reader": {TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("test-token")))}}
		handler, err := registry.New(storage, registry.Config{Entries: []registry.Entry{entry}, Principals: tokens})
		mustRegistry(t, err)
		server := httptest.NewTLSServer(handler)
		t.Cleanup(server.Close)
		ca := filepath.Join(cfgDir, model+".pem")
		mustRegistry(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600))
		return registry.Endpoint{URL: server.URL, CA: ca, TokenEnv: "SYSPI_TEST_REGISTRY_TOKEN"}
	}
	configure := func(endpoints ...registry.Endpoint) {
		config := filepath.Join(cfgDir, "registry.json")
		data, err := json.Marshal(map[string]any{"registries": endpoints})
		mustRegistry(t, err)
		mustRegistry(t, os.WriteFile(config, data, 0600))
		t.Setenv("SYSPI_REGISTRY_CONFIG", config)
	}
	t.Setenv("SYSPI_TEST_REGISTRY_TOKEN", "test-token")
	trusted, other := serve("trusted"), serve("other")
	dir := t.TempDir()
	opts := Options{Root: dir}
	p := project.Project{Name: "consumer", Version: "1.0.0", Usage: []project.Usage{{Resource: power}}}
	mustRegistry(t, p.Write(dir))
	configure(trusted)
	_, err := Run(context.Background(), opts)
	mustRegistry(t, err)
	lockPath := filepath.Join(dir, project.LockFile)
	before, err := os.ReadFile(lockPath)
	mustRegistry(t, err)
	configure(other, trusted)
	if _, err := Update(context.Background(), opts, []string{power}); err == nil {
		t.Error("update replaced a locked version with different content")
	}
	after, err := os.ReadFile(lockPath)
	mustRegistry(t, err)
	if string(before) != string(after) {
		t.Fatal("update rewrote the digest of a locked version")
	}
}

func assertPrivatePackageMode(t *testing.T, name string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(name)
	mustRegistry(t, err)
	if info.Mode().Perm()&0077 != 0 {
		t.Fatalf("delivery ZIP grants group or other access: %04o", info.Mode().Perm())
	}
}

func TestOfflineRegistryPreviewRequiresTransitiveHostedArchive(t *testing.T) {
	ctx := context.Background()
	const registryID = "pkg:generic/example/drive"
	const hostedURL = "https://example.invalid/power.kpar"
	root := t.TempDir()
	lib := filepath.Join(root, project.LibDir)
	mustRegistry(t, os.Mkdir(lib, 0700))
	consumer := project.Project{Name: "consumer", Version: "1.0.0", Usage: []project.Usage{{Resource: registryID}}}
	mustRegistry(t, consumer.Write(root))
	locked := lock.New()
	add := func(resource, name, source string, usages []project.Usage) string {
		dir := t.TempDir()
		p := project.Project{Name: name, Publisher: "example", Version: "1.0.0", Usage: usages}
		mustRegistry(t, p.Write(dir))
		file := filepath.Join(lib, p.InstallName()+project.ArchiveExt)
		_, err := project.Bundle(dir, file, time.Unix(0, 0))
		mustRegistry(t, err)
		a, err := project.OpenArchive(file)
		mustRegistry(t, err)
		entry := lock.Entry{Resource: resource, Kind: lock.KindArchive, Publisher: p.Publisher, Name: p.Name,
			Version: p.Version, Source: source, SHA256: a.SHA256}
		mustRegistry(t, a.Close())
		for _, usage := range usages {
			entry.Usage = append(entry.Usage, lock.Usage{Resource: usage.Resource, VersionConstraint: usage.VersionConstraint})
		}
		locked.Put(entry)
		return file
	}
	hosted := add(hostedURL, "power", hostedURL, nil)
	add(registryID, "drive", "https://registry.example.invalid", []project.Usage{{Resource: hostedURL}})
	_, err := locked.Write(root, project.LockFile)
	mustRegistry(t, err)

	opts := Options{Root: root, Offline: true}
	targets := []string{registryID}
	_, err = Outdated(ctx, opts, targets)
	mustRegistry(t, err)
	mustRegistry(t, os.Remove(hosted))
	for _, state := range []string{"missing", "corrupt"} {
		if state == "corrupt" {
			mustRegistry(t, os.WriteFile(hosted, []byte("invalid archive"), 0600))
		}
		for _, op := range []struct {
			name string
			run  func(context.Context, Options, []string) (*Result, error)
		}{{"outdated", Outdated}, {"update", Update}} {
			if _, err := op.run(ctx, opts, targets); err == nil || !strings.Contains(err.Error(), "offline") || !strings.Contains(err.Error(), hostedURL) {
				t.Errorf("%s accepted %s transitive archive: %v", op.name, state, err)
			}
		}
		_, err := Run(ctx, Options{Root: root, Offline: true, LockOnly: true})
		mustRegistry(t, err)
	}
}
