package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/jackwilde/agw-health-exporter/internal/azure"
	"github.com/jackwilde/agw-health-exporter/internal/config"
	"github.com/jackwilde/agw-health-exporter/internal/poller"
)

type testCredential struct {
	name string
}

func (c *testCredential) GetToken(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return azcore.AccessToken{}, nil
}

func TestConfigFilePath(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{
			name:  "uses CONFIG_FILE when set",
			value: "/tmp/custom-config.yaml",
			want:  "/tmp/custom-config.yaml",
		},
		{
			name: "uses default when CONFIG_FILE is empty",
			want: "./config.yaml",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CONFIG_FILE", tc.value)

			if got := configFilePath(); got != tc.want {
				t.Errorf("configFilePath() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCreateCredentials(t *testing.T) {
	profiles := map[string]config.AuthConfig{
		"first": {
			Type:         azure.ServicePrincipalCredential,
			TenantID:     "tenant",
			ClientID:     "client",
			ClientSecret: "test-secret",
			ObjectID:     "object",
			ResourceID:   "resource",
		},
		"second": {
			Type:     azure.ManagedIdentityCredential,
			ClientID: "other-client",
		},
	}
	wantOptions := map[string]azure.CredentialOptions{
		"client": {
			Type:         azure.ServicePrincipalCredential,
			TenantID:     "tenant",
			ClientID:     "client",
			ClientSecret: "test-secret",
			ObjectID:     "object",
			ResourceID:   "resource",
		},
		"other-client": {
			Type:     azure.ManagedIdentityCredential,
			ClientID: "other-client",
		},
	}
	first := &testCredential{name: "first"}
	second := &testCredential{name: "second"}
	wantCredentials := map[string]azcore.TokenCredential{
		"first":  first,
		"second": second,
	}
	returnedCredentials := map[string]azcore.TokenCredential{
		"client":       first,
		"other-client": second,
	}
	seen := make(map[string]azure.CredentialOptions)
	newCredential := func(options azure.CredentialOptions) (azcore.TokenCredential, error) {
		seen[options.ClientID] = options
		return returnedCredentials[options.ClientID], nil
	}

	got, err := createCredentials(profiles, newCredential)
	if err != nil {
		t.Fatalf("createCredentials() error = %v", err)
	}
	if !reflect.DeepEqual(seen, wantOptions) {
		t.Errorf("credential options = %+v, want %+v", seen, wantOptions)
	}
	if !reflect.DeepEqual(got, wantCredentials) {
		t.Errorf("credentials = %+v, want %+v", got, wantCredentials)
	}
}

func TestCreateCredentialsError(t *testing.T) {
	profiles := map[string]config.AuthConfig{
		"broken": {
			Type: azure.AzCLICredential,
		},
	}
	credentialErr := errors.New("credential creation failed")
	newCredential := func(azure.CredentialOptions) (azcore.TokenCredential, error) {
		return nil, credentialErr
	}

	credentials, err := createCredentials(profiles, newCredential)
	if !errors.Is(err, credentialErr) || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("createCredentials() error = %v, want wrapped error with profile name", err)
	}
	if credentials != nil {
		t.Errorf("createCredentials() = %v, want nil on error", credentials)
	}
}

func TestMetricsHandler(t *testing.T) {
	cfg := &config.Config{
		Azure: config.AzureConfig{
			ApplicationGateways: []config.ApplicationGatewayConfig{
				{
					Name:           "gateway",
					ResourceGroup:  "resource-group",
					SubscriptionID: "subscription",
					AuthProfile:    "default",
				},
			},
		},
	}
	credentials := map[string]azcore.TokenCredential{
		"default": &testCredential{name: "default"},
	}
	p, err := poller.New(cfg, credentials)
	if err != nil {
		t.Fatalf("poller.New() error = %v", err)
	}
	handler := metricsHandler(cfg, p)

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	sample := `azure_appgw_collection_success{gateway="gateway",resource_group="resource-group",subscription_id="subscription"} 0`
	if !strings.Contains(response.Body.String(), sample) {
		t.Errorf("response missing sample %q", sample)
	}

	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/other", nil))
	if response.Code != http.StatusNotFound {
		t.Errorf("other path status = %d, want %d", response.Code, http.StatusNotFound)
	}
}
