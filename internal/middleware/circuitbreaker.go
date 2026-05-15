package middleware

import (
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"apigw/internal/config"
	"apigw/internal/metrics"
)

// CircuitState represents the circuit breaker state.
type CircuitState int32

const (
	StateClosed CircuitState = iota
	StateOpen
	StateHalfOpen
)

var ErrCircuitOpen = errors.New("circuit breaker is open")

// circuit tracks the state for a single backend host.
type circuit struct {
	state           atomic.Int32
	failures        atomic.Uint32
	successes       atomic.Uint32
	lastFailureTime atomic.Int64
	cfg             config.CircuitBreaker
	host            string
}

func newCircuit(cfg config.CircuitBreaker, host string) *circuit {
	c := &circuit{cfg: cfg, host: host}
	c.state.Store(int32(StateClosed))
	return c
}

func (c *circuit) currentState() CircuitState {
	return CircuitState(c.state.Load())
}

func (c *circuit) recordSuccess() {
	if c.currentState() == StateHalfOpen {
		if c.successes.Add(1) >= c.cfg.SuccessThreshold {
			c.reset()
		}
	}
}

func (c *circuit) recordFailure() {
	now := time.Now().UnixNano()
	c.lastFailureTime.Store(now)

	switch c.currentState() {
	case StateClosed:
		if c.failures.Add(1) >= c.cfg.FailureThreshold {
			c.state.Store(int32(StateOpen))
			c.successes.Store(0)
			metrics.CircuitBreakerState.WithLabelValues(c.host).Set(float64(StateOpen))
		}
	case StateHalfOpen:
		c.state.Store(int32(StateOpen))
		c.successes.Store(0)
		metrics.CircuitBreakerState.WithLabelValues(c.host).Set(float64(StateOpen))
	}
}

func (c *circuit) allow() bool {
	state := c.currentState()
	if state == StateClosed {
		return true
	}
	if state == StateOpen {
		last := time.Unix(0, c.lastFailureTime.Load())
		if time.Since(last) > c.cfg.Timeout {
			if c.state.CompareAndSwap(int32(StateOpen), int32(StateHalfOpen)) {
				c.failures.Store(0)
				c.successes.Store(0)
				metrics.CircuitBreakerState.WithLabelValues(c.host).Set(float64(StateHalfOpen))
			}
			return true
		}
		return false
	}
	// HalfOpen
	return c.successes.Load() < c.cfg.HalfOpenMaxReqs
}

func (c *circuit) reset() {
	c.state.Store(int32(StateClosed))
	c.failures.Store(0)
	c.successes.Store(0)
	metrics.CircuitBreakerState.WithLabelValues(c.host).Set(float64(StateClosed))
}

// circuitBreakerRegistry holds breakers per host.
type circuitBreakerRegistry struct {
	mu       sync.RWMutex
	breakers map[string]*circuit
	cfg      config.CircuitBreaker
}

func newRegistry(cfg config.CircuitBreaker) *circuitBreakerRegistry {
	return &circuitBreakerRegistry{breakers: make(map[string]*circuit), cfg: cfg}
}

func (r *circuitBreakerRegistry) get(host string) *circuit {
	r.mu.RLock()
	c, ok := r.breakers[host]
	r.mu.RUnlock()
	if ok {
		return c
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok = r.breakers[host]; ok {
		return c
	}
	c = newCircuit(r.cfg, host)
	r.breakers[host] = c
	return c
}

// CircuitBreaker returns a middleware that trips on backend failures.
// It expects the response status to be set by the next handler.
func CircuitBreaker(cfg config.CircuitBreaker) Middleware {
	if !cfg.Enabled {
		return func(next http.Handler) http.Handler { return next }
	}
	reg := newRegistry(cfg)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := r.URL.Host
			if host == "" {
				host = r.Host
			}
			cb := reg.get(host)
			if !cb.allow() {
				http.Error(w, ErrCircuitOpen.Error(), http.StatusServiceUnavailable)
				return
			}

			rec := &statusRecorder{ResponseWriter: w, statusCode: http.StatusOK}
			next.ServeHTTP(rec, r)

			if rec.statusCode >= http.StatusInternalServerError {
				cb.recordFailure()
			} else {
				cb.recordSuccess()
			}
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
	written    bool
}

func (sr *statusRecorder) WriteHeader(code int) {
	if !sr.written {
		sr.statusCode = code
		sr.written = true
		sr.ResponseWriter.WriteHeader(code)
	}
}
