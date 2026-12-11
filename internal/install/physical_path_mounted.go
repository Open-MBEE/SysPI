// SPDX-License-Identifier: Apache-2.0

package install

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

const maxLinkHops = 255

// resolveMounted resolves the symbolic links of an absolute path whose leading directories
// the host may not expose, as above a WASI preopen: those are kept as they are named.
func resolveMounted(path string, lstat func(string) (fs.FileInfo, error), readlink func(string) (string, error)) (string, error) {
	path = filepath.Clean(path)
	volume := filepath.VolumeName(path)
	root := volume + string(filepath.Separator)
	pending := splitPath(strings.TrimPrefix(path, root))
	resolved, mounted := root, false
	for hops := 0; len(pending) > 0; {
		name := pending[0]
		pending = pending[1:]
		if name == ".." {
			resolved = filepath.Dir(resolved)
			continue
		}
		next := filepath.Join(resolved, name)
		info, err := lstat(next)
		if err != nil {
			if mounted {
				return "", err
			}
			resolved = next
			continue
		}
		mounted = true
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
			target = strings.TrimPrefix(filepath.Clean(target), filepath.VolumeName(target)+string(filepath.Separator))
		}
		pending = append(splitPath(filepath.Clean(target)), pending...)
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
