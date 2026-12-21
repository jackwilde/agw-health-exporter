package azure

import (
	"context"
	"fmt"
	"path"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/network/armnetwork/v12"
)

type Client struct {
	client *armnetwork.ApplicationGatewaysClient
}

func NewClient(subID string, cred azcore.TokenCredential) (*Client, error) {
	clientFactory, err := armnetwork.NewClientFactory(subID, cred, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create client: %w", err)
	}

	client := clientFactory.NewApplicationGatewaysClient()

	return &Client{
		client: client,
	}, nil
}

func (c *Client) GetBackendHealth(
	ctx context.Context, resourceGroupName, applicationGatewayName string,
) ([]HealthProbe, error) {
	poller, err := c.client.BeginBackendHealth(ctx, resourceGroupName, applicationGatewayName, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create backend health probe: %w", err)
	}

	resp, err := poller.PollUntilDone(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to poll the result: %w", err)
	}

	return mapBackendHealth(applicationGatewayName, resp.ApplicationGatewayBackendHealth), nil
}

func mapBackendHealth(gatewayName string, health armnetwork.ApplicationGatewayBackendHealth) []HealthProbe {
	var healthProbes []HealthProbe
	for _, bp := range health.BackendAddressPools {
		if bp == nil || bp.BackendAddressPool == nil {
			continue
		}
		for _, bhsc := range bp.BackendHTTPSettingsCollection {
			if bhsc == nil || bhsc.BackendHTTPSettings == nil {
				continue
			}
			for _, server := range bhsc.Servers {
				if server == nil {
					continue
				}
				hp := HealthProbe{
					Gateway:     gatewayName,
					BackendPool: resourceName(stringValue(bp.BackendAddressPool.ID)),
				}
				hp.HTTPSettings = resourceName(stringValue(bhsc.BackendHTTPSettings.ID))
				hp.Address = stringValue(server.Address)
				health := ""
				if server.Health != nil {
					health = string(*server.Health)
				}
				hp.Health = health
				healthProbes = append(healthProbes, hp)
			}
		}
	}
	return healthProbes
}

func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func resourceName(id string) string {
	if id == "" {
		return ""
	}
	return path.Base(id)
}
