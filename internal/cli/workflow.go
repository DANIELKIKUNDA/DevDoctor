package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/gate"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/studio"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/workflow"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/workflowquick"
)

func (r *Runner) runWorkflow(opts globalOptions, args []string) int {
	if opts.Help && opts.Lang == "en" {
		fmt.Fprintln(r.deps.Stdout, "DevDoctor | Quality checks\nworkflow quick APPROVAL_JSON SHA256\nworkflow quick-gate GATE_MANIFEST SHA256\nworkflow start|step APPROVAL_JSON SHA256 SESSION_JSON\nworkflow start-gate|step-gate GATE_MANIFEST SHA256 SESSION_JSON\nDevelopment checks only. Release certification is separate. External sessions allow up to two repair requests.")
		return ExitOK
	}
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "DevDoctor | Cycle qualité\nworkflow quick APPROBATION_JSON SHA256\nworkflow quick-gate MANIFESTE_GATE SHA256\nworkflow start|step APPROBATION_JSON SHA256 SESSION_JSON\nworkflow start-gate|step-gate MANIFESTE_GATE SHA256 SESSION_JSON\nContrôles de développement : jamais une certification de livraison. Sessions externes, deux demandes de correction maximum.")
		return ExitOK
	}
	if len(args) < 3 || opts.Base != "" || opts.Profile != "" || opts.Scope != "" || opts.Timings {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.workflow", "requires pinned approval and digest; optional external session for start/step"))
	}
	sub, manifest, digest := args[0], args[1], args[2]
	useGate := sub == "quick-gate" || sub == "start-gate" || sub == "step-gate"
	isQuick := sub == "quick" || sub == "quick-gate"
	isStart := sub == "start" || sub == "start-gate"
	isStep := sub == "step" || sub == "step-gate"
	if (!isQuick && !isStart && !isStep) || (isQuick && len(args) != 3) || ((isStart || isStep) && len(args) != 4) {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.workflow", "unknown workflow action or invalid arguments"))
	}
	fail := func(msg string) int { return r.fail(opts, apperr.New(apperr.CodeConfigInvalid, "cli.workflow", msg)) }
	var p workflow.Pins
	var review func() (any, workflow.CheckResult, int)
	if useGate {
		plan, e := gate.Load(opts.Project, manifest, digest)
		if e != nil || len(plan.Inputs) < 2 {
			return fail("manifeste de contrôle de livraison non vérifiable")
		}
		p = workflow.Pins{Kind: "gate", ApprovalPath: plan.Inputs[0].Path, ApprovalSHA256: digest, PolicyPath: plan.Inputs[1].Path, PolicySHA256: plan.Manifest.ArchitectureSHA256, BaseCommit: plan.Manifest.BaseCommit}
		review = func() (any, workflow.CheckResult, int) {
			rep := gate.RunQuick(r.ctx(), plan)
			result := workflow.CheckResult{Kind: "gate", Status: rep.Status, ApprovalSHA256: digest, PolicySHA256: p.PolicySHA256, BaseCommit: p.BaseCommit, WorktreeSHA256: rep.WorktreeSHA256, ElapsedMS: rep.DurationMS, Findings: []workflow.Finding{}}
			if rep.Architecture != nil {
				result.CoverageStatus = rep.Architecture.Inventory.ScopeStatus
				result.FindingsOmitted = rep.Architecture.ActionsOmitted
				for _, f := range rep.Architecture.Actions {
					result.Findings = append(result.Findings, workflow.Finding{Code: f.Code, File: f.File, Line: f.Line})
				}
			}
			for _, s := range rep.Stages {
				if s.Status == "FAIL" {
					if s.Category == "integrity" {
						result.Status = "blocked"
						continue
					}
					if s.ID == "architecture" {
						continue
					} // already included
					if len(s.Findings) == 0 {
						result.Findings = append(result.Findings, workflow.Finding{CheckID: s.ID, Code: "CHECK_FAILED"})
					} else {
						for _, f := range s.Findings {
							result.Findings = append(result.Findings, workflow.Finding{CheckID: s.ID, Code: "CHECK_FAILED", File: f.File, Line: f.Line})
						}
						if s.FindingCount > len(s.Findings) {
							result.FindingsOmitted += s.FindingCount - len(s.Findings)
						}
					}
				}
			}
			if len(result.Findings) > workflow.MaxFindings {
				result.FindingsOmitted += len(result.Findings) - workflow.MaxFindings
				result.Findings = result.Findings[:workflow.MaxFindings]
			}
			if result.Status == "failed" && (result.WorktreeSHA256 == "" || (len(result.Findings) == 0 && result.FindingsOmitted == 0)) {
				result.Status = "blocked"
			}
			if result.Status == "pass" && result.CoverageStatus == "partial" {
				result.Status = "blocked"
			}
			return rep, result, workflowExit(result.Status)
		}
	} else {
		base, policy, policyDigest, e := studio.ApprovedArchitecture(opts.Project, manifest, digest)
		if e != nil {
			return fail("projet ou approbation d'architecture non vérifiable")
		}
		p = workflow.Pins{Kind: "architecture", ApprovalPath: manifest, ApprovalSHA256: digest, PolicyPath: policy, PolicySHA256: policyDigest, BaseCommit: base}
		data, e := readWorkflowPolicy(policy)
		if e != nil {
			return fail("politique approuvée non lisible")
		}
		review = func() (any, workflow.CheckResult, int) {
			rep, e := workflowquick.Review(r.ctx(), opts.Project, base, data, policyDigest)
			// Independently re-read the external owner approval after the scan.
			b, path, sha, again := studio.ApprovedArchitecture(opts.Project, manifest, digest)
			if e != nil || again != nil || base != b || policy != path || policyDigest != sha {
				rep.Status = "blocked"
				rep.Reason = "approval_changed_or_unavailable"
				rep.Architecture = nil
				rep.WorktreeSHA256 = ""
				rep.NextAction = "stop_and_review"
			}
			result := workflow.CheckResult{Kind: "architecture", Status: rep.Status, ApprovalSHA256: digest, PolicySHA256: policyDigest, BaseCommit: base, WorktreeSHA256: rep.WorktreeSHA256, ElapsedMS: rep.DurationMS, Findings: []workflow.Finding{}}
			if rep.Architecture != nil {
				result.CoverageStatus = rep.Architecture.Inventory.ScopeStatus
				result.FindingsOmitted = rep.Architecture.ActionsOmitted
				for _, f := range rep.Architecture.Actions {
					result.Findings = append(result.Findings, workflow.Finding{Code: f.Code, File: f.File, Line: f.Line})
				}
			}
			return rep, result, rep.ExitCode()
		}
	}
	if isQuick {
		rep, result, code := review()
		return r.printWorkflow(opts, sub, result.Status, code, rep, nil)
	}
	sessionPath := args[3]
	var session workflow.Session
	var sessionErr error
	if isStart {
		session, sessionErr = workflow.Start(opts.Project, sessionPath, p, workflow.DefaultMaxCorrections)
		if sessionErr != nil {
			return fail("session non créée : chemin, approbation ou fichier existant invalide")
		}
	} else {
		session, sessionErr = workflow.Load(opts.Project, sessionPath, p)
		if sessionErr != nil {
			return fail("session ou références non vérifiables")
		}
		if session.Terminal() {
			return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.workflow", "session terminée ; aucun nouveau contrôle ni correction autorisés"))
		}
	}
	report, result, code := review()
	result.SessionID = session.ID
	result.ExpectedChecks = &session.Checks
	decision, e := workflow.Advance(opts.Project, sessionPath, p, result)
	if e != nil {
		return fail("session non enregistrée : contrôle ou références non vérifiables")
	}
	if decision.Action == "stop" {
		code = ExitBlocked
	}
	return r.printWorkflow(opts, sub, result.Status, code, report, &decision)
}

func readWorkflowPolicy(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("invalid policy file")
	}
	b, e := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if e != nil || len(b) > 1<<20 {
		return nil, fmt.Errorf("invalid policy bytes")
	}
	return b, nil
}
func workflowExit(status string) int {
	if status == "pass" {
		return ExitOK
	}
	if status == "failed" {
		return ExitCheckFailed
	}
	return ExitBlocked
}
func (r *Runner) printWorkflow(opts globalOptions, sub, status string, code int, report any, d *workflow.Decision) int {
	// A terminal failure remains unvalidated even when the latest observed
	// check passed but the session integrity or progress rule required a stop.
	if d != nil && d.Action == "stop" {
		status = "blocked"
	}
	if opts.Format == "agent-json" {
		v := map[string]any{"schema_version": 1, "command": "workflow." + sub, "status": status, "exit_code": code, "result": report}
		if d != nil {
			v["decision"] = d
		}
		if e := json.NewEncoder(r.deps.Stdout).Encode(v); e != nil {
			return ExitInternal
		}
		return code
	}
	w := r.deps.Stdout
	if opts.Lang == "en" {
		fmt.Fprintf(w, "DevDoctor | Change review (%s) · %s\n", sub, status)
		switch q := report.(type) {
		case workflowquick.Report:
			if q.Reason != "" {
				fmt.Fprintf(w, "Reason: %q\n", q.Reason)
			}
			fmt.Fprintln(w, "Next action:", q.NextAction)
			if q.Architecture != nil {
				englishReview(w, *q.Architecture)
			}
		case gate.QuickReport:
			fmt.Fprintf(w, "%d changed files, %d checks selected, %d skipped, %d ms.\n", q.ChangedCount, q.SelectedCount, q.SkippedCount, q.DurationMS)
			for _, s := range q.Stages {
				fmt.Fprintf(w, "  %s | %s (%q)\n", s.Status, s.ID, s.Detail)
			}
			if q.Architecture != nil {
				englishReview(w, *q.Architecture)
			}
			fmt.Fprintln(w, "Approved commands run on a disposable copy without system-level isolation.")
		}
		if d != nil {
			fmt.Fprintf(w, "Action: %s · %d checks, %d/%d correction requests.\n", d.Action, d.Checks, d.Corrections, d.MaxCorrections)
		}
		fmt.Fprintln(w, "Development check only. Run the full independent gate before release.")
		return code
	}
	fmt.Fprintf(w, "DevDoctor | Contrôle des modifications (%s)\n", sub)
	switch q := report.(type) {
	case workflowquick.Report:
		fmt.Fprintln(w, q.HumanSummary())
		if q.Architecture != nil {
			printFrenchReview(w, *q.Architecture)
		}
		if q.Reason != "" {
			fmt.Fprintf(w, "Contrôle incomplet : %s\n", q.Reason)
		}
	case gate.QuickReport:
		fmt.Fprintf(w, "%d fichier(s) modifié(s), %d contrôle(s) sélectionné(s), %d non sélectionné(s), %d ms.\n", q.ChangedCount, q.SelectedCount, q.SkippedCount, q.DurationMS)
		for _, s := range q.Stages {
			fmt.Fprintf(w, "  %s | %s (%s)\n", s.Status, s.ID, frenchGateDetail(s.Detail, s.Status))
		}
		if q.Architecture != nil {
			printFrenchReview(w, *q.Architecture)
		}
		fmt.Fprintln(w, "Les commandes approuvées s'exécutent sur une copie jetable ; ce n'est pas un bac à sable système.")
	}
	if d != nil {
		fmt.Fprintf(w, "\nCycle : %d contrôle(s), %d/%d demande(s) de correction.\n%s\n", d.Checks, d.Corrections, d.MaxCorrections, d.Instruction)
	}
	fmt.Fprintln(w, "Contrôle de développement seulement. Exécuter le gate complet indépendant avant livraison ; aucune publication automatique.")
	return code
}
