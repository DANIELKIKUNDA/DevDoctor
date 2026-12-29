package studio

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ServeDesktop is deliberately separate from the terminal/agent entry
// points. A native picker authorizes the project; a native message box
// confirms the specific approval. The browser never enumerates the disk.
func ServeDesktop(ctx context.Context, output io.Writer) error {
	userConfig, e := os.UserConfigDir()
	if e != nil {
		return fmt.Errorf("%s", localized(english(ctx), "dossier de configuration personnel indisponible", "User configuration directory unavailable"))
	}
	userConfig, e = filepath.EvalSymlinks(userConfig)
	if e != nil || !filepath.IsAbs(userConfig) {
		return fmt.Errorf("%s", localized(english(ctx), "dossier de configuration personnel indisponible", "User configuration directory unavailable"))
	}
	initial := filepath.Join(userConfig, "VolcanoTech", "DevDoctor", desktopStoreName)
	en := english(ctx)
	if os.Getenv("DEVDOCTOR_REMEMBER_LANGUAGE") == "1" && os.Getenv("DEVDOCTOR_LANG") == "" {
		en = savedLanguage(userConfig, en)
	}
	selected, existing, e := selectWithLanguage(initial, &en)
	ctx = WithLanguage(ctx, localized(en, "fr", "en"))
	if e != nil || selected == "" {
		return e // cancel does not write or launch anything
	}
	var c *projectCatalog
	if existing {
		if !strings.EqualFold(filepath.Ext(selected), ".json") {
			return fmt.Errorf("%s", localized(english(ctx), "sélectionnez un fichier d’approbation JSON", "Select a JSON approval file"))
		}
		if !isManagedApproval(selected, initial) {
			// Legacy/relocated manifest: the native picker supplies the only
			// path. A dedicated local page then requests the independently
			// known digest before reading the manifest or any policy it names.
			loader := &legacyLoader{manifest: selected, storeBase: userConfig, confirm: desktopConfirm}
			return serveStudioAuto(ctx, loader.handler, output, desktopOpenBrowser)
		}
		var digest string
		c, digest, e = reopenGraphical(selected)
		if e != nil {
			return fmt.Errorf("%s", localized(english(ctx), "configuration d’approbation invalide : choisissez le fichier original ou utilisez studio-open avec son empreinte", "Invalid approval configuration. Choose the original file or use studio-open with its digest"))
		}
		a := c.approved[0]
		message := fmt.Sprintf(localized(english(ctx), "Ouvrir cette configuration EXISTANTE sans changer sa référence ?\n\nProjet : %s\nCommit approuvé : %s\nPolitique SHA-256 : %s\nManifest SHA-256 : %s\n\nConservez l’empreinte hors des projets. Une application exécutée avec votre compte peut altérer des fichiers de votre compte : l’empreinte n’est pas une signature.", "Open this EXISTING configuration without changing the baseline?\n\nProject · %s\nApproved commit · %s\nPolicy SHA-256 · %s\nManifest SHA-256 · %s\n\nKeep the digest outside projects. Applications running as your user can modify your files. A digest does not replace a signature."), displayPlain(a.Project, 1024), a.Base, a.Digest, digest)
		ok, err := desktopConfirm(ctx, message)
		if err != nil || !ok {
			return err
		}
		// Files or project identities must not change during the dialog.
		verified, e := loadPinnedCatalog(selected, digest)
		if e != nil || !sameCatalogRoots(c, verified) {
			return fmt.Errorf("%s", localized(english(ctx), "configuration d’approbation modifiée depuis la confirmation", "Approval configuration changed after confirmation"))
		}
		c = verified
		bindDesktopApprovals(c, selected, digest, userConfig, desktopConfirm)
	} else {
		c, e = newCatalog([]string{selected})
		if e != nil {
			return fmt.Errorf("%s", localized(english(ctx), "dossier du projet indisponible", "Project folder unavailable"))
		}
		c.graphical = &graphicalOwner{storeBase: userConfig, confirm: desktopConfirm}
	}
	if os.Getenv("DEVDOCTOR_REMEMBER_LANGUAGE") == "1" {
		c.languageBase = userConfig
		c.rememberLanguage(en)
	}
	return serveStudioAuto(ctx, c.handler, output, desktopOpenBrowser)
}
