// SPDX-License-Identifier: Apache-2.0

package install

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveMountedMatchesEvalSymlinks(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "real", "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(root, "relative")); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "absolute")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "relative", "project"), filepath.Join(root, "real", "up")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"real/project", "relative/project", "absolute/project", "relative/up", "absolute/up/../project"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		want, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := resolveMounted(path, os.Lstat, os.Readlink)
		if err != nil || got != want {
			t.Errorf("resolveMounted(%s) = %q, %v; want %q", name, got, err, want)
		}
	}
	if _, err := resolveMounted(filepath.Join(root, "missing"), os.Lstat, os.Readlink); err == nil {
		t.Error("a missing directory below the mount resolved")
	}
}

// A WASI host that preopens /work/project refuses lstat on / and /work.
func TestResolveMountedKeepsDirectoriesAboveTheMount(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "work", "project", "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(root, "work", "project", "link")); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
	mount := filepath.Join(root, "work", "project")
	lstat := func(path string) (fs.FileInfo, error) {
		if path != mount && !strings.HasPrefix(path, mount+string(filepath.Separator)) {
			return nil, &fs.PathError{Op: "lstat", Path: path, Err: fs.ErrInvalid}
		}
		return os.Lstat(path)
	}
	for name, want := range map[string]string{".": mount, "link": filepath.Join(mount, "real")} {
		got, err := resolveMounted(filepath.Join(mount, name), lstat, os.Readlink)
		if err != nil || got != want {
			t.Errorf("resolveMounted(%s) = %q, %v; want %q", name, got, err, want)
		}
	}
	if _, err := resolveMounted(filepath.Join(mount, "missing"), lstat, os.Readlink); err == nil {
		t.Error("a missing directory below the mount resolved")
	}
}
