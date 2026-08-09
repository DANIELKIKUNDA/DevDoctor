package adapters

import (
	"fmt"
	"sort"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

func ParseRun(reg *Registry, checks map[string]config.CheckConfig, results map[string]domain.CheckResult) ([]diagnostics.Diagnostic, []error) {
	ids := make([]string, 0, len(results))
	for id := range results {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []diagnostics.Diagnostic
	var errs []error
	for _, id := range ids {
		r := results[id]
		if r.Status == domain.CheckPass || r.Status == domain.CheckSkipped || r.Status == domain.CheckBlocked {
			continue
		}
		c := checks[id]
		a, ok := reg.Get(c.Adapter)
		if !ok {
			a, _ = reg.Get("generic")
		}
		ds, err := a.Parse(r)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
			continue
		}
		out = append(out, ds...)
	}
	return diagnostics.Deduplicate(out), errs
}
