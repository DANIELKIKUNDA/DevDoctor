package cli

import (
	"fmt"
	"io"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

func printArchitectureTimings(w io.Writer, timings *architecture.ScanTimings) {
	fmt.Fprintln(w, "Temps du contrôle d'architecture")
	groups := []struct {
		label string
		keys  []string
	}{
		{"Lecture Git", []string{"git_reference", "git_end_head"}},
		{"Préparation de la référence", []string{"baseline_preparation"}},
		{"Inventaire", []string{"baseline.inventory", "current.inventory"}},
		{"Analyse Python", []string{"baseline.python", "current.python"}},
		{"Analyse TypeScript", []string{"baseline.typescript", "current.typescript"}},
		{"Résolution et règles", []string{"baseline.resolution_and_rules", "current.resolution_and_rules"}},
		{"Vérification des sources actuelles", []string{"worktree_validation"}},
		{"Comparaison", []string{"comparison"}},
		{"Nettoyage", []string{"cleanup"}},
	}
	for _, group := range groups {
		var sum float64
		n := 0
		for _, key := range group.keys {
			if value, ok := timings.StagesMS[key]; ok {
				sum += value
				n++
			}
		}
		switch {
		case n == 0:
			fmt.Fprintf(w, "  %s : non exécuté\n", group.label)
		case n < len(group.keys):
			fmt.Fprintf(w, "  %s : %.3f s (partiel)\n", group.label, sum/1000)
		default:
			fmt.Fprintf(w, "  %s : %.3f s\n", group.label, sum/1000)
		}
	}
	fmt.Fprintf(w, "  Total : %.3f s\n", timings.TotalMS/1000)
	fmt.Fprintf(w, "  Fichiers de référence créés : %d\n", timings.Counters["baseline_files_created"])
	fmt.Fprintf(w, "  Commandes Git préparées : %d\n", timings.Counters["git_commands_prepared"])
}
