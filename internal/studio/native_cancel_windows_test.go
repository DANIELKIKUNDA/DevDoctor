package studio

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// Only on a disposable Windows runner. Enumerate our locked test thread,
// never the desktop. No approval, file selection or project access.
func TestWindowsNativeCancel(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TEST_DIALOGS") != "1" {
		t.Skip("interactive Windows test disabled")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := initNativeDialogs(); err != nil {
		t.Fatal(err)
	}
	tid, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId").Call()
	user := syscall.NewLazyDLL("user32.dll") // loaded from System32 above
	enum := user.NewProc("EnumThreadWindows")
	visible := user.NewProc("IsWindowVisible")
	class := user.NewProc("GetClassNameW")
	post := user.NewProc("PostMessageW")
	initial := t.TempDir()
	for _, en := range []bool{false, true} {
		for _, kind := range []string{"startup", "folder", "file"} {
			cancelled := make(chan bool, 1)
			done := make(chan struct{})
			go func() {
				closed := false
				cb := syscall.NewCallback(func(hwnd, param uintptr) uintptr {
					if ok, _, _ := visible.Call(hwnd); ok == 0 {
						return 1
					}
					buf := make([]uint16, 64)
					class.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
					if syscall.UTF16ToString(buf) != "#32770" {
						return 1
					}
					ok, _, _ := post.Call(hwnd, 0x0010, 0, 0) // WM_CLOSE
					closed = ok != 0
					return 0
				})
				ticker := time.NewTicker(200 * time.Millisecond)
				defer ticker.Stop()
				for {
					select {
					case <-done:
						cancelled <- closed
						return
					case <-ticker.C:
						enum.Call(tid, cb, 0)
					}
				}
			}()
			var path string
			var err error
			switch kind {
			case "startup":
				path, _, err = desktopSelect(initial, en)
			case "folder":
				path, err = pickProjectFolder(en)
			case "file":
				path, err = pickApprovalFile(initial, en)
			}
			close(done)
			if !<-cancelled || err != nil || path != "" {
				t.Fatalf("native %s cancel, en=%t: %v", kind, en, err)
			}
			t.Logf("opened and cancelled %s, en=%t", kind, en)
		}
	}
}
