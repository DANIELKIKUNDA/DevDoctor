package architecture

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Diagnostic contains only a stable category, fixed explanation and optional
// project-relative location. Do not expose raw tool output, absolute paths,
// policy values or Python source in the agent-facing error.
type Diagnostic struct {
	Stage, Code, Reason, File string
	Coverage                  *CoverageDiagnostics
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

func safeDiagnosticPath(file string) bool {
	return len(file) <= 512 && utf8.ValidString(file) && safeTreePath(file) && strings.IndexFunc(file, unicode.IsControl) < 0
}

func diagnostic(code, reason, file string, cause error) error {
	if !safeDiagnosticPath(file) {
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

// Preserve the exact legacy code, single file and safe explanation while
// attaching a bounded aggregate of independently observed coverage findings.
func attachCoverageDiagnostic(err error, coverage *CoverageDiagnostics) error {
	if coverage == nil {
		return err
	}
	d := DeltaDiagnostic(err)
	d.Coverage = coverage
	return &diagnosticError{Diagnostic: d, cause: err}
}
