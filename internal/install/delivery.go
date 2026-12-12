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
	"strings"
	"time"

	"github.com/Open-MBEE/SysPI/internal/lock"
	"github.com/Open-MBEE/SysPI/internal/origin"
	"github.com/Open-MBEE/SysPI/internal/project"
)

// Delivery exports a workspace that can be unpacked and verified offline.
func Delivery(root, out, index string, created time.Time) error {
	out, err := deliveryDestination(out)
	if err != nil {
		return err
	}
	if index != "" {
		indexInfo, err := os.Stat(index)
		if err != nil {
			return err
		}
		if outInfo, err := os.Stat(out); err == nil && os.SameFile(indexInfo, outInfo) {
			return fmt.Errorf("the delivery output cannot overwrite the model index")
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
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

	rootKPAR := p.InstallName() + project.ArchiveExt
	excluded := []string{rootKPAR}
	if rel, err := filepath.Rel(root, out); err == nil && filepath.IsLocal(rel) {
		excluded = append(excluded, filepath.ToSlash(rel))
	}

	work, err := os.MkdirTemp("", "syspi-delivery-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	bundle := filepath.Join(work, rootKPAR)
	if _, err := project.BundleWithIndex(root, bundle, created, index, excluded...); err != nil {
		return err
	}
	verified, err := project.OpenArchive(bundle)
	if err != nil {
		return fmt.Errorf("verifying delivery root KPAR: %w", err)
	}
	if err := verified.Close(); err != nil {
		return err
	}
	model, err := zip.OpenReader(bundle)
	if err != nil {
		return err
	}
	defer model.Close()

	tmp, err := createPrivatePackageFile(filepath.Dir(out))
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
	if err := addDeliveryFile(archive, bundle, rootKPAR, verified.SHA256); err != nil {
		return err
	}
	lockMember, err := archive.CreateHeader(deliveryHeader(project.LockFile, zip.Deflate))
	if err != nil {
		return err
	}
	if _, err := lockMember.Write(locked.Marshal()); err != nil {
		return err
	}
	r := resolver{libDir: filepath.Join(root, project.LibDir)}
	archived := make(map[string]string)
	for _, entry := range locked.Packages {
		if entry.Kind == lock.KindStandard {
			continue
		}
		file := r.lockedArchivePath(&entry)
		name := path.Join(project.LibDir, filepath.Base(file))
		if previous, ok := archived[name]; ok {
			if previous != entry.SHA256 {
				return fmt.Errorf("conflicting archive checksums for %s", name)
			}
			continue
		}
		archived[name] = entry.SHA256
		if err := addDeliveryFile(archive, file, name, entry.SHA256); err != nil {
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

func deliveryDestination(out string) (string, error) {
	parent, name := filepath.Split(out)
	if !strings.EqualFold(filepath.Ext(name), ".zip") {
		return "", fmt.Errorf("delivery destination must end in .zip")
	}
	if parent == "" {
		parent = "."
	}
	// Resolve links before Abs or Join can collapse a following dot-dot.
	parent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	out = filepath.Join(parent, name)
	info, err := os.Lstat(out)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err == nil && !info.Mode().IsRegular() {
		return "", fmt.Errorf("delivery destination %s is not a regular file", out)
	}
	return out, nil
}

func deliveryHeader(name string, method uint16) *zip.FileHeader {
	h := &zip.FileHeader{Name: name, Method: method}
	h.SetMode(0600)
	return h
}

func addDeliveryFile(archive *zip.Writer, file, name, expected string) error {
	source, err := os.Open(file)
	if err != nil {
		return err
	}
	defer source.Close()
	dest, err := archive.CreateHeader(deliveryHeader(name, zip.Store))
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
