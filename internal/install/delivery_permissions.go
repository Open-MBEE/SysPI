// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package install

import "os"

func createPrivatePackageFile(dir string) (*os.File, error) {
	// CreateTemp uses 0600 before applying the process umask.
	return os.CreateTemp(dir, ".syspi-delivery-*")
}

func isPrivatePackageFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0
}
