// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package install

import "path/filepath"

func physicalDirectory(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
