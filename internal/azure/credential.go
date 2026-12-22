package azure

import (
	"fmt"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

type CredentialType string

const (
	AzCLICredential            CredentialType = "azure_cli"
	ServicePrincipalCredential CredentialType = "service_principal"
	ManagedIdentityCredential  CredentialType = "managed_identity"
	WorkloadIdentityCredential CredentialType = "workload_identity"
)

type CredentialOptions struct {
	Type         CredentialType
	TenantID     string
	ClientID     string
	ClientSecret string
	ObjectID     string
	ResourceID   string
}

func NewCredential(opts CredentialOptions) (azcore.TokenCredential, error) {
	var (
		cred azcore.TokenCredential
		err  error
	)
	switch opts.Type {

	case AzCLICredential:
		cred, err = azidentity.NewAzureCLICredential(nil)

	case ServicePrincipalCredential:
		cred, err = azidentity.NewClientSecretCredential(
			opts.TenantID,
			opts.ClientID,
			opts.ClientSecret,
			nil,
		)

	case ManagedIdentityCredential:
		var miOpts *azidentity.ManagedIdentityCredentialOptions
		switch {
		case opts.ClientID != "":
			miOpts = &azidentity.ManagedIdentityCredentialOptions{
				ID: azidentity.ClientID(opts.ClientID),
			}
			if opts.ObjectID != "" || opts.ResourceID != "" {
				return nil, fmt.Errorf(
					"%w: cannot specify ClientID with ObjectID or ResourceID",
					ErrInvalidManagedIdentityOptions,
				)
			}
		case opts.ResourceID != "":
			miOpts = &azidentity.ManagedIdentityCredentialOptions{
				ID: azidentity.ResourceID(opts.ResourceID),
			}
			if opts.ClientID != "" || opts.ObjectID != "" {
				return nil, fmt.Errorf(
					"%w: cannot specify ResourceID with ClientID or ObjectID",
					ErrInvalidManagedIdentityOptions,
				)
			}
		case opts.ObjectID != "":
			miOpts = &azidentity.ManagedIdentityCredentialOptions{
				ID: azidentity.ObjectID(opts.ObjectID),
			}
			if opts.ClientID != "" || opts.ResourceID != "" {
				return nil, fmt.Errorf(
					"%w: cannot specify ObjectID with ClientID or ResourceID",
					ErrInvalidManagedIdentityOptions,
				)
			}
		}
		cred, err = azidentity.NewManagedIdentityCredential(miOpts)

	case WorkloadIdentityCredential:
		cred, err = azidentity.NewWorkloadIdentityCredential(nil)

	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedCredentialType, opts.Type)
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrCredentialCreationFailed, opts.Type, err)
	}
	return cred, nil
}
