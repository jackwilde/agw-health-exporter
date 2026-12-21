package poller

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jackwilde/agw-health-exporter/internal/azure"
	"github.com/jackwilde/agw-health-exporter/internal/config"
)

type backendHealthClient interface {
	GetBackendHealth(context.Context, string, string) ([]azure.HealthProbe, error)
}

type Gateway struct {
	az     backendHealthClient
	config config.ApplicationGatewayConfig
	mu     sync.RWMutex
	cache  GatewayCache
}

type GatewayCache struct {
	Probes      []azure.HealthProbe
	LastSuccess time.Time
	Success     bool
}

func (g *Gateway) refresh(ctx context.Context) error {

	probes, err := g.az.GetBackendHealth(
		ctx,
		g.config.ResourceGroup,
		g.config.Name,
	)

	g.mu.Lock()
	defer g.mu.Unlock()

	if err != nil {
		g.cache.Success = false
		return fmt.Errorf("failed to refresh gateway %s: %w", g.config.ID(), err)
	}

	g.cache.Probes = probes
	g.cache.Success = true
	g.cache.LastSuccess = time.Now()

	return nil
}
