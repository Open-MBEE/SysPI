// SPDX-License-Identifier: Apache-2.0

//go:build !windows && !wasip1

package install

import "path/filepath"

func physicalDirectory(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
