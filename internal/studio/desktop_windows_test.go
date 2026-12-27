package studio

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestWindowsNativeDialogProvidersAndLayout(t *testing.T) {
	// Resolve the real Windows API entry points but never show modal
	// dialogs in a noninteractive CI session.
	if err := initNativeDialogs(); err != nil {
		t.Fatal(err)
	}
	if runtime.GOARCH == "amd64" {
		if unsafe.Sizeof(openFileName{}) != 152 || unsafe.Sizeof(browseInfo{}) != 64 {
			t.Fatalf("unexpected Win32 structure alignment: %d %d", unsafe.Sizeof(openFileName{}), unsafe.Sizeof(browseInfo{}))
		}
	}
}
