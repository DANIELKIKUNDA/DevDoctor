// Package behavioraudit compares explicitly approved deterministic test
// scenarios on independently isolated source snapshots. It never interprets
// a project-provided command or adopts a baseline automatically.
package behavioraudit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxContractBytes = 1 << 20
const maxHarnessBytes = 16 << 20
const maxInputBytes = 64 << 10
const maxOutputBytes = 256 << 10

var shaRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
var commitRE = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
var imageRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var idRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

type Contract struct {
	Version    int        `json:"version"`
	BaseCommit string     `json:"base_commit"`
	ImageID    string     `json:"image_id"`
	Harness    Harness    `json:"harness"`
	Scenarios  []Scenario `json:"scenarios"`
}

type Harness struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type Scenario struct {
	ID             string          `json:"id"`
	Input          json.RawMessage `json:"input"`
	ExpectedOutput json.RawMessage `json:"expected_output,omitempty"`
	ExpectedExit   *int            `json:"expected_exit"`
	Compare        string          `json:"compare"`
	Fields         []string        `json:"fields,omitempty"`
	TimeoutSeconds int             `json:"timeout_seconds"`
}

type approvedContract struct {
	contract Contract
	harness  []byte
	digest   string
}

func resolve(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}
func outside(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
func readPinned(path, expected string, limit int64) ([]byte, error) {
	if !shaRE.MatchString(expected) {
		return nil, fmt.Errorf("invalid SHA-256 pin")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("pinned file unavailable, nonregular or too large")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("pinned file unavailable")
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) || !actual.Mode().IsRegular() {
		return nil, fmt.Errorf("pinned file changed")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit || digest(data) != expected {
		return nil, fmt.Errorf("pinned file digest mismatch")
	}
	return data, nil
}

func loadContract(root, manifestPath, expected string) (approvedContract, error) {
	var a approvedContract
	path, err := resolve(manifestPath)
	if err != nil || !outside(root, path) {
		return a, fmt.Errorf("approved behavior contract must be outside checkout")
	}
	raw, err := readPinned(path, expected, maxContractBytes)
	if err != nil {
		return a, err
	}
	if _, err = parseJSON(raw); err != nil {
		return a, fmt.Errorf("invalid contract JSON: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var c Contract
	if err = dec.Decode(&c); err != nil {
		return a, fmt.Errorf("invalid contract fields")
	}
	if c.Version != 1 || !commitRE.MatchString(c.BaseCommit) || !imageRE.MatchString(c.ImageID) {
		return a, fmt.Errorf("version 1, full Git base commit and immutable local Docker image ID required")
	}
	if !safeRelative(c.Harness.Path) || !shaRE.MatchString(c.Harness.SHA256) {
		return a, fmt.Errorf("harness must be a safe manifest-relative path with SHA-256 pin")
	}
	harnessPath, err := resolve(filepath.Join(filepath.Dir(path), filepath.FromSlash(c.Harness.Path)))
	if err != nil || outside(filepath.Dir(path), harnessPath) || !outside(root, harnessPath) {
		return a, fmt.Errorf("approved harness must remain under owner directory and outside checkout")
	}
	harness, err := readPinned(harnessPath, c.Harness.SHA256, maxHarnessBytes)
	if err != nil || len(harness) == 0 {
		return a, fmt.Errorf("approved harness unavailable or digest mismatch")
	}
	if len(c.Scenarios) < 1 || len(c.Scenarios) > 16 {
		return a, fmt.Errorf("require 1..16 scenarios")
	}
	seen := map[string]bool{}
	for i := range c.Scenarios {
		s := &c.Scenarios[i]
		if !idRE.MatchString(s.ID) || seen[s.ID] {
			return a, fmt.Errorf("duplicate or invalid scenario ID")
		}
		seen[s.ID] = true
		if s.ExpectedExit == nil || *s.ExpectedExit < 0 || *s.ExpectedExit > 124 {
			return a, fmt.Errorf("scenario %q requires expected_exit between 0 and 124", s.ID)
		}
		if s.TimeoutSeconds < 1 || s.TimeoutSeconds > 60 {
			return a, fmt.Errorf("scenario %q timeout_seconds must be between 1 and 60", s.ID)
		}
		if s.Compare != "json" && s.Compare != "exact" {
			return a, fmt.Errorf("scenario %q compare must be json or exact", s.ID)
		}
		if len(s.Input) == 0 || len(s.Input) > maxInputBytes {
			return a, fmt.Errorf("scenario %q requires bounded JSON input", s.ID)
		}
		parsed, e := parseJSON(s.Input)
		if e != nil || unsafeInput(parsed) {
			return a, fmt.Errorf("scenario %q input must be valid fictitious data, with no URL or credential fields", s.ID)
		}
		s.Input, e = canonicalJSON(parsed)
		if e != nil {
			return a, fmt.Errorf("scenario %q invalid input", s.ID)
		}
		if len(s.Fields) > 32 || (s.Compare == "exact" && len(s.Fields) > 0) {
			return a, fmt.Errorf("scenario %q fields require json comparison", s.ID)
		}
		fields := map[string]bool{}
		for _, p := range s.Fields {
			if _, e := pointerParts(p); e != nil || fields[p] {
				return a, fmt.Errorf("scenario %q has invalid or duplicate JSON pointer", s.ID)
			}
			fields[p] = true
		}
		if len(s.ExpectedOutput) != 0 {
			v, err := parseJSON(s.ExpectedOutput)
			if err != nil || s.Compare != "json" || unsafeInput(v) {
				return a, fmt.Errorf("invalid expected JSON output")
			}
			if _, _, err = projection(*s, s.ExpectedOutput); err != nil {
				return a, fmt.Errorf("expected output does not cover requested fields")
			}
		}
	}
	return approvedContract{c, harness, expected}, nil
}

func unsafeInput(value any) bool {
	switch x := value.(type) {
	case string:
		lower := strings.ToLower(x)
		return strings.Contains(lower, "://") || strings.HasPrefix(strings.TrimSpace(lower), "//") || strings.Contains(lower, "-----begin ") || strings.ContainsRune(x, '\x00')
	case []any:
		for _, item := range x {
			if unsafeInput(item) {
				return true
			}
		}
	case map[string]any:
		for key, item := range x {
			if sensitiveName(key) || unsafeInput(item) {
				return true
			}
		}
	}
	return false
}
func sensitiveName(name string) bool {
	name = strings.ToLower(strings.NewReplacer("-", "_", " ", "_").Replace(name))
	for _, s := range []string{"password", "passwd", "secret", "credential", "token", "api_key", "apikey", "private_key", "database_url", "connection_string", "access_key", "authorization", "proxy"} {
		if strings.Contains(name, s) {
			return true
		}
	}
	return false
}

// parseJSON rejects duplicate keys, trailing content, invalid numbers and
// excessive nesting. Numeric values retain exact decimal semantics without
// conversion to float64.
func parseJSON(raw []byte) (any, error) {
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("invalid UTF-8 JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var read func(int) (any, error)
	read = func(depth int) (any, error) {
		if depth > 32 {
			return nil, fmt.Errorf("JSON nesting limit exceeded")
		}
		token, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("malformed JSON")
		}
		switch d := token.(type) {
		case json.Delim:
			switch d {
			case '{':
				out := map[string]any{}
				for dec.More() {
					k, e := dec.Token()
					key, ok := k.(string)
					if e != nil || !ok {
						return nil, fmt.Errorf("invalid object key")
					}
					if _, exists := out[key]; exists {
						return nil, fmt.Errorf("duplicate JSON object key")
					}
					item, e := read(depth + 1)
					if e != nil {
						return nil, e
					}
					out[key] = item
				}
				end, e := dec.Token()
				if e != nil || end != json.Delim('}') {
					return nil, fmt.Errorf("invalid JSON object")
				}
				return out, nil
			case '[':
				out := []any{}
				for dec.More() {
					item, e := read(depth + 1)
					if e != nil {
						return nil, e
					}
					out = append(out, item)
				}
				end, e := dec.Token()
				if e != nil || end != json.Delim(']') {
					return nil, fmt.Errorf("invalid JSON array")
				}
				return out, nil
			default:
				return nil, fmt.Errorf("unexpected JSON delimiter")
			}
		case json.Number:
			normalized, e := normalizeNumber(string(d))
			if e != nil {
				return nil, e
			}
			return json.Number(normalized), nil
		case bool, string, nil:
			return token, nil
		default:
			return nil, fmt.Errorf("invalid JSON token")
		}
	}
	value, err := read(0)
	if err != nil {
		return nil, err
	}
	if _, err = dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing JSON content")
	}
	return value, nil
}
func normalizeNumber(raw string) (string, error) {
	if len(raw) > 128 {
		return "", fmt.Errorf("JSON number exceeds precision limit")
	}
	sign := ""
	if strings.HasPrefix(raw, "-") {
		sign = "-"
		raw = raw[1:]
	}
	mantissa, exponent, _ := strings.Cut(strings.ToLower(raw), "e")
	exp := 0
	if exponent != "" {
		n, e := strconv.Atoi(exponent)
		if e != nil || n > 10000 || n < -10000 {
			return "", fmt.Errorf("JSON exponent out of bounds")
		}
		exp = n
	}
	a, b, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(a+b, "0")
	if digits == "" {
		return "0", nil
	}
	exp -= len(b)
	trimmed := strings.TrimRight(digits, "0")
	exp += len(digits) - len(trimmed)
	if exp == 0 {
		return sign + trimmed, nil
	}
	return sign + trimmed + "e" + strconv.Itoa(exp), nil
}
func canonicalJSON(v any) ([]byte, error) { return json.Marshal(v) }

func pointerParts(p string) ([]string, error) {
	if p == "" {
		return []string{}, nil
	}
	if len(p) > 256 || !strings.HasPrefix(p, "/") {
		return nil, fmt.Errorf("invalid JSON pointer")
	}
	parts := strings.Split(p[1:], "/")
	for i, part := range parts {
		var out strings.Builder
		for j := 0; j < len(part); j++ {
			if part[j] != '~' {
				out.WriteByte(part[j])
				continue
			}
			j++
			if j >= len(part) {
				return nil, fmt.Errorf("invalid JSON pointer escape")
			}
			switch part[j] {
			case '0':
				out.WriteByte('~')
			case '1':
				out.WriteByte('/')
			default:
				return nil, fmt.Errorf("invalid JSON pointer escape")
			}
		}
		parts[i] = out.String()
	}
	return parts, nil
}
func pointer(value any, p string) (any, error) {
	parts, err := pointerParts(p)
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		switch x := value.(type) {
		case map[string]any:
			var exists bool
			value, exists = x[part]
			if !exists {
				return nil, fmt.Errorf("configured field missing")
			}
		case []any:
			i, e := strconv.Atoi(part)
			if e != nil || i < 0 || i >= len(x) || strconv.Itoa(i) != part {
				return nil, fmt.Errorf("configured array item missing")
			}
			value = x[i]
		default:
			return nil, fmt.Errorf("configured field missing")
		}
	}
	return value, nil
}
