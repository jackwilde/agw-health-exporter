package poller

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/jackwilde/agw-health-exporter/internal/azure"
	"github.com/jackwilde/agw-health-exporter/internal/config"
)

func waitForSignal(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for poller")
	}
}

func TestNewPoller(t *testing.T) {
	gateway := testGatewayConfig("gateway")
	cfg := &config.Config{
		Azure: config.AzureConfig{
			ApplicationGateways: []config.ApplicationGatewayConfig{
				gateway,
			},
		},
		Poller: config.PollerConfig{
			IntervalSeconds: 30,
			TimeoutSeconds:  10,
			Concurrency:     2,
		},
	}
	cred, err := azure.NewCredential(azure.CredentialOptions{
		Type: azure.AzCLICredential,
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := New(cfg, map[string]azcore.TokenCredential{
		"default": cred,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if p.interval != 30*time.Second || p.timeout != 10*time.Second || p.concurrency != 2 {
		t.Errorf("poller settings = (%v, %v, %d), want (30s, 10s, 2)", p.interval, p.timeout, p.concurrency)
	}
	if len(p.gateways) != 1 || p.gateways[0].config != gateway || p.gateways[0].az == nil {
		t.Errorf("poller gateways = %+v, want initialized gateway", p.gateways)
	}
}

func TestNewPollerClientError(t *testing.T) {
	gateway := testGatewayConfig("gateway")
	cfg := &config.Config{
		Azure: config.AzureConfig{
			ApplicationGateways: []config.ApplicationGatewayConfig{
				gateway,
			},
		},
	}
	clientErr := errors.New("client initialization failed")
	newClient := func(string, azcore.TokenCredential) (*azure.Client, error) {
		return nil, clientErr
	}

	_, err := newPoller(cfg, nil, newClient)
	if !errors.Is(err, clientErr) || !strings.Contains(err.Error(), gateway.ID()) {
		t.Fatalf("newPoller() error = %v, want wrapped error with gateway ID", err)
	}
}

func TestPollerStartImmediateRefreshAndCancellation(t *testing.T) {
	called := make(chan struct{}, 1)
	cfg := testGatewayConfig("gateway")
	p := &Poller{
		interval:    time.Hour,
		timeout:     time.Second,
		concurrency: 1,
		gateways: []*Gateway{
			{
				config: cfg,
				az: healthClientFunc(func(context.Context, string, string) ([]azure.HealthProbe, error) {
					called <- struct{}{}
					return nil, nil
				}),
			},
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		p.Start(ctx)
		close(done)
	}()

	waitForSignal(t, called)
	cancel()
	waitForSignal(t, done)
}

func TestPollerMaximumConcurrency(t *testing.T) {
	const limit = 2
	const gatewayCount = 5
	started := make(chan struct{}, gatewayCount)
	release := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	var active, maxActive, total atomic.Int32
	client := healthClientFunc(func(ctx context.Context, _, _ string) ([]azure.HealthProbe, error) {
		total.Add(1)
		current := active.Add(1)
		defer active.Add(-1)
		for {
			maximum := maxActive.Load()
			if current <= maximum || maxActive.CompareAndSwap(maximum, current) {
				break
			}
		}
		started <- struct{}{}
		select {
		case <-release:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	p := &Poller{
		timeout:     5 * time.Second,
		concurrency: limit,
	}
	for i := 0; i < gatewayCount; i++ {
		p.gateways = append(p.gateways, &Gateway{
			az:     client,
			config: testGatewayConfig("gateway"),
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		p.refresh(ctx)
		close(done)
	}()

	for i := 0; i < limit; i++ {
		waitForSignal(t, started)
	}
	select {
	case <-started:
		t.Error("more gateways started than the concurrency limit")
	case <-time.After(100 * time.Millisecond):
	}
	releaseOnce.Do(func() { close(release) })
	waitForSignal(t, done)
	if got := maxActive.Load(); got > limit {
		t.Errorf("maximum concurrent calls = %d, want at most %d", got, limit)
	}
	if got := total.Load(); got != gatewayCount {
		t.Errorf("backend calls = %d, want %d", got, gatewayCount)
	}
}

func TestPollerParentCancellation(t *testing.T) {
	started := make(chan struct{}, 1)
	var calls atomic.Int32
	client := healthClientFunc(func(ctx context.Context, _, _ string) ([]azure.HealthProbe, error) {
		calls.Add(1)
		started <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	p := &Poller{
		timeout:     5 * time.Second,
		concurrency: 1,
	}
	for i := 0; i < 3; i++ {
		p.gateways = append(p.gateways, &Gateway{
			az:     client,
			config: testGatewayConfig("gateway"),
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		p.refresh(ctx)
		close(done)
	}()

	waitForSignal(t, started)
	cancel()
	waitForSignal(t, done)
	if got := calls.Load(); got != 1 {
		t.Errorf("backend calls = %d, want 1", got)
	}
}

func TestPollerFreshTimeoutPerGateway(t *testing.T) {
	firstExpired := make(chan time.Time, 1)
	secondDeadline := make(chan time.Time, 1)
	p := &Poller{
		timeout:     200 * time.Millisecond,
		concurrency: 1,
		gateways: []*Gateway{
			{
				config: testGatewayConfig("first"),
				az: healthClientFunc(func(ctx context.Context, _, _ string) ([]azure.HealthProbe, error) {
					<-ctx.Done()
					firstExpired <- time.Now()
					return nil, ctx.Err()
				}),
			},
			{
				config: testGatewayConfig("second"),
				az: healthClientFunc(func(ctx context.Context, _, _ string) ([]azure.HealthProbe, error) {
					if err := ctx.Err(); err != nil {
						t.Errorf("second gateway context error = %v, want nil", err)
					}
					deadline, ok := ctx.Deadline()
					if !ok || time.Until(deadline) <= 0 {
						t.Errorf("second gateway deadline = %v, valid = %v", deadline, ok)
					}
					secondDeadline <- deadline
					return nil, nil
				}),
			},
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		p.refresh(ctx)
		close(done)
	}()

	var expiredAt, deadline time.Time
	select {
	case expiredAt = <-firstExpired:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first gateway")
	}
	select {
	case deadline = <-secondDeadline:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for second gateway")
	}
	waitForSignal(t, done)
	if deadline.Sub(expiredAt) < p.timeout {
		t.Errorf("second deadline is %v after first timeout, want at least %v", deadline.Sub(expiredAt), p.timeout)
	}
}

func TestPollerGetCache(t *testing.T) {
	cfg := testGatewayConfig("Gateway")
	p := &Poller{
		gateways: []*Gateway{
			{
				config: cfg,
				cache: GatewayCache{
					Probes: []azure.HealthProbe{
						{
							Address: "original",
						},
					},
					Success:     true,
					LastSuccess: time.Unix(100, 0),
				},
			},
		},
	}

	cache, ok := p.GetCache(cfg.ID())
	if !ok || !cache.Success || len(cache.Probes) != 1 || cache.Probes[0].Address != "original" {
		t.Fatalf("GetCache() = %+v, %v; want populated cache", cache, ok)
	}
	cache.Probes[0].Address = "modified"
	again, ok := p.GetCache(cfg.ID())
	wantProbes := []azure.HealthProbe{
		{
			Address: "original",
		},
	}
	if !ok || !reflect.DeepEqual(again.Probes, wantProbes) {
		t.Errorf("GetCache() after modification = %+v, %v; want original probe", again, ok)
	}
	if _, ok := p.GetCache("missing"); ok {
		t.Error("GetCache() found unknown gateway")
	}
}
