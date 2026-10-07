package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Route holds a single route definition.
type Route struct {
	Pattern string   `yaml:"pattern"`
	Methods []string `yaml:"methods"`
	// Method is the legacy key used by existing GitOps ConfigMaps.
	Method     []string `yaml:"method"`
	BackendDNS string   `yaml:"backend_dns"`
}

// RateLimit holds rate limiting configuration.
type RateLimit struct {
	Enabled  bool          `yaml:"enabled"`
	RPS      float64       `yaml:"rps"`
	Burst    int           `yaml:"burst"`
	TTL      time.Duration `yaml:"ttl"`
	PerRoute bool          `yaml:"per_route"`
}

// CircuitBreaker holds circuit breaker configuration.
type CircuitBreaker struct {
	Enabled          bool          `yaml:"enabled"`
	FailureThreshold uint32        `yaml:"failure_threshold"`
	SuccessThreshold uint32        `yaml:"success_threshold"`
	Timeout          time.Duration `yaml:"timeout"`
	HalfOpenMaxReqs  uint32        `yaml:"half_open_max_reqs"`
}

// Retry holds retry configuration.
type Retry struct {
	Enabled    bool          `yaml:"enabled"`
	MaxRetries int           `yaml:"max_retries"`
	BaseDelay  time.Duration `yaml:"base_delay"`
	MaxDelay   time.Duration `yaml:"max_delay"`
}

// Auth holds JWT auth configuration.
type Auth struct {
	Enabled    bool     `yaml:"enabled"`
	Secret     string   `yaml:"secret"`
	JWKSURL    string   `yaml:"jwks_url"`
	Algorithms []string `yaml:"algorithms"`
}

// CORS holds CORS configuration.
type CORS struct {
	Enabled          bool     `yaml:"enabled"`
	AllowedOrigins   []string `yaml:"allowed_origins"`
	AllowedMethods   []string `yaml:"allowed_methods"`
	AllowedHeaders   []string `yaml:"allowed_headers"`
	ExposedHeaders   []string `yaml:"exposed_headers"`
	AllowCredentials bool     `yaml:"allow_credentials"`
	MaxAge           int      `yaml:"max_age"`
}

// Telemetry holds observability configuration.
type Telemetry struct {
	Enabled      bool   `yaml:"enabled"`
	OTLPEndpoint string `yaml:"otlp_endpoint"`
	ServiceName  string `yaml:"service_name"`
}

// Config is the top-level application configuration.
type Config struct {
	ServerPort     string         `yaml:"server_port"`
	HealthPort     string         `yaml:"health_port"`
	LogLevel       string         `yaml:"log_level"`
	Routes         []Route        `yaml:"routes"`
	RateLimit      RateLimit      `yaml:"rate_limit"`
	CircuitBreaker CircuitBreaker `yaml:"circuit_breaker"`
	Retry          Retry          `yaml:"retry"`
	Auth           Auth           `yaml:"auth"`
	CORS           CORS           `yaml:"cors"`
	Telemetry      Telemetry      `yaml:"telemetry"`
	ProxyTimeout   time.Duration  `yaml:"proxy_timeout"`
}

// DefaultConfig returns a Config populated with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		ServerPort:   ":8080",
		HealthPort:   ":8081",
		LogLevel:     "info",
		ProxyTimeout: 30 * time.Second,
		RateLimit: RateLimit{
			Enabled:  false,
			RPS:      100,
			Burst:    150,
			TTL:      1 * time.Minute,
			PerRoute: false,
		},
		CircuitBreaker: CircuitBreaker{
			Enabled:          false,
			FailureThreshold: 5,
			SuccessThreshold: 2,
			Timeout:          30 * time.Second,
			HalfOpenMaxReqs:  3,
		},
		Retry: Retry{
			Enabled:    false,
			MaxRetries: 3,
			BaseDelay:  100 * time.Millisecond,
			MaxDelay:   2 * time.Second,
		},
		Auth: Auth{
			Enabled:    false,
			Algorithms: []string{"HS256"},
		},
		CORS: CORS{
			Enabled:        false,
			AllowedOrigins: []string{"*"},
			AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"},
			AllowedHeaders: []string{"*"},
			MaxAge:         86400,
		},
		Telemetry: Telemetry{
			Enabled:      false,
			OTLPEndpoint: "",
			ServiceName:  "apigw",
		},
	}
}

// Load reads configuration from a YAML file and environment variables.
// Environment variables prefixed with APIGW_ override YAML values.
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config file: %w", err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config yaml: %w", err)
		}
	}

	// Environment overrides
	if v := os.Getenv("APIGW_SERVER_PORT"); v != "" {
		cfg.ServerPort = v
	}
	if v := os.Getenv("APIGW_HEALTH_PORT"); v != "" {
		cfg.HealthPort = v
	}
	if v := os.Getenv("APIGW_LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}
	if v := os.Getenv("APIGW_PROXY_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.ProxyTimeout = d
		}
	}
	if v := os.Getenv("APIGW_RATE_LIMIT_ENABLED"); v != "" {
		cfg.RateLimit.Enabled, _ = strconv.ParseBool(v)
	}
	if v := os.Getenv("APIGW_RATE_LIMIT_RPS"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.RateLimit.RPS = f
		}
	}
	if v := os.Getenv("APIGW_RATE_LIMIT_BURST"); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			cfg.RateLimit.Burst = i
		}
	}
	if v := os.Getenv("APIGW_CIRCUIT_BREAKER_ENABLED"); v != "" {
		cfg.CircuitBreaker.Enabled, _ = strconv.ParseBool(v)
	}
	if v := os.Getenv("APIGW_RETRY_ENABLED"); v != "" {
		cfg.Retry.Enabled, _ = strconv.ParseBool(v)
	}
	if v := os.Getenv("APIGW_AUTH_ENABLED"); v != "" {
		cfg.Auth.Enabled, _ = strconv.ParseBool(v)
	}
	if v := os.Getenv("APIGW_AUTH_SECRET"); v != "" {
		cfg.Auth.Secret = v
	}
	if v := os.Getenv("APIGW_CORS_ENABLED"); v != "" {
		cfg.CORS.Enabled, _ = strconv.ParseBool(v)
	}
	if v := os.Getenv("APIGW_TELEMETRY_ENABLED"); v != "" {
		cfg.Telemetry.Enabled, _ = strconv.ParseBool(v)
	}
	if v := os.Getenv("APIGW_TELEMETRY_OTLP_ENDPOINT"); v != "" {
		cfg.Telemetry.OTLPEndpoint = v
	}
	if v := os.Getenv("APIGW_TELEMETRY_SERVICE_NAME"); v != "" {
		cfg.Telemetry.ServiceName = v
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}

	return cfg, nil
}

// Validate checks that the configuration is valid.
func (c *Config) Validate() error {
	if c.ServerPort == "" {
		return fmt.Errorf("server_port is required")
	}
	if c.HealthPort == "" {
		return fmt.Errorf("health_port is required")
	}
	for i, r := range c.Routes {
		if r.Pattern == "" {
			return fmt.Errorf("route[%d]: pattern is required", i)
		}
		if len(r.Methods) == 0 {
			r.Methods = r.Method
			c.Routes[i].Methods = r.Methods
		}
		if len(r.Methods) == 0 {
			return fmt.Errorf("route[%d]: methods are required", i)
		}
		if r.BackendDNS == "" {
			return fmt.Errorf("route[%d]: backend_dns is required", i)
		}
		u, err := url.Parse(r.BackendDNS)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("route[%d]: backend_dns must be a valid HTTP(S) URL", i)
		}
		// Normalize methods to uppercase
		for j := range r.Methods {
			r.Methods[j] = strings.ToUpper(r.Methods[j])
		}
	}
	if c.Auth.Enabled && c.Auth.Secret == "" && c.Auth.JWKSURL == "" {
		return fmt.Errorf("auth enabled but neither secret nor jwks_url provided")
	}
	return nil
}
