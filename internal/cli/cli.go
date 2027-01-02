package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/adapters"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/certify"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/change"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/database"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/evidence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/identity"
	inspectengine "github.com/DANIELKIKUNDA/DevDoctor/internal/inspect"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/application"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/logging"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/ports"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/preflight"
	reportpkg "github.com/DANIELKIKUNDA/DevDoctor/internal/report"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/runner"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/security"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/studio"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/version"
)

type Dependencies struct {
	Context context.Context
	FS      ports.FileSystem
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Licence *application.Service // nil: no licence rule
}

type globalOptions struct {
	Lang            string
	Project         string
	ProjectExplicit bool
	Profile         string
	Base            string
	Timings         bool
	Scope           string
	Format          string
	ReportKind      string
	Verbose         bool
	Help            bool
}

type Runner struct {
	deps Dependencies
}

func New(deps Dependencies) *Runner {
	return &Runner{deps: deps}
}

func (r *Runner) Run(args []string) int {
	if len(args) == 1 && args[0] == "--version" {
		args = []string{"version"}
	}
	opts, commandArgs, err := parseGlobalOptions(args)
	if err != nil {
		return r.fail(opts, err)
	}
	if len(commandArgs) == 0 {
		if opts.Help {
			opts.rootHelp(r.deps.Stdout)
			return ExitOK
		}
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli", "a command is required; use --help for usage"))
	}

	if opts.Timings && commandArgs[0] != "architecture" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli", "--timings is available for architecture delta, repair or review"))
	}
	if opts.Lang == "fr" && opts.Help && frenchHelp(r.deps.Stdout, commandArgs[0]) {
		return ExitOK
	}
	if r.needsLicence(commandArgs[0], opts) {
		if err := r.licensed(); err != nil {
			return r.guardError(opts, err, ExitConfiguration)
		}
	}
	switch commandArgs[0] {
	case "licence":
		return r.runLicence(opts, commandArgs[1:])
	case "blueprint":
		return studio.Blueprint(studio.WithLanguage(r.deps.Context, opts.Lang), opts.Project, opts.ProjectExplicit, commandArgs[1:], r.deps.Stdout, r.deps.Stderr)
	case "help":
		opts.rootHelp(r.deps.Stdout)
		return ExitOK
	case "version":
		if opts.Help {
			printVersionHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) != 1 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.version", "version does not accept positional arguments"))
		}
		return r.runVersion(opts)
	case "config":
		if opts.Help && len(commandArgs) == 1 {
			printConfigHelp(r.deps.Stdout)
			return ExitOK
		}
		return r.runConfig(opts, commandArgs[1:])
	case "run":
		if opts.Help {
			printRunHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) != 1 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.run", "run does not accept positional arguments"))
		}
		return r.runChecks(opts, "")
	case "discover":
		return r.runDiscover(opts, commandArgs[1:])
	case "init":
		return r.runPremiumInit(opts, commandArgs[1:])
	case "impact":
		return r.runImpact(opts, commandArgs[1:])
	case "smart-run":
		return r.runSmart(opts, commandArgs[1:])
	case "cache":
		return r.runCache(opts, commandArgs[1:])
	case "ci":
		return r.runCI(opts, commandArgs[1:])
	case "supply-chain":
		return r.runSupplyChain(opts, commandArgs[1:])
	case "flaky":
		return r.runFlaky(opts, commandArgs[1:])
	case "performance":
		return r.runPerformance(opts, commandArgs[1:])
	case "health":
		return r.runHealth(opts, commandArgs[1:])
	case "dashboard":
		return r.runDashboard(opts, commandArgs[1:])
	case "handoff":
		return r.runHandoff(opts, commandArgs[1:])
	case "policy":
		return r.runPolicy(opts, commandArgs[1:])
	case "sandbox":
		return r.runSandbox(opts, commandArgs[1:])
	case "watch":
		return r.runWatch(opts, commandArgs[1:])
	case "release":
		return r.runRelease(opts, commandArgs[1:])
	case "status":
		return r.runMaturity(opts, commandArgs[1:])
	case "update":
		return r.runUpdate(opts, commandArgs[1:])
	case "db":
		return r.runDBPremium(opts, commandArgs[1:])
	case "remedy":
		return r.runRemedy(opts, commandArgs[1:])
	case "resume":
		if opts.Help {
			printResumeHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) != 2 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.resume", "resume requires exactly one run id"))
		}
		return r.runChecks(opts, commandArgs[1])
	case "diagnose":
		if opts.Help {
			printDiagnoseHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) != 2 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.diagnose", "diagnose requires exactly one issue id"))
		}
		return r.runDiagnose(opts, commandArgs[1])
	case "preflight":
		if opts.Help {
			printPreflightHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) != 1 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.preflight", "preflight does not accept positional arguments"))
		}
		return r.runPreflight(opts)
	case "home":
		return r.runHome(opts, commandArgs[1:])
	case "guard":
		return r.runGuard(opts, commandArgs[1:])
	case "gate":
		return r.runGate(opts, commandArgs[1:])
	case "workflow":
		return r.runWorkflow(opts, commandArgs[1:])
	case "studio-desktop":
		return r.runStudioDesktop(opts, commandArgs[1:])
	case "studio-setup":
		return r.runStudioSetup(opts, commandArgs[1:])
	case "studio-open":
		return r.runStudioOpen(opts, commandArgs[1:])
	case "studio":
		return r.runStudio(opts, commandArgs[1:])
	case "audit":
		return r.runAudit(opts, commandArgs[1:])
	case "architecture":
		return r.runArchitectureDelta(opts, commandArgs[1:])
	case "check":
		if opts.Help {
			printCheckHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) != 1 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.check", "check does not accept positional arguments"))
		}
		return r.runChangeCheck(opts)
	case "inspect":
		if opts.Help {
			printInspectHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) > 2 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.inspect", "inspect accepts optional 'database' only"))
		}
		if len(commandArgs) == 2 && commandArgs[1] != "database" {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.inspect", "unknown inspect target"))
		}
		if len(commandArgs) == 2 {
			return r.runInspectDatabase(opts)
		}
		return r.runInspectRepository(opts)
	case "certify":
		if opts.Help {
			printCertifyHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) != 1 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.certify", "certify does not accept positional arguments"))
		}
		return r.runCertify(opts)
	case "report":
		if opts.Help {
			printReportHelp(r.deps.Stdout)
			return ExitOK
		}
		if len(commandArgs) > 2 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.report", "report accepts at most one run id"))
		}
		runID := ""
		if len(commandArgs) == 2 {
			runID = commandArgs[1]
		}
		return r.runReport(opts, runID)
	default:
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli", fmt.Sprintf("unknown command %q", commandArgs[0])))
	}
}

func (r *Runner) runVersion(opts globalOptions) int {
	info := version.Current()
	if opts.Format == "agent-json" {
		payload := map[string]any{
			"schema_version": 1,
			"command":        "version",
			"status":         "pass",
			"version":        info.Version,
			"commit":         info.Commit,
			"build_date":     info.Date,
		}
		return writeJSON(r.deps.Stdout, payload)
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("DevDoctor %s (révision %s, compilation %s)\n", "DevDoctor %s (commit %s, built %s)\n"), info.Version, info.Commit, info.Date)
	return ExitOK
}

func (r *Runner) runConfig(opts globalOptions, args []string) int {
	if len(args) == 0 {
		if opts.Help {
			printConfigHelp(r.deps.Stdout)
			return ExitOK
		}
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.config", "config subcommand is required; available: validate"))
	}
	if args[0] != "validate" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.config", fmt.Sprintf("unknown config subcommand %q", args[0])))
	}
	if len(args) != 1 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.config.validate", "config validate does not accept positional arguments"))
	}
	if opts.Help {
		printConfigValidateHelp(r.deps.Stdout)
		return ExitOK
	}

	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	if err := validateConfiguredAdapters(resolved.Config.Checks); err != nil {
		return r.fail(opts, err)
	}
	if err := validateResolvedPolicies(r.deps.FS, resolved); err != nil {
		return r.fail(opts, err)
	}
	if opts.Verbose {
		logger := logging.New(r.deps.Stderr, logging.Options{Level: "debug", Format: resolved.Config.Logging.Format})
		logger.Debug("configuration validated",
			"project_id", resolved.Config.Project.ID,
			"profile", resolved.Profile,
			"config", resolved.ConfigPath,
		)
	}

	if opts.Format == "agent-json" {
		checkIDs := make([]string, 0, len(resolved.Config.Checks))
		for id := range resolved.Config.Checks {
			checkIDs = append(checkIDs, id)
		}
		sort.Strings(checkIDs)
		payload := map[string]any{
			"schema_version": 1,
			"command":        "config.validate",
			"status":         "pass",
			"config_version": resolved.Config.Version,
			"project": map[string]any{
				"id":   resolved.Config.Project.ID,
				"name": resolved.Config.Project.Name,
				"root": resolved.Root,
			},
			"profile":         resolved.Profile,
			"max_parallel":    resolved.MaxParallel,
			"resource_limits": resolved.ResourceLimits,
			"check_count":     len(checkIDs),
			"check_ids":       checkIDs,
		}
		return writeJSON(r.deps.Stdout, payload)
	}

	profile := resolved.Profile
	if profile == "" {
		profile = "(none)"
	}
	fmt.Fprintln(r.deps.Stdout, opts.say("Configuration DevDoctor valide", "DevDoctor configuration: VALID"))
	fmt.Fprintf(r.deps.Stdout, opts.say("Projet · %s (%s)\n", "Project: %s (%s)\n"), resolved.Config.Project.Name, resolved.Config.Project.ID)
	fmt.Fprintf(r.deps.Stdout, opts.say("Schéma · %d\n", "Schema: %d\n"), resolved.Config.Version)
	fmt.Fprintf(r.deps.Stdout, opts.say("Profil · %s\n", "Profile: %s\n"), profile)
	fmt.Fprintf(r.deps.Stdout, opts.say("Contrôles déclarés · %d\n", "Checks declared: %d\n"), len(resolved.Config.Checks))
	fmt.Fprintf(r.deps.Stdout, opts.say("Dossier de suivi · %s\n", "State directory: %s\n"), resolved.StateDir)
	return ExitOK
}

func (r *Runner) runChecks(opts globalOptions, resumeID string) int {
	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	if err := validateConfiguredAdapters(resolved.Config.Checks); err != nil {
		return r.fail(opts, err)
	}
	if err := validateResolvedPolicies(r.deps.FS, resolved); err != nil {
		return r.fail(opts, err)
	}
	ctx := r.deps.Context
	if ctx == nil {
		ctx = context.Background()
	}

	runID := resumeID
	if runID == "" {
		runID, err = identity.NewRunID(time.Now())
		if err != nil {
			return r.fail(opts, err)
		}
	}
	artifactRoot := filepath.Join(resolved.StateDir, "runs", runID)

	preflightSnapshot := preflight.Run(ctx, resolved.Root, resolved.StateDir, resolved.Config.Preflight, resolved.Profile)
	if err := preflight.Save(resolved.StateDir, runID, preflightSnapshot); err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.run", "cannot persist preflight snapshot", err))
	}
	if !preflightSnapshot.Ready {
		if opts.Format == "agent-json" {
			_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "run", "run_id": runID, "status": "blocked", "reason": "preflight_failed", "preflight": preflightSnapshot})
		} else {
			fmt.Fprintf(r.deps.Stdout, opts.say("Exécution DevDoctor %s BLOQUÉE par les prérequis\n", "DevDoctor run %s BLOCKED by preflight\n"), runID)
			for _, c := range preflightSnapshot.Checks {
				if c.Status == preflight.StatusFail {
					fmt.Fprintf(r.deps.Stdout, "  %s: %s\n", c.ID, c.Message)
				}
			}
		}
		return ExitBlocked
	}

	currentFP, err := currentFingerprints(ctx, resolved, preflightSnapshot.Fingerprint)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.run", "cannot fingerprint current state", err))
	}

	sink := scheduler.FileSink{StateDir: resolved.StateDir}
	sch := scheduler.Scheduler{Executor: runner.New(), MaxParallel: resolved.MaxParallel, ResourceLimits: resolved.ResourceLimits, Sink: sink}
	var state scheduler.RunState
	if resumeID == "" {
		state, err = sch.Run(ctx, runID, resolved.Root, artifactRoot, resolved.Config.Checks)
	} else {
		persisted, loadErr := sink.LoadRun(runID)
		if loadErr != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.resume", "cannot load persisted run", loadErr))
		}
		previousEvidence, evidenceErr := (evidence.Store{StateDir: resolved.StateDir}).LoadRun(runID)
		fresh := map[string]bool{}
		if evidenceErr == nil {
			for _, ev := range previousEvidence {
				if ev.Fresh(currentFP) && ev.Result == evidence.Proven {
					fresh[ev.Subject] = true
				}
			}
		}
		for id, result := range persisted.Checks {
			if (result.Status == domain.CheckPass || result.Status == domain.CheckSkipped) && !fresh["check:"+id] {
				persisted.Checks[id] = domain.CheckResult{CheckID: id, Status: domain.CheckPending}
			}
		}
		state, err = sch.Resume(ctx, resolved.Root, artifactRoot, resolved.Config.Checks, persisted)
	}
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.run", "execution engine failed", err))
	}

	registry := adapters.NewRegistry()
	issues, observations, parseErrs := adapters.ParseRun(registry, resolved.Config.Checks, state.Checks)
	for id, values := range observations {
		result := state.Checks[id]
		result.Observations = values
		state.Checks[id] = result
	}
	if len(observations) > 0 {
		if err := sink.SaveRun(state); err != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.run", "cannot persist provider observations", err))
		}
	}
	redactor := redactorFor(resolved)
	issues = redactDiagnostics(redactor, issues)
	if opts.Verbose {
		for _, pe := range parseErrs {
			fmt.Fprintf(r.deps.Stderr, opts.say("Avertissement d’analyse · %v\n", "Diagnostic parser warning: %v\n"), pe)
		}
	}

	// Bind evidence to the final source/config state after all checks. A check that
	// modified the controlled project cannot accidentally certify the pre-run state.
	finalFP, fpErr := currentFingerprints(ctx, resolved, preflightSnapshot.Fingerprint)
	if fpErr != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.run", "cannot fingerprint final state", fpErr))
	}
	records := evidence.FromRun(state, resolved.Config.Checks, finalFP)
	issues = bindDiagnosticEvidence(issues, records)

	// Parsers see original tool output first; only completed artifacts are then
	// sanitized before long-term retention and before diagnostics are persisted.
	if err := redactRunArtifacts(redactor, state); err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.run", "cannot redact run artifacts", err))
	}
	if err := (diagnostics.Store{StateDir: resolved.StateDir}).Save(state.RunID, issues); err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.run", "cannot persist diagnostics", err))
	}
	if err := (evidence.Store{StateDir: resolved.StateDir}).SaveRun(state.RunID, records); err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.run", "cannot persist evidence", err))
	}
	bundle, err := reportpkg.Generate(resolved.StateDir, state.RunID, redactor)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.run", "cannot generate run reports", err))
	}
	if err := reportpkg.Save(resolved.StateDir, bundle); err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.run", "cannot persist run reports", err))
	}
	return r.renderRun(opts, state, issues, records, bundle.Agent)
}

func currentFingerprints(ctx context.Context, resolved config.Resolved, environmentFingerprint string) (evidence.Fingerprints, error) {
	gitFP, err := evidence.GitFingerprint(ctx, resolved.Root, resolved.StateDir)
	if err != nil {
		return evidence.Fingerprints{}, err
	}
	extra := []string{resolved.PolicyPaths.Architecture, resolved.PolicyPaths.Quality, resolved.PolicyPaths.Certification}
	configFP, err := evidence.ConfigFingerprint(resolved.Root, extra...)
	if err != nil {
		return evidence.Fingerprints{}, err
	}
	providers := providerRuntimeFingerprints(ctx, resolved.Config.Checks)
	return evidence.Fingerprints{Git: gitFP, Config: configFP, Environment: environmentFingerprint, Providers: providers}, nil
}

func (r *Runner) renderRun(opts globalOptions, state scheduler.RunState, issues []diagnostics.Diagnostic, records []evidence.Record, agentReport reportpkg.AgentReport) int {
	counts := map[domain.CheckStatus]int{}
	ids := make([]string, 0, len(state.Checks))
	for id, result := range state.Checks {
		ids = append(ids, id)
		counts[result.Status]++
	}
	sort.Strings(ids)
	exit := exitCodeForRun(state.Checks)
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(agentReport)
		return exit
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Exécution DevDoctor %s\n", "DevDoctor run %s\n"), state.RunID)
	for _, id := range ids {
		res := state.Checks[id]
		fmt.Fprintf(r.deps.Stdout, opts.say("%-24s %-22s essais=%d\n", "%-24s %-22s attempts=%d\n"), id, res.Status, res.Attempts)
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Bilan · réussis=%d échecs=%d délais dépassés=%d erreurs=%d bloqués=%d ignorés=%d anomalies=%d preuves=%d\n", "Summary: pass=%d fail=%d timeout=%d error=%d blocked=%d skipped=%d issues=%d evidence=%d\n"), counts[domain.CheckPass], counts[domain.CheckFail], counts[domain.CheckTimeout], counts[domain.CheckError], counts[domain.CheckBlocked], counts[domain.CheckSkipped], len(issues), len(records))
	for _, d := range issues {
		fmt.Fprintf(r.deps.Stdout, "  %s %s %s:%d %s\n", d.IssueID, d.Code, d.File, d.Line, d.Message)
	}
	return exit
}

func exitCodeForRun(results map[string]domain.CheckResult) int {
	hasBlocked, hasFail, hasTimeout, hasError, hasCancelled := false, false, false, false, false
	for _, result := range results {
		switch result.Status {
		case domain.CheckBlocked:
			hasBlocked = true
		case domain.CheckFail:
			hasFail = true
		case domain.CheckTimeout:
			hasTimeout = true
		case domain.CheckError:
			hasError = true
		case domain.CheckCancelled:
			hasCancelled = true
		}
	}
	switch {
	case hasCancelled:
		return ExitCancelled
	case hasError:
		return ExitExecutionError
	case hasTimeout:
		return ExitTimeout
	case hasFail:
		return ExitCheckFailed
	case hasBlocked:
		return ExitBlocked
	default:
		return ExitOK
	}
}

func (r *Runner) runCertify(opts globalOptions) int {
	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	if err := validateResolvedPolicies(r.deps.FS, resolved); err != nil {
		return r.fail(opts, err)
	}
	if strings.TrimSpace(resolved.PolicyPaths.Certification) == "" {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.certify", "policies.certification is required"))
	}
	policy, err := config.LoadCertificationPolicy(resolved.PolicyPaths.Certification)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.certify", "certification policy invalid", err))
	}
	ctx := r.deps.Context
	if ctx == nil {
		ctx = context.Background()
	}
	snapshot := preflight.Run(ctx, resolved.Root, resolved.StateDir, resolved.Config.Preflight, resolved.Profile)
	if !snapshot.Ready {
		if opts.Format == "agent-json" {
			_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "certify", "status": "blocked", "preflight": snapshot})
		} else {
			fmt.Fprintln(r.deps.Stdout, opts.say("Certification BLOQUÉE · prérequis non réunis", "Certification BLOCKED: preflight is not ready"))
		}
		return ExitBlocked
	}
	fp, err := currentFingerprints(ctx, resolved, snapshot.Fingerprint)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.certify", "cannot fingerprint current state", err))
	}
	latest, err := (evidence.Store{StateDir: resolved.StateDir}).LatestBySubject()
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.certify", "cannot read evidence ledger", err))
	}
	result := certify.Evaluate(policy, latest, fp)
	if err := (certify.Store{StateDir: resolved.StateDir}).Save(result); err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.certify", "cannot persist certification", err))
	}
	if runID, latestErr := reportpkg.LatestRunID(resolved.StateDir); latestErr == nil {
		bundle, reportErr := reportpkg.Generate(resolved.StateDir, runID, redactorFor(resolved))
		if reportErr != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.certify", "cannot refresh certification report", reportErr))
		}
		if reportErr = reportpkg.Save(resolved.StateDir, bundle); reportErr != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.certify", "cannot persist certification report", reportErr))
		}
	}
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "certify", "status": strings.ToLower(result.Verdict), "certification": result})
		if result.Verdict == "CERTIFIED" {
			return ExitOK
		}
		return ExitNotCertified
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Certification %s: %s\nEmpreinte · %s\n", "Certification %s: %s\nFingerprint: %s\n"), result.CertificationID, result.Verdict, result.Fingerprint)
	for _, c := range result.Claims {
		fmt.Fprintf(r.deps.Stdout, opts.say("%-24s %-22s bloquant=%t %s\n", "%-24s %-22s blocking=%t %s\n"), c.ClaimID, c.Status, c.Blocking, strings.Join(c.Reasons, "; "))
	}
	if result.Verdict == "CERTIFIED" {
		return ExitOK
	}
	return ExitNotCertified
}

func (r *Runner) runInspectRepository(opts globalOptions) int {
	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	report, err := inspectengine.Repository(resolved.Root)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.inspect", "repository inspection failed", err))
	}
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "inspect", "status": "pass", "repository": report})
		return ExitOK
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Dépôt · fichiers=%d tests=%d configurations=%d\n", "Repository: files=%d tests=%d configs=%d\n"), report.FileCount, report.TestFileCount, report.ConfigFileCount)
	for _, t := range report.Technologies {
		fmt.Fprintf(r.deps.Stdout, opts.say("Technologie · %-20s preuves=%v\n", "Technology: %-20s evidence=%v\n"), t.Name, t.Evidence)
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Modules: %d fichiers Docker · %d procédures CI · %d\n", "Modules: %d Docker files: %d CI workflows: %d\n"), len(report.Modules), len(report.DockerFiles), len(report.CIWorkflows))
	return ExitOK
}

func (r *Runner) runInspectDatabase(opts globalOptions) int {
	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	ctx := r.deps.Context
	if ctx == nil {
		ctx = context.Background()
	}
	report, err := (database.Doctor{Config: resolved.Config.Database, Root: resolved.Root}).Inspect(ctx)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.inspect.database", "database inspection failed", err))
	}
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "inspect.database", "status": "pass", "database": report})
		return ExitOK
	}
	if !report.Enabled {
		fmt.Fprintln(r.deps.Stdout, opts.say("Base de données non configurée", "Database Doctor: NOT CONFIGURED"))
		return ExitOK
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Base de données · lecture seule=%t schémas=%d colonnes=%d contraintes=%d index=%d migrations en attente=%d hors séquence=%d\n", "Database Doctor: read_only=%t schemas=%d columns=%d constraints=%d indexes=%d pending_migrations=%d out_of_order=%d\n"), report.ReadOnly, len(report.Schemas), len(report.Columns), len(report.Constraints), len(report.Indexes), len(report.Migrations.Pending), len(report.Migrations.OutOfOrder))
	return ExitOK
}

func (r *Runner) runChangeCheck(opts globalOptions) int {
	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	if err := validateResolvedPolicies(r.deps.FS, resolved); err != nil {
		return r.fail(opts, err)
	}
	ctx := r.deps.Context
	if ctx == nil {
		ctx = context.Background()
	}
	var scopes []string
	for _, s := range strings.Split(opts.Scope, ",") {
		if strings.TrimSpace(s) != "" {
			scopes = append(scopes, strings.TrimSpace(s))
		}
	}
	changeReport, err := change.Analyze(ctx, resolved.Root, strings.TrimSpace(opts.Base), scopes)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.check", "git change analysis failed", err))
	}
	var archReport architecture.Report
	if strings.TrimSpace(resolved.PolicyPaths.Architecture) != "" {
		policy, loadErr := config.LoadArchitecturePolicy(resolved.PolicyPaths.Architecture)
		if loadErr != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.check", "architecture policy invalid", loadErr))
		}
		archReport, err = architecture.Check(ctx, resolved.Root, policy)
		if err != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.check", "architecture analysis failed", err))
		}
	}
	blocking := changeReport.HasBlocking || archReport.Violations > 0
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "check", "status": map[bool]string{true: "failed", false: "pass"}[blocking], "change": changeReport, "architecture": archReport})
		if blocking {
			return ExitCheckFailed
		}
		return ExitOK
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Modifications · référence=%s révision=%s branche=%s modifications locales=%t fichiers=%d\n", "Change Doctor base=%s head=%s branch=%s dirty=%t changed=%d\n"), changeReport.Baseline, changeReport.Head, changeReport.Branch, changeReport.Dirty, changeReport.ChangedCount)
	for _, f := range changeReport.Changes {
		fmt.Fprintf(r.deps.Stdout, opts.say("%-4s %-60s sensible=%v dans le périmètre=%t\n", "%-4s %-60s sensitive=%v in_scope=%t\n"), f.Status, f.Path, f.Sensitive, f.InScope)
	}
	for _, f := range changeReport.Findings {
		fmt.Fprintf(r.deps.Stdout, "[%s] %s %s %s\n", f.Severity, f.Code, f.Path, f.Message)
	}
	if strings.TrimSpace(resolved.PolicyPaths.Architecture) != "" {
		fmt.Fprintf(r.deps.Stdout, opts.say("Architecture · analysés=%d violations=%d dérogations=%d\n", "Architecture: checked=%d violations=%d waived=%d\n"), archReport.CheckedFiles, archReport.Violations, archReport.Waived)
		for _, f := range archReport.Findings {
			if opts.Lang == "fr" {
				title, advice := architecture.FrenchFinding(f.Code)
				fmt.Fprintf(r.deps.Stdout, "[%s] %s %q:%d %s %s\n", f.Severity, f.Code, f.File, f.Line, title, advice)
				continue
			}
			location := f.File
			if f.Line > 0 {
				location = fmt.Sprintf("%s:%d", f.File, f.Line)
			}
			fmt.Fprintf(r.deps.Stdout, "[%s] %s %s %s\n", f.Severity, f.Code, location, f.Message)
		}
	}
	if blocking {
		return ExitCheckFailed
	}
	return ExitOK
}

func (r *Runner) runPreflight(opts globalOptions) int {
	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	ctx := r.deps.Context
	if ctx == nil {
		ctx = context.Background()
	}
	snapshot := preflight.Run(ctx, resolved.Root, resolved.StateDir, resolved.Config.Preflight, resolved.Profile)
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "preflight", "status": map[bool]string{true: "pass", false: "failed"}[snapshot.Ready], "snapshot": snapshot})
		if snapshot.Ready {
			return ExitOK
		}
		return ExitBlocked
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Prérequis %s/%s prêt=%t empreinte=%s\n", "Preflight %s/%s ready=%t fingerprint=%s\n"), snapshot.OS, snapshot.Arch, snapshot.Ready, snapshot.Fingerprint)
	for _, c := range snapshot.Checks {
		fmt.Fprintf(r.deps.Stdout, opts.say("%-28s %-5s observé=%s attendu=%s %s\n", "%-28s %-5s observed=%s expected=%s %s\n"), c.ID, c.Status, c.Observed, c.Expected, c.Message)
	}
	if snapshot.Ready {
		return ExitOK
	}
	return ExitBlocked
}

func (r *Runner) runDiagnose(opts globalOptions, issueID string) int {
	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	runID, d, err := (diagnostics.Store{StateDir: resolved.StateDir}).LoadIssue(issueID)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.diagnose", "issue not found", err))
	}
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 1, "command": "diagnose", "run_id": runID, "diagnostic": d})
		return ExitOK
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("%s [%s] %s\nFournisseur · %s\nContrôle · %s\nEmplacement · %s:%d:%d\nMessage: %s\nQualité · %s\nPreuve brute · %s\n", "%s [%s] %s\nProvider: %s\nCheck: %s\nLocation: %s:%d:%d\nMessage: %s\nQuality: %s\nRaw artifact: %s\n"), d.IssueID, d.Severity, d.Code, d.Provider, d.CheckID, d.File, d.Line, d.Column, d.Message, d.DiagnosticQuality, d.RawArtifact)
	return ExitOK
}

func providerRuntimeFingerprints(ctx context.Context, checks map[string]config.CheckConfig) map[string]string {
	registry := adapters.NewRegistry()
	out := make(map[string]string, len(checks))
	for id, check := range checks {
		path := ""
		identity := "missing"
		if resolvedPath, err := exec.LookPath(check.Command.Executable); err == nil {
			path = resolvedPath
			if info, statErr := os.Stat(resolvedPath); statErr == nil {
				identity = fmt.Sprintf("size=%d;mtime=%d;mode=%s", info.Size(), info.ModTime().UnixNano(), info.Mode().String())
			}
		}
		version := ""
		if adapter, ok := registry.Get(check.Adapter); ok {
			descriptor := adapter.Describe()
			availability := adapters.DetectExecutable(ctx, check.Command.Executable, descriptor.VersionArgs)
			if availability.Version != "" {
				version = availability.Version
			}
			if path == "" && availability.Path != "" {
				path = availability.Path
			}
		}
		out["check:"+id] = evidence.ProviderFingerprintForCheckWithRuntime(check, path, version, identity)
	}
	return out
}

func validateResolvedPolicies(fs ports.FileSystem, resolved config.Resolved) error {
	policies := []struct {
		name string
		path string
	}{
		{name: "architecture", path: resolved.PolicyPaths.Architecture},
		{name: "quality", path: resolved.PolicyPaths.Quality},
		{name: "certification", path: resolved.PolicyPaths.Certification},
	}
	for _, policy := range policies {
		if strings.TrimSpace(policy.path) == "" {
			continue
		}
		info, err := fs.Stat(policy.path)
		if err != nil {
			return apperr.New(apperr.CodeConfigInvalid, "cli.policies", fmt.Sprintf("configured %s policy is missing: %s", policy.name, policy.path))
		}
		if info.IsDir() {
			return apperr.New(apperr.CodeConfigInvalid, "cli.policies", fmt.Sprintf("configured %s policy must be a file: %s", policy.name, policy.path))
		}
	}
	if strings.TrimSpace(resolved.PolicyPaths.Architecture) != "" {
		if _, err := config.LoadArchitecturePolicy(resolved.PolicyPaths.Architecture); err != nil {
			return apperr.Wrap(apperr.CodeConfigInvalid, "cli.policies", "architecture policy invalid", err)
		}
	}
	if strings.TrimSpace(resolved.PolicyPaths.Certification) != "" {
		if _, err := config.LoadCertificationPolicy(resolved.PolicyPaths.Certification); err != nil {
			return apperr.Wrap(apperr.CodeConfigInvalid, "cli.policies", "certification policy invalid", err)
		}
	}
	return nil
}

func validateConfiguredAdapters(checks map[string]config.CheckConfig) error {
	registry := adapters.NewRegistry()
	for id, check := range checks {
		if _, ok := registry.Get(check.Adapter); !ok {
			return apperr.New(apperr.CodeConfigInvalid, "cli.adapters", fmt.Sprintf("check %s references unknown adapter %q; use a built-in adapter or adapter: generic", id, check.Adapter))
		}
	}
	return nil
}

func (r *Runner) runReport(opts globalOptions, runID string) int {
	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return r.fail(opts, err)
	}
	bundle, err := reportpkg.Generate(resolved.StateDir, strings.TrimSpace(runID), redactorFor(resolved))
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.report", "cannot generate report", err))
	}
	if err := reportpkg.Save(resolved.StateDir, bundle); err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.report", "cannot persist report", err))
	}
	kind := opts.ReportKind
	if kind == "" {
		if opts.Format == "agent-json" {
			kind = "agent"
		} else {
			kind = "human"
		}
	}
	if kind == "agent" {
		b, err := reportpkg.AgentJSON(bundle)
		if err != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.report", "cannot encode agent report", err))
		}
		_, _ = r.deps.Stdout.Write(b)
		return ExitOK
	}
	_, _ = r.deps.Stdout.Write(bundle.Human)
	return ExitOK
}

func redactorFor(resolved config.Resolved) security.Redactor {
	values := make([]string, 0, len(resolved.Config.Preflight.Variables))
	for name, req := range resolved.Config.Preflight.Variables {
		if !req.Secret {
			continue
		}
		if value, ok := os.LookupEnv(name); ok && value != "" {
			values = append(values, value)
		}
	}
	return security.New(values...)
}

func redactDiagnostics(redactor security.Redactor, input []diagnostics.Diagnostic) []diagnostics.Diagnostic {
	out := make([]diagnostics.Diagnostic, 0, len(input))
	for _, d := range input {
		message := redactor.RedactString(d.Message)
		file := redactor.RedactString(d.File)
		if message != d.Message || file != d.File {
			clean := diagnostics.New(d.Provider, d.Code, d.Severity, file, d.Line, d.Column, message, d.DiagnosticQuality)
			clean.Relation = d.Relation
			clean.RootIssueID = d.RootIssueID
			clean.EvidenceRef = d.EvidenceRef
			clean.CheckID = d.CheckID
			clean.RawArtifact = d.RawArtifact
			clean.Count = d.Count
			d = clean
		}
		out = append(out, d)
	}
	return out
}

func bindDiagnosticEvidence(input []diagnostics.Diagnostic, records []evidence.Record) []diagnostics.Diagnostic {
	bySubject := make(map[string]string, len(records))
	for _, record := range records {
		bySubject[record.Subject] = record.EvidenceID
	}
	for i := range input {
		if input[i].CheckID != "" {
			input[i].EvidenceRef = bySubject["check:"+input[i].CheckID]
		}
	}
	return input
}

func redactRunArtifacts(redactor security.Redactor, state scheduler.RunState) error {
	for _, result := range state.Checks {
		for _, path := range []string{result.StdoutPath, result.StderrPath} {
			if err := redactor.RedactFile(path); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Runner) fail(opts globalOptions, err error) int {
	code := exitCodeFor(err)
	if opts.Format == "agent-json" {
		appError, ok := apperr.As(err)
		payload := map[string]any{
			"schema_version": 1,
			"status":         "error",
			"error": map[string]any{
				"code":    string(apperr.CodeOf(err)),
				"message": safeErrorMessage(err),
			},
		}
		if ok && len(appError.Details) > 0 {
			payload["error"].(map[string]any)["details"] = appError.Details
		}
		_ = json.NewEncoder(r.deps.Stdout).Encode(payload)
		return code
	}
	if opts.Format == "human-fr" {
		printFrenchReviewError(r.deps.Stderr, err)
		return code
	}
	if opts.Lang == "fr" {
		fmt.Fprintf(r.deps.Stderr, "Erreur [%s] : contrôle non établi. Vérifier les paramètres avec --help.\n", apperr.CodeOf(err))
		if code == ExitUsage {
			fmt.Fprintln(r.deps.Stderr, "Détail technique :", safeErrorMessage(err))
		}
		return code
	}
	fmt.Fprintf(r.deps.Stderr, "Error [%s]: %s\n", apperr.CodeOf(err), safeErrorMessage(err))
	if appError, ok := apperr.As(err); ok {
		if reason := appError.Details["reason"]; reason != "" {
			fmt.Fprintf(r.deps.Stderr, "Reason: %s\n", reason)
		}
	}
	return code
}

func safeErrorMessage(err error) string {
	if appError, ok := apperr.As(err); ok {
		return appError.Error()
	}
	return "internal error"
}

func writeJSON(w io.Writer, value any) int {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return ExitInternal
	}
	return ExitOK
}

func parseGlobalOptions(args []string) (globalOptions, []string, error) {
	opts := globalOptions{Project: ".", Format: "human", Lang: strings.ToLower(strings.TrimSpace(os.Getenv("DEVDOCTOR_LANG")))}
	remaining := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			remaining = append(remaining, args[i+1:]...)
			break
		}
		if arg == "--lang" || strings.HasPrefix(arg, "--lang=") {
			value := strings.TrimPrefix(arg, "--lang=")
			if arg == "--lang" {
				if i+1 >= len(args) {
					return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--lang fr|en")
				}
				i++
				value = args[i]
			}
			opts.Lang = strings.ToLower(strings.TrimSpace(value))
			if opts.Lang != "fr" && opts.Lang != "en" {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--lang fr|en")
			}
			continue
		}
		if arg == "--timings" {
			opts.Timings = true
			continue
		}
		if arg == "--help" || arg == "-h" {
			opts.Help = true
			continue
		}
		if arg == "--verbose" || arg == "-v" {
			opts.Verbose = true
			continue
		}
		if strings.HasPrefix(arg, "--project=") {
			opts.ProjectExplicit = true
			opts.Project = strings.TrimPrefix(arg, "--project=")
			continue
		}
		if arg == "--project" {
			if i+1 >= len(args) {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--project requires a path")
			}
			i++
			opts.ProjectExplicit = true
			opts.Project = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--profile=") {
			opts.Profile = strings.TrimPrefix(arg, "--profile=")
			continue
		}
		if arg == "--profile" {
			if i+1 >= len(args) {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--profile requires a name")
			}
			i++
			opts.Profile = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--base=") {
			opts.Base = strings.TrimPrefix(arg, "--base=")
			continue
		}
		if arg == "--base" {
			if i+1 >= len(args) {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--base requires a ref")
			}
			i++
			opts.Base = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--scope=") {
			opts.Scope = strings.TrimPrefix(arg, "--scope=")
			continue
		}
		if arg == "--scope" {
			if i+1 >= len(args) {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--scope requires comma-separated patterns")
			}
			i++
			opts.Scope = args[i]
			continue
		}
		if strings.HasPrefix(arg, "--format=") {
			opts.Format = strings.TrimPrefix(arg, "--format=")
			continue
		}
		if arg == "--format" {
			if i+1 >= len(args) {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--format requires human or agent-json")
			}
			i++
			opts.Format = args[i]
			continue
		}
		if arg == "--human" {
			if opts.ReportKind == "agent" {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--human and --agent are mutually exclusive")
			}
			opts.ReportKind = "human"
			continue
		}
		if arg == "--agent" {
			if opts.ReportKind == "human" {
				return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--human and --agent are mutually exclusive")
			}
			opts.ReportKind = "agent"
			continue
		}
		if strings.HasPrefix(arg, "-") {
			return opts, nil, apperr.New(apperr.CodeUsage, "cli", fmt.Sprintf("unknown option %q", arg))
		}
		remaining = append(remaining, arg)
	}

	if opts.Lang != "" && opts.Lang != "fr" && opts.Lang != "en" {
		return opts, nil, apperr.New(apperr.CodeUsage, "cli", "DEVDOCTOR_LANG: fr|en")
	}
	opts.Project = strings.TrimSpace(opts.Project)
	if opts.Project == "" {
		return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--project cannot be empty")
	}
	if strings.ContainsRune(opts.Project, '\x00') {
		return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--project contains an invalid NUL byte")
	}
	if strings.ContainsRune(opts.Profile, '\x00') {
		return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--profile contains an invalid NUL byte")
	}
	switch strings.ToLower(strings.TrimSpace(opts.Format)) {
	case "human", "text":
		opts.Format = "human"
	case "agent-json", "json":
		opts.Format = "agent-json"
	default:
		return opts, nil, apperr.New(apperr.CodeUsage, "cli", "--format must be human or agent-json")
	}
	if abs, err := filepath.Abs(opts.Project); err == nil {
		opts.Project = abs
	}
	return opts, remaining, nil
}
