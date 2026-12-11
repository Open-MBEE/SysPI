// SPDX-License-Identifier: Apache-2.0

package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Open-MBEE/SysPI/internal/lock"
	"github.com/Open-MBEE/SysPI/internal/project"
)

// ModelSource is one textual dependency model: a path unique in the export and its bytes.
type ModelSource struct {
	Path string
	Data []byte
}

// DependencyModels reads verified textual sources from the project's lock closure.
func DependencyModels(root string) ([]ModelSource, error) {
	root, err := projectRoot(root)
	if err != nil {
		return nil, err
	}
	p, err := project.ReadProject(root)
	if err != nil {
		return nil, err
	}
	if len(p.Usage) == 0 {
		return nil, nil
	}
	l, ok, err := lock.Read(root, project.LockFile)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s: no %s; run syspi install", root, project.LockFile)
	}
	if discrepancies := verifyLock(root, p, l); len(discrepancies) > 0 {
		return nil, fmt.Errorf("dependency source export requires a verified installation: %s", discrepancies[0])
	}

	type usage struct {
		resource string
		parent   *lock.Entry
	}
	queue := make([]usage, 0, len(p.Usage))
	for _, u := range p.Usage {
		queue = append(queue, usage{resource: u.Resource})
	}
	seen := make(map[string]bool)
	staged := make(map[string]bool)
	type export struct {
		dir, prefix string
		editable    bool
		models      []project.TextModel
	}
	var exports []export
	for i := 0; i < len(queue); i++ {
		o, err := usageOrigin(root, queue[i].resource, queue[i].parent)
		if err != nil {
			return nil, err
		}
		e := lockedEntry(l, o)
		if e == nil {
			return nil, fmt.Errorf("%s: missing lock entry for %s", root, queue[i].resource)
		}
		if seen[e.Resource] {
			continue
		}
		seen[e.Resource] = true
		for _, u := range e.Usage {
			queue = append(queue, usage{resource: u.Resource, parent: e})
		}

		if e.Kind == lock.KindStandard {
			continue
		}
		dir := libPath(filepath.Join(root, project.LibDir), e)
		if e.Kind == lock.KindLocal {
			dir = e.Source
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(root, filepath.FromSlash(dir))
			}
			dir, err = physicalDirectory(dir)
			if err != nil {
				return nil, fmt.Errorf("resolve editable project %q: %w", e.Source, err)
			}
		}
		dir = filepath.Clean(dir)
		if staged[dir] {
			continue
		}
		staged[dir] = true
		prefix := fmt.Sprintf("dependency-%d/", i)
		var models []project.TextModel
		if e.Kind == lock.KindArchive {
			models, err = lockedTextModels(dir, e.SHA256)
		} else {
			models, err = directoryTextModels(dir)
		}
		if err != nil {
			return nil, err
		}
		exports = append(exports, export{dir: dir, prefix: prefix, editable: e.Kind == lock.KindLocal, models: models})
	}

	// A model that an editable project inside another one exports is not exported by the outer too.
	// Directories are compared as files, so a usage spelled in another case still matches.
	directories := make(map[string]os.FileInfo)
	directory := func(dir string) os.FileInfo {
		info, ok := directories[dir]
		if !ok {
			info, _ = os.Stat(dir)
			directories[dir] = info
		}
		return info
	}
	exportedBy := func(inner export, dir os.FileInfo, name string) bool {
		if !inner.editable || !os.SameFile(dir, directory(inner.dir)) {
			return false
		}
		for _, m := range inner.models {
			if m.Name == name {
				return true
			}
		}
		return false
	}
	var sources []ModelSource
	for o, outer := range exports {
		for _, m := range outer.models {
			nested := false
			parts := strings.Split(m.Name, "/")
			for depth := 1; outer.editable && !nested && depth < len(parts); depth++ {
				dir := directory(filepath.Join(outer.dir, filepath.Join(parts[:depth]...)))
				for i, inner := range exports {
					if i != o && dir != nil && exportedBy(inner, dir, strings.Join(parts[depth:], "/")) {
						nested = true
						break
					}
				}
			}
			if !nested {
				sources = append(sources, ModelSource{Path: outer.prefix + m.Name, Data: m.Data})
			}
		}
	}
	return sources, nil
}

func lockedTextModels(file, sha256 string) ([]project.TextModel, error) {
	a, err := project.OpenArchive(file)
	if err != nil {
		return nil, err
	}
	defer a.Close()
	if a.SHA256 != sha256 {
		return nil, fmt.Errorf("%s: archive no longer matches the lock", file)
	}
	return a.TextModels()
}

func directoryTextModels(dir string) ([]project.TextModel, error) {
	members, err := project.Members(dir)
	if err != nil {
		return nil, err
	}
	var models []project.TextModel
	for _, member := range project.TextModelMembers(members) {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(member)))
		if err != nil {
			return nil, err
		}
		models = append(models, project.TextModel{Name: member, Data: data})
	}
	return models, nil
}
