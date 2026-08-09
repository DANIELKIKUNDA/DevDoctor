package adapters

import (
	"fmt"
	"sort"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

func ParseRun(reg *Registry, checks map[string]config.CheckConfig, results map[string]domain.CheckResult) ([]diagnostics.Diagnostic, map[string]map[string]string, []error) {
	ids := make([]string, 0, len(results))
	for id := range results {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []diagnostics.Diagnostic
	observations := map[string]map[string]string{}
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
			errs = append(errs, fmt.Errorf("%s diagnostics: %w", id, err))
		} else {
			out = append(out, ds...)
		}
		obs, observeErr := a.Observe(r)
		if observeErr != nil {
			errs = append(errs, fmt.Errorf("%s observations: %w", id, observeErr))
		} else if len(obs) > 0 {
			observations[id] = obs
		}
	}
	return diagnostics.Deduplicate(out), observations, errs
}
