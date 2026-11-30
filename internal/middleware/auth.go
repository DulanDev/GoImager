package middleware

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
)

func Auth(apiKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if apiKey == "" || publicAuthPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		provided := extractBearer(r)
		if subtle.ConstantTimeCompare([]byte(provided), []byte(apiKey)) != 1 {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error": "missing or invalid API key",
				"code":  "UNAUTHORIZED",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func publicAuthPath(p string) bool {
	switch p {
	case "/health", "/", "/process", "/openapi.yaml", "/openapi.json":
		return true
	}
	return strings.HasPrefix(p, "/docs/") || p == "/docs"
}

func extractBearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h == "" {
		return ""
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(h, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(h, prefix))
}

func AuthAdapter(apiKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return Auth(apiKey, next)
	}
}
