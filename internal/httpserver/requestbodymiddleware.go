package httpserver

import (
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	maxRequestBodyBytes     int64 = 10 << 20
	maxGIFRequestBodyBytes  int64 = 152 << 20
	maxEPUBRequestBodyBytes int64 = 101 << 20
	gifRequestTimeout             = 5 * time.Minute
	epubRequestTimeout            = 5 * time.Minute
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
		if strings.HasPrefix(r.URL.Path, "/api/epubmetadata/") {
			limit = maxEPUBRequestBodyBytes
			if err := extendEPUBRequestDeadlines(w); err != nil {
				http.Error(w, "failed to set EPUB request deadline", http.StatusInternalServerError)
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
	return extendRequestDeadlines(w, gifRequestTimeout)
}

func extendEPUBRequestDeadlines(w http.ResponseWriter) error {
	return extendRequestDeadlines(w, epubRequestTimeout)
}

func extendRequestDeadlines(w http.ResponseWriter, timeout time.Duration) error {
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(timeout)
	for _, setDeadline := range []func(time.Time) error{controller.SetReadDeadline, controller.SetWriteDeadline} {
		if err := setDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return err
		}
	}
	return nil
}
