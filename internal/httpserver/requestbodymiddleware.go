package httpserver

import (
	"net/http"
)

// maxRequestBodyBytes caps request bodies for every HTTP endpoint, including
// JSON, HTMX, and MCP tool requests.
const maxRequestBodyBytes int64 = 10 << 20

func requestBodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > maxRequestBodyBytes {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}

		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}
