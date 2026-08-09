package evidence

import "time"

type Status string

const (
	Proven              Status = "PROVEN"
	Failed              Status = "FAILED"
	Unproven            Status = "UNPROVEN"
	Stale               Status = "STALE"
	Blocked             Status = "BLOCKED"
	HumanReviewRequired Status = "HUMAN_REVIEW_REQUIRED"
	NotApplicable       Status = "NOT_APPLICABLE"
)

type Record struct {
	EvidenceID             string            `json:"evidence_id"`
	RunID                  string            `json:"run_id"`
	Provider               string            `json:"provider"`
	Subject                string            `json:"subject"`
	Result                 Status            `json:"result"`
	SourceArtifact         string            `json:"source_artifact,omitempty"`
	GitState               string            `json:"git_state"`
	ConfigFingerprint      string            `json:"config_fingerprint"`
	ProviderFingerprint    string            `json:"provider_fingerprint"`
	EnvironmentFingerprint string            `json:"environment_fingerprint"`
	Timestamp              time.Time         `json:"timestamp"`
	Observations           map[string]string `json:"observations,omitempty"`
}

type Fingerprints struct {
	Git         string
	Config      string
	Environment string
	Providers   map[string]string
}

func (r Record) Fresh(current Fingerprints) bool {
	if r.GitState != current.Git || r.ConfigFingerprint != current.Config || r.EnvironmentFingerprint != current.Environment {
		return false
	}
	if current.Providers != nil {
		if expected, ok := current.Providers[r.Subject]; ok && expected != r.ProviderFingerprint {
			return false
		}
	}
	return true
}
