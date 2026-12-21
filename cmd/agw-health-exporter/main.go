package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackwilde/agw-health-exporter/internal/azure"
	"github.com/jackwilde/agw-health-exporter/internal/collector"
	"github.com/jackwilde/agw-health-exporter/internal/config"
	"github.com/jackwilde/agw-health-exporter/internal/poller"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	defaultConfigFile = "./config.yaml"
)

func main() {
	slog.Info("starting agw health exporter")
	cfg, err := config.Load(configFilePath())
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	credentials, err := createCredentials(cfg.Azure.Auth, azure.NewCredential)
	if err != nil {
		slog.Error("failed to create credential", "error", err)
		os.Exit(1)
	}

	p, err := poller.New(cfg, credentials)
	if err != nil {
		slog.Error("failed to create poller", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	pollerDone := make(chan struct{})

	go func() {
		defer close(pollerDone)
		p.Start(ctx)
	}()

	slog.Info(
		"starting to poll azure application gateways",
		"interval_seconds", cfg.Poller.IntervalSeconds,
		"timeout_seconds", cfg.Poller.TimeoutSeconds,
		"concurrency", cfg.Poller.Concurrency,
	)

	addr := net.JoinHostPort(
		cfg.Server.ListenAddress,
		strconv.Itoa(cfg.Server.Port),
	)

	server := &http.Server{
		Addr:              addr,
		Handler:           metricsHandler(cfg, p),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("starting HTTP server", "address", addr)

		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()

	slog.Info("shutting down exporter")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("HTTP shutdown failed", "error", err)
	}

	select {
	case <-pollerDone:
		slog.Info("background poller stopped")
	case <-shutdownCtx.Done():
		slog.Warn("timed out waiting for background poller")
	}

	slog.Info("exporter stopped")
}

func configFilePath() string {
	if path := os.Getenv("CONFIG_FILE"); path != "" {
		return path
	}
	return defaultConfigFile
}

func createCredentials(
	profiles map[string]config.AuthConfig,
	newCredential func(azure.CredentialOptions) (azcore.TokenCredential, error),
) (map[string]azcore.TokenCredential, error) {
	credentials := make(map[string]azcore.TokenCredential, len(profiles))
	for name, profile := range profiles {
		cred, err := newCredential(azure.CredentialOptions{
			Type:         profile.Type,
			TenantID:     profile.TenantID,
			ClientID:     profile.ClientID,
			ClientSecret: profile.ClientSecret,
			ObjectID:     profile.ObjectID,
			ResourceID:   profile.ResourceID,
		})
		if err != nil {
			return nil, fmt.Errorf("auth profile %q: %w", name, err)
		}
		credentials[name] = cred
	}
	return credentials, nil
}

func metricsHandler(cfg *config.Config, p *poller.Poller) http.Handler {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collector.New(cfg, p))

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	return mux
}
