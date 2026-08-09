package adapters

import (
	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

func Builtins() []Adapter {
	testParser := func(provider string) func([]byte, []byte, domain.CheckResult) ([]diagnostics.Diagnostic, error) {
		return func(a, b []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
			return parseTestJSON(provider, a, b, r)
		}
	}
	d := func(formats []string, capabilities []string, timeout string, retry bool, sensitive ...string) Descriptor {
		return Descriptor{MachineFormats: formats, Capabilities: capabilities, RecommendedTimeout: timeout, RetrySafe: retry, SensitiveData: sensitive}
	}
	return []Adapter{
		baseAdapter{id: "generic", descriptor: d([]string{"stdout", "stderr"}, []string{"execute"}, "10m", false), parser: parseGeneric},
		baseAdapter{id: "typescript", executables: []string{"tsc"}, descriptor: d([]string{"text-diagnostics"}, []string{"typecheck"}, "10m", false), parser: parseTypeScript},
		baseAdapter{id: "eslint", executables: []string{"eslint"}, descriptor: d([]string{"json"}, []string{"lint"}, "10m", false), parser: parseESLint},
		baseAdapter{id: "vitest", executables: []string{"vitest"}, descriptor: d([]string{"json", "junit"}, []string{"test"}, "20m", false), parser: testParser("vitest")},
		baseAdapter{id: "jest", executables: []string{"jest"}, descriptor: d([]string{"json", "junit"}, []string{"test"}, "20m", false), parser: testParser("jest")},
		baseAdapter{id: "test", descriptor: d([]string{"json", "junit"}, []string{"test"}, "20m", false), parser: testParser("test")},
		baseAdapter{id: "playwright", executables: []string{"playwright"}, descriptor: d([]string{"json", "junit"}, []string{"e2e"}, "30m", false), parser: testParser("playwright")},
		baseAdapter{id: "k6", executables: []string{"k6"}, versionArgs: []string{"version"}, descriptor: d([]string{"summary-json"}, []string{"performance", "load"}, "30m", false), parser: parseK6, observer: observeK6},
		baseAdapter{id: "semgrep", executables: []string{"semgrep"}, descriptor: d([]string{"json", "sarif"}, []string{"static-analysis", "security"}, "20m", false), parser: parseSemgrep},
		baseAdapter{id: "gitleaks", executables: []string{"gitleaks"}, versionArgs: []string{"version"}, descriptor: d([]string{"json", "sarif"}, []string{"secret-scan"}, "10m", false, "secrets"), parser: parseGitleaks},
		baseAdapter{id: "trivy", executables: []string{"trivy"}, descriptor: d([]string{"json", "sarif"}, []string{"vulnerability", "config", "image"}, "30m", true), parser: parseTrivy},
		baseAdapter{id: "docker", executables: []string{"docker"}, descriptor: d([]string{"json", "stdout", "stderr"}, []string{"build", "service", "readiness"}, "30m", false, "registry-credentials"), parser: parseDocker},
		baseAdapter{id: "postgresql", executables: []string{"psql"}, descriptor: d([]string{"tsv", "sql-catalog"}, []string{"database-structure", "readiness"}, "10m", false, "database-credentials"), parser: parseGeneric},
		baseAdapter{id: "github-actions", executables: []string{"gh"}, descriptor: d([]string{"json"}, []string{"ci", "workflow-status"}, "10m", true, "github-token"), parser: parseGitHubActions},
		baseAdapter{id: "redis", executables: []string{"redis-cli"}, descriptor: d([]string{"text"}, []string{"readiness", "config"}, "2m", true, "redis-credentials"), parser: parseGeneric},
		baseAdapter{id: "npm", executables: []string{"npm"}, descriptor: d([]string{"json", "text"}, []string{"dependencies", "version"}, "10m", true), parser: parseGeneric},
		baseAdapter{id: "pnpm", executables: []string{"pnpm"}, descriptor: d([]string{"json", "text"}, []string{"dependencies", "version"}, "10m", true), parser: parseGeneric},
	}
}
