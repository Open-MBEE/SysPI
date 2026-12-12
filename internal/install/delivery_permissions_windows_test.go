// SPDX-License-Identifier: Apache-2.0

package install

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Open-MBEE/SysPI/internal/lock"
	"github.com/Open-MBEE/SysPI/internal/project"
)

func TestDeliveryWin32Path(t *testing.T) {
	for input, want := range map[string]string{
		`C:\work\delivery.zip`:        `\\?\C:\work\delivery.zip`,
		`\\server\share\delivery.zip`: `\\?\UNC\server\share\delivery.zip`,
		`\\?\C:\work\delivery.zip`:    `\\?\C:\work\delivery.zip`,
	} {
		if got := deliveryWin32Path(input); got != want {
			t.Errorf("deliveryWin32Path(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDeliveryWithLongTemporaryPath(t *testing.T) {
	root := t.TempDir()
	p := project.Project{Name: "consumer", Version: "1.0.0"}
	mustRegistry(t, p.Write(root))
	outputRoot := t.TempDir()
	const parentLength = 240
	for len(outputRoot) < parentLength {
		n := min(80, parentLength-len(outputRoot)-1)
		if n <= 0 {
			break
		}
		outputRoot = filepath.Join(outputRoot, strings.Repeat("x", n))
	}
	mustRegistry(t, os.MkdirAll(outputRoot, 0700))
	out := filepath.Join(outputRoot, "out.zip")
	if len(out) >= 260 || len(filepath.Join(outputRoot, ".syspi-delivery-"+strings.Repeat("0", 32))) < 260 {
		t.Fatalf("fixture does not straddle the legacy Windows path limit: %s", out)
	}
	mustRegistry(t, Delivery(root, out, "", time.Unix(0, 0)))
	archive, err := zip.OpenReader(out)
	mustRegistry(t, err)
	mustRegistry(t, archive.Close())
}

func TestPrivateRegistryArchiveReuseDoesNotStageOnWindows(t *testing.T) {
	dir := t.TempDir()
	f, err := createPrivatePackageFile(dir)
	mustRegistry(t, err)
	mustRegistry(t, f.Close())
	if !isPrivatePackageFile(f.Name()) {
		t.Fatal("the ACL applied at creation was not recognized")
	}
	r := &resolver{libDir: filepath.Join(dir, "no-staging-directory")}
	entry := &lock.Entry{Resource: "pkg:generic/example/power"}
	mustRegistry(t, r.protectRegistryArchive(entry, f.Name()))
	if r.stage != "" || len(r.items) != 0 {
		t.Fatal("private registry archive reuse staged a replacement")
	}
}
