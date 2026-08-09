package apperr

import (
	"errors"
	"testing"
)

func TestTypedErrorWrapAndDetails(t *testing.T) {
	cause := errors.New("cause")
	err := Wrap(CodeConfigInvalid, "config.test", "invalid config", cause)
	WithDetail(err, "reason", "bad key")
	if CodeOf(err) != CodeConfigInvalid {
		t.Fatalf("CodeOf = %s", CodeOf(err))
	}
	if !errors.Is(err, cause) {
		t.Fatal("wrapped cause is not discoverable")
	}
	if err.Details["reason"] != "bad key" {
		t.Fatalf("details = %#v", err.Details)
	}
	if got := Format(err); got != "config.test: invalid config" {
		t.Fatalf("Format = %q", got)
	}
}

func TestUnknownErrorMapsToInternal(t *testing.T) {
	if got := CodeOf(errors.New("x")); got != CodeInternal {
		t.Fatalf("CodeOf = %s, want %s", got, CodeInternal)
	}
}
