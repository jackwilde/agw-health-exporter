package config

import (
	"os"
	"testing"

	"github.com/jackwilde/agw-health-exporter/internal/azure"
)

func validAzureCLIAuth() AuthConfig {
	return AuthConfig{
		Type: azure.AzCLICredential,
	}
}

func validServicePrincipalAuth() AuthConfig {
	return AuthConfig{
		Type:         azure.ServicePrincipalCredential,
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		TenantID:     "tenant-id",
	}
}

func validManagedIdentityAuth() AuthConfig {
	return AuthConfig{
		Type: azure.ManagedIdentityCredential,
	}
}

func validWorkloadIdentityAuth() AuthConfig {
	return AuthConfig{
		Type: azure.WorkloadIdentityCredential,
	}
}

func validApplicationGatewayConfig() ApplicationGatewayConfig {
	return ApplicationGatewayConfig{
		Name:           "test-gateway",
		ResourceGroup:  "test-rg",
		SubscriptionID: "test-subscription",
		AuthProfile:    "default",
	}
}

func validAzureConfig() AzureConfig {
	return AzureConfig{
		Auth: map[string]AuthConfig{
			"default": validAzureCLIAuth(),
		},
		ApplicationGateways: []ApplicationGatewayConfig{
			validApplicationGatewayConfig(),
		},
	}
}

func TestAuthValidate(t *testing.T) {
	tests := []struct {
		name    string
		input   AuthConfig
		wantErr bool
	}{
		{
			name:    "valid azure cli auth config",
			input:   validAzureCLIAuth(),
			wantErr: false,
		},
		{
			name:    "valid service principal auth config",
			input:   validServicePrincipalAuth(),
			wantErr: false,
		},
		{
			name:    "Valid system assigned managed id config",
			input:   validManagedIdentityAuth(),
			wantErr: false,
		},
		{
			name:    "Valid workload managed id config",
			input:   validWorkloadIdentityAuth(),
			wantErr: false,
		},
		{
			name: "Valid user assigned managed id config with client id",
			input: AuthConfig{
				Type:     azure.ManagedIdentityCredential,
				ClientID: "client-id",
			},
			wantErr: false,
		},
		{
			name: "Valid user assigned managed id config with object id",
			input: AuthConfig{
				Type:     azure.ManagedIdentityCredential,
				ObjectID: "object-id",
			},
			wantErr: false,
		},
		{
			name: "Valid user assigned managed id config with resource id",
			input: AuthConfig{
				Type:       azure.ManagedIdentityCredential,
				ResourceID: "resource-id",
			},
			wantErr: false,
		},
		{
			name:    "empty auth profile",
			input:   AuthConfig{},
			wantErr: true,
		},
		{
			name: "unsupported auth type",
			input: AuthConfig{
				Type: "invalid",
			},
			wantErr: true,
		},
		{
			name: "managed identity with client and object IDs",
			input: AuthConfig{
				Type:     azure.ManagedIdentityCredential,
				ClientID: "client-id",
				ObjectID: "object-id",
			},
			wantErr: true,
		},
		{
			name: "managed identity with client and resource IDs",
			input: AuthConfig{
				Type:       azure.ManagedIdentityCredential,
				ClientID:   "client-id",
				ResourceID: "resource-id",
			},
			wantErr: true,
		},
		{
			name: "managed identity with object and resource IDs",
			input: AuthConfig{
				Type:       azure.ManagedIdentityCredential,
				ObjectID:   "object-id",
				ResourceID: "resource-id",
			},
			wantErr: true,
		},
		{
			name: "managed identity with all IDs",
			input: AuthConfig{
				Type:       azure.ManagedIdentityCredential,
				ClientID:   "client-id",
				ObjectID:   "object-id",
				ResourceID: "resource-id",
			},
			wantErr: true,
		},
		{
			name: "service principal missing client ID",
			input: AuthConfig{
				Type:         azure.ServicePrincipalCredential,
				ClientSecret: "client-secret",
				TenantID:     "tenant-id",
			},
			wantErr: true,
		},
		{
			name: "service principal missing client secret",
			input: AuthConfig{
				Type:     azure.ServicePrincipalCredential,
				ClientID: "client-id",
				TenantID: "tenant-id",
			},
			wantErr: true,
		},
		{
			name: "service principal missing tenant ID",
			input: AuthConfig{
				Type:         azure.ServicePrincipalCredential,
				ClientID:     "client-id",
				ClientSecret: "client-secret",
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

func TestAuthResolveValues(t *testing.T) {
	t.Setenv("CLIENT_ID", "test-client-id")
	t.Setenv("CLIENT_SECRET", "test-client-secret")
	t.Setenv("TENANT_ID", "test-tenant-id")

	wantConfig := AuthConfig{
		Type:         azure.ServicePrincipalCredential,
		ClientID:     "test-client-id",
		ClientSecret: "test-client-secret",
		TenantID:     "test-tenant-id",
	}

	tests := []struct {
		name    string
		input   AuthConfig
		want    AuthConfig
		wantErr bool
	}{
		{
			name: "resolve from environment variables",
			input: AuthConfig{
				Type:         azure.ServicePrincipalCredential,
				ClientID:     "env:CLIENT_ID",
				ClientSecret: "env:CLIENT_SECRET",
				TenantID:     "env:TENANT_ID",
			},
			want:    wantConfig,
			wantErr: false,
		},
		{
			name: "resolve from file",
			input: AuthConfig{
				Type:         azure.ServicePrincipalCredential,
				ClientID:     "file:" + createTestFile(t, "test-client-id\n"),
				ClientSecret: "file:" + createTestFile(t, "test-client-secret\n"),
				TenantID:     "file:" + createTestFile(t, "test-tenant-id\n"),
			},
			want:    wantConfig,
			wantErr: false,
		},
		{
			name: "resolve from string",
			input: AuthConfig{
				Type:         azure.ServicePrincipalCredential,
				ClientID:     "test-client-id",
				ClientSecret: "test-client-secret",
				TenantID:     "test-tenant-id",
			},
			want: wantConfig,
		},
		{
			name:  "empty credential fields",
			input: AuthConfig{},
			want:  AuthConfig{},
		},

		{
			name: "missing environment variable",
			input: AuthConfig{
				ClientID: "env:MISSING_CLIENT_ID",
			},
			wantErr: true,
		},
		{
			name: "missing secret file",
			input: AuthConfig{
				ClientSecret: "file:/nonexistent/secret.txt",
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.input.resolveValues()

			if (err != nil) != tc.wantErr {
				t.Fatalf("resolveValues() error = %v, wantErr %v", err, tc.wantErr)
			}

			if !tc.wantErr && tc.input != tc.want {
				t.Errorf("got %+v, want %+v", tc.input, tc.want)
			}
		})
	}
}

func TestAuthYamlUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    AuthConfig
		wantErr bool
	}{
		{
			name: "valid config",
			input: createTestFile(t, `---
azure:
  auth:
    default:
      type: managed_identity
      client_id: "test-client-id"
      client_secret: "test-client-secret"
      tenant_id: "test-tenant-id"
      resource_id: "test-resource-id"
      object_id: "test-object-id"
`),
			want: AuthConfig{
				Type:         azure.ManagedIdentityCredential,
				ClientID:     "test-client-id",
				ClientSecret: "test-client-secret",
				TenantID:     "test-tenant-id",
				ResourceID:   "test-resource-id",
				ObjectID:     "test-object-id",
			},
		},
		{
			name: "invalid config",
			input: createTestFile(t, `---
azure:
  auth:
    default:
      type: azure_cli
      client_id: [invalid]
`),
			want:    AuthConfig{},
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

			got, ok := cfg.Azure.Auth["default"]
			if !ok {
				t.Fatal("yamlUnmarshal() missing default auth profile")
			}
			if got != tc.want {
				t.Errorf("yamlUnmarshal() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestApplicationGatewayValidate(t *testing.T) {
	tests := []struct {
		name    string
		input   ApplicationGatewayConfig
		wantErr bool
	}{
		{
			name:    "valid gateway config",
			input:   validApplicationGatewayConfig(),
			wantErr: false,
		},
		{
			name:    "empty gateway config",
			input:   ApplicationGatewayConfig{},
			wantErr: true,
		},
		{
			name: "missing name",
			input: ApplicationGatewayConfig{
				ResourceGroup:  "test-rg",
				SubscriptionID: "test-subscription",
				AuthProfile:    "default",
			},
			wantErr: true,
		},
		{
			name: "missing resource group",
			input: ApplicationGatewayConfig{
				Name:           "test-gateway",
				SubscriptionID: "test-subscription",
				AuthProfile:    "default",
			},
			wantErr: true,
		},
		{
			name: "missing subscription ID",
			input: ApplicationGatewayConfig{
				Name:          "test-gateway",
				ResourceGroup: "test-rg",
				AuthProfile:   "default",
			},
			wantErr: true,
		},
		{
			name: "missing auth profile",
			input: ApplicationGatewayConfig{
				Name:           "test-gateway",
				ResourceGroup:  "test-rg",
				SubscriptionID: "test-subscription",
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

func TestApplicationGatewayResolveValues(t *testing.T) {
	t.Setenv("GATEWAY_NAME", "test-gateway")
	t.Setenv("RESOURCE_GROUP", "test-rg")
	t.Setenv("SUBSCRIPTION_ID", "test-subscription-id")
	t.Setenv("AUTH_PROFILE", "default")

	wantConfig := ApplicationGatewayConfig{
		Name:           "test-gateway",
		ResourceGroup:  "test-rg",
		SubscriptionID: "test-subscription-id",
		AuthProfile:    "default",
	}

	tests := []struct {
		name    string
		input   ApplicationGatewayConfig
		want    ApplicationGatewayConfig
		wantErr bool
	}{
		{
			name: "resolve from environment variables",
			input: ApplicationGatewayConfig{
				Name:           "env:GATEWAY_NAME",
				ResourceGroup:  "env:RESOURCE_GROUP",
				SubscriptionID: "env:SUBSCRIPTION_ID",
				AuthProfile:    "env:AUTH_PROFILE",
			},
			want:    wantConfig,
			wantErr: false,
		},
		{
			name: "resolve from file",
			input: ApplicationGatewayConfig{
				Name:           "file:" + createTestFile(t, "test-gateway\n"),
				ResourceGroup:  "file:" + createTestFile(t, "test-rg\n"),
				SubscriptionID: "file:" + createTestFile(t, "test-subscription-id\n"),
				AuthProfile:    "file:" + createTestFile(t, "default\n"),
			},
			want:    wantConfig,
			wantErr: false,
		},
		{
			name: "resolve from string",
			input: ApplicationGatewayConfig{
				Name:           "test-gateway",
				ResourceGroup:  "test-rg",
				SubscriptionID: "test-subscription-id",
				AuthProfile:    "default",
			},
			want: wantConfig,
		},
		{
			name:  "empty credential fields",
			input: ApplicationGatewayConfig{},
			want:  ApplicationGatewayConfig{},
		},

		{
			name: "missing environment variable",
			input: ApplicationGatewayConfig{
				Name: "env:MISSING_CLIENT_ID",
			},
			wantErr: true,
		},
		{
			name: "missing secret file",
			input: ApplicationGatewayConfig{
				Name: "file:/nonexistent/secret.txt",
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.input.resolveValues()

			if (err != nil) != tc.wantErr {
				t.Fatalf("resolveValues() error = %v, wantErr %v", err, tc.wantErr)
			}

			if !tc.wantErr && tc.input != tc.want {
				t.Errorf("got %+v, want %+v", tc.input, tc.want)
			}
		})
	}
}

func TestApplicationGatewayYamlUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    ApplicationGatewayConfig
		wantErr bool
	}{
		{
			name: "valid config",
			input: createTestFile(t, `---
azure:
  application_gateways:
    - name: test-gateway
      resource_group: test-rg
      subscription_id: test-subscription-id
      auth_profile: default
`),
			want: ApplicationGatewayConfig{
				Name:           "test-gateway",
				ResourceGroup:  "test-rg",
				SubscriptionID: "test-subscription-id",
				AuthProfile:    "default",
			},
			wantErr: false,
		},
		{
			name: "invalid config",
			input: createTestFile(t, `---
azure:
  application_gateways:
    - name: [invalid]
`),
			want:    ApplicationGatewayConfig{},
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

			if len(cfg.Azure.ApplicationGateways) == 0 {
				t.Fatal("yamlUnmarshal() missing application gateway config")
			}
			if got := cfg.Azure.ApplicationGateways[0]; got != tc.want {
				t.Errorf("yamlUnmarshal() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestAzureConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		input   AzureConfig
		wantErr bool
	}{
		{
			name:    "valid azure config",
			input:   validAzureConfig(),
			wantErr: false,
		},
		{
			name:    "empty azure config",
			input:   AzureConfig{},
			wantErr: true,
		},
		{
			name: "missing auth profile",
			input: AzureConfig{
				ApplicationGateways: []ApplicationGatewayConfig{
					validApplicationGatewayConfig(),
				},
			},
			wantErr: true,
		},
		{
			name: "invalid auth profile",
			input: AzureConfig{
				Auth: map[string]AuthConfig{
					"default": {},
				},
				ApplicationGateways: []ApplicationGatewayConfig{
					validApplicationGatewayConfig(),
				},
			},
			wantErr: true,
		},
		{
			name: "missing application gateway config",
			input: AzureConfig{
				Auth: map[string]AuthConfig{
					"default": validAzureCLIAuth(),
				},
			},
			wantErr: true,
		},
		{
			name: "invalid application gateway",
			input: AzureConfig{
				Auth: map[string]AuthConfig{
					"default": validAzureCLIAuth(),
				},
				ApplicationGateways: []ApplicationGatewayConfig{
					{},
				},
			},
			wantErr: true,
		},
		{
			name: "application gateway without matching auth profile",
			input: AzureConfig{
				Auth: map[string]AuthConfig{
					"custom": validAzureCLIAuth(),
				},
				ApplicationGateways: []ApplicationGatewayConfig{
					validApplicationGatewayConfig(),
				},
			},
			wantErr: true,
		},
		{
			name: "duplicate application gateway config",
			input: AzureConfig{
				Auth: map[string]AuthConfig{
					"default": validAzureCLIAuth(),
				},
				ApplicationGateways: []ApplicationGatewayConfig{
					validApplicationGatewayConfig(),
					validApplicationGatewayConfig(),
				},
			},
			wantErr: true,
		},
		{
			name: "duplicate gateway case insensitive",
			input: AzureConfig{
				Auth: map[string]AuthConfig{
					"default": validAzureCLIAuth(),
				},
				ApplicationGateways: []ApplicationGatewayConfig{
					validApplicationGatewayConfig(),
					{
						Name:           "TEST-GATEWAY",
						ResourceGroup:  "TEST-RG",
						SubscriptionID: "TEST-SUBSCRIPTION",
						AuthProfile:    "default",
					},
				},
			},
			wantErr: true,
		},
		{
			name: "same gateway name different resource group",
			input: AzureConfig{
				Auth: map[string]AuthConfig{
					"default": validAzureCLIAuth(),
				},
				ApplicationGateways: []ApplicationGatewayConfig{
					validApplicationGatewayConfig(),
					{
						Name:           "test-gateway",
						ResourceGroup:  "another-rg",
						SubscriptionID: "test-subscription",
						AuthProfile:    "default",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "same gateway name different subscription",
			input: AzureConfig{
				Auth: map[string]AuthConfig{
					"default": validAzureCLIAuth(),
				},
				ApplicationGateways: []ApplicationGatewayConfig{
					validApplicationGatewayConfig(),
					{
						Name:           "test-gateway",
						ResourceGroup:  "test-rg",
						SubscriptionID: "another-subscription",
						AuthProfile:    "default",
					},
				},
			},
			wantErr: false,
		},
		{
			name: "multiple gateways with different auth profiles",
			input: AzureConfig{
				Auth: map[string]AuthConfig{
					"cli": validAzureCLIAuth(),
					"sp":  validServicePrincipalAuth(),
				},
				ApplicationGateways: []ApplicationGatewayConfig{
					{
						Name:           "gateway-cli",
						ResourceGroup:  "rg-cli",
						SubscriptionID: "sub-cli",
						AuthProfile:    "cli",
					},
					{
						Name:           "gateway-sp",
						ResourceGroup:  "rg-sp",
						SubscriptionID: "sub-sp",
						AuthProfile:    "sp",
					},
				},
			},
			wantErr: false,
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
