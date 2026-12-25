package middleware

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"

	"apigw/internal/config"

	"github.com/golang-jwt/jwt/v5"
)

// Auth returns a JWT validation middleware.
func Auth(cfg config.Auth, publicPaths []string) Middleware {
	if !cfg.Enabled {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, p := range publicPaths {
				if r.URL.Path == p || strings.HasPrefix(r.URL.Path, strings.TrimRight(p, "/")+"/") {
					next.ServeHTTP(w, r)
					return
				}
			}

			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				http.Error(w, "missing authorization header", http.StatusUnauthorized)
				return
			}
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				http.Error(w, "invalid authorization header", http.StatusUnauthorized)
				return
			}
			tokenStr := parts[1]

			token, err := jwt.Parse(tokenStr, func(token *jwt.Token) (interface{}, error) {
				alg := token.Header["alg"]
				if alg == nil {
					return nil, fmt.Errorf("missing alg")
				}
				algStr, ok := alg.(string)
				if !ok {
					return nil, fmt.Errorf("invalid alg")
				}
				allowed := false
				for _, a := range cfg.Algorithms {
					if subtle.ConstantTimeCompare([]byte(a), []byte(algStr)) == 1 {
						allowed = true
						break
					}
				}
				if !allowed {
					return nil, fmt.Errorf("unexpected signing method: %v", alg)
				}
				return []byte(cfg.Secret), nil
			}, jwt.WithValidMethods(cfg.Algorithms))
			if err != nil || !token.Valid {
				http.Error(w, "invalid token", http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
