package routeaudit

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRegularSourceRejectsReplacementAndCap(t *testing.T) {
	root := fixture(t, map[string]string{"backend/app.py": "pass\n"})
	full := filepath.Join(root, "backend", "app.py")
	info, e := os.Lstat(full)
	if e != nil {
		t.Fatal(e)
	}
	real, e := filepath.EvalSymlinks(root)
	if e != nil {
		t.Fatal(e)
	}
	full = filepath.Join(real, "backend", "app.py")
	if _, e = readRegularSource(real, full, info); e != nil {
		t.Fatal(e)
	}
	// Preserve the old inode so the replacement is definitely a different file.
	if e = os.Rename(full, full+".old"); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(full, []byte("pass\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = readRegularSource(real, full, info); e == nil {
		t.Fatal("replacement accepted")
	}
	newInfo, e := os.Stat(full)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Truncate(full, maxFileBytes+1); e != nil {
		t.Fatal(e)
	}
	if _, e = readRegularSource(real, full, newInfo); e == nil {
		t.Fatal("oversize accepted")
	}
	r, e := Scan(context.Background(), root, Policy{})
	if e != nil {
		t.Fatal(e)
	}
	if r.Coverage.BackendAnalyzed != 0 || len(r.Unsupported) == 0 {
		t.Fatalf("oversize not disclosed: %+v", r)
	}
}
func TestSymbolicSourceNeverAnalyzed(t *testing.T) {
	root := fixture(t, map[string]string{"backend/app.py": "pass\n"})
	outside := fixture(t, map[string]string{"secret.py": "from fastapi import FastAPI\napp=FastAPI()\n@app.get('/should-never-read')\ndef f():pass"})
	link := filepath.Join(root, "backend", "linked.py")
	if e := os.Symlink(filepath.Join(outside, "secret.py"), link); e != nil {
		t.Skipf("symlink unavailable: %v", e)
	}
	r, e := Scan(context.Background(), root, Policy{})
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Declared) != 0 || r.Coverage.BackendAnalyzed > 1 || len(r.Unsupported) == 0 {
		t.Fatalf("linked source analyzed: %+v", r)
	}
}

func TestLongOrdinaryRouteSlugNotRedacted(t *testing.T) {
	const slug = "/devdoctor-rc5-pilot-unreferenced"
	if routePath(slug) != slug || clientPath(slug+"?token=ignore") != slug {
		t.Fatal("ordinary endpoint incorrectly suppressed")
	}
	if routePath("/api/ghp_ABCDEFGHIJKLMNOPQRSTUV") != "" {
		t.Fatal("credential-shaped literal leaked")
	}
}
