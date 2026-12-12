// SPDX-License-Identifier: Apache-2.0

package install

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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

func TestPrivatePackageSecurityRejectsDifferentOwner(t *testing.T) {
	expected, err := privatePackageDescriptor()
	mustRegistry(t, err)
	defer syscall.LocalFree(syscall.Handle(expected))
	dacl, ok := packageSecurityString(expected, daclSecurityInformation)
	if !ok {
		t.Fatal("could not read the private package DACL")
	}
	// S-1-5-7 denotes Anonymous Logon, distinct from the process user.
	other, err := parsePackageDescriptor("O:S-1-5-7" + dacl)
	mustRegistry(t, err)
	defer syscall.LocalFree(syscall.Handle(other))
	if !packageSecurityMatches(expected, expected) || packageSecurityMatches(other, expected) {
		t.Fatal("private package security must match both owner and protected DACL")
	}
}
