package infrastructure

import (
	"syscall"
	"unsafe"
)

func systemID() string {
	path, _ := syscall.UTF16PtrFromString(`SOFTWARE\Microsoft\Cryptography`)
	name, _ := syscall.UTF16PtrFromString("MachineGuid")
	const wow64 = 0x0100 // the same value for a 32-bit program
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, path, 0, syscall.KEY_QUERY_VALUE|wow64, &key) != nil {
		return ""
	}
	defer syscall.RegCloseKey(key)
	var kind uint32
	buf := make([]uint16, 128)
	size := uint32(len(buf) * 2)
	if syscall.RegQueryValueEx(key, name, nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil || kind != syscall.REG_SZ {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
