package adapters

import (
	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

func Builtins() []Adapter {
	sarifParser := func(provider string) func([]byte, []byte, domain.CheckResult) ([]diagnostics.Diagnostic, error) {
		return func(a, b []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
			return parseSARIF(provider, a, b, r)
		}
	}
	testParser := func(provider string) func([]byte, []byte, domain.CheckResult) ([]diagnostics.Diagnostic, error) {
		return func(a, b []byte, r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
			return parseTestJSON(provider, a, b, r)
		}
	}
	return []Adapter{
		baseAdapter{id: "generic", parser: parseGeneric},
		baseAdapter{id: "typescript", executables: []string{"tsc"}, parser: parseTypeScript},
		baseAdapter{id: "eslint", executables: []string{"eslint"}, parser: parseESLint},
		baseAdapter{id: "vitest", executables: []string{"vitest"}, parser: testParser("vitest")},
		baseAdapter{id: "jest", executables: []string{"jest"}, parser: testParser("jest")},
		baseAdapter{id: "test", parser: testParser("test")},
		baseAdapter{id: "playwright", executables: []string{"playwright"}, parser: testParser("playwright")},
		baseAdapter{id: "k6", executables: []string{"k6"}, parser: parseK6},
		baseAdapter{id: "semgrep", executables: []string{"semgrep"}, parser: sarifParser("semgrep")},
		baseAdapter{id: "gitleaks", executables: []string{"gitleaks"}, parser: sarifParser("gitleaks")},
		baseAdapter{id: "trivy", executables: []string{"trivy"}, parser: sarifParser("trivy")},
		baseAdapter{id: "docker", executables: []string{"docker"}, parser: parseDocker},
	}
}
