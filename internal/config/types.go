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
}

type ProjectConfig struct {
	ID   string
	Name string
}

type ExecutionConfig struct {
	MaxParallel           int
	StateDir              string
	AllowExternalStateDir bool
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
	Command       CommandConfig
	DependsOn     []string
	Timeout       TimeoutConfig
	Retry         RetryConfig
	ResourceClass string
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
	Config      Config
	Root        string
	ConfigPath  string
	StateDir    string
	Profile     string
	MaxParallel int
	PolicyPaths PoliciesConfig
}
