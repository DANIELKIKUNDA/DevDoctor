//go:build windows

package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// On native Windows CI, build and install the executable through the same
// PowerShell script shipped to users. All writes are within t.TempDir.
func TestWindowsPortableInstallation(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "package with spaces")
	if err := os.MkdirAll(bundle, 0755); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(bundle, "devdoctor.exe")
	build := exec.Command("go", "build", "-trimpath", "-o", binary, "./cmd/devdoctor")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	original, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	installer, err := os.ReadFile(filepath.Join(root, "scripts", "install-windows.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	ps := filepath.Join(bundle, "install-windows.ps1")
	if err := os.WriteFile(ps, installer, 0600); err != nil {
		t.Fatal(err)
	}
	targetDir := filepath.Join(t.TempDir(), "install with spaces")
	target := filepath.Join(targetDir, "devdoctor.exe")
	writeChecksum := func(hash string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bundle, "SHA256SUMS.txt"), []byte(hash+"  devdoctor.exe\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	install := func(wantSuccess bool, expectedMessage string) {
		t.Helper()
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", ps, "-InstallDir", targetDir)
		out, err := cmd.CombinedOutput()
		if (err == nil) != wantSuccess || !strings.Contains(string(out), expectedMessage) {
			t.Fatalf("install success=%v wanted=%v message=%q: %v\n%s", err == nil, wantSuccess, expectedMessage, err, out)
		}
	}
	writeChecksum(strings.Repeat("0", 64))
	install(false, "Checksum mismatch")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("corrupt package wrote target: %v", err)
	}
	writeChecksum(fmt.Sprintf("%x", sha256.Sum256(original)))
	install(true, "DevDoctor installed")
	got, err := os.ReadFile(target)
	if err != nil || sha256.Sum256(got) != sha256.Sum256(original) {
		t.Fatalf("installed binary mismatch: %v", err)
	}
	out, err := exec.Command(target, "--format", "agent-json", "version").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "1.1.1") {
		t.Fatalf("installed executable failed: %v\n%s", err, out)
	}
	install(true, "DevDoctor installed")
	// Windows may still hold a program that has just run.
	for limit := time.Now().Add(15 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		err := os.WriteFile(target, []byte("existing version"), 0600)
		if err == nil {
			break
		}
		if time.Now().After(limit) {
			t.Fatal(err)
		}
	}
	install(false, "Another DevDoctor binary")
	got, err = os.ReadFile(target)
	if err != nil || string(got) != "existing version" {
		t.Fatalf("installer overwrote existing binary: %v", err)
	}
}
