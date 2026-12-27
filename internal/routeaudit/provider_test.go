package routeaudit

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const officialSHA = "dd17428736a07e1db1a138d8a14295ddb2699ba780ee15038acdd2c6da5373a0"

func TestBundledVerifiedCompilerCopy(t *testing.T) {
	if mode := os.Getenv("DD_ROUTES_BUNDLED_TEST_CHILD"); mode != "" {
		root := fixture(t, map[string]string{
			"src/server.js":       "import express from 'express';const app=express();app.get('/api/x',handler);",
			"frontend/src/api.js": "fetch('/api/x');",
		})
		r, e := Scan(context.Background(), root, Policy{})
		if e != nil {
			t.Fatal(e)
		}
		if mode == "valid" {
			if r.Coverage.JSProvider != "available" || len(r.Matched) != 1 {
				t.Fatalf("%+v", r)
			}
		} else if r.Coverage.JSProvider != "unavailable" || len(r.Matched) != 0 {
			t.Fatalf("tampered provider not rejected: %+v", r)
		}
		return
	}
	compiler := os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE")
	raw, e := os.ReadFile(compiler)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != officialSHA {
		t.Skip("official trusted compiler required for bundle test")
	}
	bin, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(bin)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	name := "test-copy"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	testCopy := filepath.Join(dir, name)
	if e = os.WriteFile(testCopy, b, 0700); e != nil {
		t.Fatal(e)
	}
	pdir := filepath.Join(dir, "providers")
	if e = os.Mkdir(pdir, 0700); e != nil {
		t.Fatal(e)
	}
	target := filepath.Join(pdir, "typescript.js")
	if e = os.WriteFile(target, raw, 0600); e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"valid", "tampered"} {
		if mode == "tampered" {
			if e = os.WriteFile(target, []byte("throw new Error('not trusted')"), 0600); e != nil {
				t.Fatal(e)
			}
		}
		cmd := exec.Command(testCopy, "-test.run", "^TestBundledVerifiedCompilerCopy$", "-test.v")
		for _, v := range os.Environ() {
			key, _, _ := strings.Cut(v, "=")
			if key != "DEVDOCTOR_TYPESCRIPT_MODULE" && key != "DD_ROUTES_BUNDLED_TEST_CHILD" {
				cmd.Env = append(cmd.Env, v)
			}
		}
		cmd.Env = append(cmd.Env, "DEVDOCTOR_TYPESCRIPT_MODULE=", "DD_ROUTES_BUNDLED_TEST_CHILD="+mode)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("bundle mode %s: %v\n%s", mode, e, out)
		}
	}
}
