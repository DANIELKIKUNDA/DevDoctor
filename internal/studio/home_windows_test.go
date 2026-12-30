package studio

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The folder window must appear above the browser that asked for it.
func TestWindowsFolderWindowIsOnTop(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TEST_DIALOGS") != "1" {
		t.Skip("interactive Windows test disabled")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := initNativeDialogs(); err != nil {
		t.Fatal(err)
	}
	tid, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId").Call()
	user := syscall.NewLazyDLL("user32.dll")
	enum, visible, class := user.NewProc("EnumThreadWindows"), user.NewProc("IsWindowVisible"), user.NewProc("GetClassNameW")
	style, post := user.NewProc("GetWindowLongW"), user.NewProc("PostMessageW")
	onTop, done := make(chan bool, 1), make(chan struct{})
	go func() {
		found := false
		callback := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
			name := make([]uint16, 64)
			class.Call(hwnd, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
			if ok, _, _ := visible.Call(hwnd); ok == 0 || syscall.UTF16ToString(name) != "#32770" {
				return 1
			}
			index := int32(-20) // GWL_EXSTYLE
			value, _, _ := style.Call(hwnd, uintptr(index))
			found = found || value&8 != 0 // WS_EX_TOPMOST
			post.Call(hwnd, 0x0010, 0, 0)
			return 0
		})
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				onTop <- found
				return
			case <-ticker.C:
				enum.Call(tid, callback, 0)
			}
		}
	}()
	path, err := homePicker()(false)
	close(done)
	if top := <-onTop; !top || err != nil || path != "" {
		t.Fatal("folder window on top:", top, err, path)
	}
}
