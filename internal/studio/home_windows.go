package studio

import (
	"context"
	"runtime"
)

func homePicker() func(bool) (string, error) {
	return func(en bool) (string, error) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := initNativeDialogs(); err != nil {
			return "", err
		}
		return pickFolderTitle(en, localized(en, "Choisissez le dossier de votre projet", "Choose the folder of your project"))
	}
}

func homeConfirm() func(context.Context, string) (bool, error) { return desktopConfirm }

func homeOpen(url string) error { return desktopOpenBrowser(url) }
