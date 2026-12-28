package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestInternationalLanguage(t *testing.T) {
	t.Setenv("DEVDOCTOR_LANG", "fr")
	for _, tc := range []struct {
		args     []string
		contains string
		code     int
	}{
		{[]string{"check", "--help"}, "Examiner", 0},
		{[]string{"--lang", "en", "audit", "--help"}, "advisory", 0},
		{[]string{"--lang", "en", "workflow", "--help"}, "Quality checks", 0},
		{[]string{"--help"}, "Contrôle local", 0},
		{[]string{"--lang=en", "--help"}, "Global options", 0},
		{[]string{"--lang", "de", "version"}, "--lang", 2},
		{[]string{"architecture", "--help"}, "responsable", 0},
		{[]string{"--lang", "en", "architecture", "--help"}, "owner-approved", 0},
		{[]string{"version"}, "révision", 0},
		{[]string{"--lang", "en", "version"}, "built", 0},
	} {
		var out bytes.Buffer
		got := New(Dependencies{Stdout: &out, Stderr: &out}).Run(tc.args)
		if got != tc.code || !strings.Contains(out.String(), tc.contains) {
			t.Errorf("%q got %d %q", tc.args, got, out.String())
		}
	}
}
