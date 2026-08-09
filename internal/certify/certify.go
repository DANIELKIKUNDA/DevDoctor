package certify

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/evidence"
)

type ClaimResult struct {
	ClaimID     string          `json:"claim_id"`
	Description string          `json:"description"`
	Blocking    bool            `json:"blocking"`
	Status      evidence.Status `json:"status"`
	Satisfied   bool            `json:"satisfied"`
	EvidenceIDs []string        `json:"evidence_ids,omitempty"`
	Reasons     []string        `json:"reasons,omitempty"`
}
type Result struct {
	CertificationID        string        `json:"certification_id"`
	Verdict                string        `json:"verdict"`
	Fingerprint            string        `json:"fingerprint"`
	GitState               string        `json:"git_state"`
	ConfigFingerprint      string        `json:"config_fingerprint"`
	EnvironmentFingerprint string        `json:"environment_fingerprint"`
	Claims                 []ClaimResult `json:"claims"`
	GeneratedAt            time.Time     `json:"generated_at"`
}

func Evaluate(policy config.CertificationPolicy, latest map[string]evidence.Record, current evidence.Fingerprints) Result {
	r := Result{Verdict: "CERTIFIED", GitState: current.Git, ConfigFingerprint: current.Config, EnvironmentFingerprint: current.Environment, GeneratedAt: time.Now().UTC()}
	ids := make([]string, 0, len(policy.Claims))
	for id := range policy.Claims {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := policy.Claims[id]
		cr := ClaimResult{ClaimID: id, Description: p.Description, Blocking: p.Blocking, Status: evidence.Proven, Satisfied: true}
		for _, subject := range p.Requires {
			ev, ok := latest[subject]
			if !ok {
				cr.Status = worse(cr.Status, evidence.Unproven)
				cr.Satisfied = false
				cr.Reasons = append(cr.Reasons, "missing evidence for "+subject)
				continue
			}
			cr.EvidenceIDs = append(cr.EvidenceIDs, ev.EvidenceID)
			status := ev.Result
			if !ev.Fresh(current) {
				status = evidence.Stale
			}
			cr.Status = worse(cr.Status, status)
			if !allowed(status, p.AllowStates) {
				cr.Satisfied = false
				cr.Reasons = append(cr.Reasons, string(status)+" evidence for "+subject)
			}
		}
		if p.Blocking && !cr.Satisfied {
			r.Verdict = "NOT_CERTIFIED"
		}
		r.Claims = append(r.Claims, cr)
	}
	h := sha256.New()
	h.Write([]byte(r.GitState))
	h.Write([]byte{0})
	h.Write([]byte(r.ConfigFingerprint))
	h.Write([]byte{0})
	h.Write([]byte(r.EnvironmentFingerprint))
	for _, c := range r.Claims {
		h.Write([]byte(c.ClaimID))
		h.Write([]byte(c.Status))
		if c.Satisfied {
			h.Write([]byte{1})
		} else {
			h.Write([]byte{0})
		}
		for _, e := range c.EvidenceIDs {
			h.Write([]byte(e))
		}
	}
	sum := hex.EncodeToString(h.Sum(nil))
	r.Fingerprint = sum
	r.CertificationID = "DD-CERT-" + strings.ToUpper(sum[:16])
	return r
}
func allowed(s evidence.Status, allow []string) bool {
	for _, x := range allow {
		if strings.EqualFold(x, string(s)) {
			return true
		}
	}
	return false
}
func worse(a, b evidence.Status) evidence.Status {
	rank := func(s evidence.Status) int {
		switch s {
		case evidence.Failed:
			return 7
		case evidence.Stale:
			return 6
		case evidence.Blocked:
			return 5
		case evidence.HumanReviewRequired:
			return 4
		case evidence.Unproven:
			return 3
		case evidence.NotApplicable:
			return 2
		case evidence.Proven:
			return 1
		default:
			return 3
		}
	}
	if rank(b) > rank(a) {
		return b
	}
	return a
}
