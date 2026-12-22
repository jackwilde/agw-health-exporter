package azure

import (
	"errors"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
)

func TestNewCredential(t *testing.T) {
	t.Setenv("AZURE_CLIENT_ID", "client-id")
	t.Setenv("AZURE_TENANT_ID", "00000000-0000-0000-0000-000000000000")
	t.Setenv("AZURE_FEDERATED_TOKEN_FILE", "/path/to/token")

	tests := []struct {
		name    string
		opts    CredentialOptions
		want    azcore.TokenCredential
		wantErr bool
		errType error
	}{
		{
			name: "azure cli credential",
			opts: CredentialOptions{
				Type: AzCLICredential,
			},
			wantErr: false,
		},
		{
			name: "service principal credential",
			opts: CredentialOptions{
				Type:         ServicePrincipalCredential,
				TenantID:     "tenant-id",
				ClientID:     "client-id",
				ClientSecret: "client-secret",
			},
			wantErr: false,
		},
		{
			name: "system assigned managed identity credential",
			opts: CredentialOptions{
				Type: ManagedIdentityCredential,
			},
			wantErr: false,
		},
		{
			name: "user assigned managed identity credential with client id",
			opts: CredentialOptions{
				Type:     ManagedIdentityCredential,
				ClientID: "client-id",
			},
			wantErr: false,
		},
		{
			name: "user assigned managed identity credential with object id",
			opts: CredentialOptions{
				Type:     ManagedIdentityCredential,
				ObjectID: "object-id",
			},
			wantErr: false,
		},
		{
			name: "user assigned managed identity credential with resource id",
			opts: CredentialOptions{
				Type:       ManagedIdentityCredential,
				ResourceID: "resource-id",
			},
			wantErr: false,
		},
		{
			name: "workload identity credential",
			opts: CredentialOptions{
				Type: WorkloadIdentityCredential,
			},
			wantErr: false,
		},
		{
			name: "invalid credential type",
			opts: CredentialOptions{
				Type: "invalid",
			},
			wantErr: true,
			errType: ErrUnsupportedCredentialType,
		},
		{
			name: "invalid managed identity options: client id with object id",
			opts: CredentialOptions{
				Type:     ManagedIdentityCredential,
				ClientID: "client-id",
				ObjectID: "object-id",
			},
			wantErr: true,
			errType: ErrInvalidManagedIdentityOptions,
		},
		{
			name: "invalid managed identity options: client id with resource id",
			opts: CredentialOptions{
				Type:       ManagedIdentityCredential,
				ClientID:   "client-id",
				ResourceID: "resource-id",
			},
			wantErr: true,
			errType: ErrInvalidManagedIdentityOptions,
		},
		{
			name: "invalid managed identity options: object id with resource id",
			opts: CredentialOptions{
				Type:       ManagedIdentityCredential,
				ObjectID:   "object-id",
				ResourceID: "resource-id",
			},
			wantErr: true,
			errType: ErrInvalidManagedIdentityOptions,
		},
		{
			name: "missing required field for service principal",
			opts: CredentialOptions{
				Type:     ServicePrincipalCredential,
				TenantID: "tenant-id",
				ClientID: "client-id",
			},
			wantErr: true,
			errType: ErrCredentialCreationFailed,
		},
	}

	for _, tc := range tests {
		cred, err := NewCredential(tc.opts)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: NewCredential() error = %v, wantErr %v", tc.name, err, tc.wantErr)
			continue
		}

		if tc.wantErr && !errors.Is(err, tc.errType) {
			t.Errorf("%s: NewCredential() error = %v, wantErr %v", tc.name, err, tc.errType)
		}

		if cred == nil && !tc.wantErr {
			t.Errorf("%s: NewCredential() returned nil credential", tc.name)
		}
	}
}
