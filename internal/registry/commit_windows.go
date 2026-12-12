// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var moveFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")

// MoveFileExW needs absolute extended paths when long paths are disabled by policy.
func releasePath(name string) (*uint16, error) {
	full, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	switch {
	case strings.HasPrefix(full, `\\?\`), strings.HasPrefix(full, `\\.\`):
	case strings.HasPrefix(full, `\\`):
		full = `\\?\UNC\` + full[2:]
	default:
		full = `\\?\` + full
	}
	return syscall.UTF16PtrFromString(full)
}

func commitRelease(staged, final string) error {
	from, err := releasePath(staged)
	if err != nil {
		return err
	}
	to, err := releasePath(final)
	if err != nil {
		return err
	}
	// Same-directory write-through move, without MOVEFILE_REPLACE_EXISTING.
	const moveWriteThrough = 0x8
	ok, _, err := moveFileEx.Call(uintptr(unsafe.Pointer(from)), uintptr(unsafe.Pointer(to)), moveWriteThrough)
	if ok == 0 {
		return err
	}
	return nil
}
