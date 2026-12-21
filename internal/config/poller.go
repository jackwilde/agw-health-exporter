package config

import "fmt"

const (
	defaultPollInterval = 30
	minPollInterval     = 15
	maxPollInterval     = 3600
	defaultConcurrency  = 5
	minConcurrency      = 1
	maxConcurrency      = 20
	defaultMaxTimeout   = 60
)

type PollerConfig struct {
	IntervalSeconds int `yaml:"interval_seconds"`
	CacheTTL        int `yaml:"cache_ttl_seconds"`
	TimeoutSeconds  int `yaml:"timeout_seconds"`
	Concurrency     int `yaml:"concurrency"`
}

func (cfg *PollerConfig) setDefaults() {
	if cfg.IntervalSeconds == 0 {
		cfg.IntervalSeconds = defaultPollInterval
	}

	if cfg.CacheTTL == 0 {
		cfg.CacheTTL = cfg.IntervalSeconds * 2
	}

	if cfg.TimeoutSeconds == 0 {
		cfg.TimeoutSeconds = min(cfg.IntervalSeconds-1, defaultMaxTimeout)
	}

	if cfg.Concurrency == 0 {
		cfg.Concurrency = defaultConcurrency
	}
}

func (cfg *PollerConfig) Validate() error {

	if cfg.IntervalSeconds < minPollInterval || cfg.IntervalSeconds > maxPollInterval {
		return fmt.Errorf(
			"poll interval must be between %d and %d seconds",
			minPollInterval,
			maxPollInterval,
		)
	}

	if cfg.CacheTTL < cfg.IntervalSeconds {
		return fmt.Errorf(
			"cache ttl must at least the poll interval (%d seconds)",
			cfg.IntervalSeconds,
		)
	}

	if cfg.TimeoutSeconds < 1 || cfg.TimeoutSeconds >= cfg.IntervalSeconds {
		return fmt.Errorf(
			"poll timeout must be between 1 and %d seconds",
			cfg.IntervalSeconds-1,
		)
	}

	if cfg.Concurrency < minConcurrency || cfg.Concurrency > maxConcurrency {
		return fmt.Errorf(
			"poll concurrency must be between %d and %d",
			minConcurrency,
			maxConcurrency,
		)
	}

	return nil
}
