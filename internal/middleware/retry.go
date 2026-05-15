package middleware

import (
	"bytes"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"time"

	"apigw/internal/config"
)

// Retry returns a middleware that retries failed requests with exponential backoff + jitter.
func Retry(cfg config.Retry) Middleware {
	if !cfg.Enabled || cfg.MaxRetries <= 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body []byte
			if r.Body != nil {
				body, _ = io.ReadAll(r.Body)
				r.Body.Close()
			}

			var lastRec *httptest.ResponseRecorder
			for attempt := 0; attempt <= cfg.MaxRetries; attempt++ {
				if attempt > 0 {
					backoff := calculateBackoff(attempt, cfg.BaseDelay, cfg.MaxDelay)
					time.Sleep(backoff)
				}

				r.Body = io.NopCloser(bytes.NewReader(body))
				rec := httptest.NewRecorder()
				next.ServeHTTP(rec, r)

				lastRec = rec
				if rec.Code < http.StatusInternalServerError {
					// success or 4xx (don't retry)
					break
				}
			}

			// Copy final response to original writer
			for k, vv := range lastRec.Header() {
				for _, v := range vv {
					w.Header().Add(k, v)
				}
			}
			w.WriteHeader(lastRec.Code)
			_, _ = io.Copy(w, lastRec.Body)
		})
	}
}

func calculateBackoff(attempt int, base, max time.Duration) time.Duration {
	backoff := base * (1 << attempt)
	if backoff > max {
		backoff = max
	}
	jitter := time.Duration(rand.Int63n(int64(backoff) / 2))
	return backoff + jitter
}
