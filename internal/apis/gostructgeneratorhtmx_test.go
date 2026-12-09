package apis

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGoStructGeneratorHTMX_Success(t *testing.T) {
	router := setupTestAPI(RegisterGoStructGeneratorHTMX)
	requestBody, err := json.Marshal(map[string]string{"input": "settings:\n  enabled: true\n", "spaces": "2"})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/gostructgenerator/htmx", bytes.NewReader(requestBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HX-Request", "true")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(rr.Body.String(), "Settings struct") ||
		!strings.Contains(rr.Body.String(), "Enabled bool") ||
		!strings.Contains(rr.Body.String(), "\n    Enabled bool") ||
		!strings.Contains(rr.Body.String(), `class="input-group w-100"`) ||
		!strings.Contains(rr.Body.String(), `rows="25"`) ||
		!strings.Contains(rr.Body.String(), "Generated result") {
		t.Errorf("unexpected HTMX response: %s", rr.Body.String())
	}
}

func TestGoStructGeneratorHTMX_InvalidInput(t *testing.T) {
	router := setupTestAPI(RegisterGoStructGeneratorHTMX)
	requestBody, err := json.Marshal(map[string]string{"input": "invalid: [yaml"})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/gostructgenerator/htmx", bytes.NewReader(requestBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HX-Request", "true")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "ERROR:") {
		t.Errorf("expected HTMX error fragment, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestGoStructGeneratorHTMX_InvalidIndentationSpaces(t *testing.T) {
	router := setupTestAPI(RegisterGoStructGeneratorHTMX)
	requestBody, err := json.Marshal(map[string]string{"input": "name: example\n", "spaces": "many"})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/gostructgenerator/htmx", bytes.NewReader(requestBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HX-Request", "true")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "indentation spaces must be an integer") {
		t.Errorf("expected HTMX indentation error fragment, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestGoStructGeneratorHTMX_RequiresHTMXHeader(t *testing.T) {
	router := setupTestAPI(RegisterGoStructGeneratorHTMX)
	requestBody, err := json.Marshal(map[string]string{"input": "name: example"})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/gostructgenerator/htmx", bytes.NewReader(requestBody))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest ||
		!strings.Contains(rr.Body.String(), "This endpoint only supports HTMX requests") {
		t.Errorf("expected missing-HX-Request error, got %d: %s", rr.Code, rr.Body.String())
	}
}
