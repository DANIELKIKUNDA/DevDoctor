package cli

import (
	"encoding/json"
	"fmt"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/audit"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/behavioraudit"
)

func (r *Runner) expectedAudit(opts globalOptions, args []string) int {
	code, status, total := ExitBlocked, "error", 0
	diff := []string{}
	if len(args) == 4 {
		if data, err := audit.ReadPolicy(args[3]); err == nil {
			if ids, n, e := behavioraudit.CheckExpected(args[1], args[2], data); e == nil {
				diff, total = ids, n
				code, status = ExitOK, "pass"
				if len(ids) != 0 {
					code, status = ExitCheckFailed, "failed"
				}
			}
		}
	}
	if opts.Format == "agent-json" {
		report := map[string]any{"schema_version": 1, "command": "audit.expected", "status": status, "exit_code": code, "expected_count": total, "different_or_missing": diff, "project_executed": false, "provenance_verified": false}
		if json.NewEncoder(r.deps.Stdout).Encode(report) != nil {
			return ExitInternal
		}
		return code
	}
	if status == "error" {
		fmt.Fprintln(r.deps.Stdout, opts.say("Comparaison bloquée. Vérifier les fichiers, les identifiants et l’empreinte.", "Comparison blocked. Check files, scenario IDs and digest."))
	} else {
		fmt.Fprintf(r.deps.Stdout, opts.say("Scénarios attendus · %d. Différents ou absents · %d %v\n", "Expected scenarios · %d. Different or missing · %d %v\n"), total, len(diff), diff)
	}
	fmt.Fprintln(r.deps.Stdout, opts.say("Données fournies uniquement. Aucun projet exécuté. Origine et fraîcheur à vérifier séparément.", "Supplied data only. No project executed. Verify provenance and freshness separately."))
	return code
}
