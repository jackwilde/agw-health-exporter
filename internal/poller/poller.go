package poller

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackwilde/agw-health-exporter/internal/azure"
	"github.com/jackwilde/agw-health-exporter/internal/config"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
)

type Poller struct {
	gateways    []*Gateway
	interval    time.Duration
	timeout     time.Duration
	concurrency int
}

func New(cfg *config.Config, authProfiles map[string]azcore.TokenCredential) (*Poller, error) {
	return newPoller(cfg, authProfiles, azure.NewClient)
}

func newPoller(
	cfg *config.Config,
	authProfiles map[string]azcore.TokenCredential,
	newClient func(string, azcore.TokenCredential) (*azure.Client, error),
) (*Poller, error) {
	var gateways []*Gateway

	for _, agw := range cfg.Azure.ApplicationGateways {
		client, err := newClient(agw.SubscriptionID, authProfiles[agw.AuthProfile])
		if err != nil {
			return nil, fmt.Errorf("failed to create azure client for gateway %s: %w", agw.ID(), err)
		}
		gateway := &Gateway{
			az:     client,
			config: agw,
		}
		gateways = append(gateways, gateway)
	}

	return &Poller{
		gateways:    gateways,
		interval:    time.Duration(cfg.Poller.IntervalSeconds) * time.Second,
		timeout:     time.Duration(cfg.Poller.TimeoutSeconds) * time.Second,
		concurrency: cfg.Poller.Concurrency,
	}, nil
}

func (p *Poller) Start(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	p.refresh(ctx)
	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			p.refresh(ctx)
		}
	}
}

func (p *Poller) refresh(ctx context.Context) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, p.concurrency)

	for _, gateway := range p.gateways {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}

		wg.Add(1)

		go func(g *Gateway) {
			defer wg.Done()
			defer func() { <-sem }()

			ctx, cancel := context.WithTimeout(ctx, p.timeout)
			defer cancel()

			if ctx.Err() != nil {
				return
			}
			if err := g.refresh(ctx); err != nil {
				slog.Error("gateway refresh failed", "error", err)
			}
		}(gateway)
	}
	wg.Wait()
}

func (p *Poller) GetCache(gatewayID string) (GatewayCache, bool) {
	for _, gateway := range p.gateways {
		if gateway.config.ID() == gatewayID {
			gateway.mu.RLock()

			cache := gateway.cache
			cache.Probes = append([]azure.HealthProbe(nil), gateway.cache.Probes...)

			gateway.mu.RUnlock()

			return cache, true
		}
	}
	return GatewayCache{}, false
}
