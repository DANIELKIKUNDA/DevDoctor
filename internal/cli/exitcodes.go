package cli

import "github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"

const (
	ExitOK             = 0
	ExitUsage          = 2
	ExitConfiguration  = 3
	ExitCheckFailed    = 10 // reserved for later phases
	ExitExecutionError = 11 // reserved for later phases
	ExitTimeout        = 12 // reserved for later phases
	ExitCancelled      = 13 // reserved for later phases
	ExitBlocked        = 14 // reserved for later phases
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
