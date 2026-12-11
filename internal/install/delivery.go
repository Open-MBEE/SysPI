// SPDX-License-Identifier: Apache-2.0

package install

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/Open-MBEE/SysPI/internal/lock"
	"github.com/Open-MBEE/SysPI/internal/origin"
	"github.com/Open-MBEE/SysPI/internal/project"
)

// Delivery exports a workspace that can be unpacked and verified offline.
func Delivery(root, out, index string, created time.Time) error {
	p, err := project.ReadProject(root)
	if err != nil {
		return err
	}
	locked, ok, err := lock.Read(root, project.LockFile)
	if err != nil {
		return err
	}
	if !ok {
		if len(p.Usage) != 0 {
			return fmt.Errorf("run syspi install before exporting a project with dependencies")
		}
		locked = lock.New()
	}
	if issues := verifyLock(root, p, locked); len(issues) > 0 {
		return fmt.Errorf("cannot export an unverified dependency: %s", issues[0].String())
	}
	for _, e := range locked.Packages {
		if e.Kind == lock.KindStandard {
			continue
		}
		o, err := origin.Parse(e.Resource)
		if err != nil || e.Kind != lock.KindArchive || o.Kind == origin.LocalArchive {
			return fmt.Errorf("delivery requires portable KPAR dependencies: %s", e.Resource)
		}
	}

	work, err := os.MkdirTemp("", "syspi-delivery-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	bundle := filepath.Join(work, p.InstallName()+project.ArchiveExt)
	if _, err := project.BundleWithIndex(root, bundle, created, index); err != nil {
		return err
	}
	model, err := zip.OpenReader(bundle)
	if err != nil {
		return err
	}
	defer model.Close()

	tmp, err := os.CreateTemp(filepath.Dir(out), ".syspi-delivery-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	archive := zip.NewWriter(tmp)
	for _, member := range model.File {
		if err := archive.Copy(member); err != nil {
			return err
		}
	}
	if err := addDeliveryFile(archive, bundle, p.InstallName()+project.ArchiveExt, ""); err != nil {
		return err
	}
	lockMember, err := archive.Create(project.LockFile)
	if err != nil {
		return err
	}
	if _, err := lockMember.Write(locked.Marshal()); err != nil {
		return err
	}
	r := resolver{libDir: filepath.Join(root, project.LibDir)}
	for _, entry := range locked.Packages {
		if entry.Kind == lock.KindStandard {
			continue
		}
		file := r.lockedArchivePath(&entry)
		if err := addDeliveryFile(archive, file, path.Join(project.LibDir, filepath.Base(file)), entry.SHA256); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), out)
}

func addDeliveryFile(archive *zip.Writer, file, name, expected string) error {
	source, err := os.Open(file)
	if err != nil {
		return err
	}
	defer source.Close()
	dest, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		return err
	}
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(dest, hash), source); err != nil {
		return err
	}
	if expected != "" && fmt.Sprintf("%x", hash.Sum(nil)) != expected {
		return fmt.Errorf("%s changed while export was running", name)
	}
	return nil
}
