package architecture

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// These tests replay the counter-inspection of commit 3841960: a doubt is never
// turned into a pass, and ordinary code raises nothing.

type doubtCase struct {
	name  string
	files map[string]string // added to the base project; empty text deletes
	want  string            // expected code, or "" for a clean result

}

func layers(root, ext string) config.ArchitecturePolicy {
	p := config.ArchitecturePolicy{RecursivePatterns: true, Groups: map[string]config.ArchitectureGroup{}, Rules: map[string]config.ArchitectureRule{"domain": {Deny: []string{"infra"}, DenyCycles: true}}}
	for _, name := range []string{"domain", "application", "infra"} {
		p.Groups[name] = config.ArchitectureGroup{Paths: []string{root + name + "/**"}}
	}
	return p
}

func runDoubts(t *testing.T, policy config.ArchitecturePolicy, base map[string]string, cases []doubtCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for name, text := range base {
				phaseWrite(t, root, name, text)
			}
			for name, text := range c.files {
				if text == "" {
					if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
						t.Fatal(err)
					}
					continue
				}
				phaseWrite(t, root, name, text)
			}
			r, ev, err := TrialWithEvidence(context.Background(), root, policy)
			if err != nil {
				t.Fatal(err)
			}
			if c.want == "" && len(r.Findings) > 0 || c.want != "" && len(r.Findings) == 0 {
				t.Fatal(c.want, r.Findings, ev)
			}
			for _, f := range r.Findings {
				if f.Code != c.want {
					t.Fatal(c.want, r.Findings)
				}
			}
		})
	}
}

const (
	forbidden  = "ARCH_DEPENDENCY_FORBIDDEN"
	javaDoubt  = "ARCH_JAVA_INCOMPLETE"
	csDoubt    = "ARCH_CSHARP_INCOMPLETE"
	phpDoubt   = "ARCH_PHP_INCOMPLETE"
	dartDoubt  = "ARCH_DART_INCOMPLETE"
	springPom  = `<project><parent><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-parent</artifactId></parent><groupId>org.springframework.samples</groupId></project>`
	acmePom    = `<project><groupId>com.acme</groupId><dependencies><dependency><groupId>com.acme.shared</groupId><artifactId>tools</artifactId></dependency><dependency><groupId>com.acme</groupId><artifactId>shop-infra</artifactId></dependency></dependencies></project>`
	acmeGradle = "group = 'com.acme'\ndependencies {\n  // implementation 'com.acme.old:x:1'\n  implementation 'com.acme.shared:tools:1.0'\n}\n"
)

func sibling(group, artifact string) string {
	return "<project><groupId>com.acme.shop</groupId><dependencies><dependency><groupId>" + group + "</groupId><artifactId>" + artifact + "</artifactId></dependency></dependencies></project>"
}

func TestJavaDeletedSourceIsNotALibrary(t *testing.T) {
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("JDK 21 not installed")
	}
	t.Setenv("DEVDOCTOR_JAVA21", java)
	const src = "src/main/java/com/acme/"
	policy := layers("", "java")
	policy.Groups = map[string]config.ArchitectureGroup{"domain": {Paths: []string{"**/domain/**"}}, "infra": {Paths: []string{"**/infra/**"}}}
	base := map[string]string{
		src + "shop/domain/fee/Fee.java":   "package com.acme.shop.domain.fee; import com.acme.infra.Db; class Fee { Db db; }",
		src + "shop/domain/user/User.java": "package com.acme.shop.domain.user; public class User {}",
		src + "infra/Db.java":              "package com.acme.infra; public class Db { public static void open() {} }",
	}
	fee := func(body string) map[string]string {
		return map[string]string{src + "infra/Db.java": "", src + "shop/domain/fee/Fee.java": "package com.acme.shop.domain.fee; " + body}
	}
	with := func(files map[string]string, name, text string) map[string]string {
		files[name] = text
		return files
	}
	runDoubts(t, policy, base, []doubtCase{
		{name: "present", want: forbidden},
		{name: "deleted", files: map[string]string{src + "infra/Db.java": ""}, want: javaDoubt},
		{name: "deleted, static", files: fee("import static com.acme.infra.Db.open; class Fee {}"), want: javaDoubt},
		{name: "deleted, wildcard", files: fee("import com.acme.infra.*; class Fee {}"), want: javaDoubt},
		{name: "deleted, qualified", files: fee("class Fee { com.acme.infra.Db db; }"), want: javaDoubt},
		{name: "deleted, qualified call", files: fee("class Fee { void f() { com.acme.infra.Db.open(); } }"), want: javaDoubt},
		{name: "deleted, same group identifier", files: with(fee("import com.acme.infra.Db; class Fee {}"), "pom.xml", acmePom), want: javaDoubt},
		{name: "deleted, Gradle", files: with(fee("import com.acme.infra.Db; class Fee {}"), "build.gradle", acmeGradle), want: javaDoubt},
		{name: "company library, Maven", files: with(fee("import com.acme.shared.Money; class Fee {}"), "pom.xml", acmePom)},
		{name: "company library, Gradle", files: with(fee("import com.acme.shared.Money; class Fee {}"), "build.gradle", acmeGradle)},
		// A library of the same publisher proves nothing about another package.
		{name: "sibling library, Maven", files: with(fee("import com.acme.data.Db; class Fee {}"), "pom.xml", sibling("com.acme.utils", "utils")), want: javaDoubt},
		{name: "sibling library, forbidden folder", files: with(fee("import com.acme.infra.Db; class Fee {}"), "pom.xml", sibling("com.acme.utils", "utils")), want: javaDoubt},
		{name: "sibling library, target present", files: map[string]string{"pom.xml": sibling("com.acme.utils", "utils")}, want: forbidden},
		{name: "sibling library, Gradle", files: with(fee("import com.acme.data.Db; class Fee {}"), "build.gradle", "dependencies { implementation 'com.acme.utils:utils:1.0' }"), want: javaDoubt},
		{name: "sibling library itself", files: with(fee("import com.acme.utils.Money; class Fee {}"), "pom.xml", sibling("com.acme.utils", "utils"))},
		{name: "company group, other artifact", files: with(fee("import com.acme.data.Db; class Fee {}"), "pom.xml", sibling("com.acme", "acme-data-tools")), want: javaDoubt},
		{name: "company group, named artifact", files: with(fee("import com.acme.data.Db; class Fee {}"), "pom.xml", sibling("com.acme", "acme-data"))},
		{name: "excluded library", files: with(fee("import com.acme.data.Db; class Fee {}"), "pom.xml", strings.Replace(sibling("org.other", "x"), "</dependency>", "<exclusions><exclusion><groupId>com.acme.data</groupId><artifactId>data</artifactId></exclusion></exclusions></dependency>", 1)), want: javaDoubt},
		{name: "main class is not a library", files: with(fee("import com.acme.data.Db; class Fee {}"), "build.gradle", "application { mainClass = 'com.acme.data' }"), want: javaDoubt},
		{name: "commented library", files: with(fee("import com.acme.old.Money; class Fee {}"), "build.gradle", acmeGradle), want: javaDoubt},
		{name: "libraries and members", files: fee("import org.springframework.data.domain.Page; import lombok.Data; import java.util.*; class Fee { List<String> l; Page p; int total; Fee other; int f() { return other.total + this.other.total; } }")},
	})

	spring := map[string]string{
		"pom.xml": springPom,
		"src/main/java/org/springframework/samples/clinic/domain/Owner.java": "package org.springframework.samples.clinic.domain; import org.springframework.web.bind.annotation.GetMapping; class Owner { Pet pet; }",
		"src/main/java/org/springframework/samples/clinic/domain/Pet.java":   "package org.springframework.samples.clinic.domain; class Pet { Owner owner; }",
	}
	runDoubts(t, policy, spring, []doubtCase{
		// Two classes of one package may refer to each other.
		{name: "vendor project"},
		{name: "vendor project, unknown area", files: map[string]string{"src/main/java/org/springframework/samples/clinic/domain/Pet.java": "package org.springframework.samples.clinic.domain; import org.springframework.clinicdata.Db; class Pet {}"}, want: javaDoubt},
		{name: "vendor project, missing", files: map[string]string{"src/main/java/org/springframework/samples/clinic/domain/Pet.java": ""}, want: javaDoubt},
	})

	// Short packages: only the approved folders can tell.
	short := map[string]string{"domain/Fee.java": "package domain; import infra.Db; class Fee { Db db; }", "infra/Db.java": "package infra; public class Db {}"}
	runDoubts(t, layers("", "java"), short, []doubtCase{
		{name: "inherited nested type", files: map[string]string{"infra/Db.java": "", "domain/Fee.java": "package domain; class Fee implements Rule { Input input; }", "domain/Rule.java": "package domain; interface Rule { record Input(int value) {} }"}},
		{name: "short present", want: forbidden},
		{name: "short deleted", files: map[string]string{"infra/Db.java": ""}, want: javaDoubt},
	})
}

func TestSharedNamespaceUsesTheOwnerFile(t *testing.T) {
	java, _ := exec.LookPath("java")
	for _, v := range []struct {
		ext, wrap, target, doubt string
		bad, clean, missing      []string
	}{
		{"java", "package app; class Fee { %s }", "package app; public class Db { public static void open() {} public static class Inner {} }", javaDoubt,
			[]string{"Db f;", "Object f = new Db();", "void f() { Db.open(); }", "java.util.List<Db> l;", "Db[] f() { return null; }", "void f(Object o) { if (o instanceof Db d) {} }", "Db.Inner i;", "Object c = Db.class;"},
			[]string{"String s; java.util.List<Integer> l; class Db {} Db f;", "<Db> void f(Db d) {}", "int Db; int f() { return Db; }", "@Override public String toString() { return \"Db\"; } /* Db */", "int Db() { return 1; } int f() { return Db(); }"},
			[]string{"Absent f;", "Object f = new Absent();"}},
		{"cs", "namespace App; class Fee { %s }", "namespace App; public class Db { public static void Open() {} public class Inner {} }", csDoubt,
			[]string{"Db f;", "object f = new Db();", "void F() { Db.Open(); }", "List<Db> l;", "Db[] F() { return null; }", "Db? P { get; set; }", "public Db Db { get; }", "void F(object o) { if (o is Db d) {} }", "Db.Inner i;", "object t = typeof(Db);", "void F() { G<Db>(); }", "(Db, int) t;"},
			[]string{"class Db {} Db f;", "void F<Db>(Db d) {}", "int Db; int F() { return Db; }", "int Db() { return 1; } int F() { return Db(); }", "object o = new Fee { Db = 1 }; int Db;", "string s = \"Db\"; /* Db */", "List<int> l; Task F() { return null; }"},
			nil},
		{"php", "<?php namespace App; class Fee { %s }", "<?php namespace App; class Db { const X = 1; public static function open() {} }", phpDoubt,
			[]string{"private Db $f;", "function f() { return new Db(); }", "function f() { Db::open(); }", "function f() { return Db::X; }", "function f(?Db $d) {}", "function f(): Db {}", "function f($o) { return $o instanceof Db; }", "function f() { try {} catch (Db $e) {} }", "function f() { return new namespace\\Db(); }", "function f() { return Db::class; }"},
			[]string{"private self $f; function g(): static { return new static(); }", "private int $Db; function g() { return $this->Db; }", "function Db() {} function g() { return $this->Db(); }", "function f() { return new \\DateTime(); }", "function f() { return strlen('Db'); }"},
			[]string{"private Absent $f;", "function f() { return new Absent(); }"}},
	} {
		if v.ext == "java" && java == "" || v.ext != "java" && !nsEnabled() {
			t.Log(v.ext, "analyzer not configured")
			continue
		}
		if v.ext == "java" {
			t.Setenv("DEVDOCTOR_JAVA21", java)
		}
		var cases []doubtCase
		add := func(list []string, want string) {
			for _, code := range list {
				cases = append(cases, doubtCase{name: v.ext + " " + code, files: map[string]string{"domain/Fee." + v.ext: replaceOnce(v.wrap, code)}, want: want})
			}
		}
		add(v.bad, forbidden)
		add(v.clean, "")
		add(v.missing, v.doubt)
		// The same name used inside one layer is ordinary code, even in a loop.
		cases = append(cases, doubtCase{name: v.ext + " same layer", files: map[string]string{
			"domain/Fee." + v.ext: replaceOnce(v.wrap, map[string]string{"java": "Tax t;", "cs": "Tax t;", "php": "private Tax $t;"}[v.ext]),
			"domain/Tax." + v.ext: map[string]string{"java": "package app; class Tax { Fee f; }", "cs": "namespace App; class Tax { Fee f; }", "php": "<?php namespace App; class Tax { private Fee $f; }"}[v.ext]}})
		runDoubts(t, layers("", v.ext), map[string]string{"infra/Db." + v.ext: v.target, "domain/Fee." + v.ext: replaceOnce(v.wrap, "")}, cases)
	}
}

func TestCSharpMissingProjectName(t *testing.T) {
	if !nsEnabled() {
		t.Skip("set DEVDOCTOR_NS_PYTHON")
	}
	base := map[string]string{
		"src/domain/Fee.cs":     "namespace Acme.Domain.Fees; public class Fee { public int Total; public Fee Next; }",
		"src/domain/User.cs":    "namespace Acme.Domain.Users; public class User { }",
		"src/infra/sql/Db.cs":   "namespace Acme.Infra.Sql; public class Db { }",
		"src/infra/mail/Box.cs": "namespace Acme.Infra.Mail; public class Box { }",
	}
	fee := func(code string) map[string]string {
		return map[string]string{"src/domain/Fee.cs": "using System; namespace Acme.Domain.Fees; public class Fee { public int Total; public Fee Next; " + code + " }", "src/infra/sql/Db.cs": "", "src/infra/mail/Box.cs": ""}
	}
	library := fee("")
	library["src/domain/Fee.cs"] = "using Acme.Shared; namespace Acme.Domain.Fees; public class Fee { Acme.Shared.Money m; }"
	library["src/Shop.csproj"] = `<Project><ItemGroup><PackageReference Include="Acme.Shared" Version="1.0" /></ItemGroup></Project>`
	company := fee("")
	company["src/domain/Fee.cs"] = "using Acme.Toolkit; namespace Acme.Domain.Fees; public class Fee { }"
	company["src/Shop.csproj"] = `<Project><ItemGroup><PackageReference Include="Acme" /><PackageReference Include="Acme.Shared" /></ItemGroup></Project>`
	contradiction := fee("Acme.Infra.Sql.Db f;")
	contradiction["src/Shop.csproj"] = `<Project><ItemGroup><PackageReference Include="Acme.Infra" /></ItemGroup></Project>`
	using := fee("")
	using["src/domain/Fee.cs"] = "using Acme.Infra.Sql; namespace Acme.Domain.Fees; public class Fee { }"
	runDoubts(t, layers("src/", "cs"), base, []doubtCase{
		{name: "deleted field type", files: fee("Acme.Infra.Sql.Db f;"), want: csDoubt},
		{name: "deleted relative type", files: fee("Infra.Sql.Db f;"), want: csDoubt},
		{name: "deleted using", files: using, want: csDoubt},
		{name: "declared package", files: library},
		{name: "other packages of the company", files: company, want: csDoubt},
		{name: "package named like a layer", files: contradiction, want: csDoubt},
		{name: "ordinary members", files: fee("int F(Fee other) { return other.Next.Next.Total + this.Next.Total + Next.Next.Total + Math.Max(1, 2); } Environment.SpecialFolder x;")},
	})
}

func TestPHPDeletedSourceIsNotALibrary(t *testing.T) {
	if !nsEnabled() {
		t.Skip("set DEVDOCTOR_NS_PYTHON")
	}
	base := map[string]string{
		"src/domain/Fee.php":  `<?php namespace Acme\Domain\Fees; use Acme\Infra\Db; class Fee {}`,
		"src/domain/User.php": `<?php namespace Acme\Domain\Users; class User {}`,
		"src/infra/Db.php":    `<?php namespace Acme\Infra; class Db {}`,
	}
	runDoubts(t, layers("src/", "php"), base, []doubtCase{
		{name: "present", want: forbidden},
		{name: "deleted", files: map[string]string{"src/infra/Db.php": ""}, want: phpDoubt},
		// Two contradictory proofs: the approved folder and a vendor package.
		{name: "vendor package in a layer", files: map[string]string{"src/infra/Db.php": "", "composer.json": `{"require":{"acme/db":"^1.0"}}`}, want: phpDoubt},
		{name: "vendor package", files: map[string]string{"src/infra/Db.php": "", "src/domain/Fee.php": `<?php namespace Acme\Domain\Fees; use Acme\Toolkit\Money; class Fee {}`, "composer.json": `{"require":{"acme/toolkit":"^1.0"}}`}},
		{name: "other package of the vendor", files: map[string]string{"src/infra/Db.php": "", "src/domain/Fee.php": `<?php namespace Acme\Domain\Fees; use Acme\Data\Db; class Fee {}`, "composer.json": `{"require":{"acme/toolkit":"^1.0"}}`}, want: phpDoubt},
	})
}

func TestDartGeneratedNeedsAProof(t *testing.T) {
	if !dartEnabled() {
		t.Skip("set DEVDOCTOR_DART_PYTHON")
	}
	const tools = "name: school\ndependencies:\n  http: ^1.0.0\ndev_dependencies:\n  build_runner: ^2.0.0\n  json_serializable: ^6.0.0\n  injectable_generator: ^2.0.0\n"
	base := map[string]string{"pubspec.yaml": tools, "lib/domain/fee.dart": "class Fee {}", "lib/infra/db.dart": "class Db {}"}
	fee := func(text string) map[string]string { return map[string]string{"lib/domain/fee.dart": text} }
	plain := fee("part 'fee.g.dart';\nclass Fee {}")
	plain["pubspec.yaml"] = "name: school\n"
	present := fee("import '../infra/real.config.dart';\nclass Fee {}")
	present["lib/infra/real.config.dart"] = "class Setup {}"
	runDoubts(t, layers("lib/", "dart"), base, []doubtCase{
		{name: "missing config", files: fee("import '../infra/absent.config.dart';\nclass Fee {}"), want: dartDoubt},
		{name: "missing config, same folder", files: fee("import 'absent.config.dart';\nclass Fee {}"), want: dartDoubt},
		{name: "missing part of another name", files: fee("part 'other.g.dart';\nclass Fee {}"), want: dartDoubt},
		{name: "generated part imported", files: fee("import 'fee.g.dart';\nclass Fee {}"), want: dartDoubt},
		{name: "generator not declared", files: fee("part 'fee.freezed.dart';\nclass Fee {}"), want: dartDoubt},
		{name: "no generator at all", files: plain, want: dartDoubt},
		{name: "present file keeps its layer", files: present, want: forbidden},
		{name: "declared generator, own part", files: fee("part 'fee.g.dart';\nclass Fee {}")},
		{name: "declared generator, own import", files: fee("import 'fee.config.dart';\nclass Fee {}")},
		{name: "declared library", files: fee("import 'package:http/http.dart';\nclass Fee {}")},
	})
}
