package architecture

import (
	"context"
	"sync"
	"time"
)

type timingKey struct{}
type timingScopeKey struct{}

// ScanTimings contains diagnostics only. It does not participate in any
// architecture decision or modify the pinned policy or result.
type ScanTimings struct {
	Command  string             `json:"command"`
	StagesMS map[string]float64 `json:"stages_ms"`
	Counters map[string]int     `json:"counters"`
	TotalMS  float64            `json:"total_ms"`
	start    time.Time
	mu       sync.Mutex
}

// WithScanTimings enables optional per-stage instrumentation for one scan.
func WithScanTimings(ctx context.Context) (context.Context, *ScanTimings) {
	t := &ScanTimings{Command: "architecture.timings", StagesMS: map[string]float64{}, Counters: map[string]int{}, start: time.Now()}
	return context.WithValue(ctx, timingKey{}, t), t
}

// Finish ends the timing measurement after the scan and its cleanup.
func (t *ScanTimings) Finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.TotalMS = float64(time.Since(t.start)) / float64(time.Millisecond)
}
func timingScope(ctx context.Context, name string) context.Context {
	if ctx.Value(timingKey{}) == nil {
		return ctx
	}
	return context.WithValue(ctx, timingScopeKey{}, name)
}
func stopTiming(ctx context.Context, stage string) func() {
	t, _ := ctx.Value(timingKey{}).(*ScanTimings)
	if t == nil {
		return func() {}
	}
	if scope, ok := ctx.Value(timingScopeKey{}).(string); ok && scope != "" {
		stage = scope + "." + stage
	}
	start := time.Now()
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.StagesMS[stage] += float64(time.Since(start)) / float64(time.Millisecond)
	}
}
func countTiming(ctx context.Context, key string) {
	if t, ok := ctx.Value(timingKey{}).(*ScanTimings); ok {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.Counters[key]++
	}
}
