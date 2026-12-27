package businessaudit

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func put(t *testing.T, root, path, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(path))
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestScanBusinessRules(t *testing.T) {
	t.Setenv("DEVDOCTOR_TYPESCRIPT_MODULE", "invalid")
	root := t.TempDir()
	put(t, root, "src/application/fees.py", "def calculate(price,tax,score,age):\n    amount = price * tax\n    if amount > 100 and score > 50 and age > 18:\n        return amount\n")
	put(t, root, "src/api/route.ts", "const finalAmount = price * tax;\nif (score > 50 && age > 18 && stock > 3) {}\n")
	put(t, root, "src/application/validation/check.py", "amount = price * tax\n")
	put(t, root, "src/application/display.py", "def render(price,tax):\n    return price * tax\n")
	put(t, root, "src/application/test_fake.py", "amount = price * tax\n")
	put(t, root, "src/domain/rules.py", "amount = price * tax\n")
	put(t, root, "node_modules/application/generated.py", "amount = price * tax\n")
	put(t, root, "src/api/comments.ts", "// price * tax\nconst text = 'price * tax';\nif (request != null) {}\n")
	put(t, root, "src/api/ambiguous.ts", "const match = /price * tax/;\n")
	put(t, root, "src/application/invalid.py", "def broken(\n")
	r, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if r.Status != "partial" || r.FilesUnavailable < 2 {
		t.Fatalf("%+v", r)
	}
	found := map[string]bool{}
	for _, f := range r.Findings {
		if f.Severity != "warning" || f.Line < 1 || f.Evidence == "" {
			t.Fatalf("%+v", f)
		}
		if f.File != "src/application/fees.py" && f.File != "src/api/route.ts" {
			t.Fatalf("noise: %+v", f)
		}
		found[f.Code] = true
	}
	for _, code := range []string{"BUSINESS_MONEY_CALCULATION", "BUSINESS_FIXED_THRESHOLD", "BUSINESS_COMPLEX_CONDITION"} {
		if !found[code] {
			t.Fatalf("missing %s: %+v", code, r)
		}
	}
}
func TestPolicyAndLimits(t *testing.T) {
	root := t.TempDir()
	put(t, root, "services/usecases/a.ts", "const amount = price * tax;\nconst amount2 = price * tax;\n")
	put(t, root, "other/usecases/b.ts", "const amount = price * tax;\n")
	r, e := Scan(root, Policy{Roots: []string{"services"}, IncludeLayers: []string{"usecases"}, MaxFindings: 1})
	if e != nil || r.FilesScanned != 1 || len(r.Findings) != 1 || !r.Truncated || r.TotalFindings != 2 {
		t.Fatalf("%+v %v", r, e)
	}
	if _, e := Scan(root, Policy{Roots: []string{"../outside"}}); e == nil {
		t.Fatal("invalid scope accepted")
	}
	r, e = Scan(root, Policy{Roots: []string{"services"}, IncludeLayers: []string{"usecases"}, ExcludePaths: []string{"services/usecases"}})
	if e != nil || r.Status != "unavailable" || len(r.Findings) != 0 {
		t.Fatalf("%+v %v", r, e)
	}
}
func TestReadOnlyNoExecution(t *testing.T) {
	root := t.TempDir()
	put(t, root, "application/source.py", "from pathlib import Path\nPath('executed').touch()\namount = price * tax\n")
	r, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if r.FilesScanned != 1 {
		t.Skipf("Python provider unavailable: %+v", r)
	}
	if _, e := os.Stat(filepath.Join(root, "executed")); !os.IsNotExist(e) {
		t.Fatal("project executed")
	}
}

func TestExcludedUnsupportedAndLinks(t *testing.T) {
	t.Setenv("DEVDOCTOR_TYPESCRIPT_MODULE", "invalid")
	root := t.TempDir()
	put(t, root, "src/api/view.tsx", "const amount = price * tax;")
	put(t, root, "src/api/sizing.ts", "const width = 120 * 3;\nif (width > 120) {}\n")
	outside := t.TempDir()
	put(t, outside, "external.py", "amount = price * tax\n")
	_ = os.Symlink(filepath.Join(outside, "external.py"), filepath.Join(root, "src", "api", "external.py"))
	report, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if report.FilesScanned != 1 || report.FilesUnavailable != 1 || report.Status != "partial" || len(report.Findings) != 0 {
		t.Fatalf("%+v", report)
	}
}

func TestTrustedTypeScriptAST(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("trusted TS compiler not configured")
	}
	root := t.TempDir()
	put(t, root, "src/application/pricing.ts", `const regex = /amount * price/;
const literal = `+"`not a rule: score > 50`"+`;
function calculate(price: number, tax: number, score: number, age: number, stock: number) {
 const finalAmount =
   price / tax;
 if (score > 50
   && age > 18
   && stock > 3) return finalAmount;
}
function validateForm(price: number, tax: number) { return price * tax; }
`)
	put(t, root, "src/api/display.tsx", `const Display = () => <div>{price * tax}</div>;
const amount = price / tax;
`)
	put(t, root, "src/application/validators/validation.ts", "const amount = price * tax;")
	put(t, root, "src/application/invalid.ts", "function broken(")
	r, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if r.FilesAST != 2 || r.FilesLexical != 0 || r.FilesUnavailable != 1 || r.Status != "partial" {
		t.Fatalf("%+v", r)
	}
	found := map[string]bool{}
	for _, f := range r.Findings {
		if f.File == "src/application/pricing.ts" && (f.Line <= 2 || f.Line == 10) {
			t.Fatalf("noise: %+v", f)
		}
		if f.File == "src/api/display.tsx" && f.Line == 1 {
			t.Fatalf("JSX noise: %+v", f)
		}
		found[f.Code] = true
	}
	for _, code := range []string{"BUSINESS_MONEY_CALCULATION", "BUSINESS_FIXED_THRESHOLD", "BUSINESS_COMPLEX_CONDITION"} {
		if !found[code] {
			t.Fatalf("missing %s: %+v", code, r)
		}
	}
}
func TestBundledProviderRejectsTampering(t *testing.T) {
	root := t.TempDir()
	bin := t.TempDir()
	put(t, bin, "providers/typescript.js", "require('fs').writeFileSync('pwned','yes')")
	if _, _, e := resolveTSProvider(root, filepath.Join(bin, "devdoctor"), ""); e == nil {
		t.Fatal("tampered bundled provider trusted")
	}
	put(t, root, "typescript.js", "danger")
	if _, _, e := resolveTSProvider(root, filepath.Join(bin, "devdoctor"), filepath.Join(root, "typescript.js")); e == nil {
		t.Fatal("project provider trusted")
	}
}

func TestTrustedBundledTypeScriptDigest(t *testing.T) {
	provider := os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE")
	if provider == "" {
		t.Skip("trusted TS compiler not configured")
	}
	raw, e := os.ReadFile(provider)
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	bin := t.TempDir()
	put(t, bin, "providers/typescript.js", string(raw))
	_, verified, e := resolveTSProvider(root, filepath.Join(bin, "devdoctor"), "")
	if e != nil || len(verified) != len(raw) {
		t.Fatalf("official bundled digest: %v", e)
	}
	alias := filepath.Join(t.TempDir(), "bin-alias")
	if err := os.Symlink(bin, alias); err != nil {
		t.Logf("directory symlink unavailable: %v", err)
		return
	}
	if _, verified, e := resolveTSProvider(root, filepath.Join(alias, "devdoctor"), ""); e != nil || len(verified) != len(raw) {
		t.Fatalf("bundled executable parent alias: %v", e)
	}
	linkedBin := t.TempDir()
	if err := os.Symlink(filepath.Join(bin, "providers"), filepath.Join(linkedBin, "providers")); err != nil {
		t.Fatal(err)
	}
	if _, _, e := resolveTSProvider(root, filepath.Join(linkedBin, "devdoctor"), ""); e == nil {
		t.Fatal("linked bundled provider directory accepted")
	}

}

func TestProviderRejectsCanonicalProjectAlias(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	project := filepath.Join(real, "project")
	put(t, project, "typescript.js", "danger")
	alias := filepath.Join(dir, "alias")
	if e := os.Symlink(real, alias); e != nil {
		t.Skipf("directory symlink unavailable: %v", e)
	}
	bin := t.TempDir()
	aliasProject := filepath.Join(alias, "project")
	if _, _, e := resolveTSProvider(aliasProject, filepath.Join(bin, "devdoctor"), filepath.Join(project, "typescript.js")); e == nil {
		t.Fatal("canonical provider within aliased project accepted")
	}
	if _, _, e := resolveTSProvider(project, filepath.Join(bin, "devdoctor"), filepath.Join(aliasProject, "typescript.js")); e == nil {
		t.Fatal("aliased provider within canonical project accepted")
	}
}

func TestBusinessAbandonmentAndTechnicalTotals(t *testing.T) {
	root := t.TempDir()
	put(t, root, "application/metrics.py", "if abandons * 100 / inscrits > 10:\n    pass\ntotal_memory = total * 1024\nif total_disk > 100:\n    pass\nif totals > 100:\n    pass\namount = price * 2\n")
	r, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if r.FilesAST != 1 {
		t.Skip("Python AST unavailable")
	}
	foundThreshold, foundMoney := false, false
	for _, f := range r.Findings {
		if f.Line == 1 && f.Code == "BUSINESS_FIXED_THRESHOLD" {
			foundThreshold = true
		}
		if f.Line == 8 && f.Code == "BUSINESS_MONEY_CALCULATION" {
			foundMoney = true
		}
		if f.Line >= 3 && f.Line <= 7 {
			t.Errorf("technical total false positive: %+v", f)
		}
	}
	if !foundThreshold || !foundMoney {
		t.Fatalf("missing expected business signals: %+v", r.Findings)
	}
}
func TestBusinessAbandonmentAndTechnicalTotalsTS(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("trusted TypeScript compiler not configured")
	}
	root := t.TempDir()
	put(t, root, "application/metrics.ts", "if (abandons * 100 / inscrits > 10) {}\nconst totalMemory = total * 1024;\nif (totalDisk > 100) {}\nif (totals > 100) {}\nconst amount = price * 2;\n")
	r, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if r.FilesAST != 1 {
		t.Fatalf("TS AST unavailable: %+v", r)
	}
	foundThreshold, foundMoney := false, false
	for _, f := range r.Findings {
		if f.Line == 1 && f.Code == "BUSINESS_FIXED_THRESHOLD" {
			foundThreshold = true
		}
		if f.Line == 5 && f.Code == "BUSINESS_MONEY_CALCULATION" {
			foundMoney = true
		}
		if f.Line >= 2 && f.Line <= 4 {
			t.Errorf("technical total false positive: %+v", f)
		}
	}
	if !foundThreshold || !foundMoney {
		t.Fatalf("missing expected business signals: %+v", r.Findings)
	}
}

func TestCustomBusinessVocabulary(t *testing.T) {
	root := t.TempDir()
	put(t, root, "application/metrics.py", "if retention > 80:\n    pass\nif retention * 2 > 90:\n    pass\nif retentional > 90:\n    pass\nif totalDisk > 100:\n    pass\n")
	put(t, root, "application/metrics.ts", "if (retentionRate > 80) {}\nif (retention * 2 > 90) {}\nif (retentional > 90) {}\nif (totalDisk > 100) {}\n")
	initial, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	if len(initial.Findings) != 0 {
		t.Fatalf("custom term unexpectedly built in: %+v", initial.Findings)
	}
	r, e := Scan(root, Policy{BusinessTerms: []string{" Retention ", "retention"}})
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Scope.BusinessTerms) != 1 || r.Scope.BusinessTerms[0] != "retention" {
		t.Fatalf("scope not normalized: %+v", r.Scope)
	}
	counts := map[string]int{}
	for _, f := range r.Findings {
		if f.Line > 3 || f.Code != "BUSINESS_FIXED_THRESHOLD" || f.Severity != "warning" {
			t.Fatalf("false signal: %+v", f)
		}
		counts[f.File]++
	}
	if counts["application/metrics.ts"] != 2 {
		t.Fatalf("missing TS thresholds: %+v", r)
	}
	pythonAvailable := true
	for _, u := range r.Unavailable {
		if u.File == "application/metrics.py" {
			pythonAvailable = false
		}
	}
	if pythonAvailable && counts["application/metrics.py"] != 2 {
		t.Fatalf("missing Python thresholds: %+v", r)
	}
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") != "" && r.FilesLexical != 0 {
		t.Fatalf("expected AST coverage: %+v", r)
	}
}
func TestBusinessTermsLexicalFallbackCoverage(t *testing.T) {
	t.Setenv("DEVDOCTOR_TYPESCRIPT_MODULE", "invalid")
	root := t.TempDir()
	put(t, root, "api/limited.js", "// retention > 80\nif (retention * 2 > 80) {}\nif (totalDisk > 100) {}\n")
	put(t, root, "api/division.js", "if (abandons * 100 / inscrits > 10) {}\n")
	r, e := Scan(root, Policy{BusinessTerms: []string{"retention"}})
	if e != nil {
		t.Fatal(e)
	}
	if r.Status != "partial" || r.FilesLexical != 1 || r.FilesUnavailable != 1 || r.FilesAST != 0 || len(r.Findings) != 1 || r.Findings[0].Line != 2 || r.Findings[0].Code != "BUSINESS_FIXED_THRESHOLD" {
		t.Fatalf("%+v", r)
	}
}
func TestBusinessTermsRejectInvalid(t *testing.T) {
	root := t.TempDir()
	for _, terms := range [][]string{{"a"}, {"retention.*"}, {"some term"}, {"../outside"}, {"123"}, {"a_b"}, {strings.Repeat("a", 41)}, make([]string, 101)} {
		if _, e := Scan(root, Policy{BusinessTerms: terms}); e == nil {
			t.Fatalf("invalid terms accepted: %q", terms)
		}
	}
}

func TestTechnicalAgeThresholdsRetainBusinessAge(t *testing.T) {
	root := t.TempDir()
	put(t, root, "application/heartbeat.py", "if age < 60:\n    pass\nif hb_age < 300:\n    pass\nif student_age < 60:\n    pass\n")
	put(t, root, "application/enrollment.py", "if age < 60:\n    pass\nif hb_age < 300:\n    pass\nif age > 18:\n    pass\n")
	put(t, root, "application/heartbeat.ts", "if (age < 60) {}\nif (hbAge < 300) {}\nif (studentAge < 60) {}\n")
	r, e := Scan(root)
	if e != nil {
		t.Fatal(e)
	}
	found := map[string]bool{}
	for _, f := range r.Findings {
		if f.Code != "BUSINESS_FIXED_THRESHOLD" {
			continue
		}
		found[f.File+":"+fmt.Sprint(f.Line)] = true
	}
	want := map[string]bool{"application/heartbeat.py:5": true, "application/enrollment.py:1": true, "application/enrollment.py:5": true, "application/heartbeat.ts:3": true}
	if !reflect.DeepEqual(found, want) {
		t.Fatalf("unexpected age advisories: got %v want %v", found, want)
	}
}
