// SPDX-License-Identifier: Apache-2.0

package install

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var getFinalPathName = syscall.NewLazyDLL("kernel32.dll").NewProc("GetFinalPathNameByHandleW")

// Use the opened directory's path to resolve Windows junctions as well as symlinks.
func physicalDirectory(path string) (string, error) {
	dir, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	buffer := make([]uint16, 256)
	for {
		n, _, err := getFinalPathName.Call(dir.Fd(), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), 0)
		if n == 0 {
			return "", &os.PathError{Op: "resolve directory", Path: path, Err: err}
		}
		if n >= uintptr(len(buffer)) {
			buffer = make([]uint16, n+1)
			continue
		}
		resolved := syscall.UTF16ToString(buffer[:n])
		if unc, ok := strings.CutPrefix(resolved, `\\?\UNC\`); ok {
			return `\\` + unc, nil
		}
		if drive, ok := strings.CutPrefix(resolved, `\\?\`); ok && filepath.IsAbs(drive) {
			return drive, nil
		}
		return resolved, nil
	}
}
