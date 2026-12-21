package config

import (
	"os"
	"testing"
)

func TestServerConfig(t *testing.T) {
	tests := []struct {
		name    string
		runtime string
		input   ServerConfig
		want    ServerConfig
	}{
		{
			name:  "check defaults",
			input: ServerConfig{},
			want: ServerConfig{
				Port:          9090,
				ListenAddress: "127.0.0.1",
			},
		},
		{
			name:  "check custom port",
			input: ServerConfig{Port: 8080},
			want: ServerConfig{
				Port:          8080,
				ListenAddress: "127.0.0.1",
			},
		},
		{
			name: "check custom address",
			input: ServerConfig{
				ListenAddress: "0.0.0.0",
			},
			want: ServerConfig{
				Port:          9090,
				ListenAddress: "0.0.0.0",
			},
		},
		{
			name:    "check container runtime",
			runtime: "container",
			input:   ServerConfig{},
			want: ServerConfig{
				Port:          9090,
				ListenAddress: "0.0.0.0",
			},
		},
		{
			name:    "check container runtime with custom address",
			runtime: "container",
			input: ServerConfig{
				ListenAddress: "127.0.0.1",
			},
			want: ServerConfig{
				Port:          9090,
				ListenAddress: "127.0.0.1",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.runtime != "" {
				os.Setenv("EXPORTER_RUNTIME", tc.runtime)
				defer os.Unsetenv("EXPORTER_RUNTIME")
			}
			cfg := tc.input
			cfg.setDefaults()

			if cfg != tc.want {
				t.Errorf("got %+v, want %+v", cfg, tc.want)
			}
		})
	}
}

func TestServerValidate(t *testing.T) {
	tests := []struct {
		name    string
		input   ServerConfig
		wantErr bool
	}{
		{
			name:    "lowest valid port",
			input:   ServerConfig{Port: 1},
			wantErr: false,
		},
		{
			name:    "highest valid port",
			input:   ServerConfig{Port: 65535},
			wantErr: false,
		},
		{
			name:    "port lower than minimum",
			input:   ServerConfig{Port: 0},
			wantErr: true,
		},
		{
			name:    "port higher than maximum",
			input:   ServerConfig{Port: 65536},
			wantErr: true,
		},
		{
			name:    "negative port",
			input:   ServerConfig{Port: -1},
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

func TestServerYamlUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    ServerConfig
		wantErr bool
	}{
		{
			name: "valid config",
			input: createTestFile(t, `---
server:
  listen_address: 0.0.0.0
  port: 8080
`),
			want: ServerConfig{
				ListenAddress: "0.0.0.0",
				Port:          8080,
			},
		},
		{
			name: "invalid config",
			input: createTestFile(t, `---
server:
  listen_address: 0.0.0.0
  port: "8080"
`),
			want:    ServerConfig{},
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

			if cfg.Server != tc.want {
				t.Errorf("yamlUnmarshal() = %+v, want %+v", cfg.Server, tc.want)
			}
		})
	}
}
