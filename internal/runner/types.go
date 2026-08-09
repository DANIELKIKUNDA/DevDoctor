package runner

import (
	"context"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

type Spec struct {
	CheckID     string
	Executable  string
	Args        []string
	WorkingDir  string
	Environment []string
	ArtifactDir string
	Startup     time.Duration
	Idle        time.Duration
	Hard        time.Duration
}

type Executor interface {
	Execute(context.Context, Spec) domain.CheckResult
}
