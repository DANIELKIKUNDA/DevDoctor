package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/adapters"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	cachepkg "github.com/DANIELKIKUNDA/DevDoctor/internal/cache"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/certify"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/change"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/ciparity"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/dbrisk"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/discovery"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/evidence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/flaky"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/handoff"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/health"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/identity"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/impact"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/maturity"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/performance"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/persistence"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/policypack"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/preflight"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/releasecheck"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/remediation"
	reportpkg "github.com/DANIELKIKUNDA/DevDoctor/internal/report"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/runner"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/sandbox"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/supplychain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/updateverify"
	watchpkg "github.com/DANIELKIKUNDA/DevDoctor/internal/watch"
)

func (r *Runner) runDiscover(opts globalOptions, args []string) int {
	if len(args) != 0 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.discover", "discover does not accept positional arguments"))
	}
	rep, err := discovery.Scan(opts.Project)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.discover", "project discovery failed", err))
	}
	cfg := discovery.RenderConfig(rep, "", "")
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 2, "command": "discover", "status": "pass", "discovery": rep, "config_preview": cfg})
		return ExitOK
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Inventaire DevDoctor · technologies=%d contrôles proposés=%d paquets=%d\n", "DevDoctor discovery: technologies=%d suggested_checks=%d packages=%d\n"), len(rep.Technologies), len(rep.Suggested), len(rep.PackageRoots))
	for _, t := range rep.Technologies {
		fmt.Fprintf(r.deps.Stdout, "  %-24s %v\n", t.Name, t.Evidence)
	}
	for _, c := range rep.Suggested {
		fmt.Fprintf(r.deps.Stdout, opts.say("  contrôle %-24s %-12s %s %s\n", "  check %-24s %-12s %s %s\n"), c.ID, c.Adapter, c.Executable, strings.Join(c.Args, " "))
	}
	fmt.Fprintln(r.deps.Stdout, opts.say("\nAperçu de la configuration\n", "\nConfiguration preview:\n")+cfg)
	return ExitOK
}

func (r *Runner) runPremiumInit(opts globalOptions, args []string) int {
	if len(args) > 1 || (len(args) == 1 && args[0] != "write") {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.init", "usage: devdoctor init [write]"))
	}
	rep, err := discovery.Scan(opts.Project)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.init", "project discovery failed", err))
	}
	cfg := discovery.RenderConfig(rep, "", "")
	if len(args) == 0 {
		if opts.Format == "agent-json" {
			_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 2, "command": "init", "status": "preview", "config": cfg})
			return ExitOK
		}
		fmt.Fprint(r.deps.Stdout, cfg)
		return ExitOK
	}
	path := filepath.Join(opts.Project, ".devdoctor", "devdoctor.yaml")
	if _, err := os.Stat(path); err == nil {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.init", ".devdoctor/devdoctor.yaml already exists; init never overwrites it"))
	} else if !os.IsNotExist(err) {
		return r.fail(opts, err)
	}
	if err := atomicfile.Write(path, []byte(cfg), 0o600); err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.init", "cannot write discovered configuration", err))
	}
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 2, "command": "init", "status": "written", "path": path})
		return ExitOK
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Configuration créée dans %s\nRelisez-la avant toute exécution. Aucun fichier source du projet modifié.\n", "DevDoctor configuration written: %s\nReview it before the first run; no project source file was modified.\n"), path)
	return ExitOK
}

func (r *Runner) runImpact(opts globalOptions, args []string) int {
	if len(args) != 0 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.impact", "impact does not accept positional arguments"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	ctx := r.ctx()
	base := opts.Base
	if strings.TrimSpace(base) == "" {
		base = "HEAD"
	}
	ch, err := change.Analyze(ctx, resolved.Root, base, nil)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.impact", "Git impact baseline analysis failed", err))
	}
	ch = filterStateChanges(ch, resolved.Root, resolved.StateDir)
	plan := impact.Build(ch, resolved.Config.Checks)
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 2, "command": "impact", "status": "pass", "impact": plan})
		return ExitOK
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Impact depuis %s · modifiés=%d retenus=%d exécution complète=%t\n", "Impact from %s: changed=%d selected=%d full_run=%t\n"), plan.Baseline, len(plan.ChangedFiles), len(plan.SelectedChecks), plan.FullRun)
	for _, c := range plan.Checks {
		if c.Run {
			fmt.Fprintf(r.deps.Stdout, opts.say("  EXÉCUTER %-24s %s\n", "  RUN  %-24s %s\n"), c.CheckID, strings.Join(c.Reasons, "; "))
		} else {
			fmt.Fprintf(r.deps.Stdout, opts.say("  IGNORER  %-24s hors des changements identifiés\n", "  SKIP %-24s unaffected by mapped changes\n"), c.CheckID)
		}
	}
	return ExitOK
}

func (r *Runner) runSmart(opts globalOptions, args []string) int {
	if len(args) != 0 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.smart-run", "smart-run does not accept positional arguments"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	ctx := r.ctx()
	runID, err := identity.NewRunID(time.Now())
	if err != nil {
		return r.fail(opts, err)
	}
	artifactRoot := filepath.Join(resolved.StateDir, "runs", runID)
	pf := preflight.Run(ctx, resolved.Root, resolved.StateDir, resolved.Config.Preflight, resolved.Profile)
	if err := preflight.Save(resolved.StateDir, runID, pf); err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.smart-run", "cannot persist preflight", err))
	}
	if !pf.Ready {
		if opts.Format == "agent-json" {
			_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 2, "command": "smart-run", "run_id": runID, "status": "blocked", "preflight": pf})
		} else {
			fmt.Fprintf(r.deps.Stdout, opts.say("Exécution ciblée %s BLOQUÉE par les prérequis\n", "Smart run %s BLOCKED by preflight\n"), runID)
		}
		return ExitBlocked
	}
	base := opts.Base
	if strings.TrimSpace(base) == "" {
		base = "HEAD"
	}
	ch, err := change.Analyze(ctx, resolved.Root, base, nil)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.smart-run", "change analysis failed", err))
	}
	ch = filterStateChanges(ch, resolved.Root, resolved.StateDir)
	plan := impact.Build(ch, resolved.Config.Checks)
	fp, err := currentFingerprints(ctx, resolved, pf.Fingerprint)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.smart-run", "cannot fingerprint current state", err))
	}
	cstore := cachepkg.Store{StateDir: resolved.StateDir}
	initial := scheduler.RunState{RunID: runID, StartedAt: time.Now().UTC(), Checks: map[string]domain.CheckResult{}}
	cacheHits := 0
	cacheMisses := 0
	freshChecks := config.FreshChecks(resolved.Config.Checks)
	impactReuses := 0
	runByID := make(map[string]bool, len(plan.Checks))
	for _, item := range plan.Checks {
		runByID[item.CheckID] = item.Run
	}
	ids := make([]string, 0, len(resolved.Config.Checks))
	for id := range resolved.Config.Checks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		c := resolved.Config.Checks[id]
		if c.Enabled != nil && !*c.Enabled {
			initial.Checks[id] = domain.CheckResult{CheckID: id, Status: domain.CheckSkipped}
			continue
		}
		if freshChecks[id] {
			initial.Checks[id] = domain.CheckResult{CheckID: id, Status: domain.CheckPending}
			cacheMisses++
			continue
		}
		provider := fp.Providers["check:"+id]
		key, _, keyErr := cachepkg.Key(resolved.Root, resolved.StateDir, id, c, provider)
		if keyErr != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.smart-run", "cannot compute check cache key", keyErr))
		}
		rec, ok, lookupErr := cstore.Lookup(id, key)
		if lookupErr != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.smart-run", "cache integrity/read failure", lookupErr))
		}
		reuseByImpact := false
		if !ok && !runByID[id] {
			rec, ok, lookupErr = cstore.LookupLatestCompatible(id, provider)
			if lookupErr != nil {
				return r.fail(opts, apperr.Wrap(apperr.CodeStatePersistence, "cli.smart-run", "compatible cache integrity/read failure", lookupErr))
			}
			reuseByImpact = ok
		}
		if ok {
			res := rec.Result
			res.CheckID = id
			res.Status = domain.CheckPass
			res.Cached = true
			res.CacheKey = rec.Key
			res.Attempts = 0
			if reuseByImpact {
				if res.Observations == nil {
					res.Observations = map[string]string{}
				}
				res.Observations["devdoctor.cache_reuse"] = "impact-proven-unaffected"
				impactReuses++
			}
			initial.Checks[id] = res
			cacheHits++
		} else {
			initial.Checks[id] = domain.CheckResult{CheckID: id, Status: domain.CheckPending, CacheKey: key}
			cacheMisses++
		}
	}
	sink := scheduler.FileSink{StateDir: resolved.StateDir}
	sch := scheduler.Scheduler{Executor: runner.New(), MaxParallel: resolved.MaxParallel, ResourceLimits: resolved.ResourceLimits, Sink: sink}
	state, err := sch.RunPrepared(ctx, resolved.Root, artifactRoot, resolved.Config.Checks, initial)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeInternal, "cli.smart-run", "smart execution engine failed", err))
	}
	reg := adapters.NewRegistry()
	issues, observations, parseErrs := adapters.ParseRun(reg, resolved.Config.Checks, state.Checks)
	for id, values := range observations {
		res := state.Checks[id]
		res.Observations = values
		state.Checks[id] = res
	}
	if len(observations) > 0 {
		if err := sink.SaveRun(state); err != nil {
			return r.fail(opts, err)
		}
	}
	redactor := redactorFor(resolved)
	issues = redactDiagnostics(redactor, issues)
	if opts.Verbose {
		for _, pe := range parseErrs {
			fmt.Fprintf(r.deps.Stderr, opts.say("Avertissement du diagnostic · %v\n", "Diagnostic parser warning: %v\n"), pe)
		}
	}
	finalFP, err := currentFingerprints(ctx, resolved, pf.Fingerprint)
	if err != nil {
		return r.fail(opts, err)
	}
	for _, id := range ids {
		res := state.Checks[id]
		if res.Status != domain.CheckPass || res.Cached || freshChecks[id] {
			continue
		}
		c := resolved.Config.Checks[id]
		provider := finalFP.Providers["check:"+id]
		key, input, keyErr := cachepkg.Key(resolved.Root, resolved.StateDir, id, c, provider)
		if keyErr != nil {
			return r.fail(opts, keyErr)
		}
		if err := cstore.Put(id, key, input, provider, res); err != nil {
			return r.fail(opts, err)
		}
	}
	records := evidence.FromRun(state, resolved.Config.Checks, finalFP)
	issues = bindDiagnosticEvidence(issues, records)
	if err := redactRunArtifacts(redactor, state); err != nil {
		return r.fail(opts, err)
	}
	if err := (diagnostics.Store{StateDir: resolved.StateDir}).Save(state.RunID, issues); err != nil {
		return r.fail(opts, err)
	}
	if err := (evidence.Store{StateDir: resolved.StateDir}).SaveRun(state.RunID, records); err != nil {
		return r.fail(opts, err)
	}
	bundle, err := reportpkg.Generate(resolved.StateDir, state.RunID, redactor)
	if err != nil {
		return r.fail(opts, err)
	}
	if err := reportpkg.Save(resolved.StateDir, bundle); err != nil {
		return r.fail(opts, err)
	}
	exit := exitCodeForRun(state.Checks)
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 2, "command": "smart-run", "status": map[bool]string{true: "pass", false: "not-pass"}[exit == ExitOK], "impact": plan, "cache": map[string]any{"hits": cacheHits, "misses": cacheMisses, "impact_reuses": impactReuses}, "report": bundle.Agent})
		return exit
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Exécution ciblée · modifiés=%d retenus=%d cache disponible=%d absents du cache=%d réutilisés=%d\n", "Smart run: impact_changed=%d mapped_selected=%d cache_hits=%d cache_misses=%d impact_reuses=%d\n"), len(plan.ChangedFiles), len(plan.SelectedChecks), cacheHits, cacheMisses, impactReuses)
	return r.renderRun(opts, state, issues, records, bundle.Agent)
}

func (r *Runner) runCache(opts globalOptions, args []string) int {
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	if len(args) == 0 {
		args = []string{"stats"}
	}
	s := cachepkg.Store{StateDir: resolved.StateDir}
	switch args[0] {
	case "stats":
		if len(args) != 1 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.cache", "usage: cache stats"))
		}
		st, e := s.Stats()
		if e != nil {
			return r.fail(opts, e)
		}
		return r.outputPremium(opts, "cache.stats", st, fmt.Sprintf(opts.say("Cache · entrées=%d octets=%d plus ancienne=%s plus récente=%s\n", "Cache: entries=%d bytes=%d oldest=%s newest=%s\n"), st.Entries, st.Bytes, timeText(st.Oldest), timeText(st.Newest)))
	case "prune":
		age := 30 * 24 * time.Hour
		if len(args) > 2 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.cache", "usage: cache prune [duration]"))
		}
		if len(args) == 2 {
			parsed, e := time.ParseDuration(args[1])
			if e != nil {
				return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.cache", "invalid prune duration"))
			}
			age = parsed
		}
		n, e := s.Prune(age)
		if e != nil {
			return r.fail(opts, e)
		}
		return r.outputPremium(opts, "cache.prune", map[string]any{"removed": n, "max_age": age.String()}, fmt.Sprintf(opts.say("Cache nettoyé · %d entrées supprimées (âge %s)\n", "Cache pruned: %d entries removed (age %s)\n"), n, age))
	default:
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.cache", "available: stats, prune"))
	}
}

func (r *Runner) runCI(opts globalOptions, args []string) int {
	if len(args) != 1 || args[0] != "parity" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.ci", "usage: devdoctor ci parity"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	rep, err := ciparity.Analyze(r.ctx(), resolved.Root, resolved.Config.Checks)
	if err != nil {
		return r.fail(opts, err)
	}
	exit := ExitOK
	if rep.HasDrift {
		exit = ExitCheckFailed
	}
	if opts.Format == "agent-json" {
		return r.outputPremiumExit(opts, "ci.parity", rep, "", exit)
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Parité CI · procédures=%d commandes=%d divergence=%t contrôles manquants=%d\n", "CI parity: workflows=%d commands=%d drift=%t missing_checks=%d\n"), len(rep.Workflows), len(rep.CICommands), rep.HasDrift, len(rep.MissingChecks))
	for _, v := range rep.ToolVersions {
		fmt.Fprintf(r.deps.Stdout, "  %-8s %-14s CI=%s local=%s\n", v.Tool, v.Status, v.CI, v.Local)
	}
	for _, m := range rep.MissingChecks {
		fmt.Fprintf(r.deps.Stdout, opts.say("  ABSENT %-24s %s\n", "  MISSING %-24s %s\n"), m.CheckID, m.Command)
	}
	return exit
}

func (r *Runner) runSupplyChain(opts globalOptions, args []string) int {
	if len(args) > 1 || (len(args) == 1 && args[0] != "sbom") {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.supply-chain", "usage: supply-chain [sbom]"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	rep, err := supplychain.Analyze(r.ctx(), resolved.Root)
	if err != nil {
		return r.fail(opts, err)
	}
	var sbomPath string
	if len(args) == 1 {
		sb := supplychain.SBOM(rep, resolved.Config.Project.Name)
		b, e := json.MarshalIndent(sb, "", "  ")
		if e != nil {
			return r.fail(opts, e)
		}
		sbomPath = filepath.Join(resolved.StateDir, "release", "sbom.cdx.json")
		if e = atomicfile.Write(sbomPath, append(b, '\n'), 0o600); e != nil {
			return r.fail(opts, e)
		}
	}
	payload := map[string]any{"report": rep}
	if sbomPath != "" {
		payload["sbom_path"] = sbomPath
	}
	critical := false
	for _, f := range rep.Findings {
		if f.Severity == "critical" || f.Severity == "error" {
			critical = true
		}
	}
	exit := ExitOK
	if critical {
		exit = ExitCheckFailed
	}
	if opts.Format == "agent-json" {
		return r.outputPremiumExit(opts, "supply-chain", payload, "", exit)
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Dépendances · composants=%d fichiers de verrouillage=%d signalements=%d empreinte=%s\n", "Supply chain: components=%d lockfiles=%d findings=%d fingerprint=%s\n"), len(rep.Components), len(rep.Lockfiles), len(rep.Findings), rep.Fingerprint)
	if sbomPath != "" {
		fmt.Fprintf(r.deps.Stdout, "SBOM: %s\n", sbomPath)
	}
	for _, f := range rep.Findings {
		fmt.Fprintf(r.deps.Stdout, "  %-8s %-24s %s %s\n", f.Severity, f.Code, f.Path, f.Message)
	}
	return exit
}

func (r *Runner) runFlaky(opts globalOptions, args []string) int {
	if len(args) != 0 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.flaky", "flaky does not accept arguments"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	rep, err := flaky.Analyze(resolved.StateDir)
	if err != nil {
		return r.fail(opts, err)
	}
	exit := ExitOK
	if len(rep.FlakyChecks) > 0 || len(rep.CorruptRuns) > 0 {
		exit = ExitCheckFailed
	}
	if opts.Format == "agent-json" {
		return r.outputPremiumExit(opts, "flaky", rep, "", exit)
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Stabilité · exécutions=%d contrôles instables=%d données corrompues=%d\n", "Flaky Doctor: runs=%d flaky=%d corrupt=%d\n"), rep.Runs, len(rep.FlakyChecks), len(rep.CorruptRuns))
	for _, c := range rep.Checks {
		fmt.Fprintf(r.deps.Stdout, opts.say("  %-24s %-22s échantillons=%d réussites=%d échecs=%d transitions=%d instabilité=%.2f\n", "  %-24s %-22s samples=%d pass=%d fail=%d transitions=%d instability=%.2f\n"), c.CheckID, c.Classification, c.Samples, c.Passes, c.Failures, c.OutcomeTransitions, c.Instability)
	}
	return exit
}

func (r *Runner) runPerformance(opts globalOptions, args []string) int {
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	store := performance.Store{StateDir: resolved.StateDir}
	if len(args) == 0 {
		args = []string{"compare"}
	}
	switch args[0] {
	case "record":
		if len(args) < 4 || len(args) > 5 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.performance", "usage: performance record <metric> <value> <unit> [lower|higher]"))
		}
		v, e := strconv.ParseFloat(args[2], 64)
		if e != nil {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.performance", "value must be numeric"))
		}
		lower := true
		if len(args) == 5 {
			if args[4] == "higher" {
				lower = false
			} else if args[4] != "lower" {
				return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.performance", "direction must be lower or higher"))
			}
		}
		s := performance.Sample{Metric: args[1], Value: v, Unit: args[3], LowerIsBetter: lower, Source: "manual", RecordedAt: time.Now().UTC(), GitHead: gitHead(resolved.Root)}
		if e := store.Add(s); e != nil {
			return r.fail(opts, e)
		}
		return r.outputPremium(opts, "performance.record", s, fmt.Sprintf(opts.say("Mesure enregistrée · %s=%.4g %s\n", "Performance sample recorded: %s=%.4g %s\n"), s.Metric, s.Value, s.Unit))
	case "ingest":
		if len(args) != 2 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.performance", "usage: performance ingest <go-benchmark-output>"))
		}
		b, e := os.ReadFile(args[1])
		if e != nil {
			return r.fail(opts, e)
		}
		xs := performance.ParseGoBenchmark(string(b), time.Now().UTC())
		if len(xs) == 0 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.performance", "no Go benchmark metric found"))
		}
		head := gitHead(resolved.Root)
		for i := range xs {
			xs[i].GitHead = head
			if e := store.Add(xs[i]); e != nil {
				return r.fail(opts, e)
			}
		}
		return r.outputPremium(opts, "performance.ingest", map[string]any{"samples": len(xs)}, fmt.Sprintf(opts.say("Mesures importées · %d\n", "Performance metrics ingested: %d\n"), len(xs)))
	case "compare":
		if len(args) != 1 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.performance", "usage: performance compare"))
		}
		xs, e := store.Load()
		if e != nil {
			return r.fail(opts, e)
		}
		rep := performance.Compare(xs, 10)
		exit := ExitOK
		if len(rep.Regressions) > 0 {
			exit = ExitCheckFailed
		}
		if opts.Format == "agent-json" {
			return r.outputPremiumExit(opts, "performance.compare", rep, "", exit)
		}
		fmt.Fprintf(r.deps.Stdout, opts.say("Performances · mesures=%d régressions=%d seuil=%.1f%%\n", "Performance Doctor: metrics=%d regressions=%d threshold=%.1f%%\n"), len(rep.Comparisons), len(rep.Regressions), rep.ThresholdPercent)
		for _, c := range rep.Comparisons {
			fmt.Fprintf(r.deps.Stdout, opts.say("  %-32s actuel=%.4g référence=%.4g écart=%+.2f%% régression=%t\n", "  %-32s current=%.4g baseline=%.4g delta=%+.2f%% regression=%t\n"), c.Metric, c.Current, c.Baseline, c.DeltaPercent, c.Regression)
		}
		return exit
	default:
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.performance", "available: record, ingest, compare"))
	}
}

func (r *Runner) runHealth(opts globalOptions, args []string) int {
	if len(args) != 0 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.health", "health does not accept arguments"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	rep, e := health.Analyze(resolved.StateDir)
	if e != nil {
		return r.fail(opts, e)
	}
	if opts.Format == "agent-json" {
		return r.outputPremium(opts, "health", rep, "")
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Santé du projet · exécutions=%d réussites=%d taux=%.1f%% instables=%d dernière=%s\n", "Project health: runs=%d successful=%d pass_rate=%.1f%% flaky=%d latest=%s\n"), rep.Runs, rep.SuccessfulRuns, 100*rep.RunPassRate, len(rep.FlakyChecks), rep.LatestRun)
	for _, c := range rep.Checks {
		fmt.Fprintf(r.deps.Stdout, opts.say("  %-24s réussite=%6.1f%% moyenne=%8.1fms dernier état=%s\n", "  %-24s pass_rate=%6.1f%% avg=%8.1fms last=%s\n"), c.CheckID, 100*c.PassRate, c.AverageDurationMS, c.LastStatus)
	}
	return ExitOK
}

func (r *Runner) runDashboard(opts globalOptions, args []string) int {
	if len(args) > 1 || (len(args) == 1 && args[0] != "watch") {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.dashboard", "usage: dashboard [watch]"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	if len(args) == 0 {
		payload := premiumDashboardPayload(resolved.StateDir)
		if opts.Format == "agent-json" {
			return r.outputPremium(opts, "dashboard", payload, "")
		}
		r.renderPremiumDashboard(opts, payload, false)
		return ExitOK
	}
	if opts.Format == "agent-json" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.dashboard", "dashboard watch is an interactive human-only stream"))
	}
	ctx := r.ctx()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		r.renderPremiumDashboard(opts, premiumDashboardPayload(resolved.StateDir), true)
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return ExitOK
			}
			return r.fail(opts, ctx.Err())
		case <-ticker.C:
		}
	}
}

func premiumDashboardPayload(stateDir string) map[string]any {
	h, _ := health.Analyze(stateDir)
	f, _ := flaky.AnalyzeRecent(stateDir, 20)
	c, _ := (cachepkg.Store{StateDir: stateDir}).Stats()
	p, _ := (performance.Store{StateDir: stateDir}).Load()
	pc := performance.Compare(p, 10)
	return map[string]any{"health": h, "flaky": f, "cache": c, "performance": pc, "refreshed_at": time.Now().UTC()}
}

func (r *Runner) renderPremiumDashboard(opts globalOptions, payload map[string]any, live bool) {
	h, _ := payload["health"].(health.Report)
	f, _ := payload["flaky"].(flaky.Report)
	c, _ := payload["cache"].(cachepkg.Stats)
	pc, _ := payload["performance"].(performance.Report)
	if live && writerIsTerminal(r.deps.Stdout) {
		fmt.Fprint(r.deps.Stdout, "\x1b[2J\x1b[H")
	}
	fmt.Fprintln(r.deps.Stdout, opts.say("Tableau de bord DevDoctor Premium", "DevDoctor Premium Dashboard"))
	fmt.Fprintln(r.deps.Stdout, "===========================")
	fmt.Fprintf(r.deps.Stdout, opts.say("Exécutions             %d\nTaux de réussite       %.1f%%\nContrôles instables    %d\nEntrées du cache       %d\nOctets en cache        %d\nRégressions            %d\n", "Runs             %d\nRun pass rate    %.1f%%\nFlaky checks     %d\nCache entries    %d\nCache bytes      %d\nPerf regressions %d\n"), h.Runs, 100*h.RunPassRate, len(f.FlakyChecks), c.Entries, c.Bytes, len(pc.Regressions))
	if live {
		fmt.Fprintf(r.deps.Stdout, opts.say("Actualisé              %s\nCtrl+C pour arrêter\n", "Updated          %s\nCtrl+C to stop\n"), time.Now().UTC().Format(time.RFC3339))
	}
}

func writerIsTerminal(w any) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func (r *Runner) runHandoff(opts globalOptions, args []string) int {
	if len(args) > 1 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.handoff", "usage: handoff [run-id]"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	runID := ""
	if len(args) == 1 {
		runID = args[0]
	} else {
		runID, err = reportpkg.LatestRunID(resolved.StateDir)
		if err != nil {
			return r.fail(opts, err)
		}
	}
	res, err := handoff.Generate(r.ctx(), handoff.Options{Root: resolved.Root, StateDir: resolved.StateDir, RunID: runID, Base: opts.Base, Checks: resolved.Config.Checks, Redactor: redactorFor(resolved)})
	if err != nil {
		return r.fail(opts, err)
	}
	return r.outputPremium(opts, "handoff", res, fmt.Sprintf(opts.say("Dossier de transmission à l’agent · %s\nFichiers=%d octets=%d journaux tronqués=%t\n", "Agent handoff pack: %s\nFiles=%d bytes=%d truncated_logs=%t\n"), res.ZipPath, len(res.Manifest.Files), res.Manifest.TotalBytes, res.Manifest.TruncatedLogs))
}

func (r *Runner) runPolicy(opts globalOptions, args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.policy", "usage: policy list"))
		}
		packs := policypack.List()
		if opts.Format == "agent-json" {
			return r.outputPremium(opts, "policy.list", packs, "")
		}
		for _, p := range packs {
			fmt.Fprintf(r.deps.Stdout, "%-22s %-24s %s\n", p.ID, p.Name, p.Description)
		}
		return ExitOK
	case "show":
		if len(args) != 2 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.policy", "usage: policy show <id>"))
		}
		p, ok := policypack.Get(args[1])
		if !ok {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.policy", "unknown policy pack"))
		}
		if opts.Format == "agent-json" {
			return r.outputPremium(opts, "policy.show", p, "")
		}
		fmt.Fprintf(r.deps.Stdout, opts.say("%s — %s\n%s\n\nArchitecture\n%s\nCertification\n%s\n", "%s — %s\n%s\n\nArchitecture:\n%s\nCertification:\n%s\n"), p.ID, p.Name, p.Description, p.Architecture, p.Certification)
		return ExitOK
	case "install":
		if len(args) != 2 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.policy", "usage: policy install <id>"))
		}
		paths, e := policypack.Install(opts.Project, args[1], false)
		if e != nil {
			return r.fail(opts, e)
		}
		return r.outputPremium(opts, "policy.install", map[string]any{"paths": paths}, fmt.Sprintf(opts.say("Ensemble de règles installé · %s\n", "Policy pack installed: %s\n"), strings.Join(paths, "\n")))
	default:
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.policy", "available: list, show, install"))
	}
}

func (r *Runner) runSandbox(opts globalOptions, args []string) int {
	if len(args) < 2 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.sandbox", "usage: sandbox plan <check> | sandbox run <check> <image>"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	c, ok := resolved.Config.Checks[args[1]]
	if !ok {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.sandbox", "unknown check id"))
	}
	switch args[0] {
	case "plan":
		if len(args) != 2 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.sandbox", "usage: sandbox plan <check>"))
		}
		p := sandbox.Build(args[1], c, "")
		if e := sandbox.ValidatePlan(p); e != nil {
			return r.fail(opts, e)
		}
		if opts.Format == "agent-json" {
			return r.outputPremium(opts, "sandbox.plan", p, "")
		}
		fmt.Fprintf(r.deps.Stdout, opts.say("Environnement isolé %s · image=%s réseau=%s sources en lecture seule=%t\n  docker %s\n", "Sandbox %s: image=%s network=%s read_only_source=%t\n  docker %s\n"), p.CheckID, p.Image, p.Network, p.ReadOnlySource, strings.Join(p.DockerArgs, " "))
		fmt.Fprintf(r.deps.Stdout, opts.say("  commande · %s\n", "  command: %s\n"), strings.Join(p.Command, " "))
		return ExitOK
	case "run":
		if len(args) > 3 {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.sandbox", "usage: sandbox run <check> [image]"))
		}
		image := ""
		if len(args) == 3 {
			image = args[2]
		}
		p := sandbox.Build(args[1], c, image)
		if e := sandbox.ValidatePlan(p); e != nil {
			return r.fail(opts, e)
		}
		res := sandbox.Execute(r.ctx(), resolved.Root, p)
		exit := ExitOK
		if res.ExitCode != 0 {
			exit = ExitCheckFailed
		}
		if opts.Format == "agent-json" {
			return r.outputPremiumExit(opts, "sandbox.run", res, "", exit)
		}
		fmt.Fprint(r.deps.Stdout, res.Output)
		return exit
	default:
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.sandbox", "available: plan, run"))
	}
}

func (r *Runner) runWatch(opts globalOptions, args []string) int {
	if len(args) > 1 || (len(args) == 1 && args[0] != "once") {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.watch", "usage: watch [once]"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	if len(args) == 1 {
		return r.runSmart(opts, nil)
	}
	ctx := r.ctx()
	fmt.Fprintln(r.deps.Stdout, opts.say("Surveillance DevDoctor active. Ctrl+C pour arrêter. Les modifications rapprochées sont regroupées avant validation.", "DevDoctor watch active — Ctrl+C to stop. Changes are debounced before smart validation."))
	err = watchpkg.Run(ctx, resolved.Root, resolved.StateDir, 500*time.Millisecond, 750*time.Millisecond, func(e watchpkg.Event) error {
		fmt.Fprintf(r.deps.Stdout, opts.say("\nChangement détecté (%d fichiers) · %s\n", "\nChange detected (%d files): %s\n"), len(e.Changed), strings.Join(e.Changed, ", "))
		code := r.runSmart(opts, nil)
		if code != ExitOK {
			fmt.Fprintf(r.deps.Stderr, opts.say("Validation terminée avec le code %d. La surveillance continue.\n", "Smart validation finished with exit code %d; watch continues.\n"), code)
		}
		return nil
	})
	if errors.Is(err, context.Canceled) {
		return ExitOK
	}
	return r.fail(opts, err)
}

func (r *Runner) runRelease(opts globalOptions, args []string) int {
	if len(args) != 1 || args[0] != "check" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.release", "usage: release check"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	if strings.TrimSpace(resolved.PolicyPaths.Certification) == "" {
		return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.release", "certification policy is required"))
	}
	policy, err := config.LoadCertificationPolicy(resolved.PolicyPaths.Certification)
	if err != nil {
		return r.fail(opts, err)
	}
	pf := preflight.Run(r.ctx(), resolved.Root, resolved.StateDir, resolved.Config.Preflight, resolved.Profile)
	fp, err := currentFingerprints(r.ctx(), resolved, pf.Fingerprint)
	if err != nil {
		return r.fail(opts, err)
	}
	rep, err := releasecheck.Analyze(r.ctx(), releasecheck.Options{Root: resolved.Root, StateDir: resolved.StateDir, Current: fp, CertificationPolicy: policy, RequireSBOM: true, PerformanceThreshold: 10})
	if err != nil {
		return r.fail(opts, err)
	}
	exit := ExitOK
	if !rep.LocalReady {
		exit = ExitNotCertified
	}
	if opts.Format == "agent-json" {
		return r.outputPremiumExit(opts, "release.check", rep, "", exit)
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Livraison · %s prêt localement=%t vérifications externes en attente=%t\n", "Release Doctor: %s local_ready=%t external_pending=%t\n"), rep.Verdict, rep.LocalReady, rep.ExternalPending)
	for _, g := range rep.Gates {
		fmt.Fprintf(r.deps.Stdout, opts.say("  %-24s %-14s bloquant=%-5t %s\n", "  %-24s %-14s blocking=%-5t %s\n"), g.ID, g.Status, g.Blocking, g.Message)
	}
	return exit
}

func (r *Runner) runMaturity(opts globalOptions, args []string) int {
	if len(args) != 0 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.status", "status does not accept arguments"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	ctx := r.ctx()
	pf := preflight.Run(ctx, resolved.Root, resolved.StateDir, resolved.Config.Preflight, resolved.Profile)
	in := maturity.Inputs{ConfigValid: true, PreflightReady: pf.Ready}
	if id, e := reportpkg.LatestRunID(resolved.StateDir); e == nil {
		in.HasRun = true
		if st, e2 := (scheduler.FileSink{StateDir: resolved.StateDir}).LoadRun(id); e2 == nil {
			in.RunSuccessful = exitCodeForRun(st.Checks) == ExitOK
		}
	}
	if strings.TrimSpace(resolved.PolicyPaths.Certification) != "" {
		if policy, e := config.LoadCertificationPolicy(resolved.PolicyPaths.Certification); e == nil {
			if latest, e2 := (evidence.Store{StateDir: resolved.StateDir}).LatestBySubject(); e2 == nil {
				if fp, e3 := currentFingerprints(ctx, resolved, pf.Fingerprint); e3 == nil {
					cert := certify.Evaluate(policy, latest, fp)
					in.CertificationFresh = cert.Verdict == "CERTIFIED"
					in.CertificationVerdict = cert.Verdict
					if rel, e4 := releasecheck.Analyze(ctx, releasecheck.Options{
						Root: resolved.Root, StateDir: resolved.StateDir, Current: fp,
						CertificationPolicy: policy, RequireSBOM: false,
					}); e4 == nil {
						in.ReleaseLocalPassed = rel.LocalReady
						in.ExternalGatesPassed = !rel.ExternalPending
					}
				}
			}
		}
	}
	res := maturity.Evaluate(in)
	if opts.Format == "agent-json" {
		return r.outputPremium(opts, "status", res, "")
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Maturité DevDoctor · %s (niveau %d/6)\n", "DevDoctor maturity: %s (rank %d/6)\n"), res.Level, res.Rank)
	for _, reason := range res.Reasons {
		fmt.Fprintf(r.deps.Stdout, "  - %s\n", reason)
	}
	return ExitOK
}

func (r *Runner) runUpdate(opts globalOptions, args []string) int {
	if len(args) == 1 && args[0] == "check" {
		return r.runUpdateCheck(opts)
	}
	if len(args) != 3 || args[0] != "verify" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.update", "usage: update check | update verify <SHA256SUMS> <binary>"))
	}
	res, err := updateverify.Verify(args[1], args[2])
	if err != nil {
		return r.fail(opts, err)
	}
	exit := ExitOK
	if !res.Verified {
		exit = ExitCheckFailed
	}
	if opts.Format == "agent-json" {
		return r.outputPremiumExit(opts, "update.verify", res, "", exit)
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Mise à jour · vérifiée=%t\nattendu=%s\nobtenu=%s\n", "Update verification: verified=%t\nexpected=%s\nactual  =%s\n"), res.Verified, res.Expected, res.Actual)
	return exit
}

func (r *Runner) runDBPremium(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, opts.say("devdoctor [options] db risk | db persistence <contrat-relatif-au-projet.json>", "Usage: devdoctor [global options] db risk | db persistence <project-relative-contract.json>"))
		return ExitOK
	}
	if len(args) == 2 && args[0] == "persistence" {
		contract, err := persistence.Load(opts.Project, args[1])
		if err != nil {
			return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.db.persistence", "invalid persistence contract", err))
		}
		rep := persistence.Verify(r.ctx(), opts.Project, contract)
		exit := ExitCheckFailed
		if rep.Status == "pass" {
			exit = ExitOK
		} else if rep.Status == "blocked" {
			exit = ExitBlocked
		}
		if opts.Format == "agent-json" {
			return r.outputPremiumExit(opts, "db.persistence", rep, "", exit)
		}
		fmt.Fprintf(r.deps.Stdout, opts.say("Persistance PostgreSQL · %s\n", "PostgreSQL persistence: %s\n"), rep.Status)
		for _, step := range rep.Steps {
			fmt.Fprintf(r.deps.Stdout, "  %s %s\n", step.Status, step.Name)
		}
		if rep.Detail != "" {
			fmt.Fprintln(r.deps.Stdout, rep.Detail)
		}
		return exit
	}
	if len(args) != 1 || args[0] != "risk" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.db", "usage: db risk"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	rep, err := dbrisk.Analyze(resolved.Root, resolved.Config.Database.MigrationsDir)
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.db.risk", "database migration risk analysis failed", err))
	}
	exit := ExitOK
	if rep.Critical > 0 {
		exit = ExitCheckFailed
	}
	if opts.Format == "agent-json" {
		return r.outputPremiumExit(opts, "db.risk", rep, "", exit)
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Risque de migration · fichiers=%d critiques=%d avertissements=%d empreinte=%s\n", "Database migration risk: files=%d critical=%d warnings=%d fingerprint=%s\n"), len(rep.Files), rep.Critical, rep.Warnings, rep.Fingerprint)
	for _, f := range rep.Findings {
		fmt.Fprintf(r.deps.Stdout, "  %-8s %-30s %s:%d %s\n", f.Severity, f.Code, f.File, f.Line, f.Message)
	}
	return exit
}

func (r *Runner) runRemedy(opts globalOptions, args []string) int {
	if len(args) == 1 && args[0] == "list" {
		recipes := remediation.List()
		if opts.Format == "agent-json" {
			return r.outputPremium(opts, "remedy.list", recipes, "")
		}
		for _, recipe := range recipes {
			fmt.Fprintf(r.deps.Stdout, "%-28s %-12s %s\n", recipe.ID, recipe.Provider, recipe.Title)
		}
		return ExitOK
	}
	if len(args) != 1 {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.remedy", "usage: remedy <issue-id> | remedy list"))
	}
	resolved, err := r.loadPremiumConfig(opts)
	if err != nil {
		return r.fail(opts, err)
	}
	runID, d, err := (diagnostics.Store{StateDir: resolved.StateDir}).LoadIssue(args[0])
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeUsage, "cli.remedy", "diagnostic issue is unavailable", err))
	}
	m := remediation.For(d)
	payload := map[string]any{"run_id": runID, "match": m}
	if opts.Format == "agent-json" {
		return r.outputPremium(opts, "remedy", payload, "")
	}
	fmt.Fprintf(r.deps.Stdout, opts.say("Correction pour %s (%s/%s)\n%s\n", "Remediation for %s (%s/%s)\n%s\n"), d.IssueID, d.Provider, d.Code, m.Recipe.Title)
	fmt.Fprintf(r.deps.Stdout, opts.say("Explication · %s\nActions\n", "Why: %s\nActions:\n"), m.Recipe.Explanation)
	for _, x := range m.Recipe.Actions {
		fmt.Fprintf(r.deps.Stdout, "  - %s\n", x)
	}
	fmt.Fprintln(r.deps.Stdout, opts.say("Vérification", "Verification:"))
	for _, x := range m.Recipe.Verification {
		fmt.Fprintf(r.deps.Stdout, "  - %s\n", x)
	}
	fmt.Fprintln(r.deps.Stdout, opts.say("Modification automatique des sources désactivée", "Automatic source modification: disabled"))
	return ExitOK
}

func (r *Runner) loadPremiumConfig(opts globalOptions) (config.Resolved, error) {
	resolved, err := config.Load(r.deps.FS, opts.Project, opts.Profile)
	if err != nil {
		return config.Resolved{}, err
	}
	if err := validateConfiguredAdapters(resolved.Config.Checks); err != nil {
		return config.Resolved{}, err
	}
	if err := validateResolvedPolicies(r.deps.FS, resolved); err != nil {
		return config.Resolved{}, err
	}
	return resolved, nil
}
func (r *Runner) ctx() context.Context {
	if r.deps.Context != nil {
		return r.deps.Context
	}
	return context.Background()
}
func (r *Runner) outputPremium(opts globalOptions, command string, payload any, human string) int {
	return r.outputPremiumExit(opts, command, payload, human, ExitOK)
}

func (r *Runner) outputPremiumExit(opts globalOptions, command string, payload any, human string, exit int) int {
	if opts.Format == "agent-json" {
		status := "pass"
		switch exit {
		case ExitCheckFailed:
			status = "fail"
		case ExitNotCertified:
			status = "not-certified"
		case ExitBlocked:
			status = "blocked"
		case ExitTimeout:
			status = "timeout"
		case ExitCancelled:
			status = "cancelled"
		case ExitExecutionError, ExitInternal:
			status = "error"
		default:
			if exit != ExitOK {
				status = "not-pass"
			}
		}
		_ = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 2, "command": command, "status": status, "exit_code": exit, "result": payload})
		return exit
	}
	fmt.Fprint(r.deps.Stdout, human)
	return exit
}
func timeText(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.UTC().Format(time.RFC3339)
}
func gitHead(root string) string {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func filterStateChanges(ch change.Report, root, stateDir string) change.Report {
	rel, err := filepath.Rel(root, stateDir)
	if err != nil || rel == "." || rel == "" || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ch
	}
	prefix := strings.Trim(filepath.ToSlash(rel), "/")
	if prefix == "" {
		return ch
	}
	out := ch.Changes[:0]
	for _, c := range ch.Changes {
		p := strings.Trim(filepath.ToSlash(c.Path), "/")
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			continue
		}
		out = append(out, c)
	}
	ch.Changes = out
	ch.ChangedCount = len(out)
	return ch
}
