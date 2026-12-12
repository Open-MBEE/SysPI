// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package registry

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCommitReleaseSyncFailure(t *testing.T) {
	dir := t.TempDir()
	staged, final := filepath.Join(dir, "upload"), filepath.Join(dir, "release")
	if err := os.WriteFile(staged, []byte("archive"), 0600); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("directory sync failed")
	err := linkAndSync(staged, final, func() error {
		if _, err := os.Stat(final); err != nil {
			t.Fatalf("sync before link: %v", err)
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("lost sync error: %v", err)
	}
	if _, err := os.Stat(final); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed release still discoverable: %v", err)
	}
}
