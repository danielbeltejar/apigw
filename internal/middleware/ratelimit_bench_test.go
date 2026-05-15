package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"apigw/internal/config"
)

func BenchmarkRateLimit(b *testing.B) {
	cfg := config.RateLimit{Enabled: true, RPS: 1e6, Burst: 1e9, TTL: time.Minute}
	mw := RateLimit(cfg)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			b.Fatalf("unexpected status: %d", rec.Code)
		}
	}
}
