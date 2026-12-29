package studio

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// Drive only dialogs owned by the locked test thread. The manifest and
// preferences are disposable. No interaction with a user's desktop.
func TestWindowsResumeAndLanguage(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TEST_DIALOGS") != "1" {
		t.Skip("disposable Windows runner only")
	}
	l, _, digest, original, git := legacyFixture(t)
	t.Setenv("DEVDOCTOR_REMEMBER_LANGUAGE", "1")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := initNativeDialogs(); err != nil {
		t.Fatal(err)
	}
	tid, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId").Call()
	user := syscall.NewLazyDLL("user32.dll")
	enum := user.NewProc("EnumThreadWindows")
	visible := user.NewProc("IsWindowVisible")
	get := user.NewProc("GetDlgItem")
	title := user.NewProc("GetWindowTextW")
	post := user.NewProc("PostMessageW")
	set := user.NewProc("SetDlgItemTextW")
	read := func(hwnd uintptr) string {
		buf := make([]uint16, 160)
		title.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		return syscall.UTF16ToString(buf)
	}
	choose := func(en *bool, resume bool) string {
		t.Helper()
		stop := make(chan struct{})
		completed := make(chan bool, 1)
		go func() {
			step := 0
			start := time.Now()
			cb := syscall.NewCallback(func(hwnd, param uintptr) uintptr {
				if ok, _, _ := visible.Call(hwnd); ok == 0 {
					return 1
				}
				name := read(hwnd)
				if time.Since(start) > 14*time.Second {
					post.Call(hwnd, 0x10, 0, 0)
					return 0
				}
				if strings.HasPrefix(name, "DevDoctor Studio") {
					btn, _, _ := get.Call(hwnd, 101)
					switch {
					case resume && step == 0 && read(btn) == "Ouvrir un projet":
						post.Call(hwnd, 0x111, 103, 0)
						step++
					case resume && step == 1 && read(btn) == "Open a project":
						post.Call(hwnd, 0x111, 102, 0)
						step++
					case !resume && step == 0 && read(btn) == "Open a project":
						post.Call(hwnd, 0x111, 2, 0)
						step = 3
					}
				} else if resume && step == 2 && name == "Open an existing DevDoctor approval" {
					path := wide(l.manifest)
					for _, id := range []uintptr{1148, 1152} {
						ok, _, _ := set.Call(hwnd, id, uintptr(unsafe.Pointer(path)))
						if ok != 0 {
							post.Call(hwnd, 0x111, 1, 0)
							step++
							break
						}
					}
					runtime.KeepAlive(path)
				}
				return 1
			})
			tick := time.NewTicker(180 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-stop:
					completed <- step == 3
					return
				case <-tick.C:
					enum.Call(tid, cb, 0)
				}
			}
		}()
		selected, existing, err := selectWithLanguage(filepath.Dir(l.manifest), en)
		close(stop)
		if !<-completed || err != nil || resume != existing || !*en {
			t.Fatalf("native selection failed, resume=%v existing=%v en=%v err=%v", resume, existing, *en, err)
		}
		return selected
	}
	en := false
	selected := choose(&en, true)
	if !strings.EqualFold(selected, l.manifest) {
		t.Fatal("unexpected selected file")
	}
	l.manifest = selected
	l.confirm = func(context.Context, string) (bool, error) { return true, nil }
	req := legacyInput(digest)
	r := httptest.NewRequest("POST", "http://"+graphicalHost+graphicalPrefix+"open-legacy", bytes.NewReader(req))
	r.Header.Set("Origin", "http://"+graphicalHost)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-DevDoctor-Language", "en")
	w := httptest.NewRecorder()
	l.handler(graphicalHost, graphicalPrefix).ServeHTTP(w, r)
	if w.Code != 200 || l.catalog == nil {
		t.Fatalf("resume failed: %d", w.Code)
	}
	again := savedLanguage(l.storeBase, false)
	if !again || choose(&again, false) != "" || !savedLanguage(l.storeBase, false) {
		t.Fatal("language not restored after reopening or cancel")
	}
	got, err := os.ReadFile(l.manifest)
	if err != nil || !bytes.Equal(original, got) || git("status", "--short") != "" {
		t.Fatal("manifest or project modified")
	}
	t.Log("FR to EN, selected original manifest, verified digest, reopened in EN and cancelled; original files unchanged")
}
