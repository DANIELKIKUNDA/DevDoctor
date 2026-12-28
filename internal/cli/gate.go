package cli

import (
	"encoding/json"
	"fmt"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/gate"
	"io"
	"strings"
)

func (r *Runner) runGate(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "Usage: devdoctor --project PATH --format agent-json gate TRUSTED_MANIFEST_JSON MANIFEST_SHA256")
		return ExitOK
	}
	if len(args) != 2 || opts.Scope != "" || opts.Profile != "" || opts.Base != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.gate", "requires trusted manifest and SHA-256; baseline is pinned inside manifest"))
	}
	p, e := gate.Load(opts.Project, args[0], args[1])
	if e != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.gate", "invalid trusted gate manifest", e))
	}
	rep := gate.Run(r.ctx(), p)
	code := ExitOK
	if rep.Status == "failed" {
		code = ExitCheckFailed
	} else if rep.Status != "pass" {
		code = ExitBlocked
	}
	if opts.Format == "agent-json" {
		if e = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "gate", "status": rep.Status, "exit_code": code, "result": rep}); e != nil {
			return ExitInternal
		}
	} else {
		if opts.Lang == "en" {
			w := r.deps.Stdout
			fmt.Fprintf(w, "DevDoctor | Release gate: %s\n", rep.Status)
			if rep.ManifestVersion == 1 {
				fmt.Fprintln(w, "Legacy manifest: dependencies, migrations and business scenarios are not separate required stages.")
			}
			for _, s := range rep.Stages {
				fmt.Fprintf(w, "  %s | %s (%s) · findings: %d · %q\n", s.Status, s.Category, s.ID, s.FindingCount, s.Detail)
				for _, f := range s.Findings {
					fmt.Fprintf(w, "    %s %q:%d\n", f.Code, f.File, f.Line)
				}
			}
			if rep.Persistence != nil {
				fmt.Fprintln(w, "Persistence:", rep.Persistence.Status)
				for _, step := range rep.Persistence.Steps {
					fmt.Fprintln(w, step.Status, step.Name)
				}
			}
			if rep.Architecture != nil {
				englishReview(w, *rep.Architecture)
			}
			fmt.Fprintln(w, "Only configured checks are covered. This is not a general certification.")
		} else {
			printFrenchGate(r.deps.Stdout, rep)
		}
	}
	return code
}

func printFrenchGate(w io.Writer, rep gate.Report) {
	labels := map[string]string{"pass": "AUTORISÉE selon les contrôles configurés", "failed": "BLOQUÉE : anomalie détectée", "blocked": "BLOQUÉE : preuve manquante"}
	states := map[string]string{"PASS": "Réussi", "FAIL": "Échec", "BLOCKED": "Non validé", "NOT_APPLICABLE": "Non applicable"}
	cats := map[string]string{"architecture": "Architecture", "security": "Sécurité", "dependencies": "Dépendances", "quality": "Qualité et tests", "migrations": "Migrations", "business": "Scénarios métier", "persistence": "Persistance", "integrity": "Intégrité"}
	fmt.Fprintf(w, "DevDoctor | Contrôle de livraison\nRÉSULTAT : %s\n", labels[rep.Status])
	if rep.ManifestVersion == 1 {
		fmt.Fprintln(w, "Contrat historique : les dépendances, migrations et scénarios métier ne sont pas des étapes obligatoires distinctes.")
	}
	for _, s := range rep.Stages {
		fmt.Fprintf(w, "  %s | %s (%s)", states[s.Status], cats[s.Category], s.ID)
		if s.FindingCount > 0 {
			fmt.Fprintf(w, " : %d signalement(s)", s.FindingCount)
		}
		if s.Detail != "" {
			fmt.Fprintf(w, " — %s", frenchGateDetail(s.Detail, s.Status))
		}
		fmt.Fprintln(w)
		for _, f := range s.Findings {
			fmt.Fprintf(w, "    %s", f.Code)
			if f.File != "" {
				fmt.Fprintf(w, " — %q", f.File)
			}
			if f.Line > 0 {
				fmt.Fprintf(w, " (ligne %d)", f.Line)
			}
			fmt.Fprintln(w)
		}
	}
	if rep.Persistence != nil {
		fmt.Fprintln(w, "\nPreuves de persistance (base temporaire) :")
		names := map[string]string{
			"contract": "Configuration du test", "prerequisites": "Outils nécessaires", "isolation": "Isolation de la base",
			"project": "Dossier du projet", "randomness": "Donnée de test unique", "initialize": "Initialisation", "start": "Démarrage",
			"connect": "Connexion indépendante", "durability-settings": "Paramètres de durabilité", "isolated-database": "Base temporaire préparée",
			"setup": "Préparation par l’application", "permanent-table": "Table permanente", "baseline": "Absence initiale de la donnée",
			"baseline-empty": "Absence initiale de la donnée", "application-write": "Écriture par l’application",
			"independent-db-read": "Lecture indépendante de la donnée en base", "database-restart": "Redémarrage de la base",
			"independent-read-after-restart": "Lecture indépendante après redémarrage", "fresh-application-read": "Lecture par un nouveau processus de l’application",
			"independent-read-after-reopen": "Nouvelle réouverture : donnée et intégrité vérifiées", "cleanup": "Nettoyage de la base temporaire",
			"read-only-enforcement": "Enforcement des droits de lecture", "read-only-privileges": "Droits de lecture vérifiés",
			"read-only-independent-read": "Lecture indépendante avec droits limités", "read-only-postcondition": "Donnée inchangée après lecture",
			"read-only-denies-insert": "Insertion refusée au lecteur", "read-only-denies-update": "Modification refusée au lecteur", "read-only-denies-delete": "Suppression refusée au lecteur",
		}
		for _, p := range rep.Persistence.Steps {
			label := names[p.Name]
			if label == "" {
				label = p.Name
			}
			fmt.Fprintf(w, "  %s | %s\n", states[p.Status], label)
		}
		if rep.Persistence.Status != "pass" {
			fmt.Fprintln(w, "  La persistance n’est pas démontrée. Vérifier l’étape en échec.")
		}
	}
	if rep.Architecture != nil {
		fmt.Fprintf(w, "\nArchitecture : %d fichier(s), %d signalement(s) hérité(s), %d nouvelle(s) violation(s).\n", rep.Architecture.CheckedFiles, rep.Architecture.ExistingCount, rep.Architecture.NewCount)
		inv := rep.Architecture.Inventory
		fmt.Fprintf(w, "Couverture : %d/%d sources reconnues ; %d non classées, %d explicitement exclues, %d non prises en charge, %d non analysables, %d en analyse limitée.\n", inv.CheckedFiles, inv.SourceFiles, inv.UnclassifiedFiles, inv.ExcludedFiles, inv.UnsupportedFiles, inv.RejectedFiles, inv.LimitedFiles)
		if inv.ScopeStatus == "partial" {
			fmt.Fprintln(w, "COUVERTURE PARTIELLE : ce contrôle ne prouve rien pour les sources non analysées.")
		}
		for _, a := range rep.Architecture.Warnings {
			title, advice := architecture.FrenchFinding(a.Code)
			fmt.Fprintf(w, "  AVERTISSEMENT (non bloquant) : %s %q (ligne %d)\n    Conseil : %s\n", title, a.File, a.Line, advice)
		}
		for _, a := range rep.Architecture.Actions {
			title, advice := architecture.FrenchFinding(a.Code)
			fmt.Fprintf(w, "  %s — %q (ligne %d)\n    Correction : %s\n", title, a.File, a.Line, advice)
		}
	}
	if rep.Status != "pass" {
		fmt.Fprintln(w, "Après correction, relancer avec les mêmes règles et la même référence approuvées.")
	}
	fmt.Fprintln(w, "Ce résultat couvre uniquement les vérifications configurées ; il ne certifie pas tout le métier ni les conditions de production.")
}

func frenchGateDetail(s, status string) string {
	if status == "NOT_APPLICABLE" {
		return "Justification approuvée : " + s
	}
	fixed := map[string]string{
		"partial architecture coverage; result is limited to approved scope":       "Couverture partielle : résultat limité au périmètre approuvé.",
		"architecture coverage of recognized sources in approved scope":            "Couverture des sources reconnues dans le périmètre approuvé.",
		"cannot fingerprint Git checkout":                                          "Impossible de vérifier l’état Git.",
		"trusted gate input changed during validation":                             "Un fichier approuvé a changé pendant le contrôle.",
		"tracked or nonignored workspace changed during validation":                "Les sources ou l’index Git ont changé pendant le contrôle.",
		"pinned architecture analysis could not be completed":                      "Analyse d’architecture incomplète.",
		"workspace unavailable":                                                    "Dossier du projet indisponible.",
		"dependency inventory could not be completed":                              "Inventaire des dépendances incomplet.",
		"credential-like files present; use a disposable checkout without secrets": "Fichiers potentiellement sensibles ; utiliser une copie isolée sans secrets.",
		"cannot create isolated artifact directory":                                "Dossier temporaire indisponible.",
		"temporary evidence cleanup failed":                                        "Nettoyage des preuves temporaires incomplet.",
		"earlier required stage not passed":                                        "Étape précédente non validée ; ce contrôle n’a pas été exécuté.",
		"dependency declarations found; scanner required":                          "Dépendances détectées ; analyse de vulnérabilités requise.",
		"migration paths found; acceptance check required":                         "Migrations détectées ; test de validation requis.",
		"disposable SQLite contract":                                               "Test sur un fichier SQLite temporaire, réouvert par des processus indépendants.",
		"disposable PostgreSQL contract":                                           "Test sur une base PostgreSQL temporaire.",
		"final architecture analysis could not be completed":                       "Analyse finale d’architecture incomplète.",
		"configured executable unavailable":                                        "Outil configuré introuvable.",
		"executable must be trusted and outside checkout":                          "Outil approuvé requis hors du projet.",
		"cannot prepare private check directory":                                   "Préparation du dossier privé impossible.",
		"check returned nonzero":                                                   "Le test a échoué.",
		"unknown adapter":                                                          "Adaptateur inconnu.",
		"diagnostic parsing failed":                                                "Résultat de l’outil illisible.",
		"required scanner JSON missing, invalid or incomplete":                     "Preuve du scanner manquante, invalide ou incomplète.",
		"blocking tool findings":                                                   "Anomalies bloquantes signalées par l’outil.",
	}
	if translated, ok := fixed[s]; ok {
		return translated
	}
	if strings.HasPrefix(s, "partial declaration inventory:") {
		return "Inventaire partiel des déclarations, pas une analyse de vulnérabilités."
	}
	if strings.HasPrefix(s, "check did not complete successfully:") {
		return "Le contrôle n’a pas abouti."
	}
	return "Consulter le rapport technique pour le détail."
}
