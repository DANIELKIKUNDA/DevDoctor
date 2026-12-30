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
		{"php-unknown", "php", `new \App\Unknown\Store();`, "ARCH_PHP_INCOMPLETE"},
		{"cs-members", "cs", "class Use { int x, amount; void Show(Use f){ this.x=f.amount; System.Console.WriteLine(this.x); } }", ""},
		{"cs-other", "cs", "class Use { Other.Infra.Store s; System.Environment.SpecialFolder x; Environment.SpecialFolder y; }", ""},
		// Not the Infra layer, but a name of this project that nothing declares.
		{"cs-other-missing", "cs", "class Use { App.Infrared.Store x; }", "ARCH_CSHARP_INCOMPLETE"},
		{"cs-missing-static", "cs", "class Use { void F(){ App.Missing.Db.Open(); } }", "ARCH_CSHARP_INCOMPLETE"},
		{"cs-property-chain", "cs", "class App { public static App Current; public Use Main; } class Use { Use App; int Size; int F(){ return App.Main.Size.Value + this.App.Main.Size; } }", ""},
		{"cs-local-unknown", "cs", "class Use { App.Infra.Unknown s; }", "ARCH_CSHARP_INCOMPLETE"},
		{"cs-qualified", "cs", "class Use { global::App.Infra.Store s; }", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"cs-static-qualified", "cs", "class Use { void F(){ App.Infra.Store.Open(); } }", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-basic", "php", `use App\Infra\Store;`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-clean", "php", `// use App\Infra\Store;`, ""},
		{"php-alias", "php", `use App\Infra\Store as Ledger;`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-case", "php", `use app\infra\STORE;`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-group", "php", `use App\Infra\{Store as S};`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-external", "php", `use Illuminate\Support\Str; use DateTime; use function strlen;`, ""},
		{"php-members", "php", `class Other { public int $a = 0; function t(array $xs) { foreach ($xs as $x) { $this->a += $x->a; } return $this->a; } }`, ""},
		{"php-missing", "php", `use App\Infra\Absent;`, "ARCH_PHP_INCOMPLETE"},
		{"php-namespace-alias", "php", "use App\\Infra as Data;new Data\\Store();", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-trait", "php", `class Other { use \App\Infra\Store; }`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-trait-library", "php", `use Illuminate\Notifications\Notifiable; class Other { use Notifiable; }`, ""},
		{"php-include", "php", `require __DIR__ . "/../infra/Store.php";`, "ARCH_DEPENDENCY_FORBIDDEN"},
		{"php-vendor", "php", `require __DIR__ . "/../vendor/autoload.php";`, ""},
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
		{"cs-external", "cs", "using System.IO; using Microsoft.Extensions.Logging; using static System.Math;", ""},
		{"cs-missing", "cs", "using App.Absent;", "ARCH_CSHARP_INCOMPLETE"},
		{"cs-relative", "cs", "class Use { Infra.Store s; }", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"cs-relative-missing", "cs", "class Use { Infra.Absent s; }", "ARCH_CSHARP_INCOMPLETE"},
		{"cs-neighbour", "cs", "class Use { Payment p; int Total(){ return Payment.Count + p.Amount; } }", ""},
		{"cs-partial", "cs", "partial class Use { }\npartial class Use { }", ""},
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
	phaseWrite(t, root, "pubspec.yaml", "name: school\ndependencies:\n  flutter:\n    sdk: flutter\n  shared:\n    path: modules/shared\n  http: ^1.2.0\n  core: ^1.0.0\n")
	phaseWrite(t, root, "modules/core/pubspec.yaml", "name: core\n")
	phaseWrite(t, root, "modules/core/lib/store.dart", "class CoreStore {}")
	phaseWrite(t, root, "modules/shared/pubspec.yaml", "name: shared\n")
	phaseWrite(t, root, "modules/shared/lib/store.dart", "class Store {}")
	p := phasePolicy("dart")
	p.Groups["infra"] = config.ArchitectureGroup{Paths: []string{"modules/*/lib/*.dart"}}
	for _, v := range []struct{ name, uri, code string }{
		{"sdk", "flutter/widgets.dart", ""},
		{"unknown", "flutter/absent.dart", "ARCH_DART_INCOMPLETE"},
		{"outside", "flutter/../lib/widgets.dart", "ARCH_DART_INCOMPLETE"},
		{"local-package", "shared/store.dart", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"mismatch", "other/store.dart", "ARCH_DART_INCOMPLETE"},
		{"published", "http/http.dart", ""},
		{"local-missing", "shared/absent.dart", "ARCH_DART_INCOMPLETE"},
		{"workspace", "core/store.dart", "ARCH_DEPENDENCY_FORBIDDEN"},
		{"sdk-unset", "flutter/widgets.dart", ""},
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
				if r.Violations != 0 || ev.Platform+ev.External != 1 {
					t.Fatal(ev, r.Findings)
				}
			} else if r.Violations != 1 || r.Findings[0].Code != v.code {
				t.Fatal(ev, r.Findings)
			}
		})
	}
}
