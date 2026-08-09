package adapters

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

var tscLine = regexp.MustCompile(`^(.+?)\((\d+),(\d+)\):\s*error\s+(TS\d+):\s*(.+)$`)

func parseTypeScript(out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	text := string(append(append([]byte{}, out...), errb...))
	var ds []diagnostics.Diagnostic
	for _, line := range strings.Split(text, "\n") {
		m := tscLine.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) == 6 {
			ln, _ := strconv.Atoi(m[2])
			col, _ := strconv.Atoi(m[3])
			ds = append(ds, diagnostics.New("typescript", m[4], diagnostics.SeverityError, m[1], ln, col, m[5], diagnostics.QualityFull))
		}
	}
	if len(ds) == 0 && r.Status == domain.CheckFail {
		ds = append(ds, diagnostics.New("typescript", "TYPECHECK_FAILED", diagnostics.SeverityError, "", 0, 0, firstUseful(text, "TypeScript failed without parsable diagnostics"), diagnostics.QualityPartial))
	}
	return ds, nil
}

type eslintItem struct {
	FilePath string `json:"filePath"`
	Messages []struct {
		RuleID   string `json:"ruleId"`
		Severity int    `json:"severity"`
		Message  string `json:"message"`
		Line     int    `json:"line"`
		Column   int    `json:"column"`
	} `json:"messages"`
}

func parseESLint(out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	var items []eslintItem
	if err := json.Unmarshal(out, &items); err != nil {
		return genericFailure("eslint", out, errb, r), nil
	}
	var ds []diagnostics.Diagnostic
	for _, it := range items {
		for _, m := range it.Messages {
			sev := diagnostics.SeverityWarning
			if m.Severity >= 2 {
				sev = diagnostics.SeverityError
			}
			ds = append(ds, diagnostics.New("eslint", m.RuleID, sev, it.FilePath, m.Line, m.Column, m.Message, diagnostics.QualityFull))
		}
	}
	return ds, nil
}

type sarif struct {
	Runs []struct {
		Results []struct {
			RuleID  string `json:"ruleId"`
			Level   string `json:"level"`
			Message struct {
				Text string `json:"text"`
			} `json:"message"`
			Locations []struct {
				PhysicalLocation struct {
					ArtifactLocation struct {
						URI string `json:"uri"`
					} `json:"artifactLocation"`
					Region struct {
						StartLine   int `json:"startLine"`
						StartColumn int `json:"startColumn"`
					} `json:"region"`
				} `json:"physicalLocation"`
			} `json:"locations"`
		} `json:"results"`
	} `json:"runs"`
}

func parseSARIF(provider string, out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	var s sarif
	if err := json.Unmarshal(out, &s); err != nil {
		return genericFailure(provider, out, errb, r), nil
	}
	var ds []diagnostics.Diagnostic
	for _, run := range s.Runs {
		for _, x := range run.Results {
			sev := diagnostics.SeverityWarning
			if x.Level == "error" {
				sev = diagnostics.SeverityError
			}
			file := ""
			ln, col := 0, 0
			if len(x.Locations) > 0 {
				p := x.Locations[0].PhysicalLocation
				file = p.ArtifactLocation.URI
				ln = p.Region.StartLine
				col = p.Region.StartColumn
			}
			ds = append(ds, diagnostics.New(provider, x.RuleID, sev, file, ln, col, x.Message.Text, diagnostics.QualityFull))
		}
	}
	return ds, nil
}

type junitSuites struct {
	Failures int `xml:"failures,attr"`
}

func parseTestJSON(provider string, out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	var root map[string]any
	if err := json.Unmarshal(out, &root); err != nil {
		return genericFailure(provider, out, errb, r), nil
	}
	var ds []diagnostics.Diagnostic
	walkJSON(root, func(m map[string]any) {
		status := strings.ToLower(asString(m["status"]))
		if status != "failed" && status != "fail" && status != "unexpected" {
			return
		}
		msg := asString(m["message"])
		if msg == "" {
			msg = asString(m["title"])
		}
		file := asString(m["file"])
		ln := asInt(m["line"])
		col := asInt(m["column"])
		code := asString(m["errorCode"])
		if code == "" {
			code = "TEST_FAILED"
		}
		ds = append(ds, diagnostics.New(provider, code, diagnostics.SeverityError, file, ln, col, msg, diagnostics.QualityFull))
	})
	if len(ds) == 0 && r.Status == domain.CheckFail {
		return genericFailure(provider, out, errb, r), nil
	}
	return ds, nil
}
func walkJSON(v any, fn func(map[string]any)) {
	switch x := v.(type) {
	case map[string]any:
		fn(x)
		for _, v := range x {
			walkJSON(v, fn)
		}
	case []any:
		for _, v := range x {
			walkJSON(v, fn)
		}
	}
}
func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func asInt(v any) int {
	if f, ok := v.(float64); ok {
		return int(f)
	}
	return 0
}

func parseK6(out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	var root map[string]any
	if err := json.Unmarshal(out, &root); err != nil {
		return genericFailure("k6", out, errb, r), nil
	}
	var ds []diagnostics.Diagnostic
	metrics, _ := root["metrics"].(map[string]any)
	for name, v := range metrics {
		m, _ := v.(map[string]any)
		thresholds, _ := m["thresholds"].(map[string]any)
		for expr, tv := range thresholds {
			tm, _ := tv.(map[string]any)
			ok, _ := tm["ok"].(bool)
			if !ok {
				ds = append(ds, diagnostics.New("k6", "THRESHOLD_FAILED", diagnostics.SeverityError, "", 0, 0, fmt.Sprintf("metric %s threshold %s failed", name, expr), diagnostics.QualityFull))
			}
		}
	}
	if len(ds) == 0 && r.Status == domain.CheckFail {
		return genericFailure("k6", out, errb, r), nil
	}
	return ds, nil
}

func parseDocker(out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	return genericFailure("docker", out, errb, r), nil
}
func parseGeneric(out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	return genericFailure("generic", out, errb, r), nil
}
func genericFailure(provider string, out, errb []byte, r domain.CheckResult) []diagnostics.Diagnostic {
	if r.Status == domain.CheckPass {
		return nil
	}
	text := string(errb)
	if strings.TrimSpace(text) == "" {
		text = string(out)
	}
	code := r.ErrorCode
	if code == "" {
		code = "CHECK_FAILED"
	}
	return []diagnostics.Diagnostic{diagnostics.New(provider, code, diagnostics.SeverityError, "", 0, 0, firstUseful(text, "check failed"), diagnostics.QualityPartial)}
}
func firstUseful(text, fallback string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 500 {
				return line[:500]
			}
			return line
		}
	}
	return fallback
}
