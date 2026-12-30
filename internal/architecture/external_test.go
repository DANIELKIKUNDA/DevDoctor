package architecture

import (
	"context"
	"os/exec"
	"slices"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// A partial policy is the normal case: most sources have no group. Reaching one
// of them is neither a library nor a missing file.
func TestUnauditedLocalSources(t *testing.T) {
	java, _ := exec.LookPath("java")
	for _, v := range []struct {
		ext, ready, source, neighbour, layer, clean, missing string
	}{
		{"java", java, "package app.domain; %s class Payment {}", "package app.shared; public class Clock {}", "package app.infra; public class Store {}", "import app.shared.Clock; import app.shared.*;", "import app.shared.Absent;"},
		{"cs", "", "%s namespace App.Domain; class Payment {}", "namespace App.Shared; public class Clock {}", "namespace App.Infra; public class Store {}", "using App.Shared;", "using App.Absent;"},
		{"php", "", "<?php namespace App\\Domain; %s class Payment {}", "<?php namespace App\\Shared; class Clock {}", "<?php namespace App\\Infra; class Store {}", "use App\\Shared\\Clock;", "use App\\Shared\\Absent;"},
		{"dart", "", "%s class Payment {}", "class Clock {}", "class Store {}", "import '../shared/Clock.dart';", "import '../shared/Absent.dart';"},
	} {
		t.Run(v.ext, func(t *testing.T) {
			switch {
			case v.ext == "java" && java == "", v.ext == "dart" && !dartEnabled(), (v.ext == "cs" || v.ext == "php") && !nsEnabled():
				t.Skip("analyzer not configured")
			case v.ext == "java":
				t.Setenv("DEVDOCTOR_JAVA21", java)
			}
			root := t.TempDir()
			phaseWrite(t, root, "shared/Clock."+v.ext, v.neighbour)
			phaseWrite(t, root, "infra/Store."+v.ext, v.layer)
			for _, c := range []struct {
				code       string
				violations int
			}{{v.clean, 0}, {v.missing, 1}} {
				phaseWrite(t, root, "domain/Payment."+v.ext, replaceOnce(v.source, c.code))
				r, ev, err := TrialWithEvidence(context.Background(), root, phasePolicy(v.ext))
				if err != nil || r.Violations != c.violations || ev.External != 0 {
					t.Fatal(err, c.code, ev, r.Findings)
				}
			}
		})
	}
}

func replaceOnce(template, value string) string {
	for i := 0; i+1 < len(template); i++ {
		if template[i:i+2] == "%s" {
			return template[:i] + value + template[i+2:]
		}
	}
	return template
}

func TestDeclaredPackagesAndTemplates(t *testing.T) {
	if !nsEnabled() {
		t.Skip("set DEVDOCTOR_NS_PYTHON")
	}
	root := t.TempDir()
	phaseWrite(t, root, "Directory.Packages.props", `<Project><ItemGroup><PackageVersion Include="App.Toolkit" Version="1.0.0" /></ItemGroup></Project>`)
	phaseWrite(t, root, "domain/Payment.cs", "using App.Toolkit; using Microsoft.Extensions.DependencyInjection; namespace App.Domain; class Payment {}")
	phaseWrite(t, root, "infra/Setup.cs", "namespace Microsoft.Extensions.DependencyInjection; public static class Setup {}")
	r, ev, err := TrialWithEvidence(context.Background(), root, phasePolicy("cs"))
	if err != nil || r.Violations != 0 || ev.External != 2 || !slices.Contains(ev.ExternalNames, "App.Toolkit") {
		t.Fatal(err, ev, r.Findings)
	}
	root = t.TempDir()
	phaseWrite(t, root, "infra/Store.php", `<?php namespace App\Infra; class Store {}`)
	phaseWrite(t, root, "domain/view.blade.php", "<p>{{ $total }}</p>\n{{-- \\App\\Infra\\Absent --}}\n{{ \\App\\Infra\\Store::name() }}")
	r, _, err = TrialWithEvidence(context.Background(), root, phasePolicy("php"))
	if err != nil || r.Violations != 1 || r.Findings[0].Code != "ARCH_DEPENDENCY_FORBIDDEN" || r.Findings[0].Line != 3 {
		t.Fatal(err, r.Findings)
	}
}

// The composer root must be read on both sides of a Git comparison.
func TestManifestIsPartOfBaseline(t *testing.T) {
	if !nsEnabled() || !dartEnabled() {
		t.Skip("analyzers not configured")
	}
	for _, name := range []string{"composer.json", "src/App.csproj", "Directory.Packages.props", "pubspec.yaml", "app/pubspec.lock"} {
		if !virtualSourceNeeded(name) || !baselineBlobNeeded(name) {
			t.Error("missing from the Git baseline:", name)
		}
	}
	root := t.TempDir()
	phaseWrite(t, root, "composer.json", `{"autoload":{"psr-4":{"Shop\\":"src/"}}}`)
	phaseWrite(t, root, "domain/Payment.php", `<?php namespace App\Domain; use Shop\Absent; class Payment {}`)
	phaseWrite(t, root, "infra/Store.php", `<?php namespace App\Infra; class Store {}`)
	r, err := Trial(context.Background(), root, config.ArchitecturePolicy{Groups: phasePolicy("php").Groups})
	if err != nil || r.Violations != 1 || r.Findings[0].Code != "ARCH_PHP_INCOMPLETE" {
		t.Fatal(err, r.Findings)
	}
}

func TestJavaComputedReflection(t *testing.T) {
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("JDK 21 not installed")
	}
	t.Setenv("DEVDOCTOR_JAVA21", java)
	root := t.TempDir()
	phaseWrite(t, root, "infra/Store.java", "package app.infra; public class Store {}")
	phaseWrite(t, root, "domain/Payment.java", "package app.domain;\nclass Payment { Object f(String n) throws Exception { return Class.forName(n); } }")
	p := phasePolicy("java")
	p.DynamicImports, p.DenyUnverifiableDynamicImports = true, true
	r, err := Trial(context.Background(), root, p)
	if err != nil || r.Violations != 1 || r.Findings[0].Code != "ARCH_DYNAMIC_IMPORT_UNVERIFIABLE" || r.Findings[0].Line != 2 {
		t.Fatal(err, r.Findings)
	}
}
