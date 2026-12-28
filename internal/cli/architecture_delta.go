package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/studio"
)

func (r *Runner) runArchitectureDelta(opts globalOptions, args []string) int {
	if opts.Lang != "" && opts.Help {
		opts.architectureHelp(r.deps.Stdout)
		return ExitOK
	}
	if opts.Lang == "fr" && opts.Format == "human" {
		opts.Format = "human-fr"
	}
	if len(args) > 0 && args[0] == "propose-upgrade" {
		return r.runPolicyUpgrade(opts, args[1:])
	}
	if len(args) > 0 && args[0] == "self-test" {
		if opts.Timings {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.architecture.self-test", "--timings only applies to pinned architecture comparisons"))
		}
		if opts.Help {
			fmt.Fprintln(r.deps.Stdout, "devdoctor architecture self-test : fixtures temporaires intégrées, aucun projet modifié")
			return ExitOK
		}
		if len(args) != 1 || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.architecture.self-test", "self-test does not accept a policy or reference"))
		}
		report, err := architecture.SelfTest(r.ctx())
		if err != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.architecture.self-test", "self-test could not complete", err))
		}
		status, code := "pass", ExitOK
		if !report.Passed {
			status, code = "failed", ExitCheckFailed
		}
		if opts.Format == "agent-json" {
			if err := json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "architecture.self-test", "status": status, "exit_code": code, "result": report}); err != nil {
				return ExitInternal
			}
		} else {
			if opts.Lang == "en" {
				fmt.Fprintf(r.deps.Stdout, "Engine self-test: %s — %d scenarios, %d findings before, %d during, %d after\n", status, len(report.Scenarios), report.Before, report.Injected, report.After)
				for _, s := range report.Scenarios {
					fmt.Fprintf(r.deps.Stdout, "  %t : %s\n", s.Detected, englishTrap(s.Name))
				}
				fmt.Fprintln(r.deps.Stdout, "Temporary fixtures only. No user project was modified or certified.")
				return code
			}
			if opts.Lang == "fr" {
				status = "réussi"
				if !report.Passed {
					status = "échec"
				}
			}
			fmt.Fprintf(r.deps.Stdout, "Autotest du moteur : %s — %d scénarios, %d anomalies avant, %d pendant, %d après\n", status, len(report.Scenarios), report.Before, report.Injected, report.After)
			for _, s := range report.Scenarios {
				if opts.Lang == "fr" {
					label := "OK"
					if !s.Detected {
						label = "ÉCHEC"
					}
					fmt.Fprintf(r.deps.Stdout, "  %s  %s\n", label, s.Name)
					continue
				}
				fmt.Fprintf(r.deps.Stdout, "  %t : %s\n", s.Detected, s.Name)
			}
			fmt.Fprintln(r.deps.Stdout, "Fixtures temporaires intégrées uniquement. Aucun projet utilisateur modifié ni certifié.")
		}
		return code
	}

	if len(args) > 0 && args[0] == "review-approved" {
		if opts.Help {
			fmt.Fprintln(r.deps.Stdout, "devdoctor --project PATH [--format agent-json] architecture review-approved MANIFESTE_JSON SHA256_APPROUVE")
			return ExitOK
		}
		if len(args) != 3 || opts.Base != "" || opts.Scope != "" || opts.Profile != "" {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.architecture.review-approved", opts.say("fichier d'approbation et empreinte requis", "approval manifest and digest required")))
		}
		base, policy, digest, e := studio.ApprovedArchitecture(opts.Project, args[1], args[2])
		if e != nil {
			return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.architecture.review-approved", opts.say("projet ou fichier d'approbation non vérifiable", "project or approval manifest could not be verified")))
		}
		opts.Base = base
		args = []string{"review", policy, digest}
	}
	// Review is the same pinned repair check, with a French human projection
	// and an optional owner-configured environment shortcut. Never derive pins
	// from the candidate directory or its HEAD.
	if len(args) > 0 && args[0] == "review" {
		if opts.Format == "human" && opts.Lang != "en" {
			opts.Format = "human-fr"
		}
		if opts.Help {
			fmt.Fprintln(r.deps.Stdout, "devdoctor [--project PATH] [--format agent-json] architecture review")
			fmt.Fprintln(r.deps.Stdout, "Utilise DEVDOCTOR_APPROVED_BASE, DEVDOCTOR_APPROVED_POLICY et DEVDOCTOR_APPROVED_POLICY_SHA256 définis dans un environnement de confiance.")
			fmt.Fprintln(r.deps.Stdout, "Ou fournir --base COMMIT architecture review POLICY SHA256 explicitement.")
			return ExitOK
		}
		if len(args) == 1 && opts.Base == "" {
			base, policy, digest := os.Getenv("DEVDOCTOR_APPROVED_BASE"), os.Getenv("DEVDOCTOR_APPROVED_POLICY"), os.Getenv("DEVDOCTOR_APPROVED_POLICY_SHA256")
			if base == "" || policy == "" || digest == "" {
				failure := apperr.New(apperr.CodeConfigInvalid, "cli.architecture.review", "approved baseline, policy and digest must be configured by the owner")
				apperr.WithDetail(failure, "diagnostic_code", "ARCH_REVIEW_PINS_MISSING")
				return r.fail(opts, failure)
			}
			// Require an absolute policy path in shortcut mode. An
			// explicit relative policy path can still be used with repair.
			if !filepath.IsAbs(policy) {
				failure := apperr.New(apperr.CodeConfigInvalid, "cli.architecture.review", "approved policy path must be absolute")
				apperr.WithDetail(failure, "diagnostic_code", "ARCH_REVIEW_POLICY_PATH")
				return r.fail(opts, failure)
			}
			opts.Base = base
			args = []string{"repair", policy, digest}
		} else {
			args = append([]string{"repair"}, args[1:]...)
		}
	}
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "Usage: devdoctor --project PATH --base FULL_COMMIT_SHA [--format agent-json] architecture {delta|repair|review} TRUSTED_POLICY_YAML POLICY_SHA256")
		fmt.Fprintln(r.deps.Stdout, "Compare full scans using the pinned policy; repair emits only new actionable findings. Use --timings for timings on stderr (JSON when --format agent-json).")
		return ExitOK
	}
	if len(args) != 3 || (args[0] != "delta" && args[0] != "repair") || opts.Base == "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.architecture.delta", "requires --base FULL_COMMIT_SHA architecture {delta|repair} POLICY POLICY_SHA256; no --scope or --profile"))
	}
	f, err := os.Open(args[1])
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.architecture.delta", "cannot open pinned policy", err))
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.architecture.delta", "policy must be a regular file up to 1 MiB"))
	}
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.architecture.delta", "cannot read pinned policy"))
	}
	ctx := r.deps.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Timings {
		var timings *architecture.ScanTimings
		ctx, timings = architecture.WithScanTimings(ctx)
		defer func() {
			timings.Finish()
			if opts.Format == "agent-json" {
				_ = json.NewEncoder(r.deps.Stderr).Encode(timings)
			} else {
				if opts.Lang == "en" {
					fmt.Fprintf(r.deps.Stderr, "Architecture scan: %.3f s total, %d baseline files, %d Git commands\n", timings.TotalMS/1000, timings.Counters["baseline_files_created"], timings.Counters["git_commands_prepared"])
				} else {
					printArchitectureTimings(r.deps.Stderr, timings)
				}
			}
		}()
	}
	report, err := architecture.PinnedDelta(ctx, opts.Project, opts.Base, data, args[2])
	if err != nil {
		d := architecture.DeltaDiagnostic(err)
		failure := apperr.Wrap(apperr.CodeConfigInvalid, "cli.architecture.delta", "architecture delta could not be verified", err)
		apperr.WithDetail(failure, "stage", d.Stage)
		apperr.WithDetail(failure, "diagnostic_code", d.Code)
		reason := d.Code + " (" + d.Stage + "): " + d.Reason
		if d.File != "" {
			apperr.WithDetail(failure, "file", d.File)
			reason += " File: " + d.File
		}
		apperr.WithDetail(failure, "reason", reason)
		return r.failArchitectureCoverage(opts, failure, d.Coverage)
	}
	status := "pass"
	code := ExitOK
	if len(report.New) > 0 {
		status = "failed"
		code = ExitCheckFailed
	}
	if opts.Lang != "" && opts.Format != "agent-json" {
		brief := architecture.Brief(report)
		fmt.Fprintf(r.deps.Stdout, "Git %s → %s | SHA256 %s\n", report.Base, report.Head, report.PolicySHA256)
		if opts.Lang == "en" {
			englishReview(r.deps.Stdout, brief)
		} else {
			printFrenchReview(r.deps.Stdout, brief)
		}
		return code
	}
	if args[0] == "repair" {
		brief := architecture.Brief(report)
		if opts.Format == "agent-json" {
			if err = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "architecture.repair", "status": status, "coverage_status": brief.Inventory.ScopeStatus, "exit_code": code, "result": brief}); err != nil {
				return ExitInternal
			}
		} else if opts.Format == "human-fr" {
			printFrenchReview(r.deps.Stdout, brief)
		} else {
			fmt.Fprintf(r.deps.Stdout, "Architecture repair: %s | checked=%d existing=%d new=%d resolved=%d\n", status, brief.CheckedFiles, brief.ExistingCount, brief.NewCount, brief.ResolvedCount)
			fmt.Fprintf(r.deps.Stdout, "Base=%s head=%s policy_sha256=%s\n", brief.Base, brief.Head, brief.PolicySHA256)
			fmt.Fprintf(r.deps.Stdout, "Coverage=%s; analyzed=%d/%d recognized sources, unclassified=%d, unsupported=%d, excluded=%d, limited=%d\n", brief.Inventory.ScopeStatus, brief.Inventory.CheckedFiles, brief.Inventory.SourceFiles, brief.Inventory.UnclassifiedFiles, brief.Inventory.UnsupportedFiles, brief.Inventory.ExcludedFiles, brief.Inventory.LimitedFiles)
			for _, a := range brief.Actions {
				if brief.Coverage != nil && a.Code == "ARCH_COVERAGE_UNCLASSIFIED" {
					continue
				}
				fmt.Fprintf(r.deps.Stdout, "[NEW] %s %q:%d from=%q to=%q import=%q\n  %s\n", a.Code, a.File, a.Line, a.From, a.To, a.Import, a.Correction)
			}
			printCoverageDiagnostics(r.deps.Stdout, brief.Coverage)
			printPolicyAdvisories(r.deps.Stdout, brief.Advisories)
			for _, a := range brief.Warnings {
				fmt.Fprintf(r.deps.Stdout, "[WARNING] %s %q:%d\n  %s\n", a.Code, a.File, a.Line, a.Correction)
			}
			for _, step := range brief.Verification {
				fmt.Fprintln(r.deps.Stdout, step)
			}
		}
		return code
	}
	if opts.Format == "agent-json" {
		if err = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 2, "command": "architecture.delta", "status": status, "coverage_status": report.Current.Inventory.ScopeStatus, "exit_code": code, "result": report}); err != nil {
			return ExitInternal
		}
	} else {
		fmt.Fprintf(r.deps.Stdout, "Architecture delta: %s | existing=%d new=%d resolved=%d baseline_checked=%d current_checked=%d\n", status, len(report.Existing), len(report.New), len(report.Resolved), report.Baseline.CheckedFiles, report.Current.CheckedFiles)
		fmt.Fprintf(r.deps.Stdout, "Base=%s head=%s policy_sha256=%s\n", report.Base, report.Head, report.PolicySHA256)
		fmt.Fprintf(r.deps.Stdout, "Coverage=%s; analyzed=%d/%d recognized sources, unclassified=%d, unsupported=%d, excluded=%d, limited=%d\n", report.Current.Inventory.ScopeStatus, report.Current.Inventory.CheckedFiles, report.Current.Inventory.SourceFiles, report.Current.Inventory.UnclassifiedFiles, report.Current.Inventory.UnsupportedFiles, report.Current.Inventory.ExcludedFiles, report.Current.Inventory.LimitedFiles)
		for _, f := range report.Current.Findings {
			if f.Severity == "warning" {
				fmt.Fprintf(r.deps.Stdout, "[WARNING] %s %q:%d %s\n", f.Code, f.File, f.Line, f.Message)
			}
		}
		for _, f := range report.New {
			if report.Coverage != nil && f.Code == "ARCH_COVERAGE_UNCLASSIFIED" {
				continue
			}
			fmt.Fprintf(r.deps.Stdout, "[NEW] %s %s:%d %s %s\n", f.Code, f.File, f.Line, f.Import, f.Message)
		}
		printCoverageDiagnostics(r.deps.Stdout, report.Coverage)
		printPolicyAdvisories(r.deps.Stdout, report.Advisories)
	}
	return code
}
