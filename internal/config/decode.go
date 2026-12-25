package config

import (
	"fmt"
	"sort"
	"strings"
)

func decodeConfig(root *node) (Config, error) {
	m, err := expectMap(root, "root")
	if err != nil {
		return Config{}, err
	}
	if err := rejectUnknown(m, "root", "version", "project", "default_profile", "execution", "logging", "profiles", "checks", "policies", "preflight", "database"); err != nil {
		return Config{}, err
	}

	var cfg Config
	cfg.Profiles = make(map[string]ProfileConfig)
	cfg.Checks = make(map[string]CheckConfig)

	if n := m["version"]; n != nil {
		cfg.Version, err = expectInt(n, "version")
		if err != nil {
			return Config{}, err
		}
	}
	if n := m["project"]; n != nil {
		cfg.Project, err = decodeProject(n)
		if err != nil {
			return Config{}, err
		}
	}
	if n := m["default_profile"]; n != nil {
		cfg.DefaultProfile, err = expectString(n, "default_profile")
		if err != nil {
			return Config{}, err
		}
	}
	if n := m["execution"]; n != nil {
		cfg.Execution, err = decodeExecution(n, "execution")
		if err != nil {
			return Config{}, err
		}
	}
	if n := m["logging"]; n != nil {
		cfg.Logging, err = decodeLogging(n)
		if err != nil {
			return Config{}, err
		}
	}
	if n := m["profiles"]; n != nil {
		cfg.Profiles, err = decodeProfiles(n)
		if err != nil {
			return Config{}, err
		}
	}
	if n := m["checks"]; n != nil {
		cfg.Checks, err = decodeChecks(n)
		if err != nil {
			return Config{}, err
		}
	}
	if n := m["policies"]; n != nil {
		cfg.Policies, err = decodePolicies(n)
		if err != nil {
			return Config{}, err
		}
	}
	if n := m["preflight"]; n != nil {
		cfg.Preflight, err = decodePreflight(n)
		if err != nil {
			return Config{}, err
		}
	}
	if n := m["database"]; n != nil {
		cfg.Database, err = decodeDatabase(n)
		if err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

func decodeProject(n *node) (ProjectConfig, error) {
	m, err := expectMap(n, "project")
	if err != nil {
		return ProjectConfig{}, err
	}
	if err := rejectUnknown(m, "project", "id", "name"); err != nil {
		return ProjectConfig{}, err
	}
	var out ProjectConfig
	if x := m["id"]; x != nil {
		out.ID, err = expectString(x, "project.id")
		if err != nil {
			return ProjectConfig{}, err
		}
	}
	if x := m["name"]; x != nil {
		out.Name, err = expectString(x, "project.name")
		if err != nil {
			return ProjectConfig{}, err
		}
	}
	return out, nil
}

func decodeExecution(n *node, path string) (ExecutionConfig, error) {
	m, err := expectMap(n, path)
	if err != nil {
		return ExecutionConfig{}, err
	}
	if err := rejectUnknown(m, path, "max_parallel", "state_dir", "allow_external_state_dir", "resource_limits"); err != nil {
		return ExecutionConfig{}, err
	}
	var out ExecutionConfig
	if x := m["max_parallel"]; x != nil {
		out.MaxParallel, err = expectInt(x, path+".max_parallel")
		if err != nil {
			return ExecutionConfig{}, err
		}
	}
	if x := m["state_dir"]; x != nil {
		out.StateDir, err = expectString(x, path+".state_dir")
		if err != nil {
			return ExecutionConfig{}, err
		}
	}
	if x := m["allow_external_state_dir"]; x != nil {
		out.AllowExternalStateDir, err = expectBool(x, path+".allow_external_state_dir")
		if err != nil {
			return ExecutionConfig{}, err
		}
	}
	if x := m["resource_limits"]; x != nil {
		out.ResourceLimits, err = expectStringIntMap(x, path+".resource_limits")
		if err != nil {
			return ExecutionConfig{}, err
		}
	}
	return out, nil
}

func decodeLogging(n *node) (LoggingConfig, error) {
	m, err := expectMap(n, "logging")
	if err != nil {
		return LoggingConfig{}, err
	}
	if err := rejectUnknown(m, "logging", "level", "format"); err != nil {
		return LoggingConfig{}, err
	}
	var out LoggingConfig
	if x := m["level"]; x != nil {
		out.Level, err = expectString(x, "logging.level")
		if err != nil {
			return LoggingConfig{}, err
		}
	}
	if x := m["format"]; x != nil {
		out.Format, err = expectString(x, "logging.format")
		if err != nil {
			return LoggingConfig{}, err
		}
	}
	return out, nil
}

func decodeProfiles(n *node) (map[string]ProfileConfig, error) {
	m, err := expectMap(n, "profiles")
	if err != nil {
		return nil, err
	}
	out := make(map[string]ProfileConfig, len(m))
	for name, profileNode := range m {
		path := "profiles." + name
		pm, err := expectMap(profileNode, path)
		if err != nil {
			return nil, err
		}
		if err := rejectUnknown(pm, path, "description", "enabled", "execution"); err != nil {
			return nil, err
		}
		var profile ProfileConfig
		if x := pm["description"]; x != nil {
			profile.Description, err = expectString(x, path+".description")
			if err != nil {
				return nil, err
			}
		}
		if x := pm["enabled"]; x != nil {
			value, err := expectBool(x, path+".enabled")
			if err != nil {
				return nil, err
			}
			profile.Enabled = &value
		}
		if x := pm["execution"]; x != nil {
			em, err := expectMap(x, path+".execution")
			if err != nil {
				return nil, err
			}
			if err := rejectUnknown(em, path+".execution", "max_parallel"); err != nil {
				return nil, err
			}
			if p := em["max_parallel"]; p != nil {
				profile.Execution.MaxParallel, err = expectInt(p, path+".execution.max_parallel")
				if err != nil {
					return nil, err
				}
			}
		}
		out[name] = profile
	}
	return out, nil
}

func decodeChecks(n *node) (map[string]CheckConfig, error) {
	m, err := expectMap(n, "checks")
	if err != nil {
		return nil, err
	}
	out := make(map[string]CheckConfig, len(m))
	for id, checkNode := range m {
		path := "checks." + id
		cm, err := expectMap(checkNode, path)
		if err != nil {
			return nil, err
		}
		if err := rejectUnknown(cm, path, "adapter", "enabled", "always_run", "command", "depends_on", "timeout", "retry", "resource_class", "priority"); err != nil {
			return nil, err
		}
		var check CheckConfig
		if x := cm["adapter"]; x != nil {
			check.Adapter, err = expectString(x, path+".adapter")
			if err != nil {
				return nil, err
			}
		}
		if x := cm["enabled"]; x != nil {
			value, err := expectBool(x, path+".enabled")
			if err != nil {
				return nil, err
			}
			check.Enabled = &value
		}
		if x := cm["always_run"]; x != nil {
			check.AlwaysRun, err = expectBool(x, path+".always_run")
			if err != nil {
				return nil, err
			}
		}
		if x := cm["command"]; x != nil {
			check.Command, err = decodeCommand(x, path+".command")
			if err != nil {
				return nil, err
			}
		}
		if x := cm["depends_on"]; x != nil {
			check.DependsOn, err = expectStringSlice(x, path+".depends_on")
			if err != nil {
				return nil, err
			}
		}
		if x := cm["timeout"]; x != nil {
			check.Timeout, err = decodeTimeout(x, path+".timeout")
			if err != nil {
				return nil, err
			}
		}
		if x := cm["retry"]; x != nil {
			check.Retry, err = decodeRetry(x, path+".retry")
			if err != nil {
				return nil, err
			}
		}
		if x := cm["resource_class"]; x != nil {
			check.ResourceClass, err = expectString(x, path+".resource_class")
			if err != nil {
				return nil, err
			}
		}
		if x := cm["priority"]; x != nil {
			check.Priority, err = expectInt(x, path+".priority")
			if err != nil {
				return nil, err
			}
		}
		out[id] = check
	}
	return out, nil
}

func decodeCommand(n *node, path string) (CommandConfig, error) {
	m, err := expectMap(n, path)
	if err != nil {
		return CommandConfig{}, fmt.Errorf("%s must be a mapping with executable/args; shell command strings are intentionally rejected", path)
	}
	if err := rejectUnknown(m, path, "executable", "args", "working_dir"); err != nil {
		return CommandConfig{}, err
	}
	var out CommandConfig
	if x := m["executable"]; x != nil {
		out.Executable, err = expectString(x, path+".executable")
		if err != nil {
			return CommandConfig{}, err
		}
	}
	if x := m["args"]; x != nil {
		out.Args, err = expectStringSlice(x, path+".args")
		if err != nil {
			return CommandConfig{}, err
		}
	}
	if x := m["working_dir"]; x != nil {
		out.WorkingDir, err = expectString(x, path+".working_dir")
		if err != nil {
			return CommandConfig{}, err
		}
	}
	return out, nil
}

func decodeTimeout(n *node, path string) (TimeoutConfig, error) {
	m, err := expectMap(n, path)
	if err != nil {
		return TimeoutConfig{}, err
	}
	if err := rejectUnknown(m, path, "startup", "idle", "hard"); err != nil {
		return TimeoutConfig{}, err
	}
	var out TimeoutConfig
	for key, dest := range map[string]*string{"startup": &out.Startup, "idle": &out.Idle, "hard": &out.Hard} {
		if x := m[key]; x != nil {
			*dest, err = expectString(x, path+"."+key)
			if err != nil {
				return TimeoutConfig{}, err
			}
		}
	}
	return out, nil
}

func decodeRetry(n *node, path string) (RetryConfig, error) {
	m, err := expectMap(n, path)
	if err != nil {
		return RetryConfig{}, err
	}
	if err := rejectUnknown(m, path, "max_attempts", "backoff"); err != nil {
		return RetryConfig{}, err
	}
	var out RetryConfig
	if x := m["max_attempts"]; x != nil {
		out.MaxAttempts, err = expectInt(x, path+".max_attempts")
		if err != nil {
			return RetryConfig{}, err
		}
	}
	if x := m["backoff"]; x != nil {
		out.Backoff, err = expectString(x, path+".backoff")
		if err != nil {
			return RetryConfig{}, err
		}
	}
	return out, nil
}

func decodePolicies(n *node) (PoliciesConfig, error) {
	m, err := expectMap(n, "policies")
	if err != nil {
		return PoliciesConfig{}, err
	}
	if err := rejectUnknown(m, "policies", "architecture", "quality", "certification"); err != nil {
		return PoliciesConfig{}, err
	}
	var out PoliciesConfig
	for key, dest := range map[string]*string{"architecture": &out.Architecture, "quality": &out.Quality, "certification": &out.Certification} {
		if x := m[key]; x != nil {
			*dest, err = expectString(x, "policies."+key)
			if err != nil {
				return PoliciesConfig{}, err
			}
		}
	}
	return out, nil
}

func expectStringIntMap(n *node, path string) (map[string]int, error) {
	m, err := expectMap(n, path)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int, len(m))
	for key, value := range m {
		if strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("%s contains an empty key", path)
		}
		n, err := expectInt(value, path+"."+key)
		if err != nil {
			return nil, err
		}
		out[key] = n
	}
	return out, nil
}

func rejectUnknown(m map[string]*node, path string, allowed ...string) error {
	set := make(map[string]struct{}, len(allowed))
	for _, key := range allowed {
		set[key] = struct{}{}
	}
	var unknown []string
	for key := range m {
		if _, ok := set[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return fmt.Errorf("%s contains unknown key(s): %v", path, unknown)
}

func expectMap(n *node, path string) (map[string]*node, error) {
	if n == nil || n.kind != nodeMap {
		return nil, fmt.Errorf("%s must be a mapping", path)
	}
	return n.mapping, nil
}

func expectString(n *node, path string) (string, error) {
	if n == nil || n.kind != nodeScalar {
		return "", fmt.Errorf("%s must be a string", path)
	}
	value, ok := n.scalar.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", path)
	}
	return value, nil
}

func expectInt(n *node, path string) (int, error) {
	if n == nil || n.kind != nodeScalar {
		return 0, fmt.Errorf("%s must be an integer", path)
	}
	value, ok := n.scalar.(int)
	if !ok {
		return 0, fmt.Errorf("%s must be an integer", path)
	}
	return value, nil
}

func expectBool(n *node, path string) (bool, error) {
	if n == nil || n.kind != nodeScalar {
		return false, fmt.Errorf("%s must be a boolean", path)
	}
	value, ok := n.scalar.(bool)
	if !ok {
		return false, fmt.Errorf("%s must be a boolean", path)
	}
	return value, nil
}

func expectStringSlice(n *node, path string) ([]string, error) {
	if n == nil || n.kind != nodeSequence {
		return nil, fmt.Errorf("%s must be a sequence of strings", path)
	}
	out := make([]string, 0, len(n.sequence))
	for i, item := range n.sequence {
		value, err := expectString(item, fmt.Sprintf("%s[%d]", path, i))
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func decodePreflight(n *node) (PreflightConfig, error) {
	m, err := expectMap(n, "preflight")
	if err != nil {
		return PreflightConfig{}, err
	}
	if err := rejectUnknown(m, "preflight", "disk_min_mb", "tools", "variables", "services", "paths"); err != nil {
		return PreflightConfig{}, err
	}
	out := PreflightConfig{Tools: map[string]ToolRequirement{}, Variables: map[string]VariableRequirement{}, Services: map[string]ServiceRequirement{}, Paths: map[string]PathRequirement{}}
	if x := m["disk_min_mb"]; x != nil {
		out.DiskMinMB, err = expectInt(x, "preflight.disk_min_mb")
		if err != nil {
			return out, err
		}
	}
	if x := m["tools"]; x != nil {
		mm, e := expectMap(x, "preflight.tools")
		if e != nil {
			return out, e
		}
		for id, n := range mm {
			path := "preflight.tools." + id
			tm, e := expectMap(n, path)
			if e != nil {
				return out, e
			}
			if e = rejectUnknown(tm, path, "executable", "version_args", "version_contains", "required"); e != nil {
				return out, e
			}
			var v ToolRequirement
			if z := tm["executable"]; z != nil {
				v.Executable, e = expectString(z, path+".executable")
				if e != nil {
					return out, e
				}
			}
			if z := tm["version_args"]; z != nil {
				v.VersionArgs, e = expectStringSlice(z, path+".version_args")
				if e != nil {
					return out, e
				}
			}
			if z := tm["version_contains"]; z != nil {
				v.VersionContains, e = expectString(z, path+".version_contains")
				if e != nil {
					return out, e
				}
			}
			if z := tm["required"]; z != nil {
				v.Required, e = expectBool(z, path+".required")
				if e != nil {
					return out, e
				}
			}
			out.Tools[id] = v
		}
	}
	if x := m["variables"]; x != nil {
		mm, e := expectMap(x, "preflight.variables")
		if e != nil {
			return out, e
		}
		for id, n := range mm {
			path := "preflight.variables." + id
			vm, e := expectMap(n, path)
			if e != nil {
				return out, e
			}
			if e = rejectUnknown(vm, path, "required", "secret"); e != nil {
				return out, e
			}
			var v VariableRequirement
			if z := vm["required"]; z != nil {
				v.Required, e = expectBool(z, path+".required")
				if e != nil {
					return out, e
				}
			}
			if z := vm["secret"]; z != nil {
				v.Secret, e = expectBool(z, path+".secret")
				if e != nil {
					return out, e
				}
			}
			out.Variables[id] = v
		}
	}
	if x := m["services"]; x != nil {
		mm, e := expectMap(x, "preflight.services")
		if e != nil {
			return out, e
		}
		for id, n := range mm {
			path := "preflight.services." + id
			sm, e := expectMap(n, path)
			if e != nil {
				return out, e
			}
			if e = rejectUnknown(sm, path, "host", "port", "required", "timeout"); e != nil {
				return out, e
			}
			var v ServiceRequirement
			if z := sm["host"]; z != nil {
				v.Host, e = expectString(z, path+".host")
				if e != nil {
					return out, e
				}
			}
			if z := sm["port"]; z != nil {
				v.Port, e = expectInt(z, path+".port")
				if e != nil {
					return out, e
				}
			}
			if z := sm["required"]; z != nil {
				v.Required, e = expectBool(z, path+".required")
				if e != nil {
					return out, e
				}
			}
			if z := sm["timeout"]; z != nil {
				v.Timeout, e = expectString(z, path+".timeout")
				if e != nil {
					return out, e
				}
			}
			out.Services[id] = v
		}
	}
	if x := m["paths"]; x != nil {
		mm, e := expectMap(x, "preflight.paths")
		if e != nil {
			return out, e
		}
		for id, n := range mm {
			path := "preflight.paths." + id
			pm, e := expectMap(n, path)
			if e != nil {
				return out, e
			}
			if e = rejectUnknown(pm, path, "path", "required", "writable"); e != nil {
				return out, e
			}
			var v PathRequirement
			if z := pm["path"]; z != nil {
				v.Path, e = expectString(z, path+".path")
				if e != nil {
					return out, e
				}
			}
			if z := pm["required"]; z != nil {
				v.Required, e = expectBool(z, path+".required")
				if e != nil {
					return out, e
				}
			}
			if z := pm["writable"]; z != nil {
				v.Writable, e = expectBool(z, path+".writable")
				if e != nil {
					return out, e
				}
			}
			out.Paths[id] = v
		}
	}
	return out, nil
}

func decodeDatabase(n *node) (DatabaseConfig, error) {
	m, err := expectMap(n, "database")
	if err != nil {
		return DatabaseConfig{}, err
	}
	if err := rejectUnknown(m, "database", "enabled", "executable", "dsn_env", "migrations_dir", "migration_table", "statement_timeout"); err != nil {
		return DatabaseConfig{}, err
	}
	var out DatabaseConfig
	if x := m["enabled"]; x != nil {
		out.Enabled, err = expectBool(x, "database.enabled")
		if err != nil {
			return out, err
		}
	}
	for key, dest := range map[string]*string{
		"executable":        &out.Executable,
		"dsn_env":           &out.DSNEnv,
		"migrations_dir":    &out.MigrationsDir,
		"migration_table":   &out.MigrationTable,
		"statement_timeout": &out.StatementTimeout,
	} {
		if x := m[key]; x != nil {
			*dest, err = expectString(x, "database."+key)
			if err != nil {
				return out, err
			}
		}
	}
	return out, nil
}
