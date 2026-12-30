package architecture

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"os"
	"testing"
)

func TestComponentPairs(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("trusted bundle required")
	}
	t.Setenv("DEVDOCTOR_COMPONENTS", "1")
	for _, tc := range []struct {
		ext, source, code string
		line              int
	}{
		{"vue", "<script>const ok=1;</script>\r\n<script setup>\r\nimport S from '../infra/Store.svelte';\r\n</script>", "ARCH_DEPENDENCY_FORBIDDEN", 3},
		{"svelte", "<script module>const ok=1;</script>\n<script>\nimport S from '../infra/Store.vue';\n</script>", "ARCH_DEPENDENCY_FORBIDDEN", 3},
		{"vue", "<script setup>\nfetch('/api')\n</script>", "ARCH_HTTP_FORBIDDEN", 2},
		{"svelte", "<script>\nfetch('/api')\n</script>", "ARCH_HTTP_FORBIDDEN", 2},
	} {
		t.Run(tc.ext+tc.code, func(t *testing.T) {
			root := t.TempDir()
			p := phasePolicy(tc.ext)
			p.TypeScriptAST = true
			p.Groups["infra"] = config.ArchitectureGroup{Paths: []string{"infra/*.vue", "infra/*.svelte"}}
			p.Rules["domain"] = config.ArchitectureRule{Deny: []string{"infra"}, DenyTypeScriptHTTP: true}
			phaseWrite(t, root, "domain/View."+tc.ext, tc.source)
			phaseWrite(t, root, "infra/Store.vue", "<template><p>Test</p></template>")
			phaseWrite(t, root, "infra/Store.svelte", "<p>Test</p>")
			r, e := Trial(context.Background(), root, p)
			if e != nil || r.Violations != 1 || r.Findings[0].Code != tc.code || r.Findings[0].Line != tc.line {
				t.Fatal(e, r.Findings)
			}
		})
	}
}
