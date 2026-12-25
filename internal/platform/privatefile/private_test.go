package privatefile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenRestrictsBeforeWriting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "evidence.log")
	f, e := Open(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY)
	if e != nil {
		t.Fatal(e)
	}
	if e = Verify(path); e != nil {
		f.Close()
		t.Fatal(e)
	}
	if _, e = f.WriteString("test evidence"); e != nil {
		f.Close()
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	if e = Verify(path); e != nil {
		t.Fatal(e)
	}
}
