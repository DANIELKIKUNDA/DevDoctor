package cli

import (
	"fmt"
	"io"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

func printFrenchReview(w io.Writer, b architecture.RepairBrief) {
	fmt.Fprintln(w, "DevDoctor | Contrôle d'architecture")
	if b.NewCount == 0 {
		fmt.Fprintln(w, "RÉSULTAT : aucune nouvelle violation détectée.")
	} else {
		fmt.Fprintln(w, "RÉSULTAT : livraison BLOQUÉE. Corriger les nouvelles violations.")
	}
	fmt.Fprintf(w, "Fichiers analysés : %d\nSignalements préexistants : %d\nNouvelles violations : %d\nSignalements résolus : %d\n", b.CheckedFiles, b.ExistingCount, b.NewCount, b.ResolvedCount)
	if b.ExistingCount > 0 {
		fmt.Fprintln(w, "Les signalements préexistants restent à examiner ; ils ne bloquent pas ce contrôle des nouvelles modifications.")
	}
	for i, a := range b.Actions {
		title, advice := architecture.FrenchFinding(a.Code)
		fmt.Fprintf(w, "\n%d. %s\n", i+1, title)
		if a.File != "" {
			fmt.Fprintf(w, "   Fichier : %q", a.File)
			if a.Line > 0 {
				fmt.Fprintf(w, " (ligne %d)", a.Line)
			}
			fmt.Fprintln(w)
		}
		if a.Import != "" {
			fmt.Fprintf(w, "   Dépendance : %q\n", a.Import)
		}
		if a.From != "" {
			fmt.Fprintf(w, "   Couche ou contexte source : %q\n", a.From)
		}
		if a.To != "" {
			fmt.Fprintf(w, "   Couche ou contexte cible : %q\n", a.To)
		}
		fmt.Fprintf(w, "   Correction : %s\n", advice)
	}
	if b.NewCount > 0 {
		fmt.Fprintln(w, "\nAprès correction, relancer le contrôle avec les mêmes règles approuvées. Ne pas modifier la référence ou les règles pour masquer une violation.")
	}
	fmt.Fprintln(w, "\nCe contrôle statique ne prouve pas à lui seul le respect de toutes les règles métier ni le fonctionnement de la base de données. Les tests restent nécessaires.")
}

func printFrenchReviewError(w io.Writer, err error) {
	fmt.Fprintln(w, "DevDoctor | CONTRÔLE NON TERMINÉ : livraison bloquée.")
	if app, ok := apperr.As(err); ok {
		code := app.Details["diagnostic_code"]
		switch code {
		case "ARCH_REVIEW_PINS_MISSING":
			fmt.Fprintln(w, "Le responsable doit configurer la référence Git, la politique et son empreinte approuvées.")
		case "ARCH_REVIEW_POLICY_PATH":
			fmt.Fprintln(w, "Le chemin de la politique approuvée doit être absolu.")
		case "ARCH_POLICY_DIGEST_MISMATCH":
			fmt.Fprintln(w, "La politique ne correspond pas à son empreinte approuvée. Vérifier le fichier auprès du responsable.")
		case "ARCH_PYTHON_PROVIDER_UNAVAILABLE":
			fmt.Fprintln(w, "Python 3 utilisable est introuvable. Vérifier son installation.")
		default:
			fmt.Fprintln(w, "Les paramètres, les sources ou l'environnement n'ont pas pu être vérifiés. Relancer avec --format agent-json pour le diagnostic technique.")
		}
		if code != "" {
			fmt.Fprintf(w, "Référence technique : %s\n", code)
		}
		if file := app.Details["file"]; file != "" {
			fmt.Fprintf(w, "Fichier : %q\n", file)
		}
	}
}
