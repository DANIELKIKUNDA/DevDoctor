package apperr

import (
	"errors"
	"fmt"
)

// Code is a stable, machine-readable DevDoctor error code.
type Code string

const (
	CodeUsage            Code = "DD-USAGE"
	CodeConfigNotFound   Code = "DD-CONFIG-NOT-FOUND"
	CodeConfigInvalid    Code = "DD-CONFIG-INVALID"
	CodeConfigVersion    Code = "DD-CONFIG-VERSION"
	CodeProfileInvalid   Code = "DD-PROFILE-INVALID"
	CodeStatePersistence Code = "DD-STATE-PERSISTENCE"
	CodeInternal         Code = "DD-INTERNAL"
)

// Error is the typed application error crossing package boundaries.
type Error struct {
	Code    Code
	Op      string
	Message string
	Err     error
	Details map[string]string
}

func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return string(e.Code)
}

func (e *Error) Unwrap() error { return e.Err }

func New(code Code, op, message string) *Error {
	return &Error{Code: code, Op: op, Message: message}
}

func Wrap(code Code, op, message string, err error) *Error {
	return &Error{Code: code, Op: op, Message: message, Err: err}
}

func WithDetail(err *Error, key, value string) *Error {
	if err == nil {
		return nil
	}
	if err.Details == nil {
		err.Details = make(map[string]string)
	}
	err.Details[key] = value
	return err
}

func As(err error) (*Error, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

func CodeOf(err error) Code {
	if e, ok := As(err); ok {
		return e.Code
	}
	return CodeInternal
}

func Format(err error) string {
	if e, ok := As(err); ok {
		if e.Op != "" {
			return fmt.Sprintf("%s: %s", e.Op, e.Error())
		}
		return e.Error()
	}
	return err.Error()
}
