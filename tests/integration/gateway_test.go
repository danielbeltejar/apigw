package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"apigw/internal/config"
	"apigw/internal/gateway"

	"go.opentelemetry.io/otel/trace/noop"
)

var noopTracer = noop.NewTracerProvider().Tracer("test")

func writeTempConfig(t *testing.T, backendURL string) string {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	data := `server_port: ":8080"
health_port: ":8081"
proxy_timeout: "30s"
cors:
  enabled: false
auth:
  enabled: false
rate_limit:
  enabled: false
circuit_breaker:
  enabled: false
retry:
  enabled: false
routes:
  - pattern: "/api"
    methods:
      - "GET"
    backend_dns: "` + backendURL + `"
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}

func TestIntegrationProxySuccess(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer backend.Close()

	cfg, _ := config.Load(writeTempConfig(t, backend.URL))
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	gw := gateway.NewGateway(cfg, logger, noopTracer)
	if err := gw.LoadConfig(writeTempConfig(t, backend.URL)); err != nil {
		t.Fatalf("load config: %v", err)
	}

	publicPaths := []string{"/healthz", "/healthz/live", "/healthz/ready", "/metrics"}
	handler := gw.BuildHandler(publicPaths)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if string(body) != "ok" {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestIntegrationRateLimit(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	data := `server_port: ":18082"
health_port: ":18083"
proxy_timeout: "30s"
cors:
  enabled: false
auth:
  enabled: false
rate_limit:
  enabled: true
  rps: 1
  burst: 1
  ttl: "1m"
circuit_breaker:
  enabled: false
retry:
  enabled: false
routes:
  - pattern: "/api"
    methods:
      - "GET"
    backend_dns: "` + backend.URL + `"
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	cfg, _ := config.Load(path)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	gw := gateway.NewGateway(cfg, logger, noopTracer)
	if err := gw.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}

	publicPaths := []string{"/healthz", "/healthz/live", "/healthz/ready", "/metrics"}
	handler := gw.BuildHandler(publicPaths)

	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/test", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec1.Code)
	}

	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/test", nil))
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rec2.Code)
	}
}

func TestIntegrationCORS(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	data := `server_port: ":18084"
health_port: ":18085"
proxy_timeout: "30s"
cors:
  enabled: true
  allowed_origins:
    - "https://example.com"
  allowed_methods:
    - "GET"
    - "OPTIONS"
  allowed_headers:
    - "*"
  max_age: 86400
auth:
  enabled: false
rate_limit:
  enabled: false
circuit_breaker:
  enabled: false
retry:
  enabled: false
routes:
  - pattern: "/api"
    methods:
      - "GET"
    backend_dns: "` + backend.URL + `"
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	cfg, _ := config.Load(path)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	gw := gateway.NewGateway(cfg, logger, noopTracer)
	if err := gw.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}

	publicPaths := []string{"/healthz", "/healthz/live", "/healthz/ready", "/metrics"}
	handler := gw.BuildHandler(publicPaths)

	req := httptest.NewRequest(http.MethodOptions, "/api/test", nil)
	req.Header.Set("Origin", "https://example.com")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if h := rec.Header().Get("Access-Control-Allow-Origin"); h != "https://example.com" {
		t.Fatalf("expected allow origin https://example.com, got %s", h)
	}
}

func TestIntegrationGracefulShutdown(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	data := `server_port: ":18086"
health_port: ":18087"
proxy_timeout: "30s"
cors:
  enabled: false
auth:
  enabled: false
rate_limit:
  enabled: false
circuit_breaker:
  enabled: false
retry:
  enabled: false
routes:
  - pattern: "/api"
    methods:
      - "GET"
    backend_dns: "http://localhost:9999"
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	cfg, _ := config.Load(path)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	gw := gateway.NewGateway(cfg, logger, noopTracer)
	if err := gw.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}

	publicPaths := []string{"/healthz", "/healthz/live", "/healthz/ready", "/metrics"}
	handler := gw.BuildHandler(publicPaths)

	srv := &http.Server{Addr: cfg.ServerPort, Handler: handler}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			t.Errorf("server error: %v", err)
		}
	}()

	// Give server time to start
	time.Sleep(100 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Simulate shutdown
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown failed: %v", err)
	}
}

func TestIntegrationHealthCheck(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	cfg, _ := config.Load(writeTempConfig(t, backend.URL))
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	gw := gateway.NewGateway(cfg, logger, noopTracer)
	if err := gw.LoadConfig(writeTempConfig(t, backend.URL)); err != nil {
		t.Fatalf("load config: %v", err)
	}

	hc := gw.HealthCheck()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz/ready", nil)
	hc.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for ready, got %d", rec.Code)
	}

	// Without routes, ready should fail
	cfgNoRoutes := config.DefaultConfig()
	gw2 := gateway.NewGateway(cfgNoRoutes, logger, noopTracer)
	rec2 := httptest.NewRecorder()
	hc2 := gw2.HealthCheck()
	hc2.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/healthz/ready", nil))
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for ready with no routes, got %d", rec2.Code)
	}
}
