package config

import (
	"fmt"
	"strings"

	"github.com/jackwilde/agw-health-exporter/internal/azure"
)

type AzureConfig struct {
	Auth                map[string]AuthConfig      `yaml:"auth"`
	ApplicationGateways []ApplicationGatewayConfig `yaml:"application_gateways"`
}

func (cfg *AzureConfig) resolveValues() error {
	for p, ap := range cfg.Auth {
		if err := ap.resolveValues(); err != nil {
			return fmt.Errorf("failed to resolve values for auth profile %s: %w", p, err)
		}
		cfg.Auth[p] = ap
	}
	for i := range cfg.ApplicationGateways {
		ag := &cfg.ApplicationGateways[i]
		if err := ag.resolveValues(); err != nil {
			return fmt.Errorf("failed to resolve values for application gateway %s: %w", ag.Name, err)
		}
	}
	return nil
}

func (cfg *AzureConfig) Validate() error {
	if len(cfg.Auth) == 0 {
		return fmt.Errorf("no auth profiles defined")
	}
	for p, ap := range cfg.Auth {
		if err := ap.Validate(); err != nil {
			return fmt.Errorf("auth profile %s: %w", p, err)
		}
	}

	if len(cfg.ApplicationGateways) == 0 {
		return fmt.Errorf("no application gateways defined")
	}
	seen := make(map[string]bool)
	for _, ag := range cfg.ApplicationGateways {
		if err := ag.Validate(); err != nil {
			return fmt.Errorf("application gateway %s: %w", ag.Name, err)
		}
		if _, ok := cfg.Auth[ag.AuthProfile]; !ok {
			return fmt.Errorf("application gateway %s: auth profile %s not found", ag.Name, ag.AuthProfile)
		}

		id := ag.ID()
		if seen[id] {
			return fmt.Errorf("duplicate application gateway %q", ag.Name)
		}

		seen[id] = true
	}
	return nil
}

type AuthConfig struct {
	Type         azure.CredentialType `yaml:"type"`
	ClientID     string               `yaml:"client_id"`
	ClientSecret string               `yaml:"client_secret"`
	TenantID     string               `yaml:"tenant_id"`
	ObjectID     string               `yaml:"object_id"`
	ResourceID   string               `yaml:"resource_id"`
}

func (cfg *AuthConfig) resolveValues() error {
	var err error
	if cfg.ClientID, err = parseValue(cfg.ClientID); err != nil {
		return fmt.Errorf("failed to resolve client_id: %w", err)
	}
	if cfg.ClientSecret, err = parseValue(cfg.ClientSecret); err != nil {
		return fmt.Errorf("failed to resolve client_secret: %w", err)
	}
	if cfg.TenantID, err = parseValue(cfg.TenantID); err != nil {
		return fmt.Errorf("failed to resolve tenant_id: %w", err)
	}
	if cfg.ObjectID, err = parseValue(cfg.ObjectID); err != nil {
		return fmt.Errorf("failed to resolve object_id: %w", err)
	}
	if cfg.ResourceID, err = parseValue(cfg.ResourceID); err != nil {
		return fmt.Errorf("failed to resolve resource_id: %w", err)
	}
	return nil
}

func (cfg *AuthConfig) Validate() error {
	switch cfg.Type {

	case azure.AzCLICredential, azure.WorkloadIdentityCredential:

	case azure.ManagedIdentityCredential:
		count := 0

		for _, id := range []string{cfg.ClientID, cfg.ObjectID, cfg.ResourceID} {
			if id != "" {
				count++
			}
		}

		if count > 1 {
			return fmt.Errorf("managed identity requires at most one of client_id, object_id, or resource_id")
		}

	case azure.ServicePrincipalCredential:
		if cfg.ClientID == "" {
			return fmt.Errorf("client_id is required for service principal auth type")
		}
		if cfg.ClientSecret == "" {
			return fmt.Errorf("client_secret is required for service principal auth type")
		}
		if cfg.TenantID == "" {
			return fmt.Errorf("tenant_id is required for service principal auth type")
		}

	default:
		return fmt.Errorf("unsupported auth type: %s", cfg.Type)
	}
	return nil
}

type ApplicationGatewayConfig struct {
	Name           string `yaml:"name"`
	ResourceGroup  string `yaml:"resource_group"`
	SubscriptionID string `yaml:"subscription_id"`
	AuthProfile    string `yaml:"auth_profile"`
}

func (cfg *ApplicationGatewayConfig) ID() string {
	return strings.ToLower(fmt.Sprintf(
		"/%s/%s/%s",
		cfg.SubscriptionID,
		cfg.ResourceGroup,
		cfg.Name,
	))
}

func (cfg *ApplicationGatewayConfig) resolveValues() error {
	var err error
	if cfg.Name, err = parseValue(cfg.Name); err != nil {
		return fmt.Errorf("failed to resolve name: %w", err)
	}
	if cfg.ResourceGroup, err = parseValue(cfg.ResourceGroup); err != nil {
		return fmt.Errorf("failed to resolve resource_group: %w", err)
	}
	if cfg.SubscriptionID, err = parseValue(cfg.SubscriptionID); err != nil {
		return fmt.Errorf("failed to resolve subscription_id: %w", err)
	}
	if cfg.AuthProfile, err = parseValue(cfg.AuthProfile); err != nil {
		return fmt.Errorf("failed to resolve auth_profile: %w", err)
	}
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.ResourceGroup = strings.TrimSpace(cfg.ResourceGroup)
	cfg.SubscriptionID = strings.TrimSpace(cfg.SubscriptionID)
	cfg.AuthProfile = strings.TrimSpace(cfg.AuthProfile)
	return nil
}

func (cfg *ApplicationGatewayConfig) Validate() error {
	if cfg.Name == "" {
		return fmt.Errorf("name is required")
	}
	if cfg.ResourceGroup == "" {
		return fmt.Errorf("resource_group is required")
	}
	if cfg.SubscriptionID == "" {
		return fmt.Errorf("subscription_id is required")
	}
	if cfg.AuthProfile == "" {
		return fmt.Errorf("auth_profile is required")
	}
	return nil
}
