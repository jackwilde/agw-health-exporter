package config

import (
	"fmt"
	"os"
)

const (
	minPort              = 1
	maxPort              = 65535
	defaultListenAddress = "127.0.0.1"
	defaultPort          = 9090
)

type ServerConfig struct {
	ListenAddress string `yaml:"listen_address"`
	Port          int    `yaml:"port"`
}

func (cfg *ServerConfig) setDefaults() {
	if cfg.ListenAddress == "" {
		if os.Getenv("EXPORTER_RUNTIME") == "container" {
			cfg.ListenAddress = "0.0.0.0"
		} else {
			cfg.ListenAddress = defaultListenAddress
		}
	}
	if cfg.Port == 0 {
		cfg.Port = defaultPort
	}
}

func (cfg *ServerConfig) Validate() error {
	if cfg.Port < minPort || cfg.Port > maxPort {
		return fmt.Errorf("invalid server port %d: must be between %d and %d", cfg.Port, minPort, maxPort)
	}
	return nil
}
