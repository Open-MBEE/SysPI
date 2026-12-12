// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Open-MBEE/SysPI/internal/lock"
	"github.com/Open-MBEE/SysPI/internal/project"
)

func TestNamedInstallPreservesConstraint(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	consumer := t.TempDir()
	source := t.TempDir()
	const resource = "pkg:generic/example/power"
	p := project.Project{Name: "consumer", Version: "1.0.0", Usage: []project.Usage{
		{Resource: resource, VersionConstraint: "<2.0.0"},
	}}
	check(p.Write(consumer))
	manifest := filepath.Join(consumer, project.ProjectFile)
	before, err := os.ReadFile(manifest)
	check(err)
	library := project.Project{Name: "power", Publisher: "example", Version: "1.0.0"}
	check(library.Write(source))
	lib := filepath.Join(consumer, project.LibDir)
	check(os.Mkdir(lib, 0700))
	filename := filepath.Join(lib, library.InstallName()+project.ArchiveExt)
	_, err = project.Bundle(source, filename, time.Unix(0, 0))
	check(err)
	archive, err := project.OpenArchive(filename)
	check(err)
	check(archive.Close())
	locked := lock.New()
	locked.Put(lock.Entry{Resource: resource, Kind: lock.KindArchive, Publisher: library.Publisher, Name: library.Name,
		Version: library.Version, SHA256: archive.SHA256, Source: "https://registry.example"})
	_, err = locked.Write(consumer, project.LockFile)
	check(err)
	check(cmdInstall(context.Background(), "install", []string{"-C", consumer, "-offline", "example/power"}, io.Discard, io.Discard, false))
	after, err := os.ReadFile(manifest)
	check(err)
	if string(after) != string(before) {
		t.Fatal("named install changed the project manifest")
	}
}
