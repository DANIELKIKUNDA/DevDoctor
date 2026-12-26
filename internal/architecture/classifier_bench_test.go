package architecture

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// Comparable microbenchmark for RC1's per-path sorting/prefix walk versus
// RC2's scan-local matcher reuse. Source/dependency count is representative,
// not a claimed end-to-end time measurement.
func BenchmarkClassifyRepresentative(b *testing.B) {
	groups := map[string]config.ArchitectureGroup{}
	var files []string
	for _, g := range []string{"domain", "application", "infrastructure", "interfaces"} {
		var patterns []string
		for module := 0; module < 23; module++ {
			root := fmt.Sprintf("backend/src/edu/modules/module%d/%s/", module, g)
			patterns = append(patterns, root+"**")
			for file := 0; file < 8; file++ {
				files = append(files, fmt.Sprintf("%sfile%d.py", root, file))
			}
		}
		groups[g] = config.ArchitectureGroup{Paths: patterns}
	}
	// Each source classification plus ten typical import target lookups,
	// with repeated common targets within the same scan.
	classify := func(lookup func(string) []string) {
		for i, f := range files {
			lookup(f)
			for j := 0; j < 10; j++ {
				lookup(files[(i+j*7)%len(files)])
			}
		}
	}
	old := func(path string) []string {
		path = filepath.ToSlash(path)
		ids := make([]string, 0, len(groups))
		for id := range groups {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		var matches []string
		for _, id := range ids {
			for _, pat := range groups[id].Paths {
				if strings.HasSuffix(pat, "/**") && strings.HasPrefix(path, strings.TrimSuffix(pat, "**")) {
					matches = append(matches, id)
					break
				}
			}
		}
		return matches
	}
	b.Run("RC1_literal_prefix", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			classify(old)
		}
	})
	b.Run("RC2_scan_local", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			classify(newGroupClassifier(groups, false).groupsFor)
		}
	})
}
