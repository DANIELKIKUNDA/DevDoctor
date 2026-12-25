//go:build windows

package privatefile

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	daclSecurityInformation  = 0x4
	protectedDaclInformation = 0x80000000
	seDaclProtected          = 0x1000
	accessAllowedAceType     = 0
)

var (
	advapi          = syscall.NewLazyDLL("advapi32.dll")
	kernel          = syscall.NewLazyDLL("kernel32.dll")
	convertSD       = advapi.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	setFileSecurity = advapi.NewProc("SetFileSecurityW")
	getFileSecurity = advapi.NewProc("GetFileSecurityW")
	getDacl         = advapi.NewProc("GetSecurityDescriptorDacl")
	getControl      = advapi.NewProc("GetSecurityDescriptorControl")
	getAce          = advapi.NewProc("GetAce")
	localFree       = kernel.NewProc("LocalFree")
)

func userSID() (string, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String()
}

func checkRegular(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("private artifact is not a regular file: %s", path)
	}
	return nil
}

// Restrict replaces inherited access rules with a protected DACL allowing
// only the executing account and LocalSystem. Do not rely on os.Chmod:
// Windows represents writable files as 0666 regardless of their DACL.
func Restrict(path string) error {
	if err := checkRegular(path); err != nil {
		return err
	}
	sid, err := userSID()
	if err != nil {
		return err
	}
	if err := applyDACL(path, "D:P(A;;FA;;;"+sid+")(A;;FA;;;SY)"); err != nil {
		return err
	}
	return Verify(path)
}
func applyDACL(path, descriptor string) error {
	sddl, err := syscall.UTF16PtrFromString(descriptor)
	if err != nil {
		return err
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var sd unsafe.Pointer
	ok, _, e := convertSD.Call(uintptr(unsafe.Pointer(sddl)), 1, uintptr(unsafe.Pointer(&sd)), 0)
	if ok == 0 {
		return fmt.Errorf("create private DACL: %w", e)
	}
	defer localFree.Call(uintptr(sd))
	ok, _, e = setFileSecurity.Call(uintptr(unsafe.Pointer(name)), daclSecurityInformation|protectedDaclInformation, uintptr(sd))
	if ok == 0 {
		return fmt.Errorf("set private DACL: %w", e)
	}
	return nil
}

// Verify reads the actual DACL, requires protection from inheritance and
// rejects any ACE granting access to principals other than the user/System.
func Verify(path string) error {
	if err := checkRegular(path); err != nil {
		return err
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	sid, err := userSID()
	if err != nil {
		return err
	}
	var size uint32
	getFileSecurity.Call(uintptr(unsafe.Pointer(name)), daclSecurityInformation, 0, 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return fmt.Errorf("cannot size file DACL")
	}
	b := make([]byte, size)
	sd := unsafe.Pointer(&b[0])
	defer runtime.KeepAlive(b)
	ok, _, e := getFileSecurity.Call(uintptr(unsafe.Pointer(name)), daclSecurityInformation, uintptr(sd), uintptr(size), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return fmt.Errorf("read file DACL: %w", e)
	}
	var control uint16
	var revision uint32
	ok, _, e = getControl.Call(uintptr(sd), uintptr(unsafe.Pointer(&control)), uintptr(unsafe.Pointer(&revision)))
	if ok == 0 {
		return fmt.Errorf("read DACL control: %w", e)
	}
	if control&seDaclProtected == 0 {
		return fmt.Errorf("DACL permits inheritance")
	}
	var present, defaulted uint32
	var acl unsafe.Pointer
	ok, _, e = getDacl.Call(uintptr(sd), uintptr(unsafe.Pointer(&present)), uintptr(unsafe.Pointer(&acl)), uintptr(unsafe.Pointer(&defaulted)))
	if ok == 0 {
		return fmt.Errorf("read DACL: %w", e)
	}
	if present == 0 || acl == nil {
		return fmt.Errorf("DACL absent or unrestricted")
	}
	// ACL header: revision, padding, size, ACE count, padding.
	count := *(*uint16)(unsafe.Add(acl, 4))
	foundUser := false
	for i := uint16(0); i < count; i++ {
		var ace unsafe.Pointer
		ok, _, e = getAce.Call(uintptr(acl), uintptr(i), uintptr(unsafe.Pointer(&ace)))
		if ok == 0 {
			return fmt.Errorf("read ACE: %w", e)
		}
		if *(*byte)(ace) != accessAllowedAceType {
			return fmt.Errorf("unexpected ACE type")
		}
		// ACCESS_ALLOWED_ACE header (4 bytes), access mask (4), then SID.
		principal, e := (*syscall.SID)(unsafe.Add(ace, 8)).String()
		if e != nil {
			return e
		}
		if principal != sid && principal != "S-1-5-18" {
			return fmt.Errorf("unexpected DACL principal")
		}
		if principal == sid {
			foundUser = true
		}
	}
	if !foundUser {
		return fmt.Errorf("DACL lacks executing user")
	}
	return nil
}
