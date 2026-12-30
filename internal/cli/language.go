package cli

import (
	"fmt"
	"io"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

// Language is per invocation. Machine-readable status codes and data stay stable.
func (o globalOptions) say(fr, en string) string {
	if o.Lang == "fr" {
		return fr
	}
	return en
}
func (o globalOptions) rootHelp(w io.Writer) {
	if o.Lang != "fr" {
		printRootHelp(w)
		return
	}
	fmt.Fprint(w, `DevDoctor — Contrôle local des modifications logicielles
Utilisation : devdoctor [options] commande

Commencer ici :
  home     Ouvrir DevDoctor dans le navigateur : choisir un projet, accepter
  guard    Contrôler le projet avec ses règles approuvées (utilisé par les IA)

  architecture self-test         Tester le moteur sur des fichiers temporaires
  architecture review            Expliquer les écarts avec la référence approuvée
  architecture review-approved   Vérifier un manifeste externe et son empreinte
  architecture delta             Comparer les écarts anciens, nouveaux et résolus
  architecture repair            Proposer des corrections sans modifier les sources
  architecture propose-upgrade   Préparer des règles à faire approuver
  check                          Contrôler les changements et l’architecture configurée
  gate                           Contrôler la livraison selon le manifeste approuvé
  workflow quick|quick-gate      Examiner les changements ciblés
  workflow start|step            Suivre les corrections
  audit routes|tenants|business  Examiner des indices de risque
  audit expected                 Comparer les résultats fournis aux attentes approuvées
  audit behavior                 Comparer les comportements sur les scénarios approuvés
  studio                         Ouvrir l’assistant graphique local
  inspect | discover | init      Inspecter et préparer une configuration
  config validate | preflight    Vérifier la configuration et les prérequis
  run | smart-run | resume       Exécuter ou reprendre les contrôles
  diagnose | report | certify    Examiner les résultats et les preuves
  version                        Afficher la version

Options principales
  --lang fr|en                   Langue des contrôles d’architecture (DEVDOCTOR_LANG)
  --project CHEMIN               Racine du projet
  --format human|agent-json      Lecture humaine ou contrat stable pour agents
  --base COMMIT                  Référence Git approuvée
  --timings                      Durées des étapes sur la sortie d’erreur
  --help                         Aide de la commande
Autres commandes et options techniques : devdoctor --lang en --help
`)
}

func (o globalOptions) architectureHelp(w io.Writer) {
	fmt.Fprintln(w, "devdoctor --lang fr|en [--project PATH] [--format human|agent-json] [--timings]")
	fmt.Fprintln(w, "  architecture self-test")
	fmt.Fprintln(w, "  --base COMMIT architecture delta|repair|review POLICY.yaml SHA256")
	fmt.Fprintln(w, "  architecture review-approved MANIFEST.json SHA256")
	fmt.Fprintln(w, "  architecture review")
	fmt.Fprintln(w, "  architecture propose-upgrade MANIFEST.json SHA256 OUTPUT.yaml")
	fmt.Fprintln(w, o.say("Pour review sans argument, utiliser les paramètres fournis par le responsable.", "For review without arguments, use the owner-approved settings."))
	fmt.Fprintln(w, "DEVDOCTOR_APPROVED_BASE, DEVDOCTOR_APPROVED_POLICY, DEVDOCTOR_APPROVED_POLICY_SHA256")
	fmt.Fprintln(w, o.say("Le contrôle statique ne remplace pas les tests métier.", "Static analysis does not replace behavioral tests."))
}

func englishCoverage(w io.Writer, c *architecture.CoverageDiagnostics) {
	if c == nil {
		return
	}
	fmt.Fprintf(w, "Strict coverage: %d unclassified files in %d directories. Baseline: %d. Current: %d.\n", c.FilesTotal, c.DirectoriesTotal, c.BaselineFilesTotal, c.CurrentFilesTotal)
	if !c.BaselineScanComplete || !c.CurrentScanComplete {
		fmt.Fprintln(w, "Incomplete scan. Counts are lower bounds.")
	}
	for _, path := range c.Files {
		fmt.Fprintf(w, "  %q\n", path)
	}
	if c.FilesOmitted > 0 {
		fmt.Fprintf(w, "  %d more files omitted.\n", c.FilesOmitted)
	}
	fmt.Fprintln(w, "Have the policy owner review layer assignments. No rules were changed.")
}
func englishReview(w io.Writer, b architecture.RepairBrief) {
	fmt.Fprintln(w, "DevDoctor | Architecture review")
	if b.NewCount > 0 {
		fmt.Fprintln(w, "BLOCKED: resolve new violations.")
	} else {
		fmt.Fprintln(w, "No new violations detected within the analyzed scope.")
	}
	fmt.Fprintf(w, "Checked: %d | Existing: %d | New: %d | Resolved: %d\n", b.CheckedFiles, b.ExistingCount, b.NewCount, b.ResolvedCount)
	i := b.Inventory
	fmt.Fprintf(w, "Coverage: %d/%d recognized sources, %d unclassified, %d excluded, %d unsupported, %d rejected, %d limited. Technical directories skipped: %d.\n", i.CheckedFiles, i.SourceFiles, i.UnclassifiedFiles, i.ExcludedFiles, i.UnsupportedFiles, i.RejectedFiles, i.LimitedFiles, i.ExcludedDirCount)
	if i.ScopeStatus == "partial" {
		fmt.Fprintln(w, "PARTIAL COVERAGE. Unchecked files still require review.")
	}
	if b.ExistingCount > 0 {
		fmt.Fprintln(w, "Existing findings still need review. This comparison only blocks new findings.")
	}
	for _, a := range b.Advisories {
		fmt.Fprintf(w, "[INFO] %s %s\n", a.Code, englishAdvisory(a))
	}
	show := func(label string, a architecture.RepairItem) {
		fmt.Fprintf(w, "[%s] %s %q:%d", label, a.Code, a.File, a.Line)
		if a.From != "" {
			fmt.Fprintf(w, " from=%q", a.From)
		}
		if a.To != "" {
			fmt.Fprintf(w, " to=%q", a.To)
		}
		if a.Import != "" {
			fmt.Fprintf(w, " dependency=%q", a.Import)
		}
		fmt.Fprintf(w, "\n  %s\n", a.Correction)
	}
	for _, a := range b.Warnings {
		show("WARNING", a)
	}
	for _, a := range b.Actions {
		if b.Coverage == nil || a.Code != "ARCH_COVERAGE_UNCLASSIFIED" {
			show("NEW", a)
		}
	}
	englishCoverage(w, b.Coverage)
	fmt.Fprintln(w, "Repeat with the same approved rules and baseline. Static analysis does not prove business behavior. Run the relevant tests.")
}
func englishTrap(s string) string {
	names := map[string]string{
		"Import dynamique littéral autorisé":                             "Allowed literal dynamic import",
		"Texte et commentaire sans import réel":                          "Text and comment without a real import",
		"Cinq fichiers non classés en trois dossiers, signalés ensemble": "Five unclassified files across three directories reported together",
		"SQL direct (majuscules)":                                        "Direct SQL (uppercase)",
		"SQL direct (minuscules)":                                        "Direct SQL (lowercase)",
		"Import SQLAlchemy dans Application":                             "SQLAlchemy in application code",
		"Import relatif Domaine → Infrastructure":                        "Relative domain to infrastructure import",
		"Nouveau module automatique":                                     "New module discovered automatically",
		"SQL dans API":                                                   "SQL in the API",
		"Dépendance technique dans un port":                              "Technical dependency in a port",
		"Export PDF dans Application":                                    "PDF export in application code",
		"Export Excel dans Application":                                  "Excel export in application code",
		"Écriture dans un modèle de lecture":                             "Write in a read model",
		"HTTP dans Application":                                          "HTTP in application code",
		"Source non classée sous périmètre strict":                       "Unclassified source in strict scope",
		"Import caché via importlib":                                     "Hidden import via importlib",
		"Import dynamique calculé (avertissement)":                       "Computed dynamic import (warning)",
		"SQL dans une f-string":                                          "SQL in an f-string",
		"Import dans une fonction":                                       "Import inside a function",
	}
	if value := names[s]; value != "" {
		return value
	}
	return s
}

func englishAdvisory(a architecture.ComparisonAdvisory) string {
	switch a.Code {
	case "ARCH_POLICY_RECURSIVE_PATTERNS_MISSING":
		return "New modules may escape review. Check the recursive path patterns."
	case "ARCH_POLICY_PORTS_UNCLASSIFIED":
		return "Check whether port directories are assigned to the domain or application."
	case "ARCH_POLICY_INTERFACE_SQL_MISSING":
		return "Direct SQL in the interface layer is not restricted."
	case "ARCH_POLICY_DOCUMENT_EXPORT_MISSING":
		return "Review restrictions on PDF and spreadsheet libraries in the domain and application."
	case "ARCH_POLICY_STRICT_SCOPE_MISSING":
		return "Strict scope is disabled. Unclassified sources may pass this review."
	case "ARCH_POLICY_DYNAMIC_IMPORTS_MISSING":
		return "Dynamic imports are not checked. Review importlib, __import__, import() and require()."
	default:
		return a.Message
	}
}

func frenchHelp(w io.Writer, cmd string) bool {
	var help string
	switch cmd {
	case "version":
		help = "version\nAfficher la version, la révision et la date de compilation."
	case "config":
		help = "config validate\nVérifier le fichier .devdoctor/devdoctor.yaml en lecture seule."
	case "run":
		help = "run\nVérifier les prérequis, exécuter les contrôles configurés et enregistrer les rapports."
	case "resume":
		help = "resume ID\nRecalculer les empreintes et relancer les contrôles incomplets ou périmés."
	case "diagnose":
		help = "diagnose ID\nAfficher le diagnostic enregistré pour cet identifiant."
	case "preflight":
		help = "preflight\nVérifier les outils, les services, les chemins et les ressources disponibles."
	case "check":
		help = "check [--base REF] [--scope MOTIF,...]\nExaminer les changements, les tests retirés et les limites architecturales configurées."
	case "inspect":
		help = "inspect [database]\nExaminer les composants du projet ou la structure de la base en lecture seule par défaut."
	case "certify":
		help = "certify\nComparer les preuves à la politique de certification et signaler celles qui sont périmées."
	case "report":
		help = "report [ID] [--human|--agent]\nAfficher le rapport choisi ou le plus récent en Markdown ou JSON."
	default:
		return false
	}
	fmt.Fprintln(w, "devdoctor [options] "+help)
	return true
}
