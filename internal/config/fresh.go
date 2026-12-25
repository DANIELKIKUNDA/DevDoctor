package config

// FreshChecks includes explicitly non-cacheable checks and all their
// dependents. Reusing a prior dependent result would bypass the fresh DAG.
func FreshChecks(checks map[string]CheckConfig) map[string]bool {
	fresh := map[string]bool{}
	for id, c := range checks {
		if c.AlwaysRun {
			fresh[id] = true
		}
	}
	changed := true
	for changed {
		changed = false
		for id, c := range checks {
			if fresh[id] {
				continue
			}
			for _, dep := range c.DependsOn {
				if fresh[dep] {
					fresh[id] = true
					changed = true
					break
				}
			}
		}
	}
	return fresh
}
