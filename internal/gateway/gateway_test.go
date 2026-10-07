package gateway

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"apigw/internal/config"

	"go.opentelemetry.io/otel/trace/noop"
)

var noopTracer = noop.NewTracerProvider().Tracer("test")

func TestMethodAllowed(t *testing.T) {
	if !methodAllowed("GET", []string{"GET", "POST"}) {
		t.Fatal("expected GET to be allowed")
	}
	if methodAllowed("DELETE", []string{"GET"}) {
		t.Fatal("expected DELETE to be blocked")
	}
}

func TestGatewayProxy(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend", "yes")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello from backend"))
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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	gw := NewGateway(cfg, logger, noopTracer)
	gw.routes = []Route{
		{Pattern: "/api/v1", BackendURL: backendURL, AllowedMethods: []string{"GET"}},
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if string(body) != "hello from backend" {
		t.Fatalf("unexpected body: %s", body)
	}
	if rec.Header().Get("X-Backend") != "yes" {
		t.Fatal("expected X-Backend header")
	}
}

func TestGatewayProxyPreservesBackendBasePath(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/behance/projects" {
			t.Fatalf("expected backend path /behance/projects, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	backendURL, _ := url.Parse(backend.URL + "/behance")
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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	gateway := NewGateway(cfg, logger, noopTracer)
	gateway.routes = []Route{{
		Pattern:        "/api/behance",
		BackendURL:     backendURL,
		AllowedMethods: []string{"GET"},
	}}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/behance/projects", nil)
	gateway.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestTrimPublicAPIPathKeepsLegacyAPIContract(t *testing.T) {
	if got := trimPublicAPIPath("/api/behance/projects", "/api/behance"); got != "/behance/projects" {
		t.Fatalf("expected /behance/projects, got %s", got)
	}
	if got := trimPublicAPIPath("/public/projects", "/public"); got != "/projects" {
		t.Fatalf("expected /projects, got %s", got)
	}
}

func TestGatewayNotFound(t *testing.T) {
	cfg := &config.Config{
		ServerPort: ":8080",
		HealthPort: ":8081",
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	gw := NewGateway(cfg, logger, noopTracer)
	gw.routes = []Route{
		{Pattern: "/api/v1", BackendURL: &url.URL{Scheme: "http", Host: "localhost"}, AllowedMethods: []string{"GET"}},
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}
