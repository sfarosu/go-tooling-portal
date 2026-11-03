package httpserver

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func Test_requestBodyLimitMiddlewareRejectsOversizedDeclaredBody(t *testing.T) {
	called := false
	handler := requestBodyLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	request := httptest.NewRequest(http.MethodPost, "/api/jsonpretty", nil)
	request.ContentLength = maxRequestBodyBytes + 1
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
	if called {
		t.Fatal("handler was called for an oversized request body")
	}
}

func Test_requestBodyLimitMiddlewareAllowsBodyWithinLimit(t *testing.T) {
	const body = "valid request body"
	var gotBody string
	handler := requestBodyLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		gotBody = string(bodyBytes)
	}))

	request := httptest.NewRequest(http.MethodPost, "/api/jsonpretty", strings.NewReader(body))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if gotBody != body {
		t.Errorf("body = %q, want %q", gotBody, body)
	}
}

func Test_requestBodyLimitMiddlewareCapsOversizedStreamedBody(t *testing.T) {
	body := strings.NewReader(strings.Repeat("x", int(maxRequestBodyBytes+1)))
	var gotBodyBytes int
	var gotError error
	handler := requestBodyLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, err := io.ReadAll(r.Body)
		gotBodyBytes = len(bodyBytes)
		gotError = err
	}))

	request := httptest.NewRequest(http.MethodPost, "/mcp", body)
	request.ContentLength = -1
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if gotBodyBytes != int(maxRequestBodyBytes) {
		t.Errorf("read %d body bytes, want %d", gotBodyBytes, maxRequestBodyBytes)
	}
	var maxBytesError *http.MaxBytesError
	if !errors.As(gotError, &maxBytesError) {
		t.Errorf("read error = %v, want *http.MaxBytesError", gotError)
	}
}
