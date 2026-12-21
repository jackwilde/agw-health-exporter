package config

import (
	"fmt"
	"io"
	"os"
	"strings"

	"go.yaml.in/yaml/v4"
)

func yamlUnmarshal[T any](file io.Reader) (*T, error) {
	var model T

	if err := yaml.NewDecoder(file).Decode(&model); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &model, nil
}

func parseValue(s string) (string, error) {
	if v, ok := strings.CutPrefix(s, "env:"); ok {
		value, exists := os.LookupEnv(v)
		if !exists {
			return "", fmt.Errorf("environment variable %s not set", v)
		}
		if value == "" {
			return "", fmt.Errorf("environment variable %s is empty", v)
		}
		return value, nil
	}

	if v, ok := strings.CutPrefix(s, "file:"); ok {
		data, err := os.ReadFile(v)
		if err != nil {
			return "", fmt.Errorf("failed to read file %s: %w", v, err)
		}
		value := strings.TrimRight(string(data), "\r\n")
		if value == "" {
			return "", fmt.Errorf("file %s is empty", v)
		}
		return value, nil
	}

	return s, nil
}
