// SPDX-License-Identifier: Apache-2.0

package install

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	advapi                 = syscall.NewLazyDLL("advapi32.dll")
	convertDeliverySD      = advapi.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	getPackageFileSecurity = advapi.NewProc("GetFileSecurityW")
	formatPackageSD        = advapi.NewProc("ConvertSecurityDescriptorToStringSecurityDescriptorW")
)

const (
	ownerSecurityInformation   = 1
	daclSecurityInformation    = 4
	packageSecurityInformation = ownerSecurityInformation | daclSecurityInformation
)

func privatePackageDescriptor() (uintptr, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return 0, err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return 0, err
	}
	sid, err := user.User.Sid.String()
	if err != nil {
		return 0, err
	}

	// Set the owner explicitly and protect the DACL from directory inheritance.
	return parsePackageDescriptor("O:" + sid + "D:P(A;;FA;;;" + sid + ")")
}

func parsePackageDescriptor(value string) (uintptr, error) {
	sddl, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return 0, err
	}
	var descriptor uintptr
	if ok, _, callErr := convertDeliverySD.Call(uintptr(unsafe.Pointer(sddl)), 1, uintptr(unsafe.Pointer(&descriptor)), 0); ok == 0 {
		return 0, fmt.Errorf("creating delivery security descriptor: %w", callErr)
	}
	return descriptor, nil
}

func createPrivatePackageFile(dir string) (*os.File, error) {
	descriptor, err := privatePackageDescriptor()
	if err != nil {
		return nil, err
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

// isPrivatePackageFile recognizes the owner and protected DACL used at creation.
func isPrivatePackageFile(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	filename, err := syscall.UTF16PtrFromString(deliveryWin32Path(path))
	if err != nil {
		return false
	}
	var size uint32
	_, _, queryErr := getPackageFileSecurity.Call(uintptr(unsafe.Pointer(filename)), packageSecurityInformation, 0, 0, uintptr(unsafe.Pointer(&size)))
	if queryErr != syscall.ERROR_INSUFFICIENT_BUFFER || size == 0 {
		return false
	}
	actual := make([]byte, size)
	if ok, _, _ := getPackageFileSecurity.Call(uintptr(unsafe.Pointer(filename)), packageSecurityInformation, uintptr(unsafe.Pointer(&actual[0])), uintptr(size), uintptr(unsafe.Pointer(&size))); ok == 0 {
		return false
	}
	expected, err := privatePackageDescriptor()
	if err != nil {
		return false
	}
	defer syscall.LocalFree(syscall.Handle(expected))
	matches := packageSecurityMatches(uintptr(unsafe.Pointer(&actual[0])), expected)
	runtime.KeepAlive(actual)
	return matches
}

func packageSecurityMatches(actual, expected uintptr) bool {
	want, ok := packageSecurityString(expected, packageSecurityInformation)
	if !ok {
		return false
	}
	got, ok := packageSecurityString(actual, packageSecurityInformation)
	return ok && got == want
}

func packageSecurityString(descriptor uintptr, information uintptr) (string, bool) {
	var value *uint16
	var length uint32
	if ok, _, _ := formatPackageSD.Call(descriptor, 1, information, uintptr(unsafe.Pointer(&value)), uintptr(unsafe.Pointer(&length))); ok == 0 {
		return "", false
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(value))))
	return syscall.UTF16ToString(unsafe.Slice(value, length)), true
}
