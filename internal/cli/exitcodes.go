package cli

import "github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"

const (
	ExitOK             = 0
	ExitUsage          = 2
	ExitConfiguration  = 3
	ExitCheckFailed    = 10
	ExitExecutionError = 11
	ExitTimeout        = 12
	ExitCancelled      = 13
	ExitBlocked        = 14
	ExitNotCertified   = 15
	ExitInternal       = 20
)

func exitCodeFor(err error) int {
	switch apperr.CodeOf(err) {
	case apperr.CodeUsage:
		return ExitUsage
	case apperr.CodeConfigNotFound, apperr.CodeConfigInvalid, apperr.CodeConfigVersion, apperr.CodeProfileInvalid:
		return ExitConfiguration
	default:
		return ExitInternal
	}
}
