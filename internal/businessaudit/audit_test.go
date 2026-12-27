package businessaudit

import (
	"os"
	"path/filepath"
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
