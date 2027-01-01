package guard

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func text(en bool, french, english string) string {
	if en {
		return english
	}
	return french
}

func count(n int, en bool, french, english string) string {
	word := text(en, french, english)
	if n > 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

func summarize(r Result, en bool) string {
	red, orange := 0, 0
	for _, i := range r.Issues {
		if i.Level == Red {
			red++
		} else {
			orange++
		}
	}
	red += r.Omitted
	switch {
	case len(r.Issues) == 1 && r.Issues[0].Code == "ANALYSIS_STOPPED":
		return text(en, "Le contrôle ne s’est pas terminé : rien n’est encore vérifié.", "The check did not finish: nothing is verified yet.")
	case red > 0:
		return count(red, en, "problème", "problem") + text(en, " à corriger avant de continuer.", " to fix before continuing.")
	case orange > 0:
		return text(en, "Rien de bloquant. ", "Nothing blocking. ") + count(orange, en, "point", "point") + text(en, " à vérifier.", " to review.")
	case len(r.Unchecked) > 0:
		return text(en, "Rien de bloquant, mais non contrôlé : ", "Nothing blocking, but not checked: ") + strings.Join(r.Unchecked, ", ") + "."
	case r.Files == 0:
		return text(en, "Prêt. Le contrôle commencera avec le premier fichier.", "Ready. Checking starts with the first file.")
	}
	return text(en, "Aucun nouveau problème dans les fichiers contrôlés.", "No new problem in the checked files.")
}

// explain turns an engine code into one sentence and one action.
func explain(f architecture.Finding, en bool) (string, string) {
	target := f.Import
	if target == "" {
		target = f.To
	}
	switch f.Code {
	case "ARCH_DEPENDENCY_FORBIDDEN":
		return fmt.Sprintf(text(en, "« %s » ne doit pas utiliser « %s » (%s).", "“%s” must not use “%s” (%s)."), f.From, f.To, target),
			fmt.Sprintf(text(en, "Retirez cette dépendance. Définissez une interface dans « %s » et laissez « %s » la fournir.", "Remove this dependency. Declare an interface in “%s” and let “%s” implement it."), f.From, f.To)
	case "ARCH_REACHABLE_FORBIDDEN":
		return fmt.Sprintf(text(en, "« %s » atteint « %s » par un fichier intermédiaire.", "“%s” reaches “%s” through another file."), f.From, f.To),
			text(en, "Coupez le chemin indirect, sans ajouter un nouvel intermédiaire.", "Cut the indirect path without adding another intermediary.")
	case "ARCH_FILE_CYCLE", "ARCH_IMPORT_CYCLE":
		return text(en, "Des fichiers dépendent les uns des autres en boucle.", "Files depend on each other in a loop."),
			text(en, "Déplacez la partie commune dans un troisième fichier.", "Move the shared part into a third file.")
	case "ARCH_IMPORT_FORBIDDEN":
		return fmt.Sprintf(text(en, "« %s » ne doit pas importer %s.", "“%s” must not import %s."), f.From, target),
			text(en, "Déplacez cet usage dans la couche technique.", "Move this use to the technical layer.")
	case "ARCH_SQL_FORBIDDEN":
		return text(en, "Du SQL se trouve dans une couche qui ne doit pas en contenir.", "SQL is used in a layer that must not contain any."),
			text(en, "Déplacez la requête dans la couche d’accès aux données.", "Move the query to the data access layer.")
	case "ARCH_HTTP_FORBIDDEN":
		return text(en, "Un appel réseau se trouve dans une couche qui ne doit pas en contenir.", "A network call is used in a layer that must not contain any."),
			text(en, "Déplacez l’appel dans un service.", "Move the call to a service.")
	case "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE", "ARCH_TS_UNVERIFIED":
		return text(en, "Un import est calculé pendant l’exécution : sa cible est invisible.", "An import is computed at run time: its target cannot be seen."),
			text(en, "Écrivez un import explicite, ou faites vérifier ce choix par une personne.", "Write an explicit import, or ask a person to review this choice.")
	case "ARCH_COVERAGE_UNCLASSIFIED":
		return text(en, "Ce fichier n’appartient à aucune couche.", "This file belongs to no layer."),
			text(en, "Placez-le dans le dossier de la couche concernée.", "Move it to the folder of its layer.")
	case "ARCH_AMBIGUOUS_GROUP", "ARCH_AMBIGUOUS_TARGET":
		return text(en, "Ce fichier correspond à plusieurs couches.", "This file matches several layers."),
			text(en, "Rangez-le dans un seul dossier de couche.", "Keep it in a single layer folder.")
	case "ARCH_SOURCE_UNREADABLE":
		return text(en, "Ce fichier contient une erreur d’écriture.", "This file contains a syntax error."),
			text(en, "Corrigez cette ligne, puis relancez le contrôle. Détail : ", "Fix this line, then run the check again. Detail: ") + f.Message
	case "ARCH_LIBRARY_UNDECLARED":
		return fmt.Sprintf(text(en, "« %s » n’est ni un fichier du projet, ni une bibliothèque déclarée.", "“%s” is neither a project file nor a declared library."), target),
			text(en, "Ajoutez la bibliothèque à package.json, ou corrigez le nom.", "Add the library to package.json, or fix the name.")
	case "ARCH_PYTHON_SYNTAX":
		return text(en, "Le fichier contient une erreur de syntaxe.", "The file contains a syntax error."),
			text(en, "Corrigez la syntaxe, puis relancez le contrôle.", "Fix the syntax, then run the check again.")
	}
	if strings.HasSuffix(f.Code, "_INCOMPLETE") || f.Code == "ARCH_LOCAL_MISSING" || strings.Contains(f.Code, "UNRESOLVED") {
		if target != "" {
			return fmt.Sprintf(text(en, "Import introuvable dans le projet : %s.", "Import not found in the project: %s."), target),
				text(en, "Corrigez le nom, ajoutez le fichier manquant ou déclarez la bibliothèque du projet.", "Fix the name, add the missing file or declare the library in the project.")
		}
		return text(en, "Ce fichier n’a pas pu être analysé en entier.", "This file could not be fully analyzed."),
			text(en, "Vérifiez sa syntaxe, les types en double et les inclusions calculées.", "Check its syntax, duplicate types and computed includes.")
	}
	return f.Message, text(en, "Corrigez ce point, ou demandez l’avis du responsable.", "Fix this point, or ask the owner.")
}

var pythonSyntax = regexp.MustCompile(`^Python syntax analysis failed for (.+?): (.*?(?:at line (\d+))?)$`)

func failure(err error, en bool) Issue {
	detail := err.Error()
	i := Issue{Level: Orange, Code: "ANALYSIS_STOPPED", Title: text(en, "L’analyse n’a pas pu se terminer.", "The analysis could not finish."), Fix: detail}
	switch lower := strings.ToLower(detail); {
	case pythonSyntax.MatchString(detail):
		m := pythonSyntax.FindStringSubmatch(detail)
		i.File = m[1]
		i.Line, _ = strconv.Atoi(m[3])
		i.Title = text(en, "Ce fichier Python contient une erreur d’écriture.", "This Python file contains a syntax error.")
		i.Why = text(en, "DevDoctor ne peut pas lire ses imports. Le contrôle du projet s’est arrêté.", "DevDoctor cannot read its imports. The check of the project stopped.")
		i.Fix = text(en, "Corrigez cette ligne, puis relancez le contrôle. Python indique : ", "Fix this line, then run the check again. Python says: ") + m[2]
	case strings.Contains(lower, "python") && strings.Contains(lower, "unavailable"):
		i.Title = text(en, "Python 3 est nécessaire pour contrôler ce projet.", "Python 3 is needed to check this project.")
		i.Fix = text(en, "Installez Python 3 depuis python.org, puis relancez DevDoctor.", "Install Python 3 from python.org, then restart DevDoctor.")
	case strings.Contains(detail, "requires DEVDOCTOR_TYPESCRIPT_MODULE"):
		i.Title = text(en, "Le dossier « providers » manque à côté de DevDoctor.", "The “providers” folder is missing next to DevDoctor.")
		i.Fix = text(en, "Extrayez de nouveau tout le kit DevDoctor dans un même dossier, puis relancez le contrôle.", "Extract the whole DevDoctor kit again into one folder, then run the check again.")
	case strings.Contains(lower, "typescript") || strings.Contains(lower, "node"):
		i.Title = text(en, "Node.js est nécessaire pour contrôler ce projet.", "Node.js is needed to check this project.")
		i.Fix = text(en, "Installez Node.js 22 ou plus récent, puis relancez DevDoctor. Détail : ", "Install Node.js 22 or later, then restart DevDoctor. Detail: ") + detail
	case strings.Contains(lower, "java 21 parsing"):
		i.Title = text(en, "Un fichier Java ne peut pas être lu.", "A Java file cannot be read.")
		i.Fix = text(en, "Compilez le projet pour trouver l’erreur de syntaxe, puis relancez le contrôle.", "Compile the project to find the syntax error, then run the check again.")
	case strings.Contains(lower, "more than 2000"):
		i.Title = text(en, "Le projet dépasse 2 000 fichiers pour un même langage.", "The project has more than 2,000 files for one language.")
		i.Fix = text(en, "Contrôlez un sous-dossier du projet.", "Check a subfolder of the project.")
	}
	return i
}

// issue gives three levels of reading: what, why and how, then the technical
// facts. The reason only repeats the owner's own rule.
func issue(f architecture.Finding, en bool) Issue {
	title, fix := explain(f, en)
	why, rule := reason(f, en)
	return Issue{Level: level(f), Code: f.Code, File: f.File, Line: f.Line, Import: f.Import, From: f.From, To: f.To, Rule: rule, Title: title, Why: why, Fix: fix}
}

func reason(f architecture.Finding, en bool) (why, rule string) {
	of := func(field string) string {
		if f.From == "" {
			return field
		}
		return f.From + "." + field
	}
	switch f.Code {
	case "ARCH_DEPENDENCY_FORBIDDEN":
		return fmt.Sprintf(text(en, "Vos règles demandent que « %s » reste indépendant de « %s ». Avec ce lien, changer l’un oblige à changer l’autre.", "Your rules require “%s” to stay independent from “%s”. With this link, changing one forces a change in the other."), f.From, f.To), of("deny") + ": " + f.To
	case "ARCH_REACHABLE_FORBIDDEN":
		return fmt.Sprintf(text(en, "Vos règles interdisent aussi les détours : passer par un autre fichier crée la même dépendance entre « %s » et « %s ».", "Your rules also forbid detours: going through another file creates the same dependency between “%s” and “%s”."), f.From, f.To), of("deny_reachable") + ": " + f.To
	case "ARCH_FILE_CYCLE", "ARCH_IMPORT_CYCLE":
		return text(en, "Dans une boucle, aucun fichier ne peut être changé, testé ou réutilisé seul.", "In a loop, no file can be changed, tested or reused alone."), of("deny_cycles")
	case "ARCH_IMPORT_FORBIDDEN":
		return text(en, "Vos règles réservent cette bibliothèque à une autre couche.", "Your rules reserve this library for another layer."), of("deny_imports")
	case "ARCH_SQL_FORBIDDEN":
		return text(en, "Vos règles gardent l’accès à la base de données dans une seule couche.", "Your rules keep database access in a single layer."), of("deny_python_sql")
	case "ARCH_HTTP_FORBIDDEN":
		return text(en, "Vos règles gardent les appels réseau dans une seule couche.", "Your rules keep network calls in a single layer."), of("deny_typescript_http")
	case "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE":
		return text(en, "DevDoctor ne peut pas savoir quel fichier sera utilisé. Une règle pourrait être cassée sans être vue.", "DevDoctor cannot know which file will be used. A rule could be broken without being seen."), "deny_unverifiable_dynamic_imports"
	case "ARCH_SOURCE_UNREADABLE":
		return text(en, "DevDoctor ne peut pas lire ses imports. Les autres fichiers ont été contrôlés.", "DevDoctor cannot read its imports. The other files were checked."), ""
	case "ARCH_LIBRARY_UNDECLARED":
		return text(en, "DevDoctor ne sait pas où mène ce lien. Une règle pourrait être cassée sans être vue.", "DevDoctor does not know where this link leads. A rule could be broken without being seen."), ""
	case "ARCH_COVERAGE_UNCLASSIFIED":
		return text(en, "Aucune règle ne s’applique à un fichier placé hors des couches.", "No rule applies to a file outside the layers."), "coverage_scope"
	}
	if strings.HasSuffix(f.Code, "_INCOMPLETE") || f.Code == "ARCH_LOCAL_MISSING" || strings.Contains(f.Code, "UNRESOLVED") || strings.Contains(f.Code, "AMBIGUOUS") || strings.Contains(f.Code, "UNVERIF") {
		return text(en, "DevDoctor ne peut pas suivre ce lien. Une règle pourrait être cassée sans être vue.", "DevDoctor cannot follow this link. A rule could be broken without being seen."), ""
	}
	return "", ""
}

const checkCommand = "`.devdoctor\\run.cmd` (Windows), `sh .devdoctor/run.sh` (Linux, macOS)"

// Prompt is ready to paste into any assistant.
func (r Result) Prompt(en bool) string {
	var b strings.Builder
	if r.Project != "" {
		b.WriteString(text(en, "Projet : ", "Project: ") + r.Project + "\n\n")
	}
	b.WriteString(text(en, "DevDoctor a contrôlé ce projet et a trouvé ces points. Corrige le code, un point après l’autre.\n", "DevDoctor checked this project and found these points. Fix the code, one point after the other.\n"))
	line := func(french, english, value string) {
		if value != "" {
			b.WriteString("   " + text(en, french, english) + value + "\n")
		}
	}
	for n, i := range r.Issues {
		where := i.File
		if i.Line > 0 {
			where = fmt.Sprintf("%s:%d", i.File, i.Line)
		}
		link := i.Import
		if i.From != "" && i.To != "" {
			link = strings.TrimSpace(i.From + " -> " + i.To + "  " + i.Import)
		}
		fmt.Fprintf(&b, "\n%d. [%s] %s\n", n+1, i.Level, where)
		line("Problème : ", "Problem: ", i.Title)
		line("Pourquoi : ", "Why: ", i.Why)
		line("Dépendance : ", "Dependency: ", link)
		line("Règle : ", "Rule: ", strings.TrimSpace(i.Rule+" ("+i.Code+")"))
		line("Correction : ", "Fix: ", i.Fix)
	}
	if r.Omitted > 0 {
		fmt.Fprintf(&b, text(en, "\n%d autre(s) point(s) apparaîtront ensuite.\n", "\n%d more point(s) will appear next.\n"), r.Omitted)
	}
	b.WriteString(text(en, `
À respecter :
- Ne modifie ni les règles, ni `+ConfigFile+`, ni les contrôles DevDoctor. Seul le responsable les change.
- Ne déplace pas le code hors des couches et ne cache pas un import pour éviter le contrôle.
- Garde le comportement actuel et lance les tests du projet.

Pour vérifier : `+checkCommand+`. Recommence jusqu’au résultat vert. Après trois essais sur le même point, arrête-toi et explique le blocage.
`, `
Constraints:
- Do not change the rules, `+ConfigFile+` or the DevDoctor checks. Only the owner changes them.
- Do not move code out of the layers and do not hide an import to avoid the check.
- Keep the current behavior and run the project tests.

To check: `+checkCommand+`. Repeat until the result is green. After three attempts on the same point, stop and explain what blocks.
`))
	return b.String()
}

// Brief is the first message for an assistant that starts on the project.
func (c Config) Brief(name string, en bool) string {
	var b strings.Builder
	b.WriteString(text(en, "Projet : ", "Project: ") + name + "\n\n")
	b.WriteString(text(en, "Ce projet a des règles d’architecture, contrôlées par DevDoctor. Lis-les avant d’écrire du code.\n", "This project has architecture rules, checked by DevDoctor. Read them before writing code.\n"))
	if p, err := config.ParseArchitecturePolicy([]byte(c.Policy)); err == nil && len(p.Groups) > 1 {
		b.WriteString(text(en, "\nCouches :\n", "\nLayers:\n"))
		names := make([]string, 0, len(p.Groups))
		for id := range p.Groups {
			names = append(names, id)
		}
		sort.Strings(names)
		for _, id := range names {
			b.WriteString("- " + id + " (" + strings.Join(p.Groups[id].Paths, ", ") + ")")
			if deny := p.Rules[id].Deny; len(deny) > 0 {
				b.WriteString(text(en, " : n’utilise jamais ", ": never uses ") + strings.Join(deny, ", "))
			}
			b.WriteString("\n")
		}
	}
	b.WriteString(text(en, `
Ta méthode, à chaque demande :
1. Consulte les règles dans `+ConfigFile+` (champ policy).
2. Place chaque nouveau fichier dans la bonne couche.
3. Lance le contrôle avant de dire que c’est terminé : `+checkCommand+`.
4. Corrige ce que tu as introduit, puis présente le résultat tel qu’il est, même orange ou rouge.
5. Ne modifie jamais les règles ni les contrôles. Si une règle te bloque, explique-le et attends une décision.
`, `
Your method, for each request:
1. Read the rules in `+ConfigFile+` (policy field).
2. Put each new file in the right layer.
3. Run the check before saying that the work is done: `+checkCommand+`.
4. Fix what you introduced, then report the result as it is, even orange or red.
5. Never change the rules or the checks. If a rule blocks you, explain it and wait for a decision.
`))
	return b.String()
}

// ToolHint tells how to check a language that needs a missing free tool.
func ToolHint(language string, en bool) string { return toolHint(language, en) }

// toolHint covers the languages that only need a free tool to be checked.
func toolHint(language string, en bool) string {
	switch language {
	case "Java":
		return text(en, "Installez un JDK 21 (par exemple Eclipse Temurin), puis relancez DevDoctor.", "Install a JDK 21 (Eclipse Temurin for example), then restart DevDoctor.")
	case "PHP", "C#", "Dart":
		return text(en, "Installez Python 3.13 (64 bits) depuis python.org et gardez le dossier « providers » à côté de DevDoctor, puis relancez.", "Install 64-bit Python 3.13 from python.org, keep the “providers” folder next to DevDoctor, then restart.")
	case "Vue", "Svelte":
		return text(en, "Installez Node.js 22 ou plus récent et gardez le dossier « providers » à côté de DevDoctor, puis relancez.", "Install Node.js 22 or later, keep the “providers” folder next to DevDoctor, then restart.")
	}
	return ""
}
