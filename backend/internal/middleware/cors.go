package middleware

import (
	"net/http"
	"strings"
)

// CORS bổ sung header Access-Control-Allow-* cho các origin được phép
// và trả 204 No Content cho preflight OPTIONS để trình duyệt gọi API trực tiếp.
func CORS(allowedOriginsRaw string, next http.Handler) http.Handler {
	allowAll, allowed := parseAllowedOrigins(allowedOriginsRaw)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if allowAll {
				w.Header().Set("Access-Control-Allow-Origin", "*")
				setCORSCommonHeaders(w)
			} else if _, ok := allowed[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
				setCORSCommonHeaders(w)
			}
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func parseAllowedOrigins(raw string) (bool, map[string]struct{}) {
	allowed := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		if trimmed == "*" {
			return true, nil
		}
		allowed[trimmed] = struct{}{}
	}
	return false, allowed
}

func setCORSCommonHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept")
	w.Header().Set("Access-Control-Max-Age", "3600")
}
