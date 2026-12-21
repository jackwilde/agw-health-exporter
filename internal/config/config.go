package config

import (
	"fmt"
	"os"
)

type Config struct {
	Server ServerConfig `yaml:"server"`
	Poller PollerConfig `yaml:"poller"`
	Azure  AzureConfig  `yaml:"azure"`
}

func Load(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("config file not found: %w", err)
		}
		return nil, fmt.Errorf("failed to open config: %w", err)
	}
	defer file.Close()

	cfg, err := yamlUnmarshal[Config](file)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	cfg.setDefaults()

	if err := cfg.resolveValues(); err != nil {
		return nil, fmt.Errorf("failed to resolve config values: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("failed to prepare config: %w", err)
	}

	return cfg, nil
}

func (cfg *Config) setDefaults() {
	cfg.Server.setDefaults()
	cfg.Poller.setDefaults()
}

func (cfg *Config) resolveValues() error {
	if err := cfg.Azure.resolveValues(); err != nil {
		return fmt.Errorf("azure configuration: %w", err)
	}

	return nil
}

func (cfg *Config) Validate() error {
	if err := cfg.Server.Validate(); err != nil {
		return fmt.Errorf("server configuration: %w", err)
	}
	if err := cfg.Poller.Validate(); err != nil {
		return fmt.Errorf("poller configuration: %w", err)
	}
	if err := cfg.Azure.Validate(); err != nil {
		return fmt.Errorf("azure configuration: %w", err)
	}
	return nil
}
