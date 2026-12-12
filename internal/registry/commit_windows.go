// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"syscall"
	"unsafe"
)

var moveFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")

func commitRelease(staged, final string) error {
	from, err := syscall.UTF16PtrFromString(staged)
	if err != nil {
		return err
	}
	to, err := syscall.UTF16PtrFromString(final)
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
