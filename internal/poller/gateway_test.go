package poller

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackwilde/agw-health-exporter/internal/azure"
	"github.com/jackwilde/agw-health-exporter/internal/config"
)

type healthClientFunc func(context.Context, string, string) ([]azure.HealthProbe, error)

func (f healthClientFunc) GetBackendHealth(ctx context.Context, resourceGroup, name string) ([]azure.HealthProbe, error) {
	return f(ctx, resourceGroup, name)
}

func testGatewayConfig(name string) config.ApplicationGatewayConfig {
	return config.ApplicationGatewayConfig{
		Name:           name,
		ResourceGroup:  "resource-group",
		SubscriptionID: "subscription",
		AuthProfile:    "default",
	}
}

func TestGatewayRefresh(t *testing.T) {
	gatewayConfig := testGatewayConfig("gateway")
	oldTime := time.Unix(100, 0)
	oldProbes := []azure.HealthProbe{
		{
			Address: "old",
		},
	}
	newProbes := []azure.HealthProbe{
		{
			Address: "new",
			Health:  "Healthy",
		},
	}
	refreshErr := errors.New("backend health failed")

	tests := []struct {
		name       string
		probes     []azure.HealthProbe
		err        error
		wantProbes []azure.HealthProbe
		success    bool
	}{
		{
			name:       "success replaces cache",
			probes:     newProbes,
			wantProbes: newProbes,
			success:    true,
		},
		{
			name:       "failure retains last successful cache",
			err:        refreshErr,
			wantProbes: oldProbes,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := healthClientFunc(func(_ context.Context, resourceGroup, name string) ([]azure.HealthProbe, error) {
				if resourceGroup != gatewayConfig.ResourceGroup || name != gatewayConfig.Name {
					t.Errorf("GetBackendHealth(%q, %q), want (%q, %q)", resourceGroup, name, gatewayConfig.ResourceGroup, gatewayConfig.Name)
				}
				return tc.probes, tc.err
			})
			gateway := &Gateway{
				az:     client,
				config: gatewayConfig,
				cache: GatewayCache{
					Probes:      oldProbes,
					LastSuccess: oldTime,
					Success:     true,
				},
			}

			before := time.Now()
			err := gateway.refresh(context.Background())
			after := time.Now()
			if tc.err != nil {
				if !errors.Is(err, tc.err) || !strings.Contains(err.Error(), gatewayConfig.ID()) {
					t.Fatalf("refresh() error = %v, want wrapped error with gateway ID", err)
				}
			} else if err != nil {
				t.Fatalf("refresh() error = %v", err)
			}
			if gateway.cache.Success != tc.success {
				t.Errorf("cache success = %v, want %v", gateway.cache.Success, tc.success)
			}
			if !reflect.DeepEqual(gateway.cache.Probes, tc.wantProbes) {
				t.Errorf("cache probes = %+v, want %+v", gateway.cache.Probes, tc.wantProbes)
			}
			if tc.success {
				if gateway.cache.LastSuccess.Before(before) || gateway.cache.LastSuccess.After(after) {
					t.Errorf("last success = %v, want time between %v and %v", gateway.cache.LastSuccess, before, after)
				}
			} else if !gateway.cache.LastSuccess.Equal(oldTime) {
				t.Errorf("last success = %v, want %v", gateway.cache.LastSuccess, oldTime)
			}
		})
	}
}

func TestGatewayCacheConcurrentAccess(t *testing.T) {
	cfg := testGatewayConfig("gateway")
	gateway := &Gateway{
		config: cfg,
		az: healthClientFunc(func(context.Context, string, string) ([]azure.HealthProbe, error) {
			return []azure.HealthProbe{
				{
					Address: "backend",
				},
			}, nil
		}),
	}
	p := &Poller{
		gateways: []*Gateway{
			gateway,
		},
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			if err := gateway.refresh(context.Background()); err != nil {
				t.Errorf("refresh() error = %v", err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			cache, ok := p.GetCache(cfg.ID())
			if !ok {
				t.Error("GetCache() did not find gateway")
				return
			}
			if cache.Success && (len(cache.Probes) != 1 || cache.Probes[0].Address != "backend" || cache.LastSuccess.IsZero()) {
				t.Errorf("inconsistent cache: %+v", cache)
				return
			}
		}
	}()
	wg.Wait()
}
