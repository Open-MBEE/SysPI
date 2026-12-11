// SPDX-License-Identifier: Apache-2.0

package install

import "os"

func physicalDirectory(path string) (string, error) {
	return resolveMounted(path, os.Lstat, os.Readlink)
}
