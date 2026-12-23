package collector

import (
	"log/slog"
	"time"

	"github.com/jackwilde/agw-health-exporter/internal/azure"
	"github.com/jackwilde/agw-health-exporter/internal/config"
	"github.com/jackwilde/agw-health-exporter/internal/poller"

	"github.com/prometheus/client_golang/prometheus"
)

type cacheReader interface {
	GetCache(gatewayID string) (poller.GatewayCache, bool)
}

type Collector struct {
	poller  cacheReader
	metrics *metrics
	cfg     *config.Config
}

func New(cfg *config.Config, poller *poller.Poller) *Collector {
	return &Collector{
		poller:  poller,
		metrics: newMetrics(),
		cfg:     cfg,
	}
}

func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.metrics.healthProbe
	ch <- c.metrics.collectionSuccess
	ch <- c.metrics.lastSuccessTimestamp
}

func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	for _, agw := range c.cfg.Azure.ApplicationGateways {
		cache, ok := c.poller.GetCache(agw.ID())
		if !ok {
			slog.Error("failed to get cache from poller", "gateway", agw.ID())
			continue
		}
		ch <- prometheus.MustNewConstMetric(
			c.metrics.collectionSuccess,
			prometheus.GaugeValue,
			boolToFloat64(cache.Success),
			agw.Name,
			agw.ResourceGroup,
			agw.SubscriptionID,
		)
		if !cache.LastSuccess.IsZero() {
			if time.Since(cache.LastSuccess) <= time.Duration(c.cfg.Poller.CacheTTL)*time.Second {
				c.collectHealthProbeMetrics(ch, agw, cache.Probes)
			}
			ch <- prometheus.MustNewConstMetric(
				c.metrics.lastSuccessTimestamp,
				prometheus.GaugeValue,
				float64(cache.LastSuccess.Unix()),
				agw.Name,
				agw.ResourceGroup,
				agw.SubscriptionID,
			)
		}
	}
}

func (c *Collector) collectHealthProbeMetrics(
	ch chan<- prometheus.Metric, agw config.ApplicationGatewayConfig, probes []azure.HealthProbe,
) {
	for _, probe := range probes {
		healthValue, ok := healthValues[probe.Health]
		if !ok {
			continue
		}
		ch <- prometheus.MustNewConstMetric(
			c.metrics.healthProbe,
			prometheus.GaugeValue,
			healthValue,
			agw.Name,
			agw.ResourceGroup,
			agw.SubscriptionID,
			probe.BackendPool,
			probe.HTTPSettings,
			probe.Address,
		)
	}
}

func boolToFloat64(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
