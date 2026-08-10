package remediation

import (
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
)

// Recipe is deliberately advisory. DevDoctor Premium never edits audited source
// code as part of a remediation recipe; it only provides deterministic next
// actions that can be reproduced and independently verified.
type Recipe struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Provider        string   `json:"provider"`
	Code            string   `json:"code,omitempty"`
	Explanation     string   `json:"explanation"`
	Actions         []string `json:"actions"`
	Verification    []string `json:"verification"`
	AutomaticChange bool     `json:"automatic_change"`
}

type Match struct {
	Diagnostic diagnostics.Diagnostic `json:"diagnostic"`
	Recipe     Recipe                 `json:"recipe"`
	MatchedBy  string                 `json:"matched_by"`
}

var recipes = []Recipe{
	{ID: "typescript-compiler-error", Title: "Resolve a TypeScript compiler diagnostic", Provider: "typescript", Explanation: "The TypeScript compiler produced a structured diagnostic. Fix the reported type or contract at the referenced location; DevDoctor does not guess a semantic code change.", Actions: []string{"Open the referenced file/line and inspect the exact compiler diagnostic", "Prefer correcting the type contract over suppressing the diagnostic", "Do not add @ts-ignore unless an explicit project policy permits it"}, Verification: []string{"Re-run the same TypeScript check", "Confirm the issue fingerprint is absent", "Run impacted tests"}},
	{ID: "eslint-diagnostic", Title: "Resolve an ESLint rule violation", Provider: "eslint", Explanation: "ESLint reported a rule violation. Follow the rule documentation and preserve existing project policy.", Actions: []string{"Inspect the reported rule id and source location", "Fix the source instead of disabling the rule unless a documented waiver exists"}, Verification: []string{"Re-run ESLint", "Run impacted tests"}},
	{ID: "semgrep-finding", Title: "Review a Semgrep security/static-analysis finding", Provider: "semgrep", Explanation: "Semgrep matched a configured rule. Treat severity and rule metadata as evidence; do not automatically rewrite security-sensitive code.", Actions: []string{"Inspect the matched code and rule metadata", "Determine whether the finding is true positive or requires a documented waiver", "If code changes, add or update a regression test"}, Verification: []string{"Re-run Semgrep with the same ruleset", "Ensure waiver, if any, is explicit and non-expired"}},
	{ID: "gitleaks-secret", Title: "Remove and rotate an exposed secret", Provider: "gitleaks", Explanation: "Gitleaks indicates potential secret material. Removing the text alone may not be sufficient if the secret was committed or shared.", Actions: []string{"Remove the secret from source/configuration", "Rotate or revoke the credential when exposure is plausible", "Move secret delivery to environment/secret manager", "Assess Git history before rewriting it; do not rewrite shared history automatically"}, Verification: []string{"Re-run Gitleaks", "Verify the replacement credential is not committed"}},
	{ID: "trivy-vulnerability", Title: "Address a Trivy vulnerability finding", Provider: "trivy", Explanation: "Trivy reported a vulnerability or misconfiguration. Upgrade or mitigate only after confirming the affected component and fixed version.", Actions: []string{"Identify the exact package/image and vulnerability id", "Prefer the smallest supported dependency/base-image upgrade", "Document accepted risk if no safe fix exists"}, Verification: []string{"Re-run Trivy", "Run build and regression tests"}},
	{ID: "playwright-failure", Title: "Reproduce a Playwright end-to-end failure", Provider: "playwright", Explanation: "An end-to-end scenario failed. Preserve trace/screenshot/video evidence when available and distinguish product failure from environment instability.", Actions: []string{"Re-run the failing test in isolation", "Inspect trace and browser console/network errors", "Check whether the failure reproduces under the same environment fingerprint"}, Verification: []string{"Run the failing scenario repeatedly", "Run the impacted E2E shard"}},
	{ID: "k6-regression", Title: "Investigate a k6 performance regression", Provider: "k6", Explanation: "A k6 threshold or metric regressed. Compare against a versioned baseline and confirm test-environment parity before attributing cause.", Actions: []string{"Compare P50/P95/P99 and error rate to baseline", "Check environment and dataset parity", "Profile the affected service only after reproducing the regression"}, Verification: []string{"Re-run the same k6 scenario", "Record a new baseline only after an intentional accepted change"}},
	{ID: "database-risk", Title: "Review a risky SQL migration", Provider: "database-risk", Explanation: "Static migration analysis found a potentially destructive, locking, or privilege-sensitive statement.", Actions: []string{"Review the exact SQL statement and affected table/index", "Plan rollback/backup and production locking strategy", "Use a representative test database before production"}, Verification: []string{"Re-run database risk analysis", "Run Database Doctor read-only inspection after applying the migration in a safe environment"}},
}

func List() []Recipe {
	out := append([]Recipe(nil), recipes...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func For(d diagnostics.Diagnostic) Match {
	provider := strings.ToLower(strings.TrimSpace(d.Provider))
	code := strings.ToLower(strings.TrimSpace(d.Code))
	for _, r := range recipes {
		if provider != r.Provider {
			continue
		}
		if r.Code != "" && strings.ToLower(r.Code) != code {
			continue
		}
		return Match{Diagnostic: d, Recipe: r, MatchedBy: "provider"}
	}
	fallback := Recipe{ID: "generic-diagnostic", Title: "Reproduce and verify the diagnostic", Provider: provider, Code: d.Code, Explanation: "No provider-specific deterministic recipe is registered. Preserve the diagnostic as evidence and reproduce it before changing source code.", Actions: []string{"Re-run the originating check", "Inspect the referenced artifact/file/line", "Make the smallest justified correction"}, Verification: []string{"Re-run the originating check", "Run impacted tests"}}
	return Match{Diagnostic: d, Recipe: fallback, MatchedBy: "fallback"}
}
