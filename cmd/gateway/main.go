package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"apigw/internal/config"
	"apigw/internal/gateway"
	"apigw/internal/metrics"
	"apigw/internal/telemetry"
	"apigw/pkg/utils"

	"go.opentelemetry.io/otel/trace/noop"
)

func main() {
	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "config/config.yaml"
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		if cfg == nil {
			cfg = config.DefaultConfig()
		}
	}

	logger := utils.NewLogger(cfg.LogLevel)
	logger.Info("starting API Gateway", slog.String("version", "2.0.0"))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracer, tracer, err := telemetry.InitTracer(ctx, cfg.Telemetry, logger)
	if err != nil {
		logger.Warn("telemetry init failed", slog.String("error", err.Error()))
		tracer = noop.NewTracerProvider().Tracer("apigw")
	}

	gw := gateway.NewGateway(cfg, logger, tracer)
	if err := gw.LoadConfig(cfgPath); err != nil {
		logger.Error("failed to load config", slog.String("error", err.Error()))
		os.Exit(1)
	}
	for _, route := range gw.Routes() {
		logger.Info("registered route", slog.String("pattern", route.Pattern), slog.String("backend", route.BackendURL.String()))
	}

	publicPaths := []string{"/healthz", "/healthz/live", "/healthz/ready", "/metrics"}
	gwHandler := gw.BuildHandler(publicPaths)

	gatewaySrv := &http.Server{
		Addr:           cfg.ServerPort,
		Handler:        gwHandler,
		ReadTimeout:    5 * time.Second,
		WriteTimeout:   cfg.ProxyTimeout + 5*time.Second,
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}

	healthMux := http.NewServeMux()
	healthMux.Handle("/healthz/", gw.HealthCheck())
	healthMux.Handle("/healthz", gw.HealthCheck())
	healthMux.Handle("/metrics", metrics.Handler())

	healthSrv := &http.Server{
		Addr:           cfg.HealthPort,
		Handler:        healthMux,
		ReadTimeout:    5 * time.Second,
		WriteTimeout:   10 * time.Second,
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}

	go func() {
		logger.Info("health server listening", slog.String("addr", cfg.HealthPort))
		if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("health server failed", slog.String("error", err.Error()))
		}
	}()

	go func() {
		logger.Info("gateway server listening", slog.String("addr", cfg.ServerPort))
		if err := gatewaySrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("gateway server failed", slog.String("error", err.Error()))
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := gatewaySrv.Shutdown(shutdownCtx); err != nil {
		logger.Error("gateway shutdown error", slog.String("error", err.Error()))
	}
	if err := healthSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error("health shutdown error", slog.String("error", err.Error()))
	}
	if err := shutdownTracer(shutdownCtx); err != nil {
		logger.Error("tracer shutdown error", slog.String("error", err.Error()))
	}

	logger.Info("shutdown complete")
}
