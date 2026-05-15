package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"apigw/internal/config"
)

func TestCircuitBreakerTripAndRecover(t *testing.T) {
	cfg := config.CircuitBreaker{
		Enabled:          true,
		FailureThreshold: 2,
		SuccessThreshold: 1,
		Timeout:          100 * time.Millisecond,
		HalfOpenMaxReqs:  1,
	}
	mw := CircuitBreaker(cfg)

	failures := 0
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		failures++
		w.WriteHeader(http.StatusInternalServerError)
	}))

	// Trip the circuit
	for i := 0; i < int(cfg.FailureThreshold); i++ {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	}

	// Circuit should be open now
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when circuit open, got %d", rec.Code)
	}

	// Wait for timeout to transition to half-open
	time.Sleep(cfg.Timeout + 50*time.Millisecond)

	// Now serve a success to close the circuit
	successHandler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec2 := httptest.NewRecorder()
	successHandler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 after half-open recovery, got %d", rec2.Code)
	}
}
