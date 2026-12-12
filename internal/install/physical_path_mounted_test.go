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
	// A link target's ".." applies to what the link before it names, not to its spelling.
	if err := os.MkdirAll(filepath.Join(root, "other", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "other", "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("other", "sub"), filepath.Join(root, "deep")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("deep", ".."), filepath.Join(root, "jump")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"real/project", "relative/project", "absolute/project", "relative/up", "absolute/up/../project", "jump/project", "deep/../project"} {
		path := root + string(filepath.Separator) + filepath.FromSlash(name)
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
	if err := os.Symlink(filepath.Join(mount, "real"), filepath.Join(mount, "absolute")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "elsewhere"), filepath.Join(mount, "outside")); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveMounted(filepath.Join(mount, "outside"), lstat, os.Readlink); err == nil {
		t.Error("a link out of the mount resolved")
	}
	for name, want := range map[string]string{".": mount, "link": filepath.Join(mount, "real"), "absolute": filepath.Join(mount, "real")} {
		got, err := resolveMounted(filepath.Join(mount, name), lstat, os.Readlink)
		if err != nil || got != want {
			t.Errorf("resolveMounted(%s) = %q, %v; want %q", name, got, err, want)
		}
	}
	if _, err := resolveMounted(filepath.Join(mount, "missing"), lstat, os.Readlink); err == nil {
		t.Error("a missing directory below the mount resolved")
	}
}

func TestResolveMountedFindsPreopenBelowVisibleAncestor(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	mustRegistry(t, err)
	work := filepath.Join(root, "work")
	gap := filepath.Join(work, "team")
	project := filepath.Join(gap, "project")
	mustRegistry(t, os.MkdirAll(project, 0700))
	lstat := func(path string) (fs.FileInfo, error) {
		if path == gap {
			return nil, &fs.PathError{Op: "lstat", Path: path, Err: fs.ErrNotExist}
		}
		return os.Lstat(path)
	}
	got, err := resolveMounted(project, lstat, os.Readlink)
	if err != nil || got != project {
		t.Fatalf("resolveMounted(%q) = %q, %v", project, got, err)
	}
	if _, err := resolveMounted(gap, lstat, os.Readlink); err == nil {
		t.Fatal("inaccessible intermediate directory resolved on its own")
	}
}
