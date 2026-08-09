package logging

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONLoggerIsStructuredAndLevelFiltered(t *testing.T) {
	var out bytes.Buffer
	logger := New(&out, Options{Level: "warn", Format: "json"})
	logger.Info("hidden")
	logger.Warn("visible", "run_id", "DD-RUN-test")
	if strings.Contains(out.String(), "hidden") {
		t.Fatalf("info log escaped warn threshold: %s", out.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON log: %v (%s)", err, out.String())
	}
	if payload["msg"] != "visible" || payload["component"] != "devdoctor" {
		t.Fatalf("unexpected log payload: %#v", payload)
	}
}

func TestTextLoggerDefaultsToInfo(t *testing.T) {
	var out bytes.Buffer
	logger := New(&out, Options{})
	logger.Debug("hidden")
	logger.Info("visible")
	if strings.Contains(out.String(), "hidden") || !strings.Contains(out.String(), "visible") {
		t.Fatalf("unexpected text log: %s", out.String())
	}
}
