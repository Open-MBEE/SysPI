// SPDX-License-Identifier: Apache-2.0

package install

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/Open-MBEE/SysPI/internal/digest"
	"github.com/Open-MBEE/SysPI/internal/lock"
	"github.com/Open-MBEE/SysPI/internal/project"
	"github.com/Open-MBEE/SysPI/internal/registry"
	"github.com/Open-MBEE/SysPI/internal/version"
)

func (r *resolver) solveRegistry(req request) error {
	id := req.identity
	pending := pendingRequests(r.queue, id)
	saved := r.saveChoice()
	attempt := func(candidate registry.Candidate, old *lock.Entry) error {
		v, err := version.Parse(candidate.Version)
		if err != nil {
			return err
		}
		if err := checkPendingVersion(pending, id, v); err != nil {
			return err
		}
		entry, reused, err := r.reuseLocked(old)
		if err == nil && !reused {
			entry, err = r.fetchRegistry(id, candidate)
		}
		if err == nil {
			r.chosen[id] = entry
			r.fresh.Put(*entry)
			err = r.solve()
		}
		var conflict conflictError
		if errors.As(err, &conflict) {
			if restoreErr := r.restoreChoice(saved); restoreErr != nil {
				return restoreErr
			}
		}
		return err
	}
	old := r.locked(id, req.constraint)
	updating := r.updating(req.origin)
	updateRun := r.opts.UpdateAll || len(r.opts.Update) > 0
	var firstConflict error
	if old != nil && (!updating || r.opts.Offline) {
		err := attempt(registry.Candidate{Release: registry.Release{Version: old.Version, SHA256: old.SHA256}, Registry: old.Source}, old)
		var conflict conflictError
		if updateRun || !errors.As(err, &conflict) || r.opts.Offline {
			return err
		}
		firstConflict = err
	}
	if r.opts.Offline {
		return fmt.Errorf("offline: no compatible lock for %s", id)
	}
	client, err := r.registryClient()
	if err != nil {
		return err
	}
	candidates, err := client.Versions(r.ctx, id)
	if err != nil {
		return err
	}
	for _, c := range candidates {
		if _, err := version.Parse(c.Version); err != nil {
			return err
		}
	}
	slices.SortFunc(candidates, func(a, b registry.Candidate) int {
		va, _ := version.Parse(a.Version)
		vb, _ := version.Parse(b.Version)
		if compared := vb.Compare(va); compared != 0 {
			return compared
		}
		return strings.Compare(a.Version, b.Version)
	})
	for _, candidate := range candidates {
		v, _ := version.Parse(candidate.Version)
		if !req.constraint.Check(v) || (old != nil && !updating && old.Version == candidate.Version) {
			continue
		}
		// A locked version keeps its digest, whichever registry now lists it.
		if old != nil && old.Version == candidate.Version {
			if old.SHA256 != candidate.SHA256 {
				return fmt.Errorf("registry %s lists %s %s with a digest that differs from the lock", candidate.Registry, id, candidate.Version)
			}
			if old.Source == candidate.Registry {
				return attempt(candidate, old)
			}
		}
		err := attempt(candidate, nil)
		if updating {
			return err
		}
		var conflict conflictError
		if !errors.As(err, &conflict) {
			return err
		}
		if firstConflict == nil {
			firstConflict = err
		}
	}
	if firstConflict != nil {
		return firstConflict
	}
	return conflictf("%s: no registry version of %s satisfies %s", req.requester, id, req.constraint)
}

func (r *resolver) registryClient() (*registry.Client, error) {
	if r.registries == nil {
		client, err := registry.LoadClient()
		if err != nil {
			return nil, err
		}
		r.registries = client
	}
	return r.registries, nil
}

func (r *resolver) fetchRegistry(id string, candidate registry.Candidate) (*lock.Entry, error) {
	if r.opts.Offline {
		return nil, fmt.Errorf("offline: %s is not installed", id)
	}
	client, err := r.registryClient()
	if err != nil {
		return nil, err
	}
	body, err := client.Archive(r.ctx, candidate.Registry, id, candidate.Version)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	file, err := createPrivatePackageFile(os.TempDir())
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	n, copyErr := io.Copy(file, io.LimitReader(body, project.MaxArchiveSize+1))
	closeErr := file.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return nil, err
	}
	if n > project.MaxArchiveSize {
		return nil, fmt.Errorf("registry archive exceeds size limit")
	}
	if err := digest.Verify(file.Name(), []digest.Checksum{{Algorithm: "sha256", Value: candidate.SHA256}}); err != nil {
		return nil, err
	}
	a, err := project.OpenArchive(file.Name())
	if err != nil {
		return nil, err
	}
	defer a.Close()
	p := a.Project
	if a.SHA256 != candidate.SHA256 || p.Version != candidate.Version || "pkg:generic/"+p.Publisher+"/"+p.Name != id {
		return nil, fmt.Errorf("registry archive does not match %s %s", id, candidate.Version)
	}
	entry := &lock.Entry{Resource: id, Kind: lock.KindArchive, Publisher: p.Publisher, Name: p.Name,
		Version: p.Version, Source: candidate.Registry, SHA256: a.SHA256}
	return entry, r.installArchive(entry, a, file.Name())
}
