package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.ServerPort != ":8080" {
		t.Fatalf("expected server_port :8080, got %s", cfg.ServerPort)
	}
	if cfg.HealthPort != ":8081" {
		t.Fatalf("expected health_port :8081, got %s", cfg.HealthPort)
	}
	if cfg.ProxyTimeout != 30*time.Second {
		t.Fatalf("expected proxy_timeout 30s, got %v", cfg.ProxyTimeout)
	}
}

func TestLoadAndValidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	data := `
server_port: ":9090"
health_port: ":9091"
routes:
  - pattern: "/api/v1"
    methods:
      - "GET"
    backend_dns: "http://localhost:3000"
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.ServerPort != ":9090" {
		t.Fatalf("expected :9090, got %s", cfg.ServerPort)
	}
	if len(cfg.Routes) != 1 {
		t.Fatalf("expected 1 route, got %d", len(cfg.Routes))
	}
	if cfg.Routes[0].Pattern != "/api/v1" {
		t.Fatalf("unexpected pattern: %s", cfg.Routes[0].Pattern)
	}
}

func TestLoadAcceptsLegacyMethodKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	data := `
routes:
  - pattern: "/api/behance"
    method: [GET]
    backend_dns: "http://back-service"
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load legacy config: %v", err)
	}
	if got := cfg.Routes[0].Methods; len(got) != 1 || got[0] != "GET" {
		t.Fatalf("expected legacy method to normalize to GET, got %v", got)
	}
}

func TestEnvOverrides(t *testing.T) {
	os.Setenv("APIGW_SERVER_PORT", ":7777")
	os.Setenv("APIGW_LOG_LEVEL", "debug")
	os.Setenv("APIGW_RATE_LIMIT_ENABLED", "true")
	defer func() {
		os.Unsetenv("APIGW_SERVER_PORT")
		os.Unsetenv("APIGW_LOG_LEVEL")
		os.Unsetenv("APIGW_RATE_LIMIT_ENABLED")
	}()

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.ServerPort != ":7777" {
		t.Fatalf("expected :7777, got %s", cfg.ServerPort)
	}
	if cfg.LogLevel != "debug" {
		t.Fatalf("expected debug, got %s", cfg.LogLevel)
	}
	if !cfg.RateLimit.Enabled {
		t.Fatal("expected rate limit enabled")
	}
}

func TestValidateErrors(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
	}{
		{
			name: "empty server port",
			cfg:  Config{HealthPort: ":8081", Routes: []Route{{Pattern: "/", Methods: []string{"GET"}, BackendDNS: "http://localhost"}}},
		},
		{
			name: "empty health port",
			cfg:  Config{ServerPort: ":8080", Routes: []Route{{Pattern: "/", Methods: []string{"GET"}, BackendDNS: "http://localhost"}}},
		},
		{
			name: "empty pattern",
			cfg:  Config{ServerPort: ":8080", HealthPort: ":8081", Routes: []Route{{Methods: []string{"GET"}, BackendDNS: "http://localhost"}}},
		},
		{
			name: "empty methods",
			cfg:  Config{ServerPort: ":8080", HealthPort: ":8081", Routes: []Route{{Pattern: "/", BackendDNS: "http://localhost"}}},
		},
		{
			name: "empty backend_dns",
			cfg:  Config{ServerPort: ":8080", HealthPort: ":8081", Routes: []Route{{Pattern: "/", Methods: []string{"GET"}}}},
		},
		{
			name: "invalid backend_dns scheme",
			cfg:  Config{ServerPort: ":8080", HealthPort: ":8081", Routes: []Route{{Pattern: "/", Methods: []string{"GET"}, BackendDNS: "ftp://localhost"}}},
		},
		{
			name: "auth enabled without secret",
			cfg:  Config{ServerPort: ":8080", HealthPort: ":8081", Routes: []Route{{Pattern: "/", Methods: []string{"GET"}, BackendDNS: "http://localhost"}}, Auth: Auth{Enabled: true}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
