package azure

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/network/armnetwork/v12"
)

func newValidCredential(t *testing.T) azcore.TokenCredential {
	cred, err := NewCredential(CredentialOptions{
		Type: AzCLICredential,
	})
	if err != nil {
		t.Fatal("failed to create test credential:", err)
	}
	return cred
}

func newValidClient(t *testing.T) *Client {
	cred := newValidCredential(t)
	client, err := NewClient("subscription-id", cred)
	if err != nil {
		t.Fatal("failed to create test client:", err)
	}
	return client
}

func TestNewClient(t *testing.T) {
	tests := []struct {
		name    string
		cred    azcore.TokenCredential
		wantErr bool
	}{
		{
			name:    "valid credential",
			cred:    newValidCredential(t),
			wantErr: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client, err := NewClient("subscription-id", tc.cred)
			if (err != nil) != tc.wantErr {
				t.Errorf("%s: NewClient() error = %v, wantErr %v", tc.name, err, tc.wantErr)
			}

			if client == nil && !tc.wantErr {
				t.Errorf("%s: NewClient() returned nil client", tc.name)
			}
		})
	}
}

func TestStringValue(t *testing.T) {
	tests := []struct {
		name  string
		input *string
		want  string
	}{
		{
			name:  "valid pointer",
			input: new("subscription-id"),
			want:  "subscription-id",
		},
		{
			name:  "nil pointer",
			input: nil,
			want:  "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := stringValue(tc.input)
			if got != tc.want {
				t.Errorf("%s: stringValue() = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestResourceNameValue(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "valid resource",
			input: "/subscription-id/resource-group/resource-name",
			want:  "resource-name",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resourceName(tc.input)
			if got != tc.want {
				t.Errorf("%s: stringValue() = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestMapBackendHealth(t *testing.T) {
	tests := []struct {
		name   string
		health armnetwork.ApplicationGatewayBackendHealth
		want   []HealthProbe
	}{
		{
			name: "maps multiple servers and skips nil entries",
			health: armnetwork.ApplicationGatewayBackendHealth{
				BackendAddressPools: []*armnetwork.ApplicationGatewayBackendHealthPool{
					nil,
					{},
					{
						BackendAddressPool: &armnetwork.ApplicationGatewayBackendAddressPool{
							ID: new("/gateways/gateway/backendAddressPools/pool"),
						},
						BackendHTTPSettingsCollection: []*armnetwork.ApplicationGatewayBackendHealthHTTPSettings{
							nil,
							{},
							{
								BackendHTTPSettings: &armnetwork.ApplicationGatewayBackendHTTPSettings{
									ID: new("/gateways/gateway/backendHttpSettingsCollection/settings"),
								},
								Servers: []*armnetwork.ApplicationGatewayBackendHealthServer{
									nil,
									{
										Address: new("10.0.0.1"),
										Health:  new(armnetwork.ApplicationGatewayBackendHealthServerHealthUp),
									},
									{
										Address: new("10.0.0.2"),
										Health:  new(armnetwork.ApplicationGatewayBackendHealthServerHealthDown),
									},
								},
							},
						},
					},
				},
			},
			want: []HealthProbe{
				{
					Gateway:      "gateway",
					BackendPool:  "pool",
					HTTPSettings: "settings",
					Address:      "10.0.0.1",
					Health:       "Up",
				},
				{
					Gateway:      "gateway",
					BackendPool:  "pool",
					HTTPSettings: "settings",
					Address:      "10.0.0.2",
					Health:       "Down",
				},
			},
		},
		{
			name: "missing IDs, address and health",
			health: armnetwork.ApplicationGatewayBackendHealth{
				BackendAddressPools: []*armnetwork.ApplicationGatewayBackendHealthPool{
					{
						BackendAddressPool: &armnetwork.ApplicationGatewayBackendAddressPool{},
						BackendHTTPSettingsCollection: []*armnetwork.ApplicationGatewayBackendHealthHTTPSettings{
							{
								BackendHTTPSettings: &armnetwork.ApplicationGatewayBackendHTTPSettings{},
								Servers: []*armnetwork.ApplicationGatewayBackendHealthServer{
									{},
								},
							},
						},
					},
				},
			},
			want: []HealthProbe{
				{
					Gateway: "gateway",
				},
			},
		},
		{
			name: "empty response",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mapBackendHealth("gateway", tc.health)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("mapBackendHealth() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

type testCredential struct{}

func (testCredential) GetToken(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return azcore.AccessToken{
		Token:     "test-token",
		ExpiresOn: time.Now().Add(time.Hour),
	}, nil
}

type testTransport func(*http.Request) (*http.Response, error)

func (transport testTransport) Do(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestClientGetBackendHealthSuccess(t *testing.T) {
	transport := testTransport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header: http.Header{
				"Content-Type": []string{
					"application/json",
				},
			},
			Body: io.NopCloser(strings.NewReader(`{
				"backendAddressPools": [{
					"backendAddressPool": {"id": "/pools/pool"},
					"backendHttpSettingsCollection": [{
						"backendHttpSettings": {"id": "/settings/http"},
						"servers": [{"address": "10.0.0.1", "health": "Up"}]
					}]
				}]
			}`)),
			Request: req,
		}, nil
	})
	armClient, err := armnetwork.NewApplicationGatewaysClient(
		"subscription-id",
		testCredential{},
		&arm.ClientOptions{
			ClientOptions: policy.ClientOptions{
				Transport: transport,
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	got, err := (&Client{client: armClient}).GetBackendHealth(context.Background(), "resource-group", "gateway")
	if err != nil {
		t.Fatalf("GetBackendHealth() error = %v", err)
	}
	want := []HealthProbe{
		{
			Gateway:      "gateway",
			BackendPool:  "pool",
			HTTPSettings: "http",
			Address:      "10.0.0.1",
			Health:       "Up",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetBackendHealth() = %+v, want %+v", got, want)
	}
}

func TestClientGetBackendHealthErrors(t *testing.T) {
	tests := []struct {
		name        string
		beginStatus int
		wantContext string
		wantCalls   int
	}{
		{
			name:        "begin error",
			beginStatus: http.StatusBadRequest,
			wantContext: "failed to create backend health probe",
			wantCalls:   1,
		},
		{
			name:        "poll error",
			beginStatus: http.StatusAccepted,
			wantContext: "failed to poll the result",
			wantCalls:   2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			transport := testTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				status := http.StatusBadRequest
				headers := http.Header{
					"Content-Type": []string{
						"application/json",
					},
				}
				body := `{"error":{"code":"BadRequest","message":"test error"}}`
				if calls == 1 && tc.beginStatus == http.StatusAccepted {
					status = http.StatusAccepted
					headers.Set("Azure-AsyncOperation", "https://management.azure.com/test-operation")
					body = `{}`
				}
				return &http.Response{
					StatusCode: status,
					Header:     headers,
					Body:       io.NopCloser(strings.NewReader(body)),
					Request:    req,
				}, nil
			})

			armClient, err := armnetwork.NewApplicationGatewaysClient(
				"subscription-id",
				testCredential{},
				&arm.ClientOptions{
					ClientOptions: policy.ClientOptions{
						Transport: transport,
					},
				},
			)
			if err != nil {
				t.Fatal(err)
			}
			client := &Client{client: armClient}
			_, err = client.GetBackendHealth(context.Background(), "resource-group", "gateway")
			if err == nil || !strings.Contains(err.Error(), tc.wantContext) {
				t.Fatalf("GetBackendHealth() error = %v, want context %q", err, tc.wantContext)
			}
			if calls != tc.wantCalls {
				t.Errorf("transport calls = %d, want %d", calls, tc.wantCalls)
			}
		})
	}
}
