// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package install

import "os"

func createPrivateDelivery(dir string) (*os.File, error) {
	// CreateTemp uses 0600 before applying the process umask.
	return os.CreateTemp(dir, ".syspi-delivery-*")
}
