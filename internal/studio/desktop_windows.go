package studio

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Native dialogs: no shell invocation, PowerShell script, PATH lookup,
// repository code or environment-controlled dialog implementation.
var (
	nativeOnce                                                           sync.Once
	nativeErr                                                            error
	messageBoxW, shBrowseForFolderW, shGetPathFromIDListW, shellExecuteW *syscall.LazyProc
	oleInitialize, oleUninitialize, coTaskMemFree                        *syscall.LazyProc
	getOpenFileNameW, commDlgExtendedError                               *syscall.LazyProc
)

// Resolve every dialog DLL via the Windows system directory. Never search
// the chosen repository or the extracted portable package for DLLs.
func initNativeDialogs() error {
	nativeOnce.Do(func() {
		kernel := syscall.NewLazyDLL("kernel32.dll") // registered system DLL by syscall
		getSystemDir := kernel.NewProc("GetSystemDirectoryW")
		buf := make([]uint16, 32768)
		n, _, _ := getSystemDir.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 || n >= uintptr(len(buf)) {
			nativeErr = fmt.Errorf("dossier système Windows indisponible")
			return
		}
		system := syscall.UTF16ToString(buf)
		if !filepath.IsAbs(system) {
			nativeErr = fmt.Errorf("dossier système Windows invalide")
			return
		}
		user := syscall.NewLazyDLL(filepath.Join(system, "user32.dll"))
		shell := syscall.NewLazyDLL(filepath.Join(system, "shell32.dll"))
		ole := syscall.NewLazyDLL(filepath.Join(system, "ole32.dll"))
		dialog := syscall.NewLazyDLL(filepath.Join(system, "comdlg32.dll"))
		messageBoxW = user.NewProc("MessageBoxW")
		shBrowseForFolderW = shell.NewProc("SHBrowseForFolderW")
		shGetPathFromIDListW = shell.NewProc("SHGetPathFromIDListW")
		shellExecuteW = shell.NewProc("ShellExecuteW")
		oleInitialize = ole.NewProc("OleInitialize")
		oleUninitialize = ole.NewProc("OleUninitialize")
		coTaskMemFree = ole.NewProc("CoTaskMemFree")
		getOpenFileNameW = dialog.NewProc("GetOpenFileNameW")
		commDlgExtendedError = dialog.NewProc("CommDlgExtendedError")
		for _, proc := range []*syscall.LazyProc{messageBoxW, shBrowseForFolderW, shGetPathFromIDListW, shellExecuteW, oleInitialize, oleUninitialize, coTaskMemFree, getOpenFileNameW, commDlgExtendedError} {
			if err := proc.Find(); err != nil {
				nativeErr = fmt.Errorf("dialogues natifs Windows indisponibles")
				return
			}
		}
	})
	return nativeErr
}

const (
	mbYesNo       = 0x4
	mbYesNoCancel = 0x3
	mbQuestion    = 0x20
	mbDefaultNo   = 0x100
	mbTaskModal   = 0x2000
	mbForeground  = 0x10000
	mbTopmost     = 0x40000 // the question must not open behind the browser
	idYes         = 6
	idNo          = 7
)

func wide(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func nativeMessage(text string, buttons uintptr) (uintptr, error) {
	if e := initNativeDialogs(); e != nil {
		return 0, e
	}
	title := wide("DevDoctor Studio | Volcano Tech")
	body := wide(text)
	if body == nil {
		return 0, fmt.Errorf("message de confirmation invalide")
	}
	r, _, _ := messageBoxW.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)),
		buttons|mbQuestion|mbDefaultNo|mbTaskModal|mbForeground|mbTopmost)
	runtime.KeepAlive(body)
	runtime.KeepAlive(title)
	if r == 0 {
		return 0, fmt.Errorf("dialogue Windows indisponible")
	}
	return r, nil
}

func desktopSelect(initial string, locale ...bool) (string, bool, error) {
	en := len(locale) > 0 && locale[0]
	return selectWithLanguage(initial, &en)
}

func selectWithLanguage(initial string, en *bool) (string, bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for {
		action, err := chooseStudioAction(*en)
		if err != nil {
			return "", false, err
		}
		switch action {
		case 101:
			path, err := pickProjectFolder(*en)
			return path, false, err
		case 102:
			path, err := pickApprovalFile(initial, *en)
			return path, true, err
		case 103:
			*en = !*en
		default:
			return "", false, nil
		}
	}
}

func desktopConfirm(ctx context.Context, text string) (bool, error) {
	if e := ctx.Err(); e != nil {
		return false, e
	}
	start := time.Now()
	answer, e := nativeMessage(text, mbYesNo)
	if e != nil || answer != idYes {
		return false, e
	}
	if ctx.Err() != nil || time.Since(start) > 75*time.Second {
		return false, fmt.Errorf("%s", localized(english(ctx), "délai de confirmation dépassé", "Confirmation timed out"))
	}
	return true, nil
}

type browseInfo struct {
	owner, root        uintptr
	displayName, title *uint16
	flags              uint32
	callback, param    uintptr
	image              int32
}

func init() {
	chooseBlueprintFolder = func(en bool) (string, error) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := initNativeDialogs(); err != nil {
			return "", err
		}
		return pickFolderTitle(en, localized(en, "Choisissez un dossier vide ou un espace DevDoctor déjà créé", "Select an empty folder or an existing DevDoctor workspace"))
	}
}

var (
	browseOnce sync.Once
	browseProc uintptr
)

// Without this, Windows opens the folder window behind the browser that asked
// for it, and the program looks frozen.
func browseCallback() uintptr {
	browseOnce.Do(func() {
		user := syscall.NewLazyDLL("user32.dll") // already loaded from System32
		position, foreground := user.NewProc("SetWindowPos"), user.NewProc("SetForegroundWindow")
		browseProc = syscall.NewCallback(func(hwnd, msg, l, data uintptr) uintptr {
			if msg == 1 { // BFFM_INITIALIZED
				position.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x43) // HWND_TOPMOST, keep size and place, show
				foreground.Call(hwnd)
			}
			return 0
		})
	})
	return browseProc
}

func pickProjectFolder(en bool) (string, error) {
	return pickFolderTitle(en, localized(en, "Sélectionnez le dossier racine de votre dépôt Git", "Select the root of your Git repository"))
}

func pickFolderTitle(en bool, caption string) (string, error) {
	// SHBrowseForFolder's modern style requires an STA apartment.
	r, _, _ := oleInitialize.Call(0)
	if r != 0 && r != 1 {
		return "", fmt.Errorf("%s", localized(en, "sélecteur de dossiers Windows indisponible", "Windows folder picker unavailable"))
	}
	defer oleUninitialize.Call()
	display := make([]uint16, 260)
	title := wide(caption)
	info := browseInfo{displayName: &display[0], title: title, flags: 0x1 | 0x40, callback: browseCallback()}
	item, _, _ := shBrowseForFolderW.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(info)
	runtime.KeepAlive(display)
	if item == 0 {
		return "", nil // user canceled
	}
	defer coTaskMemFree.Call(item)
	path := make([]uint16, 260)
	ok, _, _ := shGetPathFromIDListW.Call(item, uintptr(unsafe.Pointer(&path[0])))
	runtime.KeepAlive(path)
	if ok == 0 {
		return "", fmt.Errorf("%s", localized(en, "dossier Windows sélectionné non accessible", "Selected Windows folder is inaccessible"))
	}
	return syscall.UTF16ToString(path), nil
}

type openFileName struct {
	size                         uint32
	owner, instance              uintptr
	filter, customFilter         *uint16
	maxCustomFilter, filterIndex uint32
	file                         *uint16
	maxFile                      uint32
	fileTitle                    *uint16
	maxFileTitle                 uint32
	initialDir, title            *uint16
	flags                        uint32
	fileOffset, fileExtension    uint16
	defExt                       *uint16
	custData, hook               uintptr
	templateName                 *uint16
	reserved                     uintptr
	reservedFlags, flagsEx       uint32
}

func pickApprovalFile(initial string, en bool) (string, error) {
	path := make([]uint16, 32768)
	filter := append(syscall.StringToUTF16(localized(en, "Approbations DevDoctor (*.json)", "DevDoctor approvals (*.json)")), syscall.StringToUTF16("*.json")...)
	filter = append(filter, 0)
	info := openFileName{
		filter: &filter[0], filterIndex: 1, file: &path[0], maxFile: uint32(len(path)),
		initialDir: wide(initial), title: wide(localized(en, "Ouvrir une approbation DevDoctor existante", "Open an existing DevDoctor approval")),
		flags: 0x8 | 0x800 | 0x1000 | 0x80000 | 0x02000000, // NOCHANGEDIR, PATH/FILEMUSTEXIST, EXPLORER, no recent
	}
	info.size = uint32(unsafe.Sizeof(info))
	r, _, _ := getOpenFileNameW.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(info)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(path)
	if r == 0 {
		code, _, _ := commDlgExtendedError.Call()
		if code != 0 {
			return "", fmt.Errorf("%s", localized(en, "sélecteur de fichier Windows indisponible", "Windows file picker unavailable"))
		}
		return "", nil
	}
	return syscall.UTF16ToString(path), nil
}

func desktopOpenBrowser(url string) error {
	if e := initNativeDialogs(); e != nil {
		return e
	}
	verb, target := wide("open"), wide(url)
	if target == nil {
		return fmt.Errorf("adresse du Studio invalide")
	}
	r, _, _ := shellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(target)
	if r <= 32 {
		return fmt.Errorf("navigateur par défaut indisponible ; utilisez l’adresse affichée dans la fenêtre DevDoctor")
	}
	return nil
}
