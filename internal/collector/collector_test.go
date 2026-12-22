package collector

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackwilde/agw-health-exporter/internal/azure"
	"github.com/jackwilde/agw-health-exporter/internal/config"
	"github.com/jackwilde/agw-health-exporter/internal/poller"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	dto "github.com/prometheus/client_model/go"
)

func TestCollector_Describe(t *testing.T) {
	collector := New(nil, nil)
	ch := make(chan *prometheus.Desc)

	go func() {
		collector.Describe(ch)
		close(ch)
	}()

	want := map[*prometheus.Desc]bool{
		collector.metrics.healthProbe:          true,
		collector.metrics.collectionSuccess:    true,
		collector.metrics.lastSuccessTimestamp: true,
	}

	for desc := range ch {
		if !want[desc] {
			t.Errorf("unexpected descriptor: %v", desc)
		}
		delete(want, desc)
	}

	if len(want) != 0 {
		t.Errorf("missing %d descriptors", len(want))
	}
}

type testCacheReader map[string]poller.GatewayCache

func (c testCacheReader) GetCache(gatewayID string) (poller.GatewayCache, bool) {
	cache, ok := c[gatewayID]
	return cache, ok
}

func newCollectorWithCache(gateway config.ApplicationGatewayConfig, cache testCacheReader) *Collector {
	cfg := &config.Config{
		Azure: config.AzureConfig{
			ApplicationGateways: []config.ApplicationGatewayConfig{
				gateway,
			},
		},
		Poller: config.PollerConfig{
			CacheTTL: 3600,
		},
	}
	collector := New(cfg, nil)
	collector.poller = cache
	return collector
}

func TestCollector_Collect(t *testing.T) {
	gateway := config.ApplicationGatewayConfig{
		Name:           "gateway1",
		ResourceGroup:  "resource-group",
		SubscriptionID: "subscription",
	}
	recent := time.Now().Add(-time.Minute).Truncate(time.Second)
	stale := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	probes := []azure.HealthProbe{
		{
			BackendPool:  "pool1",
			HTTPSettings: "http-settings1",
			Address:      "address1",
			Health:       "Healthy",
		},
	}
	type expectedMetric struct {
		value  float64
		labels map[string]string
	}
	gatewayLabels := map[string]string{
		"gateway":         "gateway1",
		"resource_group":  "resource-group",
		"subscription_id": "subscription",
	}
	healthLabels := map[string]string{
		"gateway":         "gateway1",
		"resource_group":  "resource-group",
		"subscription_id": "subscription",
		"backend_pool":    "pool1",
		"http_settings":   "http-settings1",
		"address":         "address1",
	}
	tests := []struct {
		name  string
		cache testCacheReader
		want  map[string]expectedMetric
	}{
		{
			name: "successful refresh with fresh cache",
			cache: testCacheReader{
				gateway.ID(): {
					Success:     true,
					LastSuccess: recent,
					Probes:      probes,
				},
			},
			want: map[string]expectedMetric{
				"azure_appgw_backend_health": {
					value:  1,
					labels: healthLabels,
				},
				"azure_appgw_collection_success": {
					value:  1,
					labels: gatewayLabels,
				},
				"azure_appgw_last_success_timestamp_seconds": {
					value:  float64(recent.Unix()),
					labels: gatewayLabels,
				},
			},
		},
		{
			name: "failed refresh retains last successful data",
			cache: testCacheReader{
				gateway.ID(): {
					Success:     false,
					LastSuccess: recent,
					Probes:      probes,
				},
			},
			want: map[string]expectedMetric{
				"azure_appgw_backend_health": {
					value:  1,
					labels: healthLabels,
				},
				"azure_appgw_collection_success": {
					value:  0,
					labels: gatewayLabels,
				},
				"azure_appgw_last_success_timestamp_seconds": {
					value:  float64(recent.Unix()),
					labels: gatewayLabels,
				},
			},
		},
		{
			name: "stale cache omits health probes",
			cache: testCacheReader{
				gateway.ID(): {
					Success:     false,
					LastSuccess: stale,
					Probes:      probes,
				},
			},
			want: map[string]expectedMetric{
				"azure_appgw_collection_success": {
					value:  0,
					labels: gatewayLabels,
				},
				"azure_appgw_last_success_timestamp_seconds": {
					value:  float64(stale.Unix()),
					labels: gatewayLabels,
				},
			},
		},
		{
			name: "no successful refresh omits probes and timestamp",
			cache: testCacheReader{
				gateway.ID(): {
					Success: false,
					Probes:  probes,
				},
			},
			want: map[string]expectedMetric{
				"azure_appgw_collection_success": {
					value:  0,
					labels: gatewayLabels,
				},
			},
		},
		{
			name:  "missing cache omits gateway metrics",
			cache: testCacheReader{},
			want:  map[string]expectedMetric{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			registry := prometheus.NewRegistry()
			if err := registry.Register(newCollectorWithCache(gateway, tc.cache)); err != nil {
				t.Fatal(err)
			}
			families, err := registry.Gather()
			if err != nil {
				t.Fatalf("Gather() error = %v", err)
			}

			seen := make(map[string]bool)
			for _, family := range families {
				name := family.GetName()
				want, ok := tc.want[name]
				if !ok {
					t.Errorf("unexpected metric family %q", name)
					continue
				}
				seen[name] = true
				metrics := family.GetMetric()
				if len(metrics) != 1 {
					t.Errorf("%s: got %d metrics, want 1", name, len(metrics))
					continue
				}
				if metrics[0].Gauge == nil || metrics[0].Gauge.GetValue() != want.value {
					t.Errorf("%s: gauge = %v, want %v", name, metrics[0].Gauge, want.value)
				}
				labels := make(map[string]string)
				for _, label := range metrics[0].GetLabel() {
					labels[label.GetName()] = label.GetValue()
				}
				if !reflect.DeepEqual(labels, want.labels) {
					t.Errorf("%s: labels = %v, want %v", name, labels, want.labels)
				}
			}
			for name := range tc.want {
				if !seen[name] {
					t.Errorf("metric family %q not found", name)
				}
			}
		})
	}
}

func TestCollectorHTTPMetrics(t *testing.T) {
	gateway := config.ApplicationGatewayConfig{
		Name:           "gateway1",
		ResourceGroup:  "resource-group",
		SubscriptionID: "subscription",
	}
	cache := testCacheReader{
		gateway.ID(): {
			Success:     true,
			LastSuccess: time.Now(),
			Probes: []azure.HealthProbe{
				{
					BackendPool:  "pool1",
					HTTPSettings: "http-settings1",
					Address:      "address1",
					Health:       "Healthy",
				},
			},
		},
	}
	registry := prometheus.NewRegistry()
	if err := registry.Register(newCollectorWithCache(gateway, cache)); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if contentType := response.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/plain") {
		t.Errorf("Content-Type = %q, want Prometheus text format", contentType)
	}
	for _, sample := range []string{
		`azure_appgw_collection_success{gateway="gateway1",resource_group="resource-group",subscription_id="subscription"} 1`,
		`azure_appgw_backend_health{address="address1",backend_pool="pool1",gateway="gateway1",http_settings="http-settings1",resource_group="resource-group",subscription_id="subscription"} 1`,
	} {
		if !strings.Contains(response.Body.String(), sample) {
			t.Errorf("response missing sample %q", sample)
		}
	}
}

func TestCollectorHTTPMetricsSameGatewayName(t *testing.T) {
	first := config.ApplicationGatewayConfig{
		Name:           "gateway",
		ResourceGroup:  "resource-group-1",
		SubscriptionID: "subscription-1",
	}
	second := config.ApplicationGatewayConfig{
		Name:           "gateway",
		ResourceGroup:  "resource-group-2",
		SubscriptionID: "subscription-1",
	}
	third := config.ApplicationGatewayConfig{
		Name:           "gateway",
		ResourceGroup:  "resource-group-1",
		SubscriptionID: "subscription-2",
	}
	probes := []azure.HealthProbe{{
		BackendPool:  "pool",
		HTTPSettings: "http",
		Address:      "address",
		Health:       "Healthy",
	}}
	cache := testCacheReader{
		first.ID():  {Success: true, LastSuccess: time.Now(), Probes: probes},
		second.ID(): {Success: true, LastSuccess: time.Now(), Probes: probes},
		third.ID():  {Success: true, LastSuccess: time.Now(), Probes: probes},
	}
	collector := newCollectorWithCache(first, cache)
	collector.cfg.Azure.ApplicationGateways = append(collector.cfg.Azure.ApplicationGateways, second, third)
	registry := prometheus.NewRegistry()
	if err := registry.Register(collector); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	promhttp.HandlerFor(registry, promhttp.HandlerOpts{}).ServeHTTP(
		response, httptest.NewRequest(http.MethodGet, "/metrics", nil),
	)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	body := response.Body.String()
	for _, sample := range []string{
		`azure_appgw_collection_success{gateway="gateway",resource_group="resource-group-1",subscription_id="subscription-1"} 1`,
		`azure_appgw_collection_success{gateway="gateway",resource_group="resource-group-2",subscription_id="subscription-1"} 1`,
		`azure_appgw_collection_success{gateway="gateway",resource_group="resource-group-1",subscription_id="subscription-2"} 1`,
		`azure_appgw_last_success_timestamp_seconds{gateway="gateway",resource_group="resource-group-1",subscription_id="subscription-1"} `,
		`azure_appgw_last_success_timestamp_seconds{gateway="gateway",resource_group="resource-group-2",subscription_id="subscription-1"} `,
		`azure_appgw_last_success_timestamp_seconds{gateway="gateway",resource_group="resource-group-1",subscription_id="subscription-2"} `,
		`azure_appgw_backend_health{address="address",backend_pool="pool",gateway="gateway",http_settings="http",resource_group="resource-group-1",subscription_id="subscription-1"} 1`,
		`azure_appgw_backend_health{address="address",backend_pool="pool",gateway="gateway",http_settings="http",resource_group="resource-group-2",subscription_id="subscription-1"} 1`,
		`azure_appgw_backend_health{address="address",backend_pool="pool",gateway="gateway",http_settings="http",resource_group="resource-group-1",subscription_id="subscription-2"} 1`,
	} {
		if !strings.Contains(body, sample) {
			t.Errorf("response missing sample %q", sample)
		}
	}
}

func TestCollector_collectHealthProbeMetrics(t *testing.T) {
	tests := []struct {
		name        string
		health      string
		wantValue   float64
		wantMetrics int
	}{
		{
			name:        "healthy",
			health:      "Healthy",
			wantValue:   1,
			wantMetrics: 1,
		},
		{
			name:        "unhealthy",
			health:      "Unhealthy",
			wantValue:   0,
			wantMetrics: 1,
		},
		{
			name:        "unknown",
			health:      "Unknown",
			wantValue:   2,
			wantMetrics: 1,
		},
		{
			name:        "unsupported health",
			health:      "not-recognized",
			wantMetrics: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			collector := New(nil, nil)
			ch := make(chan prometheus.Metric, 1)
			probe := azure.HealthProbe{
				BackendPool:  "pool1",
				HTTPSettings: "http-settings1",
				Address:      "address1",
				Health:       tc.health,
			}

			agw := config.ApplicationGatewayConfig{
				Name:           "gateway1",
				ResourceGroup:  "resource-group",
				SubscriptionID: "subscription",
			}

			collector.collectHealthProbeMetrics(ch, agw, []azure.HealthProbe{probe})
			close(ch)

			if got := len(ch); got != tc.wantMetrics {
				t.Fatalf("got %d metrics, want %d", got, tc.wantMetrics)
			}
			if tc.wantMetrics == 0 {
				return
			}

			metric := <-ch
			if metric.Desc() != collector.metrics.healthProbe {
				t.Errorf("unexpected descriptor: %v", metric.Desc())
			}
			if !strings.Contains(metric.Desc().String(), `fqName: "azure_appgw_backend_health"`) {
				t.Errorf("unexpected metric name in descriptor: %v", metric.Desc())
			}

			var result dto.Metric
			if err := metric.Write(&result); err != nil {
				t.Fatal(err)
			}
			if result.Gauge == nil {
				t.Fatal("metric is not a gauge")
			}
			if got := result.Gauge.GetValue(); got != tc.wantValue {
				t.Errorf("gauge value = %v, want %v", got, tc.wantValue)
			}

			labels := make(map[string]string)
			for _, label := range result.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			wantLabels := map[string]string{
				"gateway":         "gateway1",
				"resource_group":  "resource-group",
				"subscription_id": "subscription",
				"backend_pool":    "pool1",
				"http_settings":   "http-settings1",
				"address":         "address1",
			}
			if !reflect.DeepEqual(labels, wantLabels) {
				t.Errorf("labels = %v, want %v", labels, wantLabels)
			}
		})
	}
}
