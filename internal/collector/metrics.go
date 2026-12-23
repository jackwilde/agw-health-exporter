package collector

import "github.com/prometheus/client_golang/prometheus"

var healthValues = map[string]float64{
	"Healthy":   1,
	"Unhealthy": 0,
	"Unknown":   2,
}

type metrics struct {
	healthProbe          *prometheus.Desc
	collectionSuccess    *prometheus.Desc
	lastSuccessTimestamp *prometheus.Desc
}

func newMetrics() *metrics {
	return &metrics{
		healthProbe: prometheus.NewDesc(
			"azure_appgw_backend_health",
			"Health status of Azure Application Gateway backend servers.",
			[]string{"gateway", "resource_group", "subscription_id", "backend_pool", "http_settings", "address"},
			nil,
		),
		collectionSuccess: prometheus.NewDesc(
			"azure_appgw_collection_success",
			"Whether the latest Azure Application Gateway collection succeeded.",
			[]string{"gateway", "resource_group", "subscription_id"},
			nil,
		),
		lastSuccessTimestamp: prometheus.NewDesc(
			"azure_appgw_last_success_timestamp_seconds",
			"Unix timestamp of the last successful Azure Application Gateway collection.",
			[]string{"gateway", "resource_group", "subscription_id"},
			nil,
		),
	}
}
