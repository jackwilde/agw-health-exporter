package config

import (
	"os"
	"testing"
)

func TestPollerConfig(t *testing.T) {
	tests := []struct {
		name  string
		input PollerConfig
		want  PollerConfig
	}{
		{
			name:  "defaults",
			input: PollerConfig{},
			want: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  29,
				Concurrency:     5,
			},
		},
		{
			name:  "custom interval",
			input: PollerConfig{IntervalSeconds: 20},
			want: PollerConfig{
				IntervalSeconds: 20,
				CacheTTL:        40,
				TimeoutSeconds:  19,
				Concurrency:     5,
			},
		},
		{
			name:  "custom cache TTL",
			input: PollerConfig{CacheTTL: 180},
			want: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        180,
				TimeoutSeconds:  29,
				Concurrency:     5,
			},
		},
		{
			name:  "custom timeout",
			input: PollerConfig{TimeoutSeconds: 10},
			want: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  10,
				Concurrency:     5,
			},
		},
		{
			name:  "maximum default timeout",
			input: PollerConfig{IntervalSeconds: 120},
			want: PollerConfig{
				IntervalSeconds: 120,
				CacheTTL:        240,
				TimeoutSeconds:  60,
				Concurrency:     5,
			},
		},
		{
			name:  "custom concurrency",
			input: PollerConfig{Concurrency: 10},
			want: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  29,
				Concurrency:     10,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.input
			cfg.setDefaults()

			if cfg != tc.want {
				t.Errorf("got %+v, want %+v", cfg, tc.want)
			}
		})
	}
}

func TestPollerValidate(t *testing.T) {
	tests := []struct {
		name    string
		input   PollerConfig
		wantErr bool
	}{
		{
			name: "interval minimum",
			input: PollerConfig{
				IntervalSeconds: 15,
				CacheTTL:        30,
				TimeoutSeconds:  14,
				Concurrency:     5,
			},
			wantErr: false,
		},
		{
			name: "interval below minimum",
			input: PollerConfig{
				IntervalSeconds: 14,
				CacheTTL:        30,
				TimeoutSeconds:  13,
				Concurrency:     5,
			},
			wantErr: true,
		},
		{
			name: "interval maximum",
			input: PollerConfig{
				IntervalSeconds: 3600,
				CacheTTL:        7200,
				TimeoutSeconds:  3599,
				Concurrency:     5,
			},
			wantErr: false,
		},
		{
			name: "interval above maximum",
			input: PollerConfig{
				IntervalSeconds: 3601,
				CacheTTL:        7202,
				TimeoutSeconds:  3600,
				Concurrency:     5,
			},
			wantErr: true,
		},
		{
			name: "cache TTL minimum",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        30,
				TimeoutSeconds:  29,
				Concurrency:     5,
			},
			wantErr: false,
		},
		{
			name: "cache TTL below minimum",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        29,
				TimeoutSeconds:  28,
				Concurrency:     5,
			},
			wantErr: true,
		},
		{
			name: "timeout minimum",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  1,
				Concurrency:     5,
			},
			wantErr: false,
		},
		{
			name: "timeout below minimum",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  0,
				Concurrency:     5,
			},
			wantErr: true,
		},
		{
			name: "timeout equal to interval",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  30,
				Concurrency:     5,
			},
			wantErr: true,
		},
		{
			name: "timeout above interval",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  31,
				Concurrency:     5,
			},
			wantErr: true,
		},
		{
			name: "concurrency minimum",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  29,
				Concurrency:     1,
			},
			wantErr: false,
		},
		{
			name: "concurrency below minimum",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  29,
				Concurrency:     0,
			},
			wantErr: true,
		},
		{
			name: "concurrency maximum",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  29,
				Concurrency:     20,
			},
			wantErr: false,
		},
		{
			name: "concurrency above maximum",
			input: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  29,
				Concurrency:     21,
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.input.Validate()

			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestPollerYamlUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    PollerConfig
		wantErr bool
	}{
		{
			name: "valid config",
			input: createTestFile(t, `---
poller:
  interval_seconds: 30
  cache_ttl_seconds: 60
  timeout_seconds: 20
  concurrency: 10
`),
			want: PollerConfig{
				IntervalSeconds: 30,
				CacheTTL:        60,
				TimeoutSeconds:  20,
				Concurrency:     10,
			},
			wantErr: false,
		},
		{
			name: "invalid config",
			input: createTestFile(t, `---
poller:
  interval_seconds: "10"
`),
			want:    PollerConfig{},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			file, err := os.Open(tc.input)
			if err != nil {
				t.Fatalf("failed to open test file: %v", err)
			}
			defer file.Close()

			cfg, err := yamlUnmarshal[Config](file)

			if (err != nil) != tc.wantErr {
				t.Fatalf("yamlUnmarshal() error = %v, wantErr %v", err, tc.wantErr)
			}

			if err != nil {
				return
			}

			if cfg.Poller != tc.want {
				t.Errorf("yamlUnmarshal() = %+v, want %+v", cfg.Poller, tc.want)
			}
		})
	}
}
