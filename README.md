# API Gateway (apigw)

Gateway ligero en Go con proxy inverso, observabilidad y resiliencia.

## Funcionalidades

- **Proxy inverso** con routing por prefijo de path
- **Graceful shutdown** con manejo de señales (SIGINT/SIGTERM)
- **Logging estructurado** con `log/slog` y request IDs
- **Métricas Prometheus** (requests, latencia, circuit breaker, etc.)
- **Trazas OpenTelemetry** (export OTLP opcional)
- **Middlewares**:
  - Recuperación de panics
  - CORS configurable
  - Rate limiting (token bucket por IP)
  - Circuit breaker por backend
  - Retry con backoff exponencial + jitter
  - Autenticación JWT (opcional)
- **Health checks**: `/healthz/live` y `/healthz/ready`
- **Contenedor non-root** con imagen distroless

## Arrancar en local (Podman)

```bash
make podman-up
```

## Testear

```bash
make test          # unitarios
make test-race     # con race detector
make test-integration # contra el stack de Podman
make bench         # benchmarks
make ci            # todo el pipeline
```

## Endpoints útiles

- `http://localhost:8080` → API Gateway (rutas proxy)
- `http://localhost:8081/healthz/ready` → readiness
- `http://localhost:8081/metrics` → métricas Prometheus

## Configuración

Ver `deploy/local/config.yaml`. Se puede sobreescribir todo con variables de entorno (`APIGW_*`).

## Parar

```bash
make podman-down
```
