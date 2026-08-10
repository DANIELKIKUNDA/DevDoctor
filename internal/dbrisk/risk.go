package dbrisk

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Severity string

const (
	Info     Severity = "INFO"
	Warning  Severity = "WARNING"
	Critical Severity = "CRITICAL"
)

type Finding struct {
	Code       string   `json:"code"`
	Severity   Severity `json:"severity"`
	File       string   `json:"file"`
	Line       int      `json:"line"`
	Statement  string   `json:"statement"`
	Message    string   `json:"message"`
	Mitigation string   `json:"mitigation"`
}

type Report struct {
	MigrationDir string    `json:"migration_dir"`
	Files        []string  `json:"files"`
	Findings     []Finding `json:"findings"`
	Critical     int       `json:"critical"`
	Warnings     int       `json:"warnings"`
	Fingerprint  string    `json:"fingerprint"`
	GeneratedAt  time.Time `json:"generated_at"`
}

type rule struct {
	code       string
	severity   Severity
	re         *regexp.Regexp
	message    string
	mitigation string
}

var rules = []rule{
	{"DDL_DROP_SCHEMA_TABLE", Critical, regexp.MustCompile(`(?i)\bDROP\s+(SCHEMA|TABLE)\b`), "destructive schema/table drop", "Use an explicit deprecation/backup/rollback plan and validate dependencies before removal."},
	{"DDL_DROP_COLUMN", Critical, regexp.MustCompile(`(?i)\bALTER\s+TABLE\b.*\bDROP\s+COLUMN\b`), "destructive column drop", "Use an expand/migrate/contract sequence and prove consumers no longer depend on the column."},
	{"DDL_DROP_CONSTRAINT", Critical, regexp.MustCompile(`(?i)\bALTER\s+TABLE\b.*\bDROP\s+CONSTRAINT\b`), "constraint removal can weaken data integrity", "Prove the constraint is obsolete and add an equivalent control when required."},
	{"DML_TRUNCATE", Critical, regexp.MustCompile(`(?i)\bTRUNCATE\b`), "TRUNCATE can remove all rows", "Never run on production without an explicit destructive-data procedure and backup."},
	{"DML_DELETE_WITHOUT_WHERE", Critical, regexp.MustCompile(`(?i)^\s*DELETE\s+FROM\s+[^;]+;?\s*$`), "DELETE statement may affect all rows", "Add a bounded predicate or document an intentionally destructive migration with backup/verification."},
	{"DDL_ALTER_TYPE", Warning, regexp.MustCompile(`(?i)\bALTER\s+TABLE\b.*\bALTER\s+COLUMN\b.*\bTYPE\b`), "column type alteration may rewrite/lock a table", "Measure lock/rewrite behavior on representative data and plan a compatible migration path."},
	{"DDL_SET_NOT_NULL", Warning, regexp.MustCompile(`(?i)\bALTER\s+TABLE\b.*\bALTER\s+COLUMN\b.*\bSET\s+NOT\s+NULL\b`), "SET NOT NULL may scan/lock a large table", "Backfill and validate data first; use a low-lock strategy appropriate to the PostgreSQL version."},
	{"DDL_ADD_NOT_NULL_NO_DEFAULT", Warning, regexp.MustCompile(`(?i)\bADD\s+COLUMN\b.*\bNOT\s+NULL\b`), "adding a NOT NULL column needs compatibility/backfill review", "Use an expand/backfill/validate/contract sequence unless a safe constant default is proven for the target PostgreSQL version."},
	{"DDL_INDEX_BLOCKING", Warning, regexp.MustCompile(`(?i)\bCREATE\s+(UNIQUE\s+)?INDEX\b`), "non-concurrent index creation may block writes on a live table", "Consider CREATE INDEX CONCURRENTLY when production availability requires it, with its transaction restrictions."},
	{"DML_UPDATE_WITHOUT_WHERE", Warning, regexp.MustCompile(`(?i)^\s*UPDATE\s+\S+\s+SET\s+[^;]+;?\s*$`), "UPDATE statement may affect all rows", "Confirm the full-table update is intentional, batched when needed, and covered by rollback/verification."},
	{"DDL_CREATE_EXTENSION", Info, regexp.MustCompile(`(?i)\bCREATE\s+EXTENSION\b`), "extension creation may require elevated privileges and platform support", "Verify extension availability/privileges in every target environment."},
	{"DDL_RENAME", Info, regexp.MustCompile(`(?i)\bALTER\s+TABLE\b.*\bRENAME\b`), "rename can break deployed consumers during rolling releases", "Use backward-compatible rollout sequencing when old and new application versions can coexist."},
}

// Go's regexp intentionally does not support lookahead. Build the blocking-index
// check explicitly instead of weakening the rest of the analyzer.
func init() {
	for i := range rules {
		if rules[i].code == "DDL_INDEX_BLOCKING" {
			rules[i].re = regexp.MustCompile(`(?i)\bCREATE\s+(UNIQUE\s+)?INDEX\b`)
		}
	}
}

func Analyze(root, migrationDir string) (Report, error) {
	migrationDir = strings.TrimSpace(migrationDir)
	if migrationDir == "" {
		return Report{}, errors.New("database migrations_dir is not configured")
	}
	if filepath.IsAbs(filepath.FromSlash(migrationDir)) {
		return Report{}, errors.New("migration directory must be project-relative")
	}
	base := filepath.Join(root, filepath.FromSlash(migrationDir))
	info, err := os.Stat(base)
	if err != nil {
		return Report{}, err
	}
	if !info.IsDir() {
		return Report{}, errors.New("migration path is not a directory")
	}
	r := Report{MigrationDir: filepath.ToSlash(migrationDir), GeneratedAt: time.Now().UTC()}
	err = filepath.WalkDir(base, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".sql") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		r.Files = append(r.Files, rel)
		findings, err := analyzeFile(path, rel)
		if err != nil {
			return err
		}
		r.Findings = append(r.Findings, findings...)
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	sort.Strings(r.Files)
	sort.SliceStable(r.Findings, func(i, j int) bool {
		if r.Findings[i].File != r.Findings[j].File {
			return r.Findings[i].File < r.Findings[j].File
		}
		if r.Findings[i].Line != r.Findings[j].Line {
			return r.Findings[i].Line < r.Findings[j].Line
		}
		return r.Findings[i].Code < r.Findings[j].Code
	})
	for _, f := range r.Findings {
		switch f.Severity {
		case Critical:
			r.Critical++
		case Warning:
			r.Warnings++
		}
	}
	h := sha256.New()
	for _, file := range r.Files {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return Report{}, err
		}
		fmt.Fprintf(h, "%s\x00", file)
		h.Write(b)
		h.Write([]byte{0})
	}
	for _, f := range r.Findings {
		fmt.Fprintf(h, "%s\x00%s\x00%d\x00", f.Code, f.File, f.Line)
	}
	r.Fingerprint = hex.EncodeToString(h.Sum(nil))
	return r, nil
}

type sqlStatement struct {
	line int
	text string
}

func analyzeFile(path, rel string) ([]Finding, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, st := range splitSQLStatements(string(b)) {
		out = append(out, analyzeStatement(rel, st.line, st.text)...)
	}
	return out, nil
}

// splitSQLStatements is a deliberately small PostgreSQL-aware lexer. It avoids
// interpreting semicolons/comments inside quoted strings and dollar-quoted
// bodies as migration boundaries. It is not a SQL parser; risk findings remain
// static evidence, never permission to execute SQL automatically.
func splitSQLStatements(src string) []sqlStatement {
	var out []sqlStatement
	var b strings.Builder
	line, startLine := 1, 1
	inSingle, inDouble, inLineComment, inBlockComment := false, false, false, false
	dollarTag := ""
	flush := func() {
		text := strings.TrimSpace(b.String())
		if text != "" {
			out = append(out, sqlStatement{line: startLine, text: text})
		}
		b.Reset()
		startLine = line
	}
	for i := 0; i < len(src); {
		if inLineComment {
			if src[i] == '\n' {
				inLineComment = false
				b.WriteByte('\n')
				line++
				if strings.TrimSpace(b.String()) == "" {
					startLine = line
				}
			}
			i++
			continue
		}
		if inBlockComment {
			if i+1 < len(src) && src[i] == '*' && src[i+1] == '/' {
				inBlockComment = false
				b.WriteByte(' ')
				i += 2
				continue
			}
			if src[i] == '\n' {
				b.WriteByte('\n')
				line++
			}
			i++
			continue
		}
		if dollarTag != "" {
			if strings.HasPrefix(src[i:], dollarTag) {
				b.WriteString(dollarTag)
				i += len(dollarTag)
				dollarTag = ""
				continue
			}
			b.WriteByte(src[i])
			if src[i] == '\n' {
				line++
			}
			i++
			continue
		}
		if inSingle {
			b.WriteByte(src[i])
			if src[i] == '\n' {
				line++
			}
			if src[i] == '\'' {
				if i+1 < len(src) && src[i+1] == '\'' {
					b.WriteByte(src[i+1])
					i += 2
					continue
				}
				inSingle = false
			}
			i++
			continue
		}
		if inDouble {
			b.WriteByte(src[i])
			if src[i] == '\n' {
				line++
			}
			if src[i] == '"' {
				if i+1 < len(src) && src[i+1] == '"' {
					b.WriteByte(src[i+1])
					i += 2
					continue
				}
				inDouble = false
			}
			i++
			continue
		}
		if i+1 < len(src) && src[i] == '-' && src[i+1] == '-' {
			inLineComment = true
			i += 2
			continue
		}
		if i+1 < len(src) && src[i] == '/' && src[i+1] == '*' {
			inBlockComment = true
			i += 2
			continue
		}
		if src[i] == '\'' {
			if b.Len() == 0 {
				startLine = line
			}
			inSingle = true
			b.WriteByte(src[i])
			i++
			continue
		}
		if src[i] == '"' {
			if b.Len() == 0 {
				startLine = line
			}
			inDouble = true
			b.WriteByte(src[i])
			i++
			continue
		}
		if src[i] == '$' {
			if tag, ok := scanDollarTag(src[i:]); ok {
				if b.Len() == 0 {
					startLine = line
				}
				dollarTag = tag
				b.WriteString(tag)
				i += len(tag)
				continue
			}
		}
		if src[i] == ';' {
			flush()
			i++
			startLine = line
			continue
		}
		if !isSQLSpace(src[i]) && strings.TrimSpace(b.String()) == "" {
			startLine = line
		}
		b.WriteByte(src[i])
		if src[i] == '\n' {
			line++
		}
		i++
	}
	flush()
	return out
}

func scanDollarTag(src string) (string, bool) {
	if len(src) < 2 || src[0] != '$' {
		return "", false
	}
	for i := 1; i < len(src); i++ {
		if src[i] == '$' {
			return src[:i+1], true
		}
		c := src[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return "", false
		}
	}
	return "", false
}
func isSQLSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

func analyzeStatement(file string, line int, stmt string) []Finding {
	clean := strings.Join(strings.Fields(stmt), " ")
	matchText := strings.Join(strings.Fields(maskSQLLiterals(stmt)), " ")
	var out []Finding
	for _, r := range rules {
		if !r.re.MatchString(matchText) {
			continue
		}
		if r.code == "DDL_INDEX_BLOCKING" && regexp.MustCompile(`(?i)\bCREATE\s+(UNIQUE\s+)?INDEX\s+CONCURRENTLY\b`).MatchString(matchText) {
			continue
		}
		if r.code == "DDL_ADD_NOT_NULL_NO_DEFAULT" && regexp.MustCompile(`(?i)\bDEFAULT\b`).MatchString(matchText) {
			continue
		}
		if r.code == "DML_DELETE_WITHOUT_WHERE" && regexp.MustCompile(`(?i)\bWHERE\b`).MatchString(matchText) {
			continue
		}
		if r.code == "DML_UPDATE_WITHOUT_WHERE" && regexp.MustCompile(`(?i)\bWHERE\b`).MatchString(matchText) {
			continue
		}
		out = append(out, Finding{Code: r.code, Severity: r.severity, File: file, Line: line, Statement: truncate(clean, 300), Message: r.message, Mitigation: r.mitigation})
	}
	return out
}

func maskSQLLiterals(src string) string {
	out := []byte(src)
	inSingle, inDouble := false, false
	dollarTag := ""
	for i := 0; i < len(src); {
		if dollarTag != "" {
			if strings.HasPrefix(src[i:], dollarTag) {
				for j := 0; j < len(dollarTag); j++ {
					out[i+j] = ' '
				}
				i += len(dollarTag)
				dollarTag = ""
				continue
			}
			if out[i] != '\n' {
				out[i] = ' '
			}
			i++
			continue
		}
		if inSingle {
			if src[i] == '\'' {
				out[i] = ' '
				if i+1 < len(src) && src[i+1] == '\'' {
					out[i+1] = ' '
					i += 2
					continue
				}
				inSingle = false
				i++
				continue
			}
			if out[i] != '\n' {
				out[i] = ' '
			}
			i++
			continue
		}
		if inDouble {
			if src[i] == '"' {
				out[i] = ' '
				if i+1 < len(src) && src[i+1] == '"' {
					out[i+1] = ' '
					i += 2
					continue
				}
				inDouble = false
				i++
				continue
			}
			if out[i] != '\n' {
				out[i] = ' '
			}
			i++
			continue
		}
		if src[i] == '\'' {
			out[i] = ' '
			inSingle = true
			i++
			continue
		}
		if src[i] == '"' {
			out[i] = ' '
			inDouble = true
			i++
			continue
		}
		if src[i] == '$' {
			if tag, ok := scanDollarTag(src[i:]); ok {
				for j := 0; j < len(tag); j++ {
					out[i+j] = ' '
				}
				dollarTag = tag
				i += len(tag)
				continue
			}
		}
		i++
	}
	return string(out)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
