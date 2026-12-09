package httpserver

import (
	"errors"
	"net/http"
	"time"
)

const (
	maxRequestBodyBytes    int64 = 10 << 20
	maxGIFRequestBodyBytes int64 = 152 << 20
	gifRequestTimeout            = 5 * time.Minute
)

func requestBodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := maxRequestBodyBytes
		if r.URL.Path == "/api/gifgenerator" {
			limit = maxGIFRequestBodyBytes
			if err := extendGIFRequestDeadlines(w); err != nil {
				http.Error(w, "failed to set GIF request deadline", http.StatusInternalServerError)
				return
			}
		}

		if r.ContentLength > limit {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}

		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

func extendGIFRequestDeadlines(w http.ResponseWriter) error {
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(gifRequestTimeout)
	for _, setDeadline := range []func(time.Time) error{controller.SetReadDeadline, controller.SetWriteDeadline} {
		if err := setDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return err
		}
	}
	return nil
}
