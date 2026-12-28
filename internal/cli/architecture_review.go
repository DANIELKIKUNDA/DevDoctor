package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

func printFrenchReview(w io.Writer, b architecture.RepairBrief) {
	fmt.Fprintln(w, "DevDoctor | Contrôle d'architecture")
	if b.NewCount == 0 {
		if b.Inventory.ScopeStatus == "partial" {
			fmt.Fprintln(w, "RÉSULTAT : aucune nouvelle violation dans le périmètre analysé. COUVERTURE PARTIELLE.")
		} else {
			fmt.Fprintln(w, "RÉSULTAT : aucune nouvelle violation détectée.")
		}
	} else {
		fmt.Fprintln(w, "RÉSULTAT : livraison BLOQUÉE. Corriger les nouvelles violations.")
	}
	fmt.Fprintf(w, "Fichiers analysés : %d\nSignalements préexistants : %d\nNouvelles violations : %d\nSignalements résolus : %d\n", b.CheckedFiles, b.ExistingCount, b.NewCount, b.ResolvedCount)
	fmt.Fprintf(w, "Couverture : %d/%d sources reconnues ; %d non classées, %d exclues, %d non prises en charge, %d non analysables, %d en analyse limitée.\n", b.Inventory.CheckedFiles, b.Inventory.SourceFiles, b.Inventory.UnclassifiedFiles, b.Inventory.ExcludedFiles, b.Inventory.UnsupportedFiles, b.Inventory.RejectedFiles, b.Inventory.LimitedFiles)
	if b.Inventory.ExcludedDirCount > 0 {
		fmt.Fprintf(w, "%d dossier(s) techniques ignorés (nombre de fichiers non compté).\n", b.Inventory.ExcludedDirCount)
	}
	if b.Inventory.ScopeStatus == "partial" {
		fmt.Fprintln(w, "Pour les chemins détaillés, consulter le rapport architecture delta au format agent-json ou DevDoctor Studio.")
	}
	for _, a := range b.Advisories {
		switch a.Code {
		case "ARCH_SAME_SOURCE":
			fmt.Fprintln(w, "ATTENTION : la référence et les sources reconnues sont identiques ; aucun nouveau code comparé.")
		case "ARCH_LOCAL_MAIN_BEHIND":
			fmt.Fprintln(w, "ATTENTION : le code est en retard sur une référence main locale. Aucun accès distant.")
		case "ARCH_LOCAL_MAIN_DIVERGENCE":
			fmt.Fprintln(w, "ATTENTION : le code diverge d’une référence main locale. Aucun accès distant.")
		default:
			if strings.HasPrefix(a.Code, "ARCH_POLICY_") {
				fmt.Fprintln(w, "ATTENTION (non bloquant) :", a.Message)
			}
		}
	}
	for _, a := range b.Warnings {
		title, advice := architecture.FrenchFinding(a.Code)
		fmt.Fprintf(w, "AVERTISSEMENT (non bloquant) : %s %q (ligne %d). %s\n", title, a.File, a.Line, advice)
	}
	if b.ExistingCount > 0 {
		fmt.Fprintln(w, "Les signalements préexistants restent à examiner ; ils ne bloquent pas ce contrôle des nouvelles modifications.")
	}
	number := 0
	for _, a := range b.Actions {
		if b.Coverage != nil && a.Code == "ARCH_COVERAGE_UNCLASSIFIED" {
			continue
		}
		number++
		title, advice := architecture.FrenchFinding(a.Code)
		fmt.Fprintf(w, "\n%d. %s [%s]\n", number, title, a.Code)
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
	printCoverageDiagnostics(w, b.Coverage)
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
		case "ARCH_COVERAGE_UNCLASSIFIED":
			fmt.Fprintln(w, "La référence contient des fichiers du périmètre strict qui ne sont affectés à aucune couche approuvée.")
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
