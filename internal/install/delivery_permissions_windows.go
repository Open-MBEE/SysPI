// SPDX-License-Identifier: Apache-2.0

package install

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var convertDeliverySD = syscall.NewLazyDLL("advapi32.dll").NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")

func createPrivatePackageFile(dir string) (*os.File, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return nil, err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return nil, err
	}
	sid, err := user.User.Sid.String()
	if err != nil {
		return nil, err
	}

	// Protect the DACL from inheriting access granted by the destination directory.
	sddl, err := syscall.UTF16PtrFromString("D:P(A;;FA;;;" + sid + ")")
	if err != nil {
		return nil, err
	}
	var descriptor uintptr
	if ok, _, callErr := convertDeliverySD.Call(uintptr(unsafe.Pointer(sddl)), 1, uintptr(unsafe.Pointer(&descriptor)), 0); ok == 0 {
		return nil, fmt.Errorf("creating delivery security descriptor: %w", callErr)
	}
	defer syscall.LocalFree(syscall.Handle(descriptor))
	attributes := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), SecurityDescriptor: descriptor}
	for range 10 {
		var suffix [16]byte
		if _, err := rand.Read(suffix[:]); err != nil {
			return nil, err
		}
		name := filepath.Join(dir, ".syspi-delivery-"+hex.EncodeToString(suffix[:]))
		filename, err := syscall.UTF16PtrFromString(deliveryWin32Path(name))
		if err != nil {
			return nil, err
		}
		handle, err := syscall.CreateFile(filename, syscall.GENERIC_WRITE, 0, &attributes, syscall.CREATE_NEW, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return nil, &os.PathError{Op: "create private delivery", Path: name, Err: err}
		}
		return os.NewFile(uintptr(handle), name), nil
	}
	return nil, fmt.Errorf("could not allocate a unique temporary delivery path in %s", dir)
}

// deliveryWin32Path converts an already absolute, clean path for CreateFileW.
func deliveryWin32Path(name string) string {
	if strings.HasPrefix(name, `\\?\`) || strings.HasPrefix(name, `\\.\`) {
		return name
	}
	if strings.HasPrefix(name, `\\`) {
		return `\\?\UNC\` + name[2:]
	}
	return `\\?\` + name
}

// Reapply the protected ACL when reusing registry packages installed by older builds.
func isPrivatePackageFile(string) bool { return false }
