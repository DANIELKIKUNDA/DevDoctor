package architecture

import (
	"context"
	"regexp"
	"strconv"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// One source with a syntax error must neither stop the check of a project nor
// hide the faults of the other files. Strict callers keep the former refusal.
type unreadableKey struct{}

func keepUnreadable(ctx context.Context, p config.ArchitecturePolicy) context.Context {
	if !p.KeepUnreadable {
		return ctx
	}
	return context.WithValue(ctx, unreadableKey{}, true)
}

func keepsUnreadable(ctx context.Context) bool { return ctx.Value(unreadableKey{}) != nil }

var atLine = regexp.MustCompile(`at line (\d+)`)

func unreadableLine(message string) int {
	if m := atLine.FindStringSubmatch(message); m != nil {
		line, _ := strconv.Atoi(m[1])
		return line
	}
	return 0
}
