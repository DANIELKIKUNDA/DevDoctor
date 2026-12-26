package security

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/privatefile"
)

const replacement = "[REDACTED]"

var (
	bearerPattern        = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{8,}`)
	githubPattern        = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b`)
	urlCredentialPattern = regexp.MustCompile(`(?i)(https?://[^:/@\s]+:)([^@\s/]+)(@)`)
	jsonSecretPattern    = regexp.MustCompile(`(?i)("(?:password|passwd|pwd|token|access_token|refresh_token|api[_-]?key|secret|authorization)"\s*:\s*)"[^"]*"`)
	assignmentPattern    = regexp.MustCompile(`(?i)\b(password|passwd|pwd|token|access_token|refresh_token|api[_-]?key|secret|authorization)\s*([:=])\s*([^\s,;]+)`)
)

// Redactor removes explicitly known secret values and common credential forms.
// It is deliberately deterministic: no entropy or heuristic model is involved.
type Redactor struct {
	known []string
}

func New(knownValues ...string) Redactor {
	seen := map[string]struct{}{}
	known := make([]string, 0, len(knownValues))
	for _, value := range knownValues {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		known = append(known, value)
	}
	// Longer values first avoids partially replacing one secret that is a prefix of another.
	sort.Slice(known, func(i, j int) bool { return len(known[i]) > len(known[j]) })
	return Redactor{known: known}
}

func (r Redactor) RedactString(value string) string {
	out := value
	for _, secret := range r.known {
		out = strings.ReplaceAll(out, secret, replacement)
	}
	out = bearerPattern.ReplaceAllString(out, "Bearer "+replacement)
	out = githubPattern.ReplaceAllString(out, replacement)
	out = urlCredentialPattern.ReplaceAllString(out, `${1}`+replacement+`${3}`)
	out = jsonSecretPattern.ReplaceAllString(out, `${1}"`+replacement+`"`)
	out = assignmentPattern.ReplaceAllString(out, `${1}${2}`+replacement)
	return out
}

func (r Redactor) RedactBytes(value []byte) []byte {
	return []byte(r.RedactString(string(value)))
}

// RedactFile rewrites a completed artifact through a temporary file with mode 0600.
// It never loads the complete file into memory. A single logical line can still be
// buffered so credentials split across ordinary Write calls cannot escape redaction.
func (r Redactor) RedactFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	in, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(path), ".devdoctor-redact-*")
	if err != nil {
		return err
	}
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}

	if err := privatefile.Restrict(tmp.Name()); err != nil {
		cleanup()
		return err
	}
	reader := bufio.NewReaderSize(in, 64*1024)
	for {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			if _, err := io.WriteString(tmp, r.RedactString(line)); err != nil {
				cleanup()
				return err
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				cleanup()
				return readErr
			}
			break
		}
	}
	// Windows does not allow replacing the source while the input handle is open.
	if err := in.Close(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := privatefile.Verify(tmp.Name()); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := atomicfile.Replace(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return privatefile.Verify(path)
}
