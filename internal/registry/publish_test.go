// SPDX-License-Identifier: Apache-2.0
package registry

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Open-MBEE/SysPI/internal/project"
)

func TestPublish(t *testing.T) {
	storage, src := t.TempDir(), t.TempDir()
	cfg := Config{Principals: map[string]Principal{}, Namespaces: map[string]Policy{"test": {Publishers: []string{"writer"}, Readers: []string{"reader"}}}}
	for _, name := range []string{"reader", "writer"} {
		cfg.Principals[name] = Principal{TokenSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(name)))}
	}
	p := project.Project{Name: "sensor", Publisher: "test", Version: "1.0.0"}
	if err := p.Write(src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "Sensor.kerml"), []byte("package Sensor {}"), 0600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "sensor.kpar")
	if _, err := project.Bundle(src, file, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	server, err := New(storage, cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := "/v1/packages/test/sensor/1.0.0.kpar"
	call := func(method, path, user string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+user)
		if method == "PUT" {
			req.Header.Set("If-None-Match", "*")
		}
		response := httptest.NewRecorder()
		server.ServeHTTP(response, req)
		return response
	}
	for _, tc := range []struct {
		user, path string
		data       []byte
		status     int
	}{
		{"unknown", path, data, 401}, {"reader", path, data, 403}, {"writer", path, []byte("broken"), 422},
		{"writer", strings.Replace(path, "sensor", "other", 1), data, 422}, {"writer", strings.Replace(path, "test", "other", 1), data, 403},
	} {
		if got := call("PUT", tc.path, tc.user, tc.data); got.Code != tc.status {
			t.Fatalf("got %d, want %d", got.Code, tc.status)
		}
	}
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- call("PUT", path, "writer", data).Code }()
	}
	a, b := <-results, <-results
	if !(a == 201 && b == 412 || a == 412 && b == 201) {
		t.Fatalf("concurrent uploads: %d %d", a, b)
	}
	for range 2 {
		archive := "/v1/archive?package=pkg:generic/test/sensor&version=1.0.0"
		if got := call("GET", archive, "reader", nil); got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), data) {
			t.Fatal("download mismatch")
		}
		if got := call("GET", archive, "writer", nil); got.Code != 404 {
			t.Fatal("writer also granted read")
		}
		server, err = New(storage, cfg)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestPublishingDestination(t *testing.T) {
	c := Client{endpoints: []Endpoint{{Name: "one"}, {Name: "two"}}}
	if _, err := c.destination(""); err == nil {
		t.Fatal("ambiguous default")
	}
	if _, err := c.destination("missing"); err == nil {
		t.Fatal("unknown destination")
	}
	c.endpoints[1].DefaultPublish = true
	if ep, err := c.destination(""); err != nil || ep.Name != "two" {
		t.Fatal("incorrect default")
	}
	if ep, err := c.destination("one"); err != nil || ep.Name != "one" {
		t.Fatal("incorrect named destination")
	}
}
