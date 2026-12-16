package apis

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestK8sKubeconfig_JSON(t *testing.T) {
	router := setupTestAPI(RegisterK8sKubeconfig)
	requestBody := `{"server":"https://kubernetes.example.com:6443","token":"private-token","namespace":"apps"}`
	req := httptest.NewRequest(http.MethodPost, "/api/k8skubeconfig", bytes.NewBufferString(requestBody))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	var response struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"kind: Config", "server: https://kubernetes.example.com:6443", "token: private-token", "namespace: apps"} {
		if !strings.Contains(response.Result, expected) {
			t.Errorf("kubeconfig missing %q: %s", expected, response.Result)
		}
	}
}

func TestK8sKubeconfigHTMX_ReturnsCredentialBearingConfig(t *testing.T) {
	router := setupTestAPI(RegisterK8sKubeconfigHTMX)
	requestBody := `{"server":"https://kubernetes.example.com","token":"private-token"}`
	req := httptest.NewRequest(http.MethodPost, "/api/k8skubeconfig/htmx", bytes.NewBufferString(requestBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HX-Request", "true")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("content type = %q", rr.Header().Get("Content-Type"))
	}
	for _, expected := range []string{"Kubeconfig YAML (contains your bearer token)", "token: private-token"} {
		if !strings.Contains(rr.Body.String(), expected) {
			t.Errorf("HTMX response missing %q: %s", expected, rr.Body.String())
		}
	}
}

func TestK8sKubeconfigHTMX_RequiresHTMXHeader(t *testing.T) {
	router := setupTestAPI(RegisterK8sKubeconfigHTMX)
	req := httptest.NewRequest(http.MethodPost, "/api/k8skubeconfig/htmx", bytes.NewBufferString(`{"server":"https://kubernetes.example.com","token":"token"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", rr.Code, rr.Body.String())
	}
}
