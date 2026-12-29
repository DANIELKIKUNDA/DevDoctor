package studio

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// The OS owns keyboard navigation, DPI scaling, focus, close and Escape.
// Dialog units follow the system font. Buttons are commands, never approval.
var chooserOnce sync.Once
var chooserProc uintptr

func chooseStudioAction(en bool) (uintptr, error) {
	if err := initNativeDialogs(); err != nil {
		return 0, err
	}
	user := syscall.NewLazyDLL("user32.dll") // already loaded by initNativeDialogs
	dialog := user.NewProc("DialogBoxIndirectParamW")
	chooserOnce.Do(func() {
		end := user.NewProc("EndDialog")
		chooserProc = syscall.NewCallback(func(hwnd, msg, w, l uintptr) uintptr {
			switch msg {
			case 0x110: // WM_INITDIALOG
				return 1
			case 0x10: // WM_CLOSE
				end.Call(hwnd, 2)
				return 1
			case 0x111: // WM_COMMAND
				switch w & 0xffff {
				case 2, 101, 102, 103:
					end.Call(hwnd, w&0xffff)
					return 1
				}
			}
			return 0
		})
	})
	var buf []byte
	word := func(x ...uint16) {
		for _, n := range x {
			buf = binary.LittleEndian.AppendUint16(buf, n)
		}
	}
	label := func(s string) { word(syscall.StringToUTF16(s)...) }
	// DS_SETFONT, DS_CENTER, DS_MODALFRAME, WS_POPUP, WS_CAPTION, WS_SYSMENU
	word(0x0840|0x80, 0x80c8, 0, 0, 5, 0, 0, 248, 136, 0, 0)
	label("DevDoctor Studio  |  Volcano Tech")
	word(10)
	label("Segoe UI")
	item := func(style, flags, x, y, width, height, id, class uint16, text string) {
		if len(buf)%4 != 0 {
			word(0)
		}
		word(style, flags, 0, 0, x, y, width, height, id, 0xffff, class)
		label(text)
		word(0)
	}
	item(0, 0x5000, 12, 10, 226, 17, 100, 0x82, localized(en, "Que souhaitez-vous faire ?", "How would you like to start?"))
	item(1, 0x5001, 12, 30, 224, 26, 101, 0x80, localized(en, "Ouvrir un projet", "Open a project"))
	item(0, 0x5001, 12, 61, 224, 26, 102, 0x80, localized(en, "Reprendre une configuration", "Resume a configuration"))
	item(0, 0x5001, 12, 102, 106, 21, 103, 0x80, localized(en, "English", "Français"))
	item(0, 0x5001, 130, 102, 106, 21, 2, 0x80, localized(en, "Annuler", "Cancel"))
	r, _, _ := dialog.Call(0, uintptr(unsafe.Pointer(&buf[0])), 0, chooserProc, 0)
	runtime.KeepAlive(buf)
	if r != 101 && r != 102 && r != 103 && r != 2 {
		return 0, fmt.Errorf("%s", localized(en, "Lanceur Windows indisponible.", "Windows launcher unavailable."))
	}
	return r, nil
}
