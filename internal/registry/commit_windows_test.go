// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitLongWindowsReleasePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("storage-", 16), strings.Repeat("nested-", 20))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(dir, ".upload-test.kpar")
	final := filepath.Join(dir, "published-"+strings.Repeat("a", 64)+".kpar")
	if err := os.WriteFile(staged, []byte("archive"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := commitRelease(staged, final); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(final); err != nil || string(got) != "archive" {
		t.Fatalf("published contents: %q, %v", got, err)
	}
}
