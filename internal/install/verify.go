// SPDX-License-Identifier: Apache-2.0

package install

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Open-MBEE/SysPI/internal/digest"
	"github.com/Open-MBEE/SysPI/internal/lock"
	"github.com/Open-MBEE/SysPI/internal/origin"
	"github.com/Open-MBEE/SysPI/internal/project"
	"github.com/Open-MBEE/SysPI/internal/version"
)

// Discrepancy is one way the project disagrees with its lock: an installed
// copy under lib/ that is not what the lock recorded, or a usage the lock
// does not cover.
type Discrepancy struct {
	// Resource is the lock entry concerned, or the usage of .project.json.
	Resource string `json:"resource"`
	// Path is the installed copy, relative to the project root; empty when
	// the discrepancy is not about a file.
	Path    string `json:"path,omitempty"`
	Problem string `json:"problem"`
}

func (d *Discrepancy) String() string {
	if d.Path != "" {
		return d.Path + ": " + d.Problem
	}
	return d.Resource + ": " + d.Problem
}

// Verify checks the project at root against its lock without contacting a
// repository and without writing anything: every usage of .project.json has
// a lock entry, and every lock entry's installed copy under lib/ (or local
// directory) is what the lock recorded — its .project.json, the checksums
// its .meta.json records, its tree or .kpar SHA-256 and the usages it
// declares. It returns every discrepancy, in resource order, and the number
// of lock entries checked.
func Verify(root string) ([]Discrepancy, int, error) {
	root, err := projectRoot(root)
	if err != nil {
		return nil, 0, err
	}
	proj, err := project.ReadProject(root)
	if err != nil {
		return nil, 0, err
	}
	l, ok, err := lock.Read(root, project.LockFile)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, 0, fmt.Errorf("%s: no %s; run syspi lock or syspi install first", root, project.LockFile)
	}
	return verifyLock(root, proj, l), len(l.Packages), nil
}

func verifyLock(root string, proj *project.Project, l *lock.Lock) []Discrepancy {
	sort.Slice(l.Packages, func(i, j int) bool { return l.Packages[i].Resource < l.Packages[j].Resource })
	var out []Discrepancy
	for _, u := range proj.Usage {
		out = append(out, verifyUsage(root, l, project.ProjectFile, "usage of "+project.ProjectFile, u, nil)...)
	}
	libDir := filepath.Join(root, project.LibDir)
	for i := range l.Packages {
		e := &l.Packages[i]
		for _, u := range e.Usage {
			out = append(out, verifyUsage(root, l, e.Resource, "usage of "+e.Resource, project.Usage{Resource: u.Resource, VersionConstraint: u.VersionConstraint}, e)...)
		}
		switch e.Kind {
		case lock.KindVCS:
			out = append(out, verifyTree(root, libPath(libDir, e), e)...)
		case lock.KindArchive:
			out = append(out, verifyArchive(root, libPath(libDir, e), e)...)
		case lock.KindLocal:
			out = append(out, verifyLocal(root, e)...)
		case lock.KindStandard:
		default:
			out = append(out, Discrepancy{Resource: e.Resource, Problem: fmt.Sprintf("lock entry has the unknown kind %q; nothing of it can be checked", e.Kind)})
		}
	}
	return out
}

// verifyUsage checks that a declared usage — of the project, or of a locked
// package — has a lock entry at a version its constraint accepts.
func verifyUsage(root string, l *lock.Lock, requester, what string, u project.Usage, parent *lock.Entry) []Discrepancy {
	at := func(problem string) []Discrepancy {
		return []Discrepancy{{Resource: requester, Problem: what + " " + u.Resource + ": " + problem}}
	}
	o, err := usageOrigin(root, u.Resource, parent)
	if err != nil {
		return at(err.Error())
	}
	e := lockedEntry(l, o)
	if e == nil {
		return at("no lock entry; run syspi lock")
	}
	c, err := usageConstraint(u, o)
	if err != nil {
		return at(err.Error())
	}
	if !c.IsZero() && e.Version != "" {
		if v, err := version.Parse(e.Version); err != nil || !c.Check(v) {
			return at("the lock entry is at " + e.Version + ", the usage wants " + c.String())
		}
	}
	if len(o.Checksums) > 0 {
		file := libPath(filepath.Join(root, project.LibDir), e)
		if e.Kind != lock.KindArchive || file == "" {
			return at("checksum pin requires an installed KPAR archive")
		}
		if err := digest.Verify(file, o.Checksums); err != nil {
			return at(err.Error())
		}
	}
	return nil
}

// lockedEntry finds the lock entry a usage resolves to: by repository key
// and recorded location for a vcs resource (repo and repo.git differ, as
// the resolver has it), by the resource itself otherwise.
func lockedEntry(l *lock.Lock, o *origin.Origin) *lock.Entry {
	if o.Kind != origin.VCS {
		return l.Find(o.Identity())
	}
	for i := range l.Packages {
		e := &l.Packages[i]
		if e.Kind != lock.KindVCS {
			continue
		}
		if eo, err := origin.Parse(e.Resource); err == nil && eo.Key() == o.Key() && (e.Source == "" || locationKey(e.Source) == locationKey(o.Source)) {
			return e
		}
	}
	return nil
}

func verifyTree(root, dir string, e *lock.Entry) []Discrepancy {
	p := rel(root, dir)
	at := func(problem string) Discrepancy { return Discrepancy{Resource: e.Resource, Path: p, Problem: problem} }
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return []Discrepancy{at("installed copy missing")}
	}
	var out []Discrepancy
	var skip []string
	if e.MetaGenerated {
		skip = append(skip, project.MetaFile)
	}
	if d, err := digest.TreeExcept(dir, skip...); err != nil {
		out = append(out, at(err.Error()))
	} else if d != e.SHA256 {
		out = append(out, at("tree SHA-256 "+d+" differs from the locked "+e.SHA256))
	}
	meta, hasMeta, err := project.ReadMeta(dir)
	switch {
	case err != nil:
		out = append(out, at(err.Error()))
	case !hasMeta:
		out = append(out, at(project.MetaFile+" missing"))
	default:
		bad, err := project.MismatchedChecksums(dir, meta)
		if err != nil {
			out = append(out, at(err.Error()))
		}
		for _, b := range bad {
			out = append(out, at(b))
		}
	}
	pj, err := project.ReadProject(dir)
	if err != nil {
		return append(out, at(err.Error()))
	}
	return append(out, verifyProject(at, pj, e)...)
}

func verifyArchive(root, file string, e *lock.Entry) []Discrepancy {
	p := rel(root, file)
	at := func(problem string) Discrepancy { return Discrepancy{Resource: e.Resource, Path: p, Problem: problem} }
	if st, err := os.Stat(file); err != nil || st.IsDir() {
		return []Discrepancy{at("installed copy missing")}
	}
	var out []Discrepancy
	if d, err := digest.File(file); err != nil {
		out = append(out, at(err.Error()))
	} else if d != e.SHA256 {
		out = append(out, at("SHA-256 "+d+" differs from the locked "+e.SHA256))
	}
	a, bad, err := project.InspectArchive(file)
	if err != nil {
		return append(out, at(strings.TrimPrefix(err.Error(), file+": ")))
	}
	defer a.Close()
	for _, b := range bad {
		out = append(out, at(b))
	}
	return append(out, verifyProject(at, a.Project, e)...)
}

// verifyLocal reads the local directory as the resolver does: a relative
// source is relative to the project root.
func verifyLocal(root string, e *lock.Entry) []Discrepancy {
	dir := e.Source
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, filepath.FromSlash(dir))
	}
	at := func(problem string) Discrepancy {
		return Discrepancy{Resource: e.Resource, Path: e.Source, Problem: problem}
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return []Discrepancy{at("local directory missing")}
	}
	pj, err := project.ReadProject(dir)
	if err != nil {
		return []Discrepancy{at(err.Error())}
	}
	return verifyProject(at, pj, e)
}

// verifyProject compares the .project.json of an installed copy with what
// the lock recorded of it: publisher, name, version and the declared usages.
func verifyProject(at func(string) Discrepancy, p *project.Project, e *lock.Entry) []Discrepancy {
	var out []Discrepancy
	if p.Publisher != e.Publisher || p.Name != e.Name || p.Version != e.Version {
		out = append(out, at(fmt.Sprintf("%s says %s %s, the lock %s %s", project.ProjectFile, installName(p.Publisher, p.Name), p.Version, installName(e.Publisher, e.Name), e.Version)))
	}
	declared := make([]string, 0, len(p.Usage))
	for _, u := range p.Usage {
		declared = append(declared, usageKey(u.Resource, u.VersionConstraint))
	}
	locked := make([]string, 0, len(e.Usage))
	for _, u := range e.Usage {
		locked = append(locked, usageKey(u.Resource, u.VersionConstraint))
	}
	sort.Strings(declared)
	sort.Strings(locked)
	for _, u := range missingFrom(declared, locked) {
		out = append(out, at("declares usage "+usageText(u)+", which the lock does not record"))
	}
	for _, u := range missingFrom(locked, declared) {
		out = append(out, at("the lock records usage "+usageText(u)+", which "+project.ProjectFile+" no longer declares"))
	}
	return out
}

// usageKey joins a usage's resource and constraint with a byte neither can
// hold, so "a 1.0.0" with no constraint and "a" constrained to 1.0.0 differ.
func usageKey(resource, constraint string) string {
	return resource + "\x00" + constraint
}

// usageText renders a usageKey for a message.
func usageText(key string) string {
	resource, constraint, _ := strings.Cut(key, "\x00")
	if constraint == "" {
		return resource
	}
	return resource + " " + constraint
}

func installName(publisher, name string) string {
	if publisher == "" {
		return name
	}
	return publisher + "/" + name
}

// missingFrom lists the sorted strings of a that b lacks.
func missingFrom(a, b []string) []string {
	have := map[string]bool{}
	for _, s := range b {
		have[s] = true
	}
	var out []string
	for _, s := range a {
		if !have[s] {
			out = append(out, s)
		}
	}
	return out
}
