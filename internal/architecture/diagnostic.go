package architecture

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Diagnostic contains only a stable category, fixed explanation and optional
// project-relative location. Do not expose raw tool output, absolute paths,
// policy values or Python source in the agent-facing error.
type Diagnostic struct {
	Stage, Code, Reason, File string
}

type diagnosticError struct {
	Diagnostic
	cause error
}

func (e *diagnosticError) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return e.Reason
}
func (e *diagnosticError) Unwrap() error { return e.cause }

func diagnostic(code, reason, file string, cause error) error {
	if len(file) > 512 || !safeTreePath(file) || strings.IndexFunc(file, unicode.IsControl) >= 0 {
		file = ""
	}
	return &diagnosticError{Diagnostic: Diagnostic{Code: code, Reason: reason, File: file}, cause: cause}
}

func deltaStage(stage, code, reason string, cause error) error {
	var nested *diagnosticError
	if errors.As(cause, &nested) {
		d := nested.Diagnostic
		d.Stage = stage
		return &diagnosticError{Diagnostic: d, cause: cause}
	}
	return &diagnosticError{Diagnostic: Diagnostic{Stage: stage, Code: code, Reason: reason}, cause: cause}
}

// DeltaDiagnostic exposes safe details without returning untrusted causes.
func DeltaDiagnostic(err error) Diagnostic {
	var typed *diagnosticError
	if errors.As(err, &typed) {
		return typed.Diagnostic
	}
	return Diagnostic{Stage: "unknown", Code: "ARCH_DELTA_UNCLASSIFIED", Reason: "Architecture verification stopped; inspect the local environment and configured policy."}
}

func baselineFinding(f Finding) error {
	return diagnostic(f.Code, "The approved baseline contains a structural finding that cannot be inherited; review coverage or source classification.", f.File,
		fmt.Errorf("base has non-inheritable finding %s (%s)", f.Code, f.File))
}
