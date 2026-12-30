package architecture

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"os"
	"strings"
	"testing"
)

func TestComponents(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("requires trusted component bundle")
	}
	t.Setenv("DEVDOCTOR_COMPONENTS", "1")
	for _, ext := range []string{"vue", "svelte"} {
		t.Run(ext, func(t *testing.T) {
			root := t.TempDir()
			tag := "<script lang=\"ts\">"
			mark := "<h1>Fees</h1>"
			if ext == "vue" {
				tag = "<script setup lang=\"ts\">"
				mark = "<template><h1>Fees</h1></template>"
			}
			p := phasePolicy(ext)
			p.TypeScriptAST = true
			p.Groups["infra"] = config.ArchitectureGroup{Paths: []string{"infra/*." + ext, "infra/*.ts"}}
			phaseWrite(t, root, "infra/Store."+ext, mark)
			check := func(name, source, code string, line int) {
				t.Run(name, func(t *testing.T) {
					phaseWrite(t, root, "domain/View."+ext, source)
					r, ev, e := TrialWithEvidence(context.Background(), root, p)
					if e != nil || ev.Files[ext+"-script"] != 2 {
						t.Fatal(e, ev)
					}
					if code == "" {
						if r.Violations != 0 || r.Inventory.LimitedFiles != 0 {
							t.Fatal(r.Findings)
						}
						return
					}
					if r.Violations != 1 || r.Findings[0].Code != code || line > 0 && r.Findings[0].Line != line {
						t.Fatal(r.Findings, ev)
					}
					if strings.HasSuffix(code, "INCOMPLETE") && r.Inventory.LimitedFiles != 1 {
						t.Fatal(r.Inventory)
					}
				})
			}
			block := func(src string) string { return mark + "\n" + tag + "\n" + src + "\n</script>" }
			bad := "import Store from '../infra/Store." + ext + "';"
			limited := "ARCH_" + strings.ToUpper(ext) + "_INCOMPLETE"
			check("direct", block(bad), "ARCH_DEPENDENCY_FORBIDDEN", 3)
			check("repair", block("const fee: number = 60;"), "", 0)
			check("again", block(bad), "ARCH_DEPENDENCY_FORBIDDEN", 3)
			check("comment", block("// "+bad), "", 0)
			check("literal", block("const s = \""+bad+"\";"), "", 0)
			check("extensionless", block("import x from '../infra/Store';"), "ARCH_DEPENDENCY_FORBIDDEN", 3)
			check("dynamic", block("const x=import('../infra/Store."+ext+"');"), "ARCH_DEPENDENCY_FORBIDDEN", 3)
			check("computed", block("const x=import(path);"), limited, 0)
			check("external", block("import x from 'not-installed';"), limited, 3)
			check("missing", block("import x from './Missing."+ext+"';"), limited, 3)
			check("source", mark+"<script src=\"./other.js\"></script>", limited, 0)
			check("disabled", mark+"<script lang=\"coffee\">x = 1</script>", limited, 0)
			phaseWrite(t, root, "infra/Store.ts", "export const sum=1;")
			check("ambiguous", block("import x from '../infra/Store';"), limited, 3)
			check("typescript", block("import {sum} from '../infra/Store.ts';"), "ARCH_DEPENDENCY_FORBIDDEN", 3)
			p.TypeScriptAST = false
			phaseWrite(t, root, "domain/View."+ext, block(bad))
			r, e := Trial(context.Background(), root, p)
			if e == nil && r.Inventory.LimitedFiles < 2 {
				t.Fatal("silent fallback", r)
			}
		})
	}
	t.Setenv("DEVDOCTOR_COMPONENTS", "")
	var inv SourceInventory
	if inv.CountStudioSource("View.vue") || inv.CountStudioSource("View.svelte") {
		t.Fatal("default scope changed")
	}
}
