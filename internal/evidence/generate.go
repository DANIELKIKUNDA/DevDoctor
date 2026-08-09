package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
)

func FromRun(run scheduler.RunState, checks map[string]config.CheckConfig, fp Fingerprints) []Record {
	out := make([]Record, 0, len(run.Checks))
	ids := make([]string, 0, len(run.Checks))
	for id := range run.Checks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		res := run.Checks[id]
		check := checks[id]
		provider := check.Adapter
		status := fromCheck(res)
		subject := "check:" + id
		providerFP := fp.Providers[subject]
		if providerFP == "" {
			providerFP = ProviderFingerprintForCheck(check)
		}
		seed := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s\x00%s", run.RunID, subject, status, fp.Git, fp.Config, providerFP)
		h := sha256.Sum256([]byte(seed))
		eid := "DD-EVI-" + strings.ToUpper(hex.EncodeToString(h[:8]))
		artifact := res.EventsPath
		if artifact == "" {
			artifact = res.StdoutPath
		}
		out = append(out, Record{EvidenceID: eid, RunID: run.RunID, Provider: provider, Subject: subject, Result: status, SourceArtifact: artifact, GitState: fp.Git, ConfigFingerprint: fp.Config, ProviderFingerprint: providerFP, EnvironmentFingerprint: fp.Environment, Timestamp: time.Now().UTC(), Observations: cloneObservations(res.Observations)})
	}
	return out
}
func fromCheck(r domain.CheckResult) Status {
	if r.Flaky {
		return HumanReviewRequired
	}
	switch r.Status {
	case domain.CheckPass:
		return Proven
	case domain.CheckFail:
		return Failed
	case domain.CheckSkipped:
		return NotApplicable
	case domain.CheckTimeout, domain.CheckError, domain.CheckCancelled, domain.CheckBlocked:
		return Blocked
	default:
		return Unproven
	}
}
func ProviderFingerprintForCheck(c config.CheckConfig) string {
	h := sha256.New()
	fmt.Fprintln(h, strings.ToLower(strings.TrimSpace(c.Adapter)))
	fmt.Fprintln(h, c.Command.Executable)
	for _, a := range c.Command.Args {
		fmt.Fprintln(h, a)
	}
	fmt.Fprintln(h, c.Command.WorkingDir)
	return hex.EncodeToString(h.Sum(nil))
}
func ProviderMap(checks map[string]config.CheckConfig) map[string]string {
	out := make(map[string]string, len(checks))
	for id, c := range checks {
		out["check:"+id] = ProviderFingerprintForCheck(c)
	}
	return out
}

func ProviderFingerprintForCheckWithRuntime(c config.CheckConfig, executablePath, version, fileIdentity string) string {
	h := sha256.New()
	fmt.Fprintln(h, ProviderFingerprintForCheck(c))
	fmt.Fprintln(h, executablePath)
	fmt.Fprintln(h, version)
	fmt.Fprintln(h, fileIdentity)
	return hex.EncodeToString(h.Sum(nil))
}

func cloneObservations(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
