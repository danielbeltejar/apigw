package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"apigw/internal/config"

	"github.com/golang-jwt/jwt/v5"
)

func generateToken(secret string, expired bool) string {
	claims := jwt.MapClaims{
		"sub": "user1",
		"iat": time.Now().Unix(),
	}
	if expired {
		claims["exp"] = time.Now().Add(-time.Hour).Unix()
	} else {
		claims["exp"] = time.Now().Add(time.Hour).Unix()
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	s, _ := token.SignedString([]byte(secret))
	return s
}

func TestAuthValidToken(t *testing.T) {
	cfg := config.Auth{Enabled: true, Secret: "test-secret", Algorithms: []string{"HS256"}}
	mw := Auth(cfg, nil)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+generateToken(cfg.Secret, false))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestAuthMissingHeader(t *testing.T) {
	cfg := config.Auth{Enabled: true, Secret: "supersecret", Algorithms: []string{"HS256"}}
	mw := Auth(cfg, nil)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestAuthPublicPathBypass(t *testing.T) {
	cfg := config.Auth{Enabled: true, Secret: "supersecret", Algorithms: []string{"HS256"}}
	mw := Auth(cfg, []string{"/healthz"})
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestAuthPublicPathRequiresSegmentBoundary(t *testing.T) {
	cfg := config.Auth{Enabled: true, Secret: "test-secret", Algorithms: []string{"HS256"}}
	mw := Auth(cfg, []string{"/healthz"})
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/healthzevil", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for lookalike public path, got %d", rec.Code)
	}
}

func TestAuthInvalidToken(t *testing.T) {
	cfg := config.Auth{Enabled: true, Secret: "supersecret", Algorithms: []string{"HS256"}}
	mw := Auth(cfg, nil)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer invalidtoken")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}
