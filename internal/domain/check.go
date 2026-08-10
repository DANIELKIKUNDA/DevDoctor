package domain

import "time"

type CheckStatus string

const (
	CheckPending   CheckStatus = "PENDING"
	CheckRunning   CheckStatus = "RUNNING"
	CheckPass      CheckStatus = "PASS"
	CheckFail      CheckStatus = "FAIL"
	CheckTimeout   CheckStatus = "TIMEOUT"
	CheckError     CheckStatus = "ERROR"
	CheckCancelled CheckStatus = "CANCELLED"
	CheckSkipped   CheckStatus = "SKIPPED_BY_POLICY"
	CheckBlocked   CheckStatus = "BLOCKED_BY_DEPENDENCY"
)

func (s CheckStatus) Terminal() bool {
	switch s {
	case CheckPass, CheckFail, CheckTimeout, CheckError, CheckCancelled, CheckSkipped, CheckBlocked:
		return true
	default:
		return false
	}
}

func (s CheckStatus) Succeeded() bool { return s == CheckPass }

type TimeoutKind string

const (
	TimeoutNone    TimeoutKind = ""
	TimeoutStartup TimeoutKind = "STARTUP"
	TimeoutIdle    TimeoutKind = "IDLE"
	TimeoutHard    TimeoutKind = "HARD"
)

type CheckResult struct {
	CheckID       string            `json:"check_id"`
	Status        CheckStatus       `json:"status"`
	ExitCode      int               `json:"exit_code"`
	StartedAt     time.Time         `json:"started_at"`
	FinishedAt    time.Time         `json:"finished_at"`
	Duration      time.Duration     `json:"duration_ns"`
	Attempts      int               `json:"attempts"`
	TimeoutKind   TimeoutKind       `json:"timeout_kind,omitempty"`
	StdoutBytes   int64             `json:"stdout_bytes"`
	StderrBytes   int64             `json:"stderr_bytes"`
	StdoutPath    string            `json:"stdout_path,omitempty"`
	StderrPath    string            `json:"stderr_path,omitempty"`
	EventsPath    string            `json:"events_path,omitempty"`
	ErrorCode     string            `json:"error_code,omitempty"`
	ErrorMessage  string            `json:"error_message,omitempty"`
	BlockedBy     []string          `json:"blocked_by,omitempty"`
	Flaky         bool              `json:"flaky,omitempty"`
	Cached        bool              `json:"cached,omitempty"`
	CacheKey      string            `json:"cache_key,omitempty"`
	CommandDigest string            `json:"command_digest,omitempty"`
	Observations  map[string]string `json:"observations,omitempty"`
}
