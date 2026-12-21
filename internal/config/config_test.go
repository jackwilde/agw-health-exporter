package config

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jackwilde/agw-health-exporter/internal/azure"
)

func validServerConfig() ServerConfig {

	return ServerConfig{
		Port:          9090,
		ListenAddress: "127.0.0.1",
	}
}

func validPollerConfig() PollerConfig {
	return PollerConfig{
		IntervalSeconds: 30,
		CacheTTL:        60,
		TimeoutSeconds:  15,
		Concurrency:     5,
	}
}

func validMinimalYAML() string {
	return `---
azure:
  auth:
    default:
      type: azure_cli
  application_gateways:
    - name: test-gateway
      resource_group: test-rg
      subscription_id: test-subscription
      auth_profile: default
`
}

func validCustomConfigYAML() string {
	return `---
server:
  listen_address: "0.0.0.0"
  port: 8080

poller:
  interval_seconds: 30
  cache_ttl_seconds: 60
  timeout_seconds: 15
  concurrency: 10

azure:
  auth:
    sp:
      type: "service_principal"
      tenant_id: "test-tenant-id"
      client_id: "test-client-id"
      client_secret: "env:CLIENT_SECRET"
    cli:
      type: "azure_cli"

  application_gateways:
    - name: "test-gateway-01"
      resource_group: "test-rg-01"
      subscription_id: "test-subscription-id-01"
      auth_profile: "sp"

    - name: "test-gateway-02"
      resource_group: "test-rg-02"
      subscription_id: "test-subscription-id-02"
      auth_profile: "cli"
`
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		input   Config
		wantErr bool
	}{
		{
			name: "valid default configuration",
			input: Config{
				Server: validServerConfig(),
				Poller: validPollerConfig(),
				Azure:  validAzureConfig(),
			},
			wantErr: false,
		},
		{
			name: "valid full custom config",
			input: Config{
				Server: ServerConfig{
					Port:          8080,
					ListenAddress: "0.0.0.0",
				},
				Poller: PollerConfig{
					IntervalSeconds: 60,
					CacheTTL:        120,
					TimeoutSeconds:  30,
					Concurrency:     10,
				},
				Azure: AzureConfig{
					Auth: map[string]AuthConfig{
						"default": {
							Type:         azure.ServicePrincipalCredential,
							ClientID:     "test-client-id",
							ClientSecret: "test-client-secret",
							TenantID:     "test-tenant-id",
						},
					},
					ApplicationGateways: []ApplicationGatewayConfig{
						{
							Name:           "test-gateway",
							ResourceGroup:  "test-rg",
							SubscriptionID: "test-subscription-id",
							AuthProfile:    "default",
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name: "empty config",
			input: Config{
				Server: ServerConfig{},
				Poller: PollerConfig{},
				Azure:  AzureConfig{},
			},
			wantErr: true,
		},
		{
			name: "invalid server config",
			input: Config{
				Server: ServerConfig{
					Port:          65536,
					ListenAddress: "127.0.0.1",
				},
				Poller: validPollerConfig(),
				Azure:  validAzureConfig(),
			},
			wantErr: true,
		},
		{
			name: "invalid poller config",
			input: Config{
				Server: validServerConfig(),
				Poller: PollerConfig{
					IntervalSeconds: 30,
					CacheTTL:        60,
					TimeoutSeconds:  31,
					Concurrency:     5,
				},
				Azure: validAzureConfig(),
			},
			wantErr: true,
		},
		{
			name: "invalid azure config",
			input: Config{
				Server: validServerConfig(),
				Poller: validPollerConfig(),
				Azure:  AzureConfig{},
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

func TestConfigLoad(t *testing.T) {
	t.Setenv("CLIENT_SECRET", "test-client-secret")

	tests := []struct {
		name    string
		input   string
		want    Config
		wantErr bool
	}{
		{
			name:  "valid minimal configuration",
			input: createTestFile(t, validMinimalYAML()),
			want: Config{
				Server: ServerConfig{
					ListenAddress: "127.0.0.1",
					Port:          9090,
				},
				Poller: PollerConfig{
					IntervalSeconds: 30,
					CacheTTL:        60,
					TimeoutSeconds:  29,
					Concurrency:     5,
				},
				Azure: AzureConfig{
					Auth: map[string]AuthConfig{
						"default": {
							Type: azure.AzCLICredential,
						},
					},
					ApplicationGateways: []ApplicationGatewayConfig{
						{
							Name:           "test-gateway",
							ResourceGroup:  "test-rg",
							SubscriptionID: "test-subscription",
							AuthProfile:    "default",
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name:  "valid custom configuration with environment variable",
			input: createTestFile(t, validCustomConfigYAML()),
			want: Config{
				Server: ServerConfig{
					ListenAddress: "0.0.0.0",
					Port:          8080,
				},
				Poller: PollerConfig{
					IntervalSeconds: 30,
					CacheTTL:        60,
					TimeoutSeconds:  15,
					Concurrency:     10,
				},
				Azure: AzureConfig{
					Auth: map[string]AuthConfig{
						"sp": {
							Type:         azure.ServicePrincipalCredential,
							TenantID:     "test-tenant-id",
							ClientID:     "test-client-id",
							ClientSecret: "test-client-secret",
						},
						"cli": {
							Type: azure.AzCLICredential,
						},
					},
					ApplicationGateways: []ApplicationGatewayConfig{
						{
							Name:           "test-gateway-01",
							ResourceGroup:  "test-rg-01",
							SubscriptionID: "test-subscription-id-01",
							AuthProfile:    "sp",
						},
						{
							Name:           "test-gateway-02",
							ResourceGroup:  "test-rg-02",
							SubscriptionID: "test-subscription-id-02",
							AuthProfile:    "cli",
						},
					},
				},
			},
			wantErr: false,
		},
		{
			name:    "non-existent configuration file",
			input:   "non_existent_config.yaml",
			want:    Config{},
			wantErr: true,
		},
		{
			name:    "empty configuration",
			input:   createTestFile(t, ""),
			want:    Config{},
			wantErr: true,
		},
		{
			name:    "invalid YAML",
			input:   createTestFile(t, "azure: [invalid"),
			want:    Config{},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Load(tc.input)

			if (err != nil) != tc.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tc.wantErr)
			}

			if tc.wantErr {
				return
			}

			if cfg != nil && !reflect.DeepEqual(tc.want, *cfg) {
				t.Errorf("Config() = %+v, want %+v", *cfg, tc.want)
			}
		})
	}
}

func TestLoadUnreadableConfig(t *testing.T) {
	path := createTestFile(t, validMinimalYAML())

	if err := os.Chmod(path, 0000); err != nil {
		t.Fatal(err)
	}

	if file, err := os.Open(path); err == nil {
		file.Close()
		t.Skip("file permissions are not enforced")
	}

	if _, err := Load(path); err == nil {
		t.Fatal("Load() succeeded for an unreadable file")
	}
}

func TestLoadResolvesValuesBeforeValidation(t *testing.T) {
	t.Setenv("TEST_AUTH_PROFILE", "default")
	profileFile := createTestFile(t, "default\n")

	tests := []struct {
		name  string
		value string
	}{
		{name: "environment", value: "env:TEST_AUTH_PROFILE"},
		{name: "file", value: "file:" + profileFile},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			yaml := strings.Replace(validMinimalYAML(), "auth_profile: default",
				fmt.Sprintf("auth_profile: %q", tc.value), 1)
			cfg, err := Load(createTestFile(t, yaml))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if len(cfg.Azure.ApplicationGateways) != 1 {
				t.Fatalf("got %d gateways, want 1", len(cfg.Azure.ApplicationGateways))
			}
			if got := cfg.Azure.ApplicationGateways[0].AuthProfile; got != "default" {
				t.Errorf("AuthProfile = %q, want %q", got, "default")
			}
		})
	}
}

func TestLoadValidationErrorContext(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		context string
	}{
		{
			name:    "server",
			yaml:    "server:\n  port: 65536\n" + strings.TrimPrefix(validMinimalYAML(), "---\n"),
			context: "server configuration",
		},
		{
			name:    "poller",
			yaml:    "poller:\n  concurrency: 21\n" + strings.TrimPrefix(validMinimalYAML(), "---\n"),
			context: "poller configuration",
		},
		{
			name:    "azure",
			yaml:    strings.Replace(validMinimalYAML(), "auth_profile: default", "auth_profile: missing", 1),
			context: "azure configuration",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(createTestFile(t, tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.context) {
				t.Fatalf("Load() error = %v, want context %q", err, tc.context)
			}
		})
	}
}
