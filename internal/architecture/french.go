package architecture

// FrenchFinding describes a finding without reproducing its source code.
func FrenchFinding(code string) (string, string) {
	switch code {
	case "ARCH_TS_UNVERIFIED":
		return "Lecture seule non vérifiable.", "Vérifier la fonction importée, la méthode calculée, le SQL dynamique ou la limite d’analyse. Exposer une lecture explicite et testée."
	case "ARCH_TS_CLOCK":
		return "Horloge système utilisée directement.", "Fournir l’instant au calcul ou injecter une horloge contrôlable."
	case "ARCH_TS_RANDOM":
		return "Valeur aléatoire dans un calcul reproductible.", "Générer la valeur à l’extérieur et la transmettre au calcul."
	case "ARCH_TS_ENV":
		return "Configuration globale lue directement.", "Valider la configuration au démarrage et injecter le paramètre nécessaire."
	case "ARCH_TS_EFFECTS_EMPTY":
		return "Aucune source JS ou TS analysée pour cette règle.", "Vérifier le groupe et les chemins attendus."
	case "ARCH_FILE_CYCLE":
		return "Dépendance circulaire entre fichiers.", "Extraire un contrat partagé ou inverser la dépendance."
	case "ARCH_REACHABLE_FORBIDDEN":
		return "Dépendance indirecte interdite.", "Examiner les réexportations et passer par un port autorisé."
	case "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE":
		return "Import dynamique non vérifiable.", "Utiliser un nom de module littéral ou une dépendance explicite validée ; le moteur ne peut pas deviner une cible calculée."
	case "ARCH_HTTP_FORBIDDEN":
		return "Appel HTTP direct dans une couche interdite.", "Déplacer l’appel dans un adaptateur réseau derrière un port ; conserver les autorisations, les erreurs et les délais."
	case "ARCH_SQL_FORBIDDEN":
		return "Requête SQL dans une couche interdite.", "Déplacer le SQL dans un adaptateur de persistance derrière un port ; conserver les paramètres, les transactions et l'isolation des clients."
	case "ARCH_IMPORT_FORBIDDEN", "ARCH_DEPENDENCY_FORBIDDEN":
		return "Dépendance interdite entre couches.", "Utiliser un port ou une abstraction autorisée ; déplacer la mise en œuvre technique dans la couche autorisée."
	case "ARCH_TS_CQRS_WRITE", "ARCH_CQRS_WRITE_FORBIDDEN", "ARCH_CQRS_ORM_WRITE_FORBIDDEN":
		return "Écriture interdite dans le côté lecture CQRS.", "Déplacer l'écriture dans un adaptateur de commandes derrière un port, en conservant les règles de transaction et d'isolation."
	case "ARCH_CONTEXT_EDGE_FORBIDDEN":
		return "Dépendance interdite entre contextes métier.", "Utiliser un contrat d'intégration approuvé ou faire valider la carte des contextes."
	case "ARCH_CONTEXT_PRIVATE_IMPORT":
		return "Accès à un élément privé d'un autre contexte.", "Passer par le contrat public déclaré du contexte cible."
	case "ARCH_IMPORT_CYCLE":
		return "Dépendance circulaire.", "Examiner le cycle dans le rapport détaillé et le rompre avec une abstraction autorisée."
	case "ARCH_AMBIGUOUS_GROUP", "ARCH_AMBIGUOUS_TARGET", "ARCH_CONTEXT_UNCLASSIFIED", "ARCH_CONTEXT_AMBIGUOUS", "ARCH_CONTEXT_OUTSIDE_SCOPE", "ARCH_CONTEXT_UNCLASSIFIED_TARGET", "ARCH_CONTEXT_AMBIGUOUS_TARGET", "ARCH_CQRS_UNCLASSIFIED":
		return "Classement architectural absent ou ambigu.", "Rétablir le classement prévu ou demander une validation du responsable de l'architecture."
	case "ARCH_EMPTY_COVERAGE", "ARCH_CONTEXT_EMPTY_COVERAGE", "ARCH_CONTEXT_PUBLIC_EMPTY", "ARCH_CQRS_EMPTY_COVERAGE", "ARCH_COVERAGE_UNCLASSIFIED", "ARCH_COVERAGE_SCOPE_EMPTY", "ARCH_COVERAGE_EXCLUSION_OVERLAP", "ARCH_COVERAGE_UNSUPPORTED", "ARCH_COVERAGE_LIMITED":
		return "Périmètre d'analyse incomplet.", "Rétablir les sources et contrats attendus ; ne pas contourner les règles."
	case "ARCH_NONREGULAR_SOURCE":
		return "Fichier source non analysable.", "Rétablir un fichier source ordinaire dans le projet."
	default:
		return "Violation à examiner (" + code + ").", "Vérifier le rapport détaillé avant de modifier le code."
	}
}
