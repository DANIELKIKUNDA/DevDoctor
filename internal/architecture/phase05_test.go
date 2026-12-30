package architecture

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func phaseWrite(t *testing.T, root, name, src string) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
}
func phasePolicy(ext string) config.ArchitecturePolicy {
	return config.ArchitecturePolicy{RequireCoverage: true, Groups: map[string]config.ArchitectureGroup{"domain": {Paths: []string{"domain/*." + ext}}, "infra": {Paths: []string{"infra/*." + ext}}}, Rules: map[string]config.ArchitectureRule{"domain": {Deny: []string{"infra"}, DenyCycles: true}}}
}
func TestNamespaces(t *testing.T) {
	if !nsEnabled() {
		t.Skip("set DEVDOCTOR_NS_PYTHON")
	}
	for _, v := range []struct{ name, ext, src, code string }{
		{"php-qualified", "php", `new \App\Infra\Store();`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-unknown", "php", `new \Unknown\Store();`, "ARCH_PHP_INCOMPLETE"},
		{"cs-members", "cs", "class Use { int x, amount; void Show(Use f){ this.x=f.amount; System.Console.WriteLine(this.x); } }", ""},
		{"cs-other", "cs", "class Use { Other.Infra.Store s; App.Infrared.Store x; }", ""},
		{"cs-local-unknown", "cs", "class Use { App.Infra.Unknown s; }", "ARCH_CSHARP_INCOMPLETE"},
		{"cs-qualified", "cs", "class Use { global::App.Infra.Store s; }", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"cs-static-qualified", "cs", "class Use { void F(){ App.Infra.Store.Open(); } }", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-basic", "php", `use App\Infra\Store;`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-clean", "php", `// use App\Infra\Store;`, ""},
		{"php-alias", "php", `use App\Infra\Store as Ledger;`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-case", "php", `use app\infra\STORE;`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-group", "php", `use App\Infra\{Store as S};`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-external", "php", `use Other\Infra\Store;`, "ARCH_PHP_INCOMPLETE"},
		{"php-loader", "php", `require_once $file;`, "ARCH_PHP_INCOMPLETE"},
		{"php-bad", "php", "use ;", "ARCH_PHP_INCOMPLETE"},
		{"php-duplicate", "php", `use App\Infra\Store;`, "duplicate"},
		{"cs-basic", "cs", "using App.Infra;", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"cs-clean", "cs", "// using App.Infra;", ""},
		{"cs-global", "cs", "global using App.Infra;", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"cs-static", "cs", "using static App.Infra.Store;", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"cs-alias", "cs", "using Ledger = global::App.Infra.Store;", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"cs-space-alias", "cs", "using Data = App.Infra;", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"cs-case", "cs", "using app.infra;", "ARCH_CSHARP_INCOMPLETE"},
		{"cs-external", "cs", "using System.IO;", "ARCH_CSHARP_INCOMPLETE"},
		{"cs-bad", "cs", "using ;", "ARCH_CSHARP_INCOMPLETE"},
		{"cs-several", "cs", "using App.Infra;", "several"},
	} {
		t.Run(v.name, func(t *testing.T) {
			root := t.TempDir()
			src := "// demo\n" + v.src + "\nnamespace App.Domain; class Payment {}"
			target := "namespace App.Infra { public class Store {} }"
			if strings.HasPrefix(v.src, "class Use") {
				src = "namespace App.Domain;\n" + v.src
			}
			if v.ext == "php" {
				src = "<?php namespace App\\Domain;\n" + v.src + "\nclass Payment {}"
				target = `<?php namespace App\Infra {class Store{}}`
			}
			if v.code == "duplicate" {
				phaseWrite(t, root, "infra/Duplicate.php", target)
			}
			if v.code == "several" {
				phaseWrite(t, root, "infra/Other.cs", "namespace App.Infra; public record Order();")
			}
			phaseWrite(t, root, "domain/Payment."+v.ext, src)
			phaseWrite(t, root, "infra/Store."+v.ext, target)
			r, ev, err := TrialWithEvidence(context.Background(), root, phasePolicy(v.ext))
			if err != nil {
				t.Fatal(err)
			}
			switch v.code {
			case "":
				if r.Violations != 0 || ev.Local != 0 {
					t.Fatal(r.Findings)
				}
			case "duplicate":
				if r.Inventory.LimitedFiles != 3 || ev.Local != 0 {
					t.Fatal(r.Findings)
				}
			case "several":
				if ev.Local != 2 || r.Violations != 2 {
					t.Fatal(ev, r.Findings)
				}
			default:
				if r.Violations != 1 || r.Findings[0].Code != v.code {
					t.Fatal(ev, r.Findings)
				}
				if v.code == "ARCH_DEPENDENCY_FORBIDDEN" && (ev.Local != 1 || r.Findings[0].Line != 2) {
					t.Fatal(ev, r.Findings)
				}
			}
		})
	}
}
func TestFlutterLocal(t *testing.T) {
	if !dartEnabled() {
		t.Skip("set DEVDOCTOR_DART_PYTHON")
	}
	root := t.TempDir()
	sdk := t.TempDir()
	t.Setenv("DEVDOCTOR_FLUTTER_ROOT", sdk)
	phaseWrite(t, sdk, "bin/flutter", "fixture only")
	phaseWrite(t, sdk, "packages/flutter/lib/widgets.dart", "library widgets;")
	phaseWrite(t, root, "pubspec.yaml", "name: school\ndependencies:\n  flutter:\n    sdk: flutter\n  shared:\n    path: modules/shared\n")
	phaseWrite(t, root, "modules/shared/pubspec.yaml", "name: shared\n")
	phaseWrite(t, root, "modules/shared/lib/store.dart", "class Store {}")
	p := phasePolicy("dart")
	p.Groups["infra"] = config.ArchitectureGroup{Paths: []string{"modules/shared/lib/*.dart"}}
	for _, v := range []struct{ name, uri, code string }{
		{"sdk", "flutter/widgets.dart", ""},
		{"unknown", "flutter/absent.dart", "ARCH_DART_INCOMPLETE"},
		{"outside", "flutter/../lib/widgets.dart", "ARCH_DART_INCOMPLETE"},
		{"local-package", "shared/store.dart", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"mismatch", "other/store.dart", "ARCH_DART_INCOMPLETE"},
		{"sdk-unset", "flutter/widgets.dart", "ARCH_DART_INCOMPLETE"},
	} {
		t.Run(v.name, func(t *testing.T) {
			if v.name == "sdk-unset" {
				t.Setenv("DEVDOCTOR_FLUTTER_ROOT", "")
			}
			phaseWrite(t, root, "domain/View.dart", "import 'package:"+v.uri+"';\nclass View {}")
			r, ev, e := TrialWithEvidence(context.Background(), root, p)
			if e != nil {
				t.Fatal(e)
			}
			if v.code == "" {
				if r.Violations != 0 || ev.Platform != 1 {
					t.Fatal(ev, r.Findings)
				}
			} else if r.Violations != 1 || r.Findings[0].Code != v.code {
				t.Fatal(ev, r.Findings)
			}
		})
	}
}
