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
		fmt.Fprintln(r.deps.Stdout, "devdoctor [--lang fr|en] [--format agent-json] audit expected EXPECTED.json SHA256 OBSERVED.json")
	}
	if opts.Help && opts.Lang == "en" {
		fmt.Fprintln(r.deps.Stdout, "devdoctor --project PATH [--format agent-json] audit routes [POLICY.json] | tenants POLICY.json | business [POLICY.json] | behavior CONTRACT.json SHA256\nStatic audits are advisory. Behavioral comparisons require an approved contract and isolated environment.")
		return ExitOK
	}
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "Usage: devdoctor --project PATH [--format agent-json] audit routes [POLICY.json] | tenants POLICY.json | business [POLICY.json] | behavior CONTRACT.json SHA256\nAudits statiques : avis non bloquants, jamais une certification. Comparaison de comportement : contrat et environnement isolé explicitement approuvés.")
		return ExitOK
	}
	if len(args) == 0 || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.audit", "audit nécessite un sous-contrôle et sa configuration, sans --base/--scope/--profile"))
	}
	kind := args[0]
	if kind == "expected" {
		return r.expectedAudit(opts, args)
	}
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
			if opts.Lang == "en" {
				w := r.deps.Stdout
				fmt.Fprintf(w, "DevDoctor | Behavior comparison: %s · %s\nBaseline sources: %d, candidate: %d, untracked: %d\n", rep.Status, rep.Reason, rep.BaselineFiles, rep.CandidateFiles, rep.NonignoredUntracked)
				for _, s := range rep.Scenarios {
					fmt.Fprintf(w, "%s · %s · %s · differences: %q\n", s.ID, s.Status, s.Reason, s.DifferingFields)
				}
				fmt.Fprintln(w, "Results apply only to executed scenarios.")
				return code
			}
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
	if opts.Lang == "en" {
		printEnglishAudit(r.deps.Stdout, summary)
	} else {
		printAuditSummary(r.deps.Stdout, summary)
	}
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
	reasons["approved expectation not met"] = "Résultat différent de la valeur métier approuvée."
	reasons["invalid expected output"] = "Résultat métier attendu invalide."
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

func printEnglishAudit(w io.Writer, s audit.Summary) {
	labels := map[string]string{
		"Routes et interface utilisateur":                   "Routes and user interface",
		"Sources serveur analysées":                         "Server files analyzed",
		"Sources serveur reconnues":                         "Server files recognized",
		"Sources interface analysées":                       "UI files analyzed",
		"Sources interface reconnues":                       "UI files recognized",
		"Sources hors périmètre":                            "Files outside scope",
		"Routes déclarées":                                  "Declared routes",
		"Routes rapprochées":                                "Matched routes",
		"Routes sans appel local résolu (total)":            "Routes with no resolved local call",
		"Aucune trace d’adresse détectée":                   "No address reference found",
		"Adresse repérée, appel non résolu":                 "Address found but call unresolved",
		"Usages externes déclarés":                          "Declared external uses",
		"Cas non résolus":                                   "Unresolved cases",
		"Cas non pris en charge":                            "Unsupported cases",
		"Usage à vérifier":                                  "Review usage",
		"Référence non résolue":                             "Unresolved reference",
		"Analyse limitée":                                   "Limited analysis",
		"Appels sans route rapprochée":                      "Calls without a matched route",
		"Appel à vérifier":                                  "Review call",
		"Séparation des données entre établissements":       "Tenant isolation",
		"Fichiers contrôlés":                                "Files checked",
		"Opérations SQL repérées":                           "SQL operations",
		"SQL concernant les tables retenues":                "SQL for selected tables",
		"Opérations ORM repérées":                           "ORM operations",
		"Signalements":                                      "Findings",
		"Expressions dynamiques":                            "Dynamic expressions",
		"Fichiers concernés par les expressions dynamiques": "Files with dynamic expressions",
		"Non pris en charge":                                "Unsupported",
		"Erreurs d’analyse":                                 "Parse errors",
		"Isolation à vérifier":                              "Review isolation",
		"Source non prise en charge":                        "Unsupported source",
		"Règles métier potentiellement mal placées":         "Potentially misplaced business rules",
		"Fichiers analysés":                                 "Files analyzed",
		"Analyse syntaxique AST":                            "AST analysis",
		"Analyse lexicale limitée":                          "Limited lexical analysis",
		"Fichiers non analysés":                             "Skipped files",
		"Sources non analysables":                           "Unavailable sources",
		"Source non analysable":                             "Unavailable source",
		"À relire avec le responsable métier":               "Review with the business owner",
		"Aide à la revue uniquement. Aucun résultat de cet audit ne certifie le logiciel.": "Review aid only. This audit does not certify the software.",
		"COUVERTURE LIMITÉE : des cas n'ont pas pu être vérifiés. Consultez les détails.":  "PARTIAL COVERAGE. Some cases could not be checked.",
		"COUVERTURE LIMITÉE : vérification incomplète du périmètre des routes.":            "PARTIAL COVERAGE. Incomplete route analysis.",
		"Une adresse repérée ne prouve pas un appel réellement exécuté ; une adresse non repérée peut servir à un client externe, un webhook ou un autre service. Ne supprimez jamais automatiquement une route.": "A reference does not prove execution. External consumers may use unmatched routes. Never delete a route automatically.",
		"Une condition de filtre détectée ne prouve ni les droits d'accès, ni l'isolation RLS. Tester les permissions et les accès entre tenants sur une base fictive.":                                           "Filters cannot prove permissions or row-level isolation. Test access across tenants in a disposable database.",
		"Les calculs et conditions peuvent être légitimes dans l'application ou l'interface. Aucun reclassement automatique.":                                                                                     "Calculations can be legitimate in UI or application code. No automatic reclassification.",
	}
	tr := func(s string) string {
		if label, ok := labels[s]; ok {
			return label
		}
		return s
	}
	fmt.Fprintf(w, "DevDoctor | %s · ADVISORY ONLY\n", tr(s.Title))
	for _, m := range s.Metrics {
		fmt.Fprintf(w, "  %s: %d\n", tr(m.Label), m.Count)
	}
	for _, o := range s.Observations {
		fmt.Fprintf(w, "  %s %q:%d %s\n", tr(o.Label), o.File, o.Line, o.Detail)
	}
	if s.Omitted > 0 {
		fmt.Fprintf(w, "%d details omitted. See agent JSON.\n", s.Omitted)
	}
	for _, n := range s.Notes {
		fmt.Fprintln(w, tr(n))
	}
}
