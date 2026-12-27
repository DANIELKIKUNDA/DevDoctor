package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/audit"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/behavioraudit"
)

func (r *Runner) runAudit(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "Usage: devdoctor --project PATH [--format agent-json] audit routes [POLICY.json] | tenants POLICY.json | business [POLICY.json] | behavior CONTRACT.json SHA256\nAudits statiques : avis non bloquants, jamais une certification. Comparaison de comportement : contrat et environnement isolé explicitement approuvés.")
		return ExitOK
	}
	if len(args) == 0 || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.audit", "audit nécessite un sous-contrôle et sa configuration, sans --base/--scope/--profile"))
	}
	kind := args[0]
	if kind == "behavior" {
		if len(args) != 3 || !opts.ProjectExplicit {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.audit.behavior", "--project, contrat approuvé et empreinte SHA-256 requis"))
		}
		rep, err := behavioraudit.Run(r.ctx(), opts.Project, args[1], args[2])
		code := ExitOK
		if err != nil || rep.Status != "pass" && rep.Status != "failed" {
			code = ExitBlocked
		} else if rep.Status == "failed" {
			code = ExitCheckFailed
		}
		if opts.Format == "agent-json" {
			if e := json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "audit.behavior", "status": rep.Status, "exit_code": code, "result": rep}); e != nil {
				return ExitInternal
			}
		} else {
			label := map[string]string{"pass": "Parcours configurés équivalents", "failed": "Différence de comportement détectée", "error": "Comparaison non établie"}[rep.Status]
			if label == "" {
				label = "Comparaison non établie"
			}
			fmt.Fprintf(r.deps.Stdout, "DevDoctor | Avant / après\n%s\n", label)
			printBehaviorSummary(r.deps.Stdout, rep)
			fmt.Fprintln(r.deps.Stdout, "Résultat limité aux scénarios réellement exécutés. Aucune certification générale.")
		}
		return code
	}
	if kind != "routes" && kind != "tenants" && kind != "business" || len(args) > 2 || kind == "tenants" && len(args) != 2 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.audit", "audit routes [POLICY.json], tenants POLICY.json ou business [POLICY.json]"))
	}
	data := []byte("{}")
	if len(args) == 2 {
		var err error
		data, err = audit.ReadPolicy(args[1])
		if err != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.audit", "configuration de l’audit invalide", err))
		}
	}
	result, err := audit.Run(r.ctx(), opts.Project, kind, data)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.audit", "audit non établi", err))
	}
	if opts.Format == "agent-json" {
		if err = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "audit." + kind, "status": "advisory", "exit_code": ExitOK, "result": result}); err != nil {
			return ExitInternal
		}
		return ExitOK
	}
	summary, err := audit.Summarize(kind, result)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.audit", "rapport non disponible", err))
	}
	printAuditSummary(r.deps.Stdout, summary)
	return ExitOK
}

func printAuditSummary(w io.Writer, s audit.Summary) {
	fmt.Fprintf(w, "DevDoctor | %s\nRÉSULTAT : AVIS NON BLOQUANT (pas une certification)\n", s.Title)
	for _, m := range s.Metrics {
		fmt.Fprintf(w, "  %s : %d\n", m.Label, m.Count)
	}
	for _, o := range s.Observations {
		fmt.Fprintf(w, "\n  %s", o.Label)
		if o.File != "" {
			fmt.Fprintf(w, " — %q", o.File)
		}
		if o.Line > 0 {
			fmt.Fprintf(w, " (ligne %d)", o.Line)
		}
		if o.Detail != "" {
			fmt.Fprintf(w, " : %s", o.Detail)
		}
		fmt.Fprintln(w)
	}
	if s.Omitted > 0 {
		fmt.Fprintf(w, "\n%d détail(s) non affichés ; consultez le rapport agent JSON.\n", s.Omitted)
	}
	for _, n := range s.Notes {
		fmt.Fprintln(w, "\n", n)
	}
}

func printBehaviorSummary(w io.Writer, rep behavioraudit.Report) {
	labels := map[string]string{"pass": "identique", "failed": "différent", "error": "non établi"}
	reasons := map[string]string{
		"project unavailable":                                                             "Dossier du projet indisponible.",
		"approved contract invalid":                                                       "Contrat ou empreinte d’approbation invalide.",
		"Git reference unavailable":                                                       "Référence Git ou code candidat non vérifiable ; examinez les sources suivies et les fichiers non suivis.",
		"private temporary location unavailable":                                          "Dossier temporaire indépendant indisponible.",
		"temporary snapshot cleanup failed":                                               "Nettoyage du dossier temporaire non confirmé.",
		"harness copy failed":                                                             "Impossible de copier le programme de test approuvé.",
		"isolated runtime unavailable":                                                    "Environnement Docker local isolé indisponible ; vérifiez Docker et l’image approuvée.",
		"snapshot preparation failed":                                                     "Préparation des copies isolées impossible.",
		"pinned baseline snapshot failed":                                                 "Impossible de préparer la référence Git approuvée.",
		"tracked candidate snapshot failed":                                               "Impossible de préparer la copie du code candidat.",
		"candidate changed during capture":                                                "Code candidat modifié pendant la préparation ; recommencez.",
		"candidate changed during test":                                                   "Code candidat modifié pendant le test ; recommencez.",
		"one or more scenarios could not be compared":                                     "Au moins un scénario n’a pas pu être comparé.",
		"observed behavior differs from approved baseline or expected exit":               "Le comportement ou le code de retour diffère.",
		"baseline execution unavailable or incomplete":                                    "Exécution de la référence non établie.",
		"candidate execution unavailable or incomplete":                                   "Exécution du candidat non établie.",
		"unexpected observed exit code":                                                   "Code de retour différent de celui approuvé.",
		"baseline observation malformed or required field missing":                        "Réponse de référence invalide ou champ requis absent.",
		"candidate observation malformed or required field missing":                       "Réponse candidate invalide ou champ requis absent.",
		"nonignored untracked files must be staged or removed before behavior comparison": "Des fichiers non ignorés ne sont pas suivis. Examinez-les puis ajoutez les sources à Git avant le contrôle.",
		"untracked path inventory unavailable":                                            "Impossible de vérifier les fichiers non suivis.",
		"scenario not run after cancellation":                                             "Scénario non exécuté après interruption.",
		"snapshots identical; no changed code was certified":                              "Les sources capturées sont identiques : aucun changement de code démontré.",
		"baseline execution timed out or was cancelled":                                   "Délai de la référence dépassé ou interrompu.",
		"candidate execution timed out or was cancelled":                                  "Délai du candidat dépassé ou interrompu.",
		"baseline output exceeded limit":                                                  "Réponse de référence trop volumineuse.",
		"candidate output exceeded limit":                                                 "Réponse candidate trop volumineuse.",
		"baseline isolation cleanup failed":                                               "Nettoyage de la référence non confirmé.",
		"candidate isolation cleanup failed":                                              "Nettoyage du candidat non confirmé.",
		"baseline isolation verification failed":                                          "Isolation de la référence non vérifiée.",
		"candidate isolation verification failed":                                         "Isolation du candidat non vérifiée.",
		"observed output differs":                                                         "Les réponses observées diffèrent.",
	}
	if rep.Reason != "" {
		reason := reasons[rep.Reason]
		if reason == "" {
			reason = "Vérification non établie ou différence : consulter le rapport agent."
		}
		fmt.Fprintln(w, reason)
	}
	fmt.Fprintf(w, "Sources dans la référence : %d ; candidat : %d.\n", rep.BaselineFiles, rep.CandidateFiles)
	if rep.NonignoredUntracked > 0 {
		fmt.Fprintf(w, "Fichiers non suivis et non ignorés : %d.\n", rep.NonignoredUntracked)
	}
	for _, s := range rep.Scenarios {
		label := labels[s.Status]
		if label == "" {
			label = "non établi"
		}
		fmt.Fprintf(w, "  %s : %s", s.ID, label)
		if reason := reasons[s.Reason]; reason != "" {
			fmt.Fprintf(w, " · %s", reason)
		}
		fmt.Fprintln(w)
		for _, f := range s.DifferingFields {
			fmt.Fprintf(w, "    Champ : %q\n", f)
		}
	}
}
