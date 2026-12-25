package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

func (r *Runner) runArchitectureDelta(opts globalOptions, args []string) int {
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, "Usage: devdoctor --project PATH --base FULL_COMMIT_SHA [--format agent-json] architecture delta TRUSTED_POLICY_YAML POLICY_SHA256")
		fmt.Fprintln(r.deps.Stdout, "Compare full scans using the pinned policy; old identical violations are reported, new violations block.")
		return ExitOK
	}
	if len(args) != 3 || args[0] != "delta" || opts.Base == "" || opts.Scope != "" || opts.Profile != "" {
		return r.fail(opts, apperr.New(apperr.CodeUsage, "cli.architecture.delta", "requires --base FULL_COMMIT_SHA architecture delta POLICY POLICY_SHA256; no --scope or --profile"))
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
	report, err := architecture.PinnedDelta(ctx, opts.Project, opts.Base, data, args[2])
	if err != nil {
		return r.fail(opts, apperr.Wrap(apperr.CodeConfigInvalid, "cli.architecture.delta", "architecture delta could not be verified", err))
	}
	status := "pass"
	code := ExitOK
	if len(report.New) > 0 {
		status = "failed"
		code = ExitCheckFailed
	}
	if opts.Format == "agent-json" {
		if err = json.NewEncoder(r.deps.Stdout).Encode(map[string]any{"schema_version": 2, "command": "architecture.delta", "status": status, "exit_code": code, "result": report}); err != nil {
			return ExitInternal
		}
	} else {
		fmt.Fprintf(r.deps.Stdout, "Architecture delta: %s | existing=%d new=%d resolved=%d baseline_checked=%d current_checked=%d\n", status, len(report.Existing), len(report.New), len(report.Resolved), report.Baseline.CheckedFiles, report.Current.CheckedFiles)
		fmt.Fprintf(r.deps.Stdout, "Base=%s head=%s policy_sha256=%s\n", report.Base, report.Head, report.PolicySHA256)
		for _, f := range report.New {
			fmt.Fprintf(r.deps.Stdout, "[NEW] %s %s:%d %s %s\n", f.Code, f.File, f.Line, f.Import, f.Message)
		}
	}
	return code
}
