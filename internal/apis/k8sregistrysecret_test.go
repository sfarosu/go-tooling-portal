package apis

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sfarosu/go-tooling-portal/internal/logger"
)

func TestK8sRegistrySecret_JSON(t *testing.T) {
	router := setupTestAPI(RegisterK8sRegistrySecret)
	requestBody := `{"registry":"registry.example.com","username":"build-user","accessToken":"private-token","name":"registry-creds","namespace":"apps"}`
	req := httptest.NewRequest(http.MethodPost, "/api/k8sregistrysecret", bytes.NewBufferString(requestBody))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var response struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	for _, expected := range []string{"kind: Secret", "name: registry-creds", "namespace: apps", "kubernetes.io/dockerconfigjson", "data:\n  .dockerconfigjson:"} {
		if !strings.Contains(response.Result, expected) {
			t.Errorf("manifest does not contain %q: %s", expected, response.Result)
		}
	}
}

func TestK8sRegistrySecretHTMX_GeneratesManifest(t *testing.T) {
	router := setupTestAPI(RegisterK8sRegistrySecretHTMX)
	requestBody := `{"registry":"registry.example.com","username":"build-user","accessToken":"private-token","name":"registry-creds"}`
	req := httptest.NewRequest(http.MethodPost, "/api/k8sregistrysecret/htmx", bytes.NewBufferString(requestBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HX-Request", "true")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("expected HTML content type, got %q", rr.Header().Get("Content-Type"))
	}
	if !strings.Contains(rr.Body.String(), "kubernetes.io/dockerconfigjson") || !strings.Contains(rr.Body.String(), "data:\n  .dockerconfigjson:") {
		t.Errorf("expected Secret manifest in HTML output: %s", rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "private-token") {
		t.Errorf("token should only appear in the encoded manifest: %s", rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "Treat it as a secret") {
		t.Errorf("result contains the removed credential notice: %s", rr.Body.String())
	}
}

func TestK8sRegistrySecretHTMX_CustomIndentation(t *testing.T) {
	router := setupTestAPI(RegisterK8sRegistrySecretHTMX)
	requestBody := `{"registry":"registry.example.com","username":"user","accessToken":"token","name":"registry-creds","spaces":"4"}`
	req := httptest.NewRequest(http.MethodPost, "/api/k8sregistrysecret/htmx", bytes.NewBufferString(requestBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HX-Request", "true")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "data:\n    .dockerconfigjson:") {
		t.Errorf("expected four-space indentation in manifest: %s", rr.Body.String())
	}
}

func TestK8sRegistrySecretHTMX_RejectsIndentationBelowMinimum(t *testing.T) {
	previousLogger := logger.Logger
	logger.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Cleanup(func() { logger.Logger = previousLogger })

	router := setupTestAPI(RegisterK8sRegistrySecretHTMX)
	requestBody := `{"registry":"registry.example.com","username":"user","accessToken":"token","name":"registry-creds","spaces":"1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/k8sregistrysecret/htmx", bytes.NewBufferString(requestBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HX-Request", "true")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "indentation must be between 2 and 9 spaces") {
		t.Fatalf("expected an HTMX indentation error, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestK8sRegistrySecretHTMX_RequiresHTMXHeader(t *testing.T) {
	router := setupTestAPI(RegisterK8sRegistrySecretHTMX)
	requestBody := `{"registry":"registry.example.com","username":"user","accessToken":"token","name":"pull-secret"}`
	req := httptest.NewRequest(http.MethodPost, "/api/k8sregistrysecret/htmx", bytes.NewBufferString(requestBody))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}
