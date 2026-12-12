// SPDX-License-Identifier: Apache-2.0

package install

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

const maxLinkHops = 255

// resolveMounted resolves links through the visible portions of a WASI path.
// Unavailable ancestors can precede a deeper preopen, but cannot resolve on their own.
func resolveMounted(path string, lstat func(string) (fs.FileInfo, error), readlink func(string) (string, error)) (string, error) {
	volume := filepath.VolumeName(path)
	root := volume + string(filepath.Separator)
	pending := splitPath(strings.TrimPrefix(path, root))
	resolved := root
	var unmounted error
	for hops := 0; len(pending) > 0; {
		name := pending[0]
		pending = pending[1:]
		if name == ".." {
			if unmounted != nil {
				return "", unmounted
			}
			resolved = filepath.Dir(resolved)
			continue
		}
		next := filepath.Join(resolved, name)
		info, err := lstat(next)
		if err != nil {
			resolved, unmounted = next, err
			continue
		}
		unmounted = nil
		if info.Mode()&fs.ModeSymlink == 0 {
			resolved = next
			continue
		}
		if hops++; hops > maxLinkHops {
			return "", fmt.Errorf("%s: too many symbolic links", path)
		}
		target, err := readlink(next)
		if err != nil {
			return "", err
		}
		if filepath.IsAbs(target) {
			resolved = root
			target = strings.TrimPrefix(target, filepath.VolumeName(target))
		}
		pending = append(splitPath(target), pending...)
	}
	// A path with no readable directory at all, such as a link out of the mount, does not resolve.
	if unmounted != nil {
		return "", unmounted
	}
	return resolved, nil
}

func splitPath(path string) []string {
	var names []string
	for _, name := range strings.Split(path, string(filepath.Separator)) {
		if name != "" && name != "." {
			names = append(names, name)
		}
	}
	return names
}
