package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"apigw/internal/config"
	"log/slog"

	"go.opentelemetry.io/otel/trace/noop"
)

func BenchmarkGatewayProxy(b *testing.B) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer backend.Close()

	backendURL, _ := url.Parse(backend.URL)
	cfg := &config.Config{
		ServerPort:     ":8080",
		HealthPort:     ":8081",
		ProxyTimeout:   30 * time.Second,
		CORS:           config.CORS{Enabled: false},
		Auth:           config.Auth{Enabled: false},
		RateLimit:      config.RateLimit{Enabled: false},
		CircuitBreaker: config.CircuitBreaker{Enabled: false},
		Retry:          config.Retry{Enabled: false},
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	gw := NewGateway(cfg, logger, noop.NewTracerProvider().Tracer("test"))
	gw.routes = []Route{
		{Pattern: "/api", BackendURL: backendURL, AllowedMethods: []string{"GET"}},
	}

	publicPaths := []string{"/healthz", "/healthz/live", "/healthz/ready", "/metrics"}
	handler := gw.BuildHandler(publicPaths)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("unexpected status: %d", rec.Code)
		}
	}
}
