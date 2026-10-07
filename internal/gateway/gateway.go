package gateway

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"apigw/internal/config"
	"apigw/internal/metrics"
	"apigw/internal/middleware"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// Gateway is the API Gateway handler.
type Gateway struct {
	cfg        *config.Config
	logger     *slog.Logger
	tracer     trace.Tracer
	routes     []Route
	transport  http.RoundTripper
	propagator propagation.TextMapPropagator
}

// Route represents a parsed route.
type Route struct {
	Pattern        string
	BackendURL     *url.URL
	AllowedMethods []string
}

// NewGateway creates a new Gateway.
func NewGateway(cfg *config.Config, logger *slog.Logger, tracer trace.Tracer) *Gateway {
	return &Gateway{
		cfg:    cfg,
		logger: logger,
		tracer: tracer,
		transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		},
		propagator: propagation.TraceContext{},
	}
}

// LoadConfig parses the YAML routes into the Gateway.
func (g *Gateway) LoadConfig(filename string) error {
	cfg, err := config.Load(filename)
	if err != nil {
		return err
	}
	g.cfg = cfg
	g.routes = nil
	for _, rc := range cfg.Routes {
		u, err := url.Parse(rc.BackendDNS)
		if err != nil {
			return fmt.Errorf("invalid backend_dns for route %s: %w", rc.Pattern, err)
		}
		g.routes = append(g.routes, Route{
			Pattern:        rc.Pattern,
			BackendURL:     u,
			AllowedMethods: rc.Methods,
		})
	}
	return nil
}

// Routes returns the loaded routes.
func (g *Gateway) Routes() []Route {
	return g.routes
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	for _, route := range g.routes {
		if !strings.HasPrefix(path, route.Pattern) {
			continue
		}
		if len(path) != len(route.Pattern) && path[len(route.Pattern)] != '/' {
			continue
		}

		if !methodAllowed(r.Method, route.AllowedMethods) {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		g.proxy(w, r, route)
		return
	}

	http.NotFound(w, r)
}

func methodAllowed(method string, allowed []string) bool {
	for _, m := range allowed {
		if m == method {
			return true
		}
	}
	return false
}

func (g *Gateway) proxy(w http.ResponseWriter, r *http.Request, route Route) {
	ctx, span := g.tracer.Start(r.Context(), "proxy")
	defer span.End()

	trimmed := trimPublicAPIPath(r.URL.Path, route.Pattern)
	if trimmed == "" {
		trimmed = "/"
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}

	backend := *route.BackendURL
	backend.Path = joinBackendPath(backend.Path, trimmed)
	backend.RawPath = ""
	if r.URL.RawQuery != "" {
		backend.RawQuery = r.URL.RawQuery
	}

	g.propagator.Inject(ctx, propagation.HeaderCarrier(r.Header))

	outReq := r.Clone(ctx)
	outReq.URL = &backend
	outReq.Host = backend.Host
	outReq.RequestURI = ""

	outReq.Header.Set("X-Forwarded-Host", r.Host)
	outReq.Header.Set("X-Forwarded-Proto", "http")
	if r.TLS != nil {
		outReq.Header.Set("X-Forwarded-Proto", "https")
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		outReq.Header.Set("X-Forwarded-For", xff+", "+r.RemoteAddr)
	} else {
		outReq.Header.Set("X-Forwarded-For", r.RemoteAddr)
	}

	g.logger.Debug("proxying request",
		slog.String("method", outReq.Method),
		slog.String("url", outReq.URL.String()),
	)

	client := &http.Client{Transport: g.transport, Timeout: g.cfg.ProxyTimeout}
	resp, err := client.Do(outReq)
	if err != nil {
		g.logger.Error("backend request failed", slog.String("error", err.Error()))
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, resp.Body); err != nil {
		g.logger.Error("copy response body", slog.String("error", err.Error()))
	}
}

// trimPublicAPIPath preserves the path contract of the deployed gateway:
// /api/<resource> is forwarded as /<resource>. Routes outside /api still use
// their configured pattern as the public prefix.
func trimPublicAPIPath(publicPath, routePattern string) string {
	if strings.HasPrefix(publicPath, "/api") &&
		(len(publicPath) == len("/api") || publicPath[len("/api")] == '/') {
		return strings.TrimPrefix(publicPath, "/api")
	}
	return strings.TrimPrefix(publicPath, routePattern)
}

// joinBackendPath preserves a path prefix configured in backend_dns while
// still replacing the public route prefix. This lets /api/behance/projects
// reach a backend router mounted at /behance/projects.
func joinBackendPath(basePath, requestPath string) string {
	if basePath == "" || basePath == "/" {
		return requestPath
	}
	trimmedBase := strings.TrimRight(basePath, "/")
	if requestPath == trimmedBase || strings.HasPrefix(requestPath, trimmedBase+"/") {
		return requestPath
	}
	if requestPath == "/" {
		return trimmedBase + "/"
	}
	return trimmedBase + "/" + strings.TrimLeft(requestPath, "/")
}

// BuildHandler wraps the gateway with middlewares.
func (g *Gateway) BuildHandler(publicPaths []string) http.Handler {
	h := http.Handler(g)
	mws := []middleware.Middleware{
		middleware.Recovery(g.logger),
		middleware.RequestLog(g.logger),
		middleware.CORS(g.cfg.CORS),
		middleware.Auth(g.cfg.Auth, publicPaths),
		middleware.RateLimit(g.cfg.RateLimit),
		middleware.CircuitBreaker(g.cfg.CircuitBreaker),
		middleware.Retry(g.cfg.Retry),
		metrics.ObserveRequest,
	}
	return middleware.Chain(h, mws...)
}

// HealthCheck returns a handler for liveness and readiness probes.
func (g *Gateway) HealthCheck() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz/ready" {
			if len(g.routes) == 0 {
				http.Error(w, "no routes loaded", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "OK\n")
	})
}
