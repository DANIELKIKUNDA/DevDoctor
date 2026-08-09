package adapters

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"regexp"
	"sort"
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
	Suites []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name      string          `xml:"name,attr"`
	Failures  int             `xml:"failures,attr"`
	Errors    int             `xml:"errors,attr"`
	TestCases []junitTestCase `xml:"testcase"`
	Suites    []junitSuite    `xml:"testsuite"`
}

type junitTestCase struct {
	Name      string `xml:"name,attr"`
	ClassName string `xml:"classname,attr"`
	File      string `xml:"file,attr"`
	Line      int    `xml:"line,attr"`
	Failure   *struct {
		Message string `xml:"message,attr"`
		Type    string `xml:"type,attr"`
		Body    string `xml:",chardata"`
	} `xml:"failure"`
	Error *struct {
		Message string `xml:"message,attr"`
		Type    string `xml:"type,attr"`
		Body    string `xml:",chardata"`
	} `xml:"error"`
}

func parseTestJSON(provider string, out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	var root any
	if err := json.Unmarshal(out, &root); err == nil {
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

	if ds, ok := parseJUnit(provider, out); ok {
		if len(ds) == 0 && r.Status == domain.CheckFail {
			return genericFailure(provider, out, errb, r), nil
		}
		return ds, nil
	}
	return genericFailure(provider, out, errb, r), nil
}

func parseJUnit(provider string, data []byte) ([]diagnostics.Diagnostic, bool) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || !strings.HasPrefix(trimmed, "<") {
		return nil, false
	}
	var wrapper junitSuites
	if err := xml.Unmarshal(data, &wrapper); err == nil && len(wrapper.Suites) > 0 {
		var ds []diagnostics.Diagnostic
		for _, suite := range wrapper.Suites {
			ds = append(ds, junitSuiteDiagnostics(provider, suite)...)
		}
		return ds, true
	}
	var suite junitSuite
	if err := xml.Unmarshal(data, &suite); err != nil {
		return nil, false
	}
	return junitSuiteDiagnostics(provider, suite), true
}

func junitSuiteDiagnostics(provider string, suite junitSuite) []diagnostics.Diagnostic {
	var ds []diagnostics.Diagnostic
	for _, tc := range suite.TestCases {
		var message, code string
		if tc.Failure != nil {
			message = strings.TrimSpace(tc.Failure.Message + " " + tc.Failure.Body)
			code = strings.TrimSpace(tc.Failure.Type)
		} else if tc.Error != nil {
			message = strings.TrimSpace(tc.Error.Message + " " + tc.Error.Body)
			code = strings.TrimSpace(tc.Error.Type)
		} else {
			continue
		}
		if code == "" {
			code = "TEST_FAILED"
		}
		if message == "" {
			message = strings.TrimSpace(tc.ClassName + " " + tc.Name)
		}
		ds = append(ds, diagnostics.New(provider, code, diagnostics.SeverityError, tc.File, tc.Line, 0, message, diagnostics.QualityFull))
	}
	for _, child := range suite.Suites {
		ds = append(ds, junitSuiteDiagnostics(provider, child)...)
	}
	return ds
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

func observeK6(out, errb []byte, r domain.CheckResult) map[string]string {
	var root map[string]any
	if err := json.Unmarshal(out, &root); err != nil {
		return nil
	}
	metrics, _ := root["metrics"].(map[string]any)
	obs := map[string]string{}
	captureValue := func(metric, value, key string) {
		m, _ := metrics[metric].(map[string]any)
		values, _ := m["values"].(map[string]any)
		if n, ok := values[value].(float64); ok {
			obs[key] = strconv.FormatFloat(n, 'f', -1, 64)
		}
	}
	captureValue("http_reqs", "count", "k6.http_reqs.count")
	captureValue("http_req_failed", "rate", "k6.http_req_failed.rate")
	captureValue("http_req_duration", "p(90)", "k6.http_req_duration.p90_ms")
	captureValue("http_req_duration", "p(95)", "k6.http_req_duration.p95_ms")
	captureValue("http_req_duration", "p(99)", "k6.http_req_duration.p99_ms")

	metricNames := make([]string, 0, len(metrics))
	for name := range metrics {
		metricNames = append(metricNames, name)
	}
	sort.Strings(metricNames)
	for _, name := range metricNames {
		m, _ := metrics[name].(map[string]any)
		thresholds, _ := m["thresholds"].(map[string]any)
		expressions := make([]string, 0, len(thresholds))
		for expr := range thresholds {
			expressions = append(expressions, expr)
		}
		sort.Strings(expressions)
		for _, expr := range expressions {
			tm, _ := thresholds[expr].(map[string]any)
			ok, present := tm["ok"].(bool)
			if !present {
				continue
			}
			state := "failed"
			if ok {
				state = "passed"
			}
			obs["k6.threshold."+name+"."+expr] = state
		}
	}
	return obs
}

func parseSemgrep(out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	if ds, ok := parseSemgrepJSON(out); ok {
		if len(ds) == 0 && r.Status == domain.CheckFail {
			return genericFailure("semgrep", out, errb, r), nil
		}
		return ds, nil
	}
	return parseSARIF("semgrep", out, errb, r)
}

func parseSemgrepJSON(data []byte) ([]diagnostics.Diagnostic, bool) {
	var root struct {
		Results []struct {
			CheckID string `json:"check_id"`
			Path    string `json:"path"`
			Start   struct {
				Line int `json:"line"`
				Col  int `json:"col"`
			} `json:"start"`
			Extra struct {
				Message  string `json:"message"`
				Severity string `json:"severity"`
			} `json:"extra"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, false
	}
	// Semgrep JSON always exposes a results array, including [] on a clean run.
	if !jsonHasTopLevelKey(data, "results") {
		return nil, false
	}
	var ds []diagnostics.Diagnostic
	for _, item := range root.Results {
		severity := mapSeverity(item.Extra.Severity)
		ds = append(ds, diagnostics.New("semgrep", item.CheckID, severity, item.Path, item.Start.Line, item.Start.Col, item.Extra.Message, diagnostics.QualityFull))
	}
	return ds, true
}

func parseGitleaks(out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	var findings []struct {
		RuleID      string `json:"RuleID"`
		Description string `json:"Description"`
		File        string `json:"File"`
		StartLine   int    `json:"StartLine"`
		StartColumn int    `json:"StartColumn"`
	}
	if err := json.Unmarshal(out, &findings); err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "[") {
		var ds []diagnostics.Diagnostic
		for _, f := range findings {
			code := strings.TrimSpace(f.RuleID)
			if code == "" {
				code = "SECRET_DETECTED"
			}
			message := strings.TrimSpace(f.Description)
			if message == "" {
				message = "secret detected by Gitleaks"
			}
			ds = append(ds, diagnostics.New("gitleaks", code, diagnostics.SeverityError, f.File, f.StartLine, f.StartColumn, message, diagnostics.QualityFull))
		}
		if len(ds) == 0 && r.Status == domain.CheckFail {
			return genericFailure("gitleaks", out, errb, r), nil
		}
		return ds, nil
	}
	return parseSARIF("gitleaks", out, errb, r)
}

func parseTrivy(out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	var root struct {
		Results []struct {
			Target          string `json:"Target"`
			Vulnerabilities []struct {
				VulnerabilityID string `json:"VulnerabilityID"`
				PkgName         string `json:"PkgName"`
				Severity        string `json:"Severity"`
				Title           string `json:"Title"`
				Description     string `json:"Description"`
				Installed       string `json:"InstalledVersion"`
				Fixed           string `json:"FixedVersion"`
			} `json:"Vulnerabilities"`
			Misconfigurations []struct {
				ID          string `json:"ID"`
				Title       string `json:"Title"`
				Description string `json:"Description"`
				Severity    string `json:"Severity"`
				Cause       struct {
					StartLine   int `json:"StartLine"`
					StartColumn int `json:"StartColumn"`
				} `json:"CauseMetadata"`
			} `json:"Misconfigurations"`
		} `json:"Results"`
	}
	if err := json.Unmarshal(out, &root); err == nil && jsonHasTopLevelKey(out, "Results") {
		var ds []diagnostics.Diagnostic
		for _, result := range root.Results {
			for _, v := range result.Vulnerabilities {
				msg := strings.TrimSpace(v.Title)
				if msg == "" {
					msg = strings.TrimSpace(v.Description)
				}
				if v.PkgName != "" {
					msg = strings.TrimSpace(fmt.Sprintf("%s: %s (installed %s, fixed %s)", v.PkgName, msg, v.Installed, v.Fixed))
				}
				ds = append(ds, diagnostics.New("trivy", v.VulnerabilityID, mapSeverity(v.Severity), result.Target, 0, 0, msg, diagnostics.QualityFull))
			}
			for _, m := range result.Misconfigurations {
				msg := strings.TrimSpace(m.Title)
				if msg == "" {
					msg = strings.TrimSpace(m.Description)
				}
				ds = append(ds, diagnostics.New("trivy", m.ID, mapSeverity(m.Severity), result.Target, m.Cause.StartLine, m.Cause.StartColumn, msg, diagnostics.QualityFull))
			}
		}
		if len(ds) == 0 && r.Status == domain.CheckFail {
			return genericFailure("trivy", out, errb, r), nil
		}
		return ds, nil
	}
	return parseSARIF("trivy", out, errb, r)
}

func parseGitHubActions(out, errb []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	var root struct {
		Name         string `json:"name"`
		WorkflowName string `json:"workflowName"`
		Status       string `json:"status"`
		Conclusion   string `json:"conclusion"`
		Jobs         []struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			Steps      []struct {
				Name       string `json:"name"`
				Status     string `json:"status"`
				Conclusion string `json:"conclusion"`
				Number     int    `json:"number"`
			} `json:"steps"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(out, &root); err != nil || (!jsonHasTopLevelKey(out, "jobs") && !jsonHasTopLevelKey(out, "conclusion")) {
		return genericFailure("github-actions", out, errb, r), nil
	}
	var ds []diagnostics.Diagnostic
	for _, job := range root.Jobs {
		for _, step := range job.Steps {
			if conclusionFailed(step.Conclusion) {
				message := fmt.Sprintf("workflow %s job %s step %d %s concluded %s", firstNonEmpty(root.WorkflowName, root.Name, "GitHub Actions"), job.Name, step.Number, step.Name, step.Conclusion)
				ds = append(ds, diagnostics.New("github-actions", "CI_STEP_FAILED", diagnostics.SeverityError, "", 0, 0, message, diagnostics.QualityFull))
			}
		}
		if conclusionFailed(job.Conclusion) && len(job.Steps) == 0 {
			message := fmt.Sprintf("workflow %s job %s concluded %s", firstNonEmpty(root.WorkflowName, root.Name, "GitHub Actions"), job.Name, job.Conclusion)
			ds = append(ds, diagnostics.New("github-actions", "CI_JOB_FAILED", diagnostics.SeverityError, "", 0, 0, message, diagnostics.QualityFull))
		}
	}
	if len(ds) == 0 && conclusionFailed(root.Conclusion) {
		ds = append(ds, diagnostics.New("github-actions", "CI_RUN_FAILED", diagnostics.SeverityError, "", 0, 0, fmt.Sprintf("workflow %s concluded %s", firstNonEmpty(root.WorkflowName, root.Name, "GitHub Actions"), root.Conclusion), diagnostics.QualityFull))
	}
	if len(ds) == 0 && r.Status == domain.CheckFail {
		return genericFailure("github-actions", out, errb, r), nil
	}
	return ds, nil
}

func jsonHasTopLevelKey(data []byte, key string) bool {
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return false
	}
	_, ok := raw[key]
	return ok
}

func mapSeverity(raw string) diagnostics.Severity {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "CRITICAL", "HIGH", "ERROR", "FATAL":
		return diagnostics.SeverityError
	case "MEDIUM", "WARNING", "WARN":
		return diagnostics.SeverityWarning
	default:
		return diagnostics.SeverityInfo
	}
}

func conclusionFailed(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "failure", "failed", "timed_out", "cancelled", "startup_failure", "action_required":
		return true
	default:
		return false
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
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
