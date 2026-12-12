// SPDX-License-Identifier: Apache-2.0

package install

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Open-MBEE/SysPI/internal/project"
)

func TestDeliveryPreservesModelDestination(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Name: "consumer", Version: "1.0.0"}
	mustRegistry(t, p.Write(root))
	model := filepath.Join(root, "Model.kerml")
	original := "package Model {}\n"
	mustRegistry(t, os.WriteFile(model, []byte(original), 0600))
	if err := Delivery(root, model, "", time.Unix(0, 0)); err == nil {
		t.Error("export accepted a model file as its destination")
	}
	contents, err := os.ReadFile(model)
	mustRegistry(t, err)
	if string(contents) != original {
		t.Fatal("export changed the model")
	}
}

func TestDeliveryResolvesParentSymlinkBeforeDotDot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows resolves dot-dot lexically in filesystem paths")
	}
	root := t.TempDir()
	p := project.Project{Name: "consumer", Version: "1.0.0"}
	mustRegistry(t, p.Write(root))
	outer := t.TempDir()
	actual := filepath.Join(outer, "actual")
	nested := filepath.Join(actual, "nested")
	mustRegistry(t, os.MkdirAll(nested, 0700))
	link := filepath.Join(outer, "link")
	if err := os.Symlink(nested, link); errors.Is(err, os.ErrPermission) {
		t.Skipf("creating symlinks is unavailable: %v", err)
	} else {
		mustRegistry(t, err)
	}
	name := "delivery.zip"
	wrong := filepath.Join(outer, name)
	original := "unrelated file"
	mustRegistry(t, os.WriteFile(wrong, []byte(original), 0600))
	// Joining the path would erase the component order being tested.
	out := link + string(os.PathSeparator) + ".." + string(os.PathSeparator) + name
	mustRegistry(t, Delivery(root, out, "", time.Unix(0, 0)))
	contents, err := os.ReadFile(wrong)
	mustRegistry(t, err)
	if string(contents) != original {
		t.Fatal("export replaced the file at the lexically cleaned path")
	}
	archive, err := zip.OpenReader(filepath.Join(actual, name))
	mustRegistry(t, err)
	mustRegistry(t, archive.Close())
}

func TestDeliveryPreservesOwnerOnlyPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses ACLs instead of POSIX permission bits")
	}
	root := t.TempDir()
	p := project.Project{Name: "consumer", Version: "1.0.0"}
	mustRegistry(t, p.Write(root))
	out := filepath.Join(t.TempDir(), "delivery.zip")
	for range 2 {
		mustRegistry(t, Delivery(root, out, "", time.Unix(0, 0)))
		assertPrivatePackageMode(t, out)
	}
}

func TestDeliveryPreservesIndexUsedAsDestination(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Name: "consumer", Version: "1.0.0"}
	mustRegistry(t, p.Write(root))
	index := filepath.Join(root, "index.zip")
	original := "{}"
	mustRegistry(t, os.WriteFile(index, []byte(original), 0600))
	if err := Delivery(root, index, index, time.Unix(0, 0)); err == nil {
		t.Error("export accepted its index as the destination")
	}
	contents, err := os.ReadFile(index)
	mustRegistry(t, err)
	if string(contents) != original {
		t.Fatal("export changed the index")
	}
}
