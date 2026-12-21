package azure

import "errors"

var (
	ErrUnsupportedCredentialType     = errors.New("unsupported credential type")
	ErrCredentialCreationFailed      = errors.New("failed to create credential")
	ErrInvalidManagedIdentityOptions = errors.New(
		"managed identity requires at most one of ClientID, ObjectID, or ResourceID",
	)
)
