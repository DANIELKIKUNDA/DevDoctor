//go:build windows

package privatefile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsDACLRejectsEveryoneGrant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty-fixture.txt")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	sid, err := userSID()
	if err != nil {
		t.Fatal(err)
	}
	// Deliberately permissive empty fixture, no real data.
	if err := applyDACL(path, "D:P(A;;FA;;;"+sid+")(A;;FR;;;WD)"); err != nil {
		t.Fatal(err)
	}
	if err := Verify(path); err == nil {
		t.Fatal("Everyone grant was accepted")
	}
	if err := Restrict(path); err != nil {
		t.Fatal(err)
	}
	if err := Verify(path); err != nil {
		t.Fatal(err)
	}
}
