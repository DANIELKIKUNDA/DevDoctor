package diagnostics

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityError    Severity = "error"
	SeverityCritical Severity = "critical"
)

type Quality string

const (
	QualityFull    Quality = "full"
	QualityPartial Quality = "partial"
)

type Diagnostic struct {
	IssueID           string   `json:"issue_id"`
	Provider          string   `json:"provider"`
	Severity          Severity `json:"severity"`
	Code              string   `json:"code,omitempty"`
	Message           string   `json:"message"`
	File              string   `json:"file,omitempty"`
	Line              int      `json:"line,omitempty"`
	Column            int      `json:"column,omitempty"`
	Fingerprint       string   `json:"fingerprint"`
	DiagnosticQuality Quality  `json:"diagnostic_quality"`
	Relation          string   `json:"relation,omitempty"`
	RootIssueID       string   `json:"root_issue_id,omitempty"`
	EvidenceRef       string   `json:"evidence_ref,omitempty"`
	CheckID           string   `json:"check_id,omitempty"`
	RawArtifact       string   `json:"raw_artifact,omitempty"`
	Count             int      `json:"count,omitempty"`
}

func New(provider, code string, severity Severity, file string, line, column int, message string, quality Quality) Diagnostic {
	provider = strings.TrimSpace(strings.ToLower(provider))
	code = strings.TrimSpace(code)
	file = normalizePath(file)
	message = strings.TrimSpace(message)
	fp := fingerprint(provider, code, file, line, column, message)
	return Diagnostic{IssueID: issueID(provider, fp), Provider: provider, Severity: severity, Code: code, File: file, Line: line, Column: column, Message: message, Fingerprint: fp, DiagnosticQuality: quality, Count: 1}
}

func fingerprint(parts ...any) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%v\x00", p)
	}
	return hex.EncodeToString(h.Sum(nil))
}
func issueID(provider, fp string) string {
	p := strings.ToUpper(provider)
	if len(p) > 8 {
		p = p[:8]
	}
	p = strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, p)
	if p == "" {
		p = "GEN"
	}
	return "DD-" + p + "-" + strings.ToUpper(fp[:10])
}
func normalizePath(v string) string { return strings.ReplaceAll(strings.TrimSpace(v), "\\", "/") }

func Deduplicate(in []Diagnostic) []Diagnostic {
	by := map[string]Diagnostic{}
	for _, d := range in {
		if d.Count <= 0 {
			d.Count = 1
		}
		if old, ok := by[d.Fingerprint]; ok {
			old.Count += d.Count
			by[d.Fingerprint] = old
		} else {
			by[d.Fingerprint] = d
		}
	}
	out := make([]Diagnostic, 0, len(by))
	for _, d := range by {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Severity != b.Severity {
			return severityRank(a.Severity) > severityRank(b.Severity)
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.IssueID < b.IssueID
	})
	return out
}
func severityRank(s Severity) int {
	switch s {
	case SeverityCritical:
		return 4
	case SeverityError:
		return 3
	case SeverityWarning:
		return 2
	default:
		return 1
	}
}
