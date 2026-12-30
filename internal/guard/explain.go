package guard

import (
	"fmt"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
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
	case "ARCH_PYTHON_SYNTAX":
		return text(en, "Le fichier contient une erreur de syntaxe.", "The file contains a syntax error."),
			text(en, "Corrigez la syntaxe, puis relancez le contrôle.", "Fix the syntax, then run the check again.")
	}
	if strings.HasSuffix(f.Code, "_INCOMPLETE") || strings.Contains(f.Code, "UNRESOLVED") {
		if target != "" {
			return fmt.Sprintf(text(en, "Import introuvable dans le projet : %s.", "Import not found in the project: %s."), target),
				text(en, "Corrigez le nom, ajoutez le fichier manquant ou déclarez la bibliothèque du projet.", "Fix the name, add the missing file or declare the library in the project.")
		}
		return text(en, "Ce fichier n’a pas pu être analysé en entier.", "This file could not be fully analyzed."),
			text(en, "Vérifiez sa syntaxe, les types en double et les inclusions calculées.", "Check its syntax, duplicate types and computed includes.")
	}
	return f.Message, text(en, "Corrigez ce point, ou demandez l’avis du responsable.", "Fix this point, or ask the owner.")
}

func failure(err error, en bool) Issue {
	detail := err.Error()
	i := Issue{Level: Orange, Code: "ANALYSIS_STOPPED", Title: text(en, "L’analyse n’a pas pu se terminer.", "The analysis could not finish."), Fix: detail}
	switch lower := strings.ToLower(detail); {
	case strings.Contains(lower, "python") && strings.Contains(lower, "unavailable"):
		i.Title = text(en, "Python 3 est nécessaire pour contrôler ce projet.", "Python 3 is needed to check this project.")
		i.Fix = text(en, "Installez Python 3 depuis python.org, puis relancez DevDoctor.", "Install Python 3 from python.org, then restart DevDoctor.")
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

// Prompt is ready to paste into any assistant.
func (r Result) Prompt(en bool) string {
	var b strings.Builder
	b.WriteString(text(en, "DevDoctor a contrôlé ce projet et a trouvé ces points. Corrige-les un par un, sans modifier les règles ni le fichier "+ConfigFile+", puis relance DevDoctor jusqu’au résultat vert.\n", "DevDoctor checked this project and found these points. Fix them one by one without changing the rules or "+ConfigFile+", then run DevDoctor again until the result is green.\n"))
	for n, i := range r.Issues {
		where := i.File
		if i.Line > 0 {
			where = fmt.Sprintf("%s:%d", i.File, i.Line)
		}
		fmt.Fprintf(&b, "\n%d. [%s] %s\n   %s\n   → %s\n", n+1, i.Level, where, i.Title, i.Fix)
	}
	if r.Omitted > 0 {
		fmt.Fprintf(&b, text(en, "\n%d autre(s) point(s) apparaîtront ensuite.\n", "\n%d more point(s) will appear next.\n"), r.Omitted)
	}
	return b.String()
}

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
