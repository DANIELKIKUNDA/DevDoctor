package identity

import (
	"strings"
	"testing"
	"time"
)

func TestNewRunIDFormatAndUniqueness(t *testing.T) {
	now := time.Date(2026, 8, 9, 18, 42, 1, 123000000, time.UTC)
	seen := make(map[string]struct{}, 1000)
	for i := 0; i < 1000; i++ {
		id, err := NewRunID(now)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(id, "DD-RUN-20260809T184201.123Z-") {
			t.Fatalf("unexpected id format: %q", id)
		}
		if _, exists := seen[id]; exists {
			t.Fatalf("duplicate run id: %s", id)
		}
		seen[id] = struct{}{}
	}
}

func TestNewCheckExecutionIDValidatesConfiguredID(t *testing.T) {
	id, err := NewCheckExecutionID("DD-RUN-x", "unit.test")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(id, "DD-CHECK-unit.test-") {
		t.Fatalf("unexpected check execution id: %q", id)
	}
	if _, err := NewCheckExecutionID("DD-RUN-x", "../../escape"); err == nil {
		t.Fatal("expected unsafe check id to be rejected")
	}
}
