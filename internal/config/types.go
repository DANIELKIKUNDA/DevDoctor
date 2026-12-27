package config

type Config struct {
	Version        int
	Project        ProjectConfig
	DefaultProfile string
	Execution      ExecutionConfig
	Logging        LoggingConfig
	Profiles       map[string]ProfileConfig
	Checks         map[string]CheckConfig
	Policies       PoliciesConfig
	Preflight      PreflightConfig
	Database       DatabaseConfig
}

type ProjectConfig struct {
	ID   string
	Name string
}

type ExecutionConfig struct {
	MaxParallel           int
	StateDir              string
	AllowExternalStateDir bool
	ResourceLimits        map[string]int
}

type LoggingConfig struct {
	Level  string
	Format string
}

type ProfileConfig struct {
	Description string
	Enabled     *bool
	Execution   ProfileExecutionConfig
}

type ProfileExecutionConfig struct {
	MaxParallel int
}

type CheckConfig struct {
	Adapter       string
	Enabled       *bool
	AlwaysRun     bool
	Command       CommandConfig
	DependsOn     []string
	Timeout       TimeoutConfig
	Retry         RetryConfig
	ResourceClass string
	Priority      int
}

type CommandConfig struct {
	Executable string
	Args       []string
	WorkingDir string
}

type TimeoutConfig struct {
	Startup string
	Idle    string
	Hard    string
}

type RetryConfig struct {
	MaxAttempts int
	Backoff     string
}

type PoliciesConfig struct {
	Architecture  string
	Quality       string
	Certification string
}

type Resolved struct {
	Config         Config
	Root           string
	ConfigPath     string
	StateDir       string
	Profile        string
	MaxParallel    int
	ResourceLimits map[string]int
	PolicyPaths    PoliciesConfig
}

type PreflightConfig struct {
	DiskMinMB int
	Tools     map[string]ToolRequirement
	Variables map[string]VariableRequirement
	Services  map[string]ServiceRequirement
	Paths     map[string]PathRequirement
}

type ToolRequirement struct {
	Executable      string
	VersionArgs     []string
	VersionContains string
	Required        bool
}
type VariableRequirement struct {
	Required bool
	Secret   bool
}
type ServiceRequirement struct {
	Host     string
	Port     int
	Required bool
	Timeout  string
}
type PathRequirement struct {
	Path     string
	Required bool
	Writable bool
}

type DatabaseConfig struct {
	Enabled          bool
	Executable       string
	DSNEnv           string
	MigrationsDir    string
	MigrationTable   string
	StatementTimeout string
}
