package dg_config

import "time"

// DGDshConfig controls the managed upstream DeepSeek Harness runtimes.
type DGDshConfig struct {
	Enabled             bool     `yaml:"enabled" json:"enabled" toml:"enabled" comment:"Enable the managed DeepSeek Harness service"`
	ListenAddress       string   `yaml:"listen_address" json:"listen_address" toml:"listen_address" comment:"Manager listen address; use 0.0.0.0 only behind a trusted LAN boundary"`
	Port                int      `yaml:"port" json:"port" toml:"port" comment:"Manager HTTP port"`
	RuntimePort         int      `yaml:"runtime_port,omitempty" json:"runtime_port,omitempty" toml:"runtime_port,omitempty" comment:"Optional original DSH port override; zero keeps upstream configuration"`
	DataRoot            string   `yaml:"data_root" json:"data_root" toml:"data_root" comment:"Root for tenant runtime data"`
	WorkspaceRoot       string   `yaml:"workspace_root" json:"workspace_root" toml:"workspace_root" comment:"Only workspaces below this root may be registered"`
	RuntimeCommand      string   `yaml:"runtime_command" json:"runtime_command" toml:"runtime_command" comment:"Optional dsh launcher override"`
	RuntimeArguments    []string `yaml:"runtime_arguments" json:"runtime_arguments" toml:"runtime_arguments"`
	StartTimeoutSeconds int      `yaml:"start_timeout_seconds" json:"start_timeout_seconds" toml:"start_timeout_seconds" comment:"Maximum wait for dsh web readiness"`
	MaxRuntimes         int      `yaml:"max_runtimes" json:"max_runtimes" toml:"max_runtimes" comment:"Maximum simultaneously managed runtimes"`
	TLSCertFile         string   `yaml:"tls_cert_file" json:"tls_cert_file" toml:"tls_cert_file" comment:"Optional TLS certificate file"`
	TLSKeyFile          string   `yaml:"tls_key_file" json:"tls_key_file" toml:"tls_key_file" comment:"Optional TLS private key file"`
}

func (c *DGDshConfig) DGStartTimeout() time.Duration {
	if c == nil || c.StartTimeoutSeconds <= 0 {
		return 90 * time.Second
	}
	return time.Duration(c.StartTimeoutSeconds) * time.Second
}
