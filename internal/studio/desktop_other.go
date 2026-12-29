//go:build !windows

package studio

import (
	"context"
	"fmt"
)

func desktopSelect(string, ...bool) (string, bool, error) {
	return "", false, fmt.Errorf("lanceur natif disponible sous Windows ; utilisez studio ou studio-setup sur ce système")
}
func desktopConfirm(context.Context, string) (bool, error) {
	return false, fmt.Errorf("confirmation native indisponible")
}
func desktopOpenBrowser(string) error {
	return fmt.Errorf("lanceur natif indisponible")
}

func selectWithLanguage(initial string, en *bool) (string, bool, error) {
	return desktopSelect(initial, *en)
}
