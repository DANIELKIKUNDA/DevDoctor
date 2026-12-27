package config

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/identity"
)

var projectIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
var profileIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func validateAndResolve(cfg Config, root, configPath, requestedProfile string) (Resolved, error) {
	const op = "config.Validate"
	if cfg.Version == 0 {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "configuration version is required")
	}
	if cfg.Version != SchemaVersion {
		e := apperr.New(apperr.CodeConfigVersion, op, fmt.Sprintf("unsupported configuration version %d; supported version is %d", cfg.Version, SchemaVersion))
		apperr.WithDetail(e, "supported_version", fmt.Sprint(SchemaVersion))
		return Resolved{}, e
	}

	cfg.Project.Name = strings.TrimSpace(cfg.Project.Name)
	if cfg.Project.Name == "" {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "project.name is required")
	}
	if len(cfg.Project.Name) > 128 {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "project.name must not exceed 128 bytes")
	}
	cfg.Project.ID = strings.TrimSpace(cfg.Project.ID)
	if cfg.Project.ID == "" {
		cfg.Project.ID = slugProjectID(cfg.Project.Name)
	}
	if !projectIDPattern.MatchString(cfg.Project.ID) {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "project.id must match [a-z0-9][a-z0-9-]{0,63}")
	}

	if cfg.Execution.MaxParallel == 0 {
		cfg.Execution.MaxParallel = 2
	}
	if cfg.Execution.MaxParallel < 1 || cfg.Execution.MaxParallel > 64 {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "execution.max_parallel must be between 1 and 64")
	}
	if cfg.Execution.ResourceLimits == nil {
		cfg.Execution.ResourceLimits = map[string]int{}
	}
	for class, limit := range cfg.Execution.ResourceLimits {
		if !profileIDPattern.MatchString(class) {
			return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, fmt.Sprintf("invalid execution.resource_limits class %q", class))
		}
		if limit < 1 || limit > 64 {
			return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, fmt.Sprintf("execution.resource_limits.%s must be between 1 and 64", class))
		}
	}
	if strings.TrimSpace(cfg.Execution.StateDir) == "" {
		cfg.Execution.StateDir = ".devdoctor-state"
	}
	if err := ensureNoNUL("execution.state_dir", cfg.Execution.StateDir); err != nil {
		return Resolved{}, apperr.Wrap(apperr.CodeConfigInvalid, op, err.Error(), err)
	}

	cfg.Logging.Level = strings.ToLower(strings.TrimSpace(cfg.Logging.Level))
	if cfg.Logging.Level == "" {
		cfg.Logging.Level = "info"
	}
	if !contains([]string{"debug", "info", "warn", "error"}, cfg.Logging.Level) {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "logging.level must be one of debug, info, warn, error")
	}
	cfg.Logging.Format = strings.ToLower(strings.TrimSpace(cfg.Logging.Format))
	if cfg.Logging.Format == "" {
		cfg.Logging.Format = "text"
	}
	if !contains([]string{"text", "json"}, cfg.Logging.Format) {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "logging.format must be text or json")
	}

	for name, profile := range cfg.Profiles {
		if !profileIDPattern.MatchString(name) {
			return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, fmt.Sprintf("invalid profile id %q", name))
		}
		if profile.Execution.MaxParallel < 0 || profile.Execution.MaxParallel > 64 {
			return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, fmt.Sprintf("profiles.%s.execution.max_parallel must be between 1 and 64 when set", name))
		}
	}

	profileName, err := resolveProfile(cfg, requestedProfile)
	if err != nil {
		return Resolved{}, err
	}
	maxParallel := cfg.Execution.MaxParallel
	if profileName != "" {
		profile := cfg.Profiles[profileName]
		if profile.Execution.MaxParallel > 0 {
			maxParallel = profile.Execution.MaxParallel
		}
	}

	if err := validateChecks(cfg.Checks); err != nil {
		return Resolved{}, apperr.Wrap(apperr.CodeConfigInvalid, op, "invalid check configuration", err)
	}
	if err := validatePreflight(cfg.Preflight); err != nil {
		return Resolved{}, apperr.Wrap(apperr.CodeConfigInvalid, op, "invalid preflight configuration", err)
	}
	if err := validateDatabase(cfg.Database); err != nil {
		return Resolved{}, apperr.Wrap(apperr.CodeConfigInvalid, op, "invalid database configuration", err)
	}

	stateDir := resolvePath(root, cfg.Execution.StateDir)
	if !cfg.Execution.AllowExternalStateDir && !sameOrChildPath(stateDir, root) {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "execution.state_dir must stay inside the project root unless allow_external_state_dir is true")
	}
	configDir := filepath.Clean(filepath.Join(root, ".devdoctor"))
	if sameOrChildPath(stateDir, configDir) {
		return Resolved{}, apperr.New(apperr.CodeConfigInvalid, op, "execution.state_dir must not be inside the versioned .devdoctor configuration directory")
	}

	policies := PoliciesConfig{
		Architecture:  resolvePath(root, cfg.Policies.Architecture),
		Quality:       resolvePath(root, cfg.Policies.Quality),
		Certification: resolvePath(root, cfg.Policies.Certification),
	}
	return Resolved{
		Config:         cfg,
		Root:           root,
		ConfigPath:     configPath,
		StateDir:       stateDir,
		Profile:        profileName,
		MaxParallel:    maxParallel,
		ResourceLimits: cloneIntMap(cfg.Execution.ResourceLimits),
		PolicyPaths:    policies,
	}, nil
}

func cloneIntMap(in map[string]int) map[string]int {
	out := make(map[string]int, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func resolveProfile(cfg Config, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	name := requested
	if name == "" {
		name = strings.TrimSpace(cfg.DefaultProfile)
	}
	if name == "" {
		if _, ok := cfg.Profiles["local"]; ok {
			name = "local"
		}
	}
	if name == "" {
		return "", nil
	}
	profile, ok := cfg.Profiles[name]
	if !ok {
		e := apperr.New(apperr.CodeProfileInvalid, "config.ResolveProfile", fmt.Sprintf("profile %q does not exist", name))
		if len(cfg.Profiles) > 0 {
			keys := make([]string, 0, len(cfg.Profiles))
			for key := range cfg.Profiles {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			apperr.WithDetail(e, "available_profiles", strings.Join(keys, ","))
		}
		return "", e
	}
	if profile.Enabled != nil && !*profile.Enabled {
		return "", apperr.New(apperr.CodeProfileInvalid, "config.ResolveProfile", fmt.Sprintf("profile %q is disabled", name))
	}
	return name, nil
}

func validateChecks(checks map[string]CheckConfig) error {
	for id, check := range checks {
		if check.AlwaysRun && check.Enabled != nil && !*check.Enabled {
			return fmt.Errorf("checks.%s always_run cannot be disabled", id)
		}
		if !identity.ValidCheckID(id) {
			return fmt.Errorf("check id %q must match [A-Za-z0-9][A-Za-z0-9._-]{0,63}", id)
		}
		check.Adapter = strings.TrimSpace(check.Adapter)
		if check.Adapter == "" {
			return fmt.Errorf("checks.%s.adapter is required", id)
		}
		if strings.TrimSpace(check.Command.Executable) == "" {
			return fmt.Errorf("checks.%s.command.executable is required", id)
		}
		if err := ensureNoNUL("checks."+id+".command.executable", check.Command.Executable); err != nil {
			return err
		}
		if err := ensureNoNUL("checks."+id+".command.working_dir", check.Command.WorkingDir); err != nil {
			return err
		}
		if wd := strings.TrimSpace(check.Command.WorkingDir); wd != "" {
			if looksAbsoluteCrossPlatform(wd) {
				return fmt.Errorf("checks.%s.command.working_dir must be project-relative", id)
			}
			clean := filepath.Clean(filepath.FromSlash(wd))
			if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
				return fmt.Errorf("checks.%s.command.working_dir must not escape the project root", id)
			}
		}
		for i, arg := range check.Command.Args {
			if err := ensureNoNUL(fmt.Sprintf("checks.%s.command.args[%d]", id, i), arg); err != nil {
				return err
			}
		}
		if class := strings.TrimSpace(check.ResourceClass); class != "" {
			if !profileIDPattern.MatchString(class) {
				return fmt.Errorf("checks.%s.resource_class has an invalid identifier", id)
			}
		}
		if check.Priority < -100 || check.Priority > 100 {
			return fmt.Errorf("checks.%s.priority must be between -100 and 100", id)
		}
		for field, raw := range map[string]string{"startup": check.Timeout.Startup, "idle": check.Timeout.Idle, "hard": check.Timeout.Hard} {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			d, err := time.ParseDuration(raw)
			if err != nil || d <= 0 {
				return fmt.Errorf("checks.%s.timeout.%s must be a positive Go duration", id, field)
			}
		}
		if check.Retry.MaxAttempts < 0 || check.Retry.MaxAttempts > 10 {
			return fmt.Errorf("checks.%s.retry.max_attempts must be between 1 and 10 when set", id)
		}
		if check.Retry.Backoff != "" {
			d, err := time.ParseDuration(check.Retry.Backoff)
			if err != nil || d <= 0 {
				return fmt.Errorf("checks.%s.retry.backoff must be a positive Go duration", id)
			}
		}
		seen := make(map[string]struct{})
		for _, dependency := range check.DependsOn {
			if dependency == id {
				return fmt.Errorf("checks.%s.depends_on cannot reference itself", id)
			}
			if _, ok := checks[dependency]; !ok {
				return fmt.Errorf("checks.%s.depends_on references unknown check %q", id, dependency)
			}
			if _, duplicate := seen[dependency]; duplicate {
				return fmt.Errorf("checks.%s.depends_on contains duplicate %q", id, dependency)
			}
			seen[dependency] = struct{}{}
		}
	}
	return nil
}

func slugProjectID(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	lastDash := false
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	value := strings.Trim(b.String(), "-")
	if len(value) > 64 {
		value = strings.TrimRight(value[:64], "-")
	}
	if value == "" {
		value = "project"
	}
	return value
}

func looksAbsoluteCrossPlatform(value string) bool {
	value = strings.TrimSpace(value)
	if filepath.IsAbs(value) || strings.HasPrefix(value, `\`) || strings.HasPrefix(value, "/") {
		return true
	}
	if len(value) >= 2 && ((value[0] >= 'A' && value[0] <= 'Z') || (value[0] >= 'a' && value[0] <= 'z')) && value[1] == ':' {
		return true
	}
	return false
}

func sameOrChildPath(path, parent string) bool {
	path = filepath.Clean(path)
	parent = filepath.Clean(parent)
	if path == parent {
		return true
	}
	rel, err := filepath.Rel(parent, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func validatePreflight(p PreflightConfig) error {
	if p.DiskMinMB < 0 {
		return fmt.Errorf("preflight.disk_min_mb must be >= 0")
	}
	for id, t := range p.Tools {
		if !profileIDPattern.MatchString(id) {
			return fmt.Errorf("invalid preflight tool id %q", id)
		}
		if strings.TrimSpace(t.Executable) == "" {
			return fmt.Errorf("preflight.tools.%s.executable is required", id)
		}
		if err := ensureNoNUL("preflight.tools."+id+".executable", t.Executable); err != nil {
			return err
		}
	}
	for id, s := range p.Services {
		if !profileIDPattern.MatchString(id) {
			return fmt.Errorf("invalid service id %q", id)
		}
		if s.Host == "" {
			return fmt.Errorf("preflight.services.%s.host is required", id)
		}
		if s.Port < 1 || s.Port > 65535 {
			return fmt.Errorf("preflight.services.%s.port must be 1..65535", id)
		}
		if s.Timeout != "" {
			d, e := time.ParseDuration(s.Timeout)
			if e != nil || d <= 0 {
				return fmt.Errorf("preflight.services.%s.timeout must be positive duration", id)
			}
		}
	}
	for id, v := range p.Variables {
		_ = v
		if !profileIDPattern.MatchString(id) {
			return fmt.Errorf("invalid environment variable id %q", id)
		}
	}
	for id, x := range p.Paths {
		if !profileIDPattern.MatchString(id) {
			return fmt.Errorf("invalid path requirement id %q", id)
		}
		if strings.TrimSpace(x.Path) == "" {
			return fmt.Errorf("preflight.paths.%s.path is required", id)
		}
		if looksAbsoluteCrossPlatform(x.Path) {
			return fmt.Errorf("preflight.paths.%s.path must be project-relative", id)
		}
		clean := filepath.Clean(filepath.FromSlash(x.Path))
		if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("preflight.paths.%s.path must not escape project root", id)
		}
	}
	return nil
}

var dbIdentifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)

func validateDatabase(d DatabaseConfig) error {
	if !d.Enabled {
		return nil
	}
	if strings.TrimSpace(d.DSNEnv) == "" {
		return fmt.Errorf("database.dsn_env is required when database.enabled=true")
	}
	if !profileIDPattern.MatchString(d.DSNEnv) {
		return fmt.Errorf("database.dsn_env must be a safe environment variable name")
	}
	if d.MigrationsDir != "" {
		if looksAbsoluteCrossPlatform(d.MigrationsDir) {
			return fmt.Errorf("database.migrations_dir must be project-relative")
		}
		clean := filepath.Clean(filepath.FromSlash(d.MigrationsDir))
		if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("database.migrations_dir must not escape project root")
		}
	}
	if d.MigrationTable != "" && !dbIdentifierPattern.MatchString(d.MigrationTable) {
		return fmt.Errorf("database.migration_table contains unsafe identifier characters")
	}
	if d.StatementTimeout != "" {
		dur, err := time.ParseDuration(d.StatementTimeout)
		if err != nil || dur <= 0 {
			return fmt.Errorf("database.statement_timeout must be a positive duration")
		}
	}
	return nil
}
