package httpserver

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

func Test_requestBodyLimitMiddlewareAllowsLargerGIFRequest(t *testing.T) {
	called := false
	handler := requestBodyLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	request := httptest.NewRequest(http.MethodPost, "/api/gifgenerator", nil)
	request.ContentLength = maxRequestBodyBytes + 1
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if !called {
		t.Fatal("GIF request over the default limit was rejected")
	}
}

func Test_requestBodyLimitMiddlewareRejectsOversizedGIFRequest(t *testing.T) {
	called := false
	handler := requestBodyLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	request := httptest.NewRequest(http.MethodPost, "/api/gifgenerator", nil)
	request.ContentLength = maxGIFRequestBodyBytes + 1
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
	if called {
		t.Fatal("handler was called for an oversized GIF request")
	}
}

func Test_requestBodyLimitMiddlewareAllowsMaximumEPUBUploadWithMultipartOverhead(t *testing.T) {
	called := false
	handler := requestBodyLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	request := httptest.NewRequest(http.MethodPost, "/api/epubmetadata/inspect", nil)
	request.ContentLength = maxEPUBRequestBodyBytes
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if !called {
		t.Fatal("maximum EPUB multipart request was rejected")
	}
}

func Test_extendGIFRequestDeadlines(t *testing.T) {
	writer := &deadlineTestResponseWriter{ResponseWriter: httptest.NewRecorder()}
	started := time.Now()
	if err := extendGIFRequestDeadlines(writer); err != nil {
		t.Fatalf("extend GIF request deadlines: %v", err)
	}

	minimumDeadline := started.Add(gifRequestTimeout - time.Second)
	if writer.readDeadline.Before(minimumDeadline) {
		t.Errorf("read deadline = %v, want at least %v", writer.readDeadline, minimumDeadline)
	}
	if writer.writeDeadline.Before(minimumDeadline) {
		t.Errorf("write deadline = %v, want at least %v", writer.writeDeadline, minimumDeadline)
	}
}

func Test_extendEPUBRequestDeadlines(t *testing.T) {
	writer := &deadlineTestResponseWriter{ResponseWriter: httptest.NewRecorder()}
	started := time.Now()
	if err := extendEPUBRequestDeadlines(writer); err != nil {
		t.Fatalf("extend EPUB request deadlines: %v", err)
	}

	minimumDeadline := started.Add(epubRequestTimeout - time.Second)
	if writer.readDeadline.Before(minimumDeadline) {
		t.Errorf("read deadline = %v, want at least %v", writer.readDeadline, minimumDeadline)
	}
	if writer.writeDeadline.Before(minimumDeadline) {
		t.Errorf("write deadline = %v, want at least %v", writer.writeDeadline, minimumDeadline)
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

type deadlineTestResponseWriter struct {
	http.ResponseWriter
	readDeadline  time.Time
	writeDeadline time.Time
}

func (writer *deadlineTestResponseWriter) SetReadDeadline(deadline time.Time) error {
	writer.readDeadline = deadline
	return nil
}

func (writer *deadlineTestResponseWriter) SetWriteDeadline(deadline time.Time) error {
	writer.writeDeadline = deadline
	return nil
}
