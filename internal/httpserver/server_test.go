package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sfarosu/go-tooling-portal/internal/logger"
	"github.com/sfarosu/go-tooling-portal/internal/metrics"
	"github.com/sfarosu/go-tooling-portal/internal/version"
)

func Test_setupRouter(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "router is not nil and serves static files"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := setupRouter()
			if router == nil {
				t.Fatal("setupRouter() returned nil")
			}
			// Optionally, check that static file handler is registered
			req := httptest.NewRequest("GET", "/", nil)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			// Accept 200, 403, or 404 depending on your static file setup
			if rr.Code != http.StatusOK && rr.Code != http.StatusNotFound && rr.Code != http.StatusForbidden {
				t.Errorf("setupRouter() root handler returned status [%v], want 200, 403, or 404", rr.Code)
			}
		})
	}
}

func Test_setupRouterServesEmbeddedAssets(t *testing.T) {
	router := setupRouter()
	tests := []struct {
		path         string
		contentType  string
		bodyContains string
		status       int
	}{
		{path: "/", contentType: "text/html", bodyContains: "Go Tooling Portal", status: http.StatusOK},
		{path: "/base64converter.html", contentType: "text/html", bodyContains: `rows="13"`, status: http.StatusOK},
		{path: "/formatconverter.html", contentType: "text/html", bodyContains: `rows="20"`, status: http.StatusOK},
		{path: "/jsonpretty.html", contentType: "text/html", bodyContains: `rows="28"`, status: http.StatusOK},
		{path: "/urldecoder.html", contentType: "text/html", bodyContains: `rows="20"`, status: http.StatusOK},
		{path: "/gifgenerator.html", contentType: "text/html", bodyContains: `id="gif-generator-form"`, status: http.StatusOK},
		{path: "/epubmetadata.html", contentType: "text/html", bodyContains: `id="epub-editor"`, status: http.StatusOK},
		{path: "/assets/js/epubmetadata.js", contentType: "javascript", bodyContains: "/api/epubmetadata/inspect", status: http.StatusOK},
		{path: "/assets/js/gifgenerator.js", contentType: "javascript", bodyContains: "gif-generator-form", status: http.StatusOK},
		{path: "/assets/js/common.js", contentType: "javascript", bodyContains: "copyToClipboard", status: http.StatusOK},
		{path: "/assets/js/index.js", contentType: "javascript", bodyContains: "initSearch", status: http.StatusOK},
		{path: "/assets/js/timeconverter.js", contentType: "javascript", bodyContains: "initTimeConverterTimezone", status: http.StatusOK},
		{path: "/gostructgenerator.html", contentType: "text/html", bodyContains: "Go Struct Generator", status: http.StatusOK},
		{path: "/k8sregistrysecret.html", contentType: "text/html", bodyContains: `value="registry-creds"`, status: http.StatusOK},
		{path: "/assets/css/styles.css", contentType: "text/css", bodyContains: ".gif-drag-handle {", status: http.StatusOK},
		{path: "/assets/favicon.ico", contentType: "image/", status: http.StatusOK},
		{path: "/assets/", contentType: "text/html", bodyContains: "404", status: http.StatusNotFound},
		{path: "/metrics", contentType: "text/plain", status: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, test.path, nil)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)

			if rr.Code != test.status {
				t.Fatalf("GET %s returned status %d, want %d: %s", test.path, rr.Code, test.status, rr.Body.String())
			}
			if contentType := rr.Header().Get("Content-Type"); !strings.Contains(contentType, test.contentType) {
				t.Errorf("GET %s Content-Type = %q, want it to contain %q", test.path, contentType, test.contentType)
			}
			if !strings.Contains(rr.Body.String(), test.bodyContains) {
				t.Errorf("GET %s body does not contain %q", test.path, test.bodyContains)
			}
		})
	}
}

func Test_setupRouterK8sRegistrySecretForm(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/k8sregistrysecret.html", nil)
	rr := httptest.NewRecorder()
	setupRouter().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET /k8sregistrysecret.html returned status %d: %s", rr.Code, rr.Body.String())
	}
	for _, expected := range []string{
		`placeholder="registry.example.com"`,
		`placeholder="alice"`,
		`placeholder="new-token"`,
		`name="spaces"`,
		`value="2" min="2" max="9"`,
		`togglePasswordVisibility('accessToken', 'toggleAccessTokenIcon')`,
	} {
		if !strings.Contains(rr.Body.String(), expected) {
			t.Errorf("K8s Registry Secret page does not contain %q", expected)
		}
	}
}

func Test_setupRouterK8sKubeconfigForm(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/k8skubeconfig.html", nil)
	rr := httptest.NewRecorder()
	setupRouter().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /k8skubeconfig.html returned status %d: %s", rr.Code, rr.Body.String())
	}
	for _, expected := range []string{
		`name="server"`,
		`name="token"`,
		`type="password"`,
		`name="caCertificate"`,
		`Cluster CA PEM certificate (optional)`,
		`K8s Kubeconfig Generator`,
		`title="Build a kubeconfig using a service account token you already have. This tool does not connect to your cluster or issue tokens."`,
	} {
		if !strings.Contains(rr.Body.String(), expected) {
			t.Errorf("K8s Kubeconfig page does not contain %q", expected)
		}
	}
	if strings.Contains(rr.Body.String(), "does not limit the token's permissions") {
		t.Error("K8s Kubeconfig page contains the removed warning")
	}
}

func Test_setupRouterBase64ConverterDefaultsToDecode(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/base64converter.html", nil)
	rr := httptest.NewRecorder()
	setupRouter().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET /base64converter.html returned status %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `<option value="decode" selected>decode</option>`) {
		t.Error("Base64 Converter does not default the operation to decode")
	}
}

func Test_setupRouterIndexListsGIFGenerator(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	setupRouter().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET / returned status %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `href="gifgenerator.html"`) ||
		!strings.Contains(rr.Body.String(), "Create an animated GIF from images") {
		t.Error("index page does not list the GIF Generator")
	}
}

func Test_setupRouterUsesConsistentToolCategoryOrder(t *testing.T) {
	categories := []string{
		"Developer Tools",
		"Security &amp; Credentials",
		"Images &amp; Files",
		"Date &amp; Time",
	}
	for _, path := range []string{"/", "/navbar.html", "/navbar-index.html"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rr := httptest.NewRecorder()
			setupRouter().ServeHTTP(rr, req)

			if rr.Code != http.StatusOK {
				t.Fatalf("GET %s returned status %d: %s", path, rr.Code, rr.Body.String())
			}
			if path == "/" {
				if !strings.Contains(rr.Body.String(), `class="d-flex flex-column gap-4"`) {
					t.Error("homepage categories are not arranged in vertical rows")
				}
				if got := strings.Count(rr.Body.String(), `class="section-box mb-0"`); got != len(categories) {
					t.Errorf("homepage has %d category panels, want %d", got, len(categories))
				}
				body := rr.Body.String()
				developerTools := strings.Index(body, "Developer Tools")
				goStruct := strings.Index(body, `href="gostructgenerator.html"`)
				security := strings.Index(body, "Security &amp; Credentials")
				if developerTools < 0 || goStruct <= developerTools || security <= goStruct {
					t.Error("Go Struct Generator is not listed inside the Developer Tools section")
				}
				if strings.Contains(body, "Text &amp; Data") || strings.Count(body, "Developer Tools") != 1 {
					t.Error("homepage contains a stale or duplicate tool category")
				}
			}
			lastIndex := -1
			for _, category := range categories {
				index := strings.Index(rr.Body.String(), category)
				if index <= lastIndex {
					t.Errorf("category %q is missing or out of order on %s", category, path)
				}
				lastIndex = index
			}
			body := rr.Body.String()
			if strings.Contains(body, "Images &amp; Media") || strings.Contains(body, "Files &amp; Documents") {
				t.Errorf("%s contains a removed tool category", path)
			}
			securityTools := []string{
				`href="passgen.html"`,
				`href="htpasswd.html"`,
				`href="sshgen.html"`,
				`href="k8sregistrysecret.html"`,
				`href="k8skubeconfig.html"`,
			}
			security := strings.Index(body, "Security &amp; Credentials")
			lastSecurityTool := security
			for _, tool := range securityTools {
				index := strings.Index(body, tool)
				if security < 0 || index <= lastSecurityTool {
					t.Errorf("security tool %s is missing or out of order on %s", tool, path)
				}
				lastSecurityTool = index
			}
			imagesFiles := strings.Index(body, "Images &amp; Files")
			epub := strings.Index(body, `href="epubmetadata.html"`)
			dateTime := strings.Index(body, "Date &amp; Time")
			if imagesFiles < 0 || epub <= imagesFiles || dateTime <= epub {
				t.Errorf("EPUB Metadata Editor is not listed under Images & Files before Date & Time on %s", path)
			}
		})
	}
}

func Test_setupRouterGoStructGeneratorUsesSideBySidePanels(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/gostructgenerator.html", nil)
	rr := httptest.NewRecorder()
	setupRouter().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET /gostructgenerator.html returned status %d: %s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if got := strings.Count(body, `class="col-12 col-lg-6"`); got != 2 {
		t.Errorf("Go struct generator has %d responsive columns, want 2", got)
	}
	if !strings.Contains(body, `rows="25"`) {
		t.Error("Go struct generator input does not have 25 rows")
	}
	if strings.Index(body, `id="typeName"`) < strings.Index(body, `id="input"`) {
		t.Error("root struct name field appears before the input")
	}
	if !strings.Contains(body, `value="4" min="2" max="9"`) {
		t.Error("Go struct indentation control is not set to the supported 2-9 range")
	}
}

func Test_setupRouterJSONPrettyIndentationControl(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/jsonpretty.html", nil)
	rr := httptest.NewRecorder()
	setupRouter().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET /jsonpretty.html returned status %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `value="2" min="2" max="9"`) {
		t.Error("JSON prettifier indentation control is not set to the supported 2-9 range")
	}
}

func Test_setupRouterURLDecoderUsesSideBySidePanels(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/urldecoder.html", nil)
	rr := httptest.NewRecorder()
	setupRouter().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET /urldecoder.html returned status %d: %s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, `class="col-12 col-lg-8"`) ||
		!strings.Contains(body, `class="col-12 col-lg-4"`) {
		t.Error("URL decoder does not use an 8/4 responsive column split")
	}
	if !strings.Contains(body, `rows="20"`) {
		t.Error("URL decoder input does not have 20 rows")
	}
}

func Test_mcpEndpointExposesJSONOperationsAsTools(t *testing.T) {
	previousLogger := logger.Logger
	logger.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Cleanup(func() {
		logger.Logger = previousLogger
	})

	session := connectMCPTestClient(t, setupRouter())
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list MCP tools: %v", err)
	}

	wantNames := []string{
		"base64-converter",
		"format-converter",
		"generate-htpasswd",
		"generate-password",
		"generate-ssh-key",
		"get-version",
		"go-struct-generator",
		"json-pretty",
		"k8s-kubeconfig-generator",
		"k8s-registry-secret-generator",
		"time-converter",
		"url-decoder",
	}
	gotNames := make([]string, 0, len(tools.Tools))
	toolByName := make(map[string]*mcp.Tool, len(tools.Tools))
	for i := range tools.Tools {
		tool := tools.Tools[i]
		gotNames = append(gotNames, tool.Name)
		toolByName[tool.Name] = tool
	}
	sort.Strings(gotNames)
	if strings.Join(gotNames, ",") != strings.Join(wantNames, ",") {
		t.Fatalf("MCP tools = %v, want %v", gotNames, wantNames)
	}

	base64Properties := mcpToolProperties(t, toolByName["base64-converter"])
	if got := mcpToolProperty(t, base64Properties, "input")["minLength"]; got != float64(1) {
		t.Errorf("base64 input minLength = %v, want 1", got)
	}
	assertMCPToolEnum(t, mcpToolProperty(t, base64Properties, "operation"), "encode", "decode")
	assertMCPToolEnum(t, mcpToolProperty(t, base64Properties, "format"), "standard", "url-compatible")

	jsonProperties := mcpToolProperties(t, toolByName["json-pretty"])
	spacesSchema := mcpToolProperty(t, jsonProperties, "spaces")
	if got := spacesSchema["minimum"]; got != float64(2) {
		t.Errorf("JSON spaces minimum = %v, want 2", got)
	}
	if got := spacesSchema["maximum"]; got != float64(9) {
		t.Errorf("JSON spaces maximum = %v, want 9", got)
	}

	passwordProperties := mcpToolProperties(t, toolByName["generate-password"])
	if got := mcpToolProperty(t, passwordProperties, "length")["type"]; got != "integer" {
		t.Errorf("password length type = %v, want integer", got)
	}
	passwordSchema := toolByName["generate-password"].InputSchema.(map[string]any)
	required, ok := passwordSchema["required"].([]any)
	if !ok || len(required) != 1 || required[0] != "length" {
		t.Errorf("generate-password required fields = %v, want only length", passwordSchema["required"])
	}

	goStructGeneratorProperties := mcpToolProperties(t, toolByName["go-struct-generator"])
	if got := mcpToolProperty(t, goStructGeneratorProperties, "typeName")["default"]; got != "AutoGenerated" {
		t.Errorf("Go struct typeName default = %v, want AutoGenerated", got)
	}
	goStructSpacesSchema := mcpToolProperty(t, goStructGeneratorProperties, "spaces")
	if got := goStructSpacesSchema["default"]; got != float64(4) {
		t.Errorf("Go struct spaces default = %v, want 4", got)
	}
	if got := goStructSpacesSchema["minimum"]; got != float64(2) {
		t.Errorf("Go struct spaces minimum = %v, want 2", got)
	}
	if got := goStructSpacesSchema["maximum"]; got != float64(9) {
		t.Errorf("Go struct spaces maximum = %v, want 9", got)
	}

	k8sRegistrySecretProperties := mcpToolProperties(t, toolByName["k8s-registry-secret-generator"])
	k8sSpacesSchema := mcpToolProperty(t, k8sRegistrySecretProperties, "spaces")
	if got := k8sSpacesSchema["default"]; got != float64(2) {
		t.Errorf("K8s registry Secret spaces default = %v, want 2", got)
	}
	if got := k8sSpacesSchema["minimum"]; got != float64(2) {
		t.Errorf("K8s registry Secret spaces minimum = %v, want 2", got)
	}
	if got := k8sSpacesSchema["maximum"]; got != float64(9) {
		t.Errorf("K8s registry Secret spaces maximum = %v, want 9", got)
	}
	kubeconfigProperties := mcpToolProperties(t, toolByName["k8s-kubeconfig-generator"])
	if got := mcpToolProperty(t, kubeconfigProperties, "server")["minLength"]; got != float64(1) {
		t.Errorf("K8s kubeconfig server minLength = %v, want 1", got)
	}
	kubeconfigSchema := toolByName["k8s-kubeconfig-generator"].InputSchema.(map[string]any)
	kubeconfigRequired, ok := kubeconfigSchema["required"].([]any)
	if !ok || len(kubeconfigRequired) != 2 {
		t.Errorf("K8s kubeconfig required fields = %v, want server and token", kubeconfigSchema["required"])
	}

	timeProperties := mcpToolProperties(t, toolByName["time-converter"])
	assertMCPToolEnum(t, mcpToolProperty(t, timeProperties, "precision"), "seconds", "millis", "micros")
	timeSchema := toolByName["time-converter"].InputSchema.(map[string]any)
	timeRequired, ok := timeSchema["required"].([]any)
	timeRequiredSet := make(map[string]bool, len(timeRequired))
	for _, field := range timeRequired {
		if name, ok := field.(string); ok {
			timeRequiredSet[name] = true
		}
	}
	if !ok || !timeRequiredSet["timezone"] || timeRequiredSet["epochToHumanMode"] || timeRequiredSet["humanToEpochMode"] {
		t.Errorf("time-converter required fields = %v, want timezone required and mode flags optional", timeSchema["required"])
	}
	for _, field := range []string{"millisecond", "microsecond"} {
		schema := mcpToolProperty(t, timeProperties, field)
		if got := schema["minimum"]; got != float64(0) {
			t.Errorf("time %s minimum = %v, want 0", field, got)
		}
		if got := schema["maximum"]; got != float64(999) {
			t.Errorf("time %s maximum = %v, want 999", field, got)
		}
	}

	for _, call := range []struct {
		name string
		args map[string]any
	}{
		{"base64-converter", map[string]any{"input": "abc", "operation": "encode", "format": "standard"}},
		{"format-converter", map[string]any{"input": `{"hello":"world"}`}},
		{"go-struct-generator", map[string]any{"input": `{"global":{"unit1":"test1","unit2":"test2","flower":"test"},"env":{"region":"reg1","cloud":"aws"}}`}},
		{"generate-htpasswd", map[string]any{"username": "alice", "password": "test-password", "algorithm": "apr1"}},
		{"k8s-registry-secret-generator", map[string]any{"registry": "registry.example.com", "username": "alice", "accessToken": "test-token", "name": "registry-creds", "spaces": 2}},
		{"k8s-kubeconfig-generator", map[string]any{"server": "https://kubernetes.example.com", "token": "test-token", "namespace": "apps"}},
		{"json-pretty", map[string]any{"input": `{"hello":"world"}`, "operation": "pretty", "spaces": 2}},
		{"generate-password", map[string]any{"length": 16, "lowercase": true}},
		{"generate-ssh-key", map[string]any{"algorithm": "ed25519", "email": "test@example.com"}},
		{"time-converter", map[string]any{"epochToHumanMode": true, "epochTime": 0, "precision": "seconds", "year": 0, "month": 0, "day": 0, "hour": 0, "minute": 0, "second": 0, "timezone": "UTC"}},
		{"url-decoder", map[string]any{"url": "https://example.com/foo?key=value"}},
		{"get-version", map[string]any{}},
	} {
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: call.name, Arguments: call.args})
		if err != nil {
			t.Errorf("call MCP tool %q: %v", call.name, err)
			continue
		}
		if result.IsError {
			t.Errorf("MCP tool %q returned an error", call.name)
		}
	}

	for _, call := range []struct {
		name string
		args map[string]any
	}{
		{"base64-converter", map[string]any{"input": "not-base64!", "operation": "decode", "format": "standard"}},
		{"go-struct-generator", map[string]any{"input": `{"name":"example"}`, "spaces": 1}},
		{"generate-password", map[string]any{"length": 16, "uppercase": false, "lowercase": false, "numbers": false, "symbols": false}},
		{"generate-ssh-key", map[string]any{"algorithm": "ecdsa"}},
		{"k8s-registry-secret-generator", map[string]any{"registry": "registry.example.com", "username": "alice", "accessToken": "test-token", "name": "registry-creds", "spaces": 1}},
		{"json-pretty", map[string]any{"input": `{"name":"example"}`, "operation": "pretty", "spaces": 10}},
	} {
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: call.name, Arguments: call.args})
		if err != nil {
			t.Errorf("call invalid MCP tool %q: %v", call.name, err)
			continue
		}
		if !result.IsError {
			t.Errorf("invalid MCP tool call %q was not returned as an error", call.name)
		}
	}
}

func Test_mcpToolCallsPreserveRequestIDsAndAPIRequestMetrics(t *testing.T) {
	previousLogger := logger.Logger
	var logOutput bytes.Buffer
	logger.Logger = slog.New(slog.NewTextHandler(&logOutput, nil))
	t.Cleanup(func() {
		logger.Logger = previousLogger
	})

	handler := requestBodyLimitMiddleware(requestIDMiddleware(loggingMiddleware(setupRouter())))
	session := connectMCPTestClient(t, handler)
	before := apiRequestMetricValue(t, "/api/base64converter")
	beforeErrors := mcpToolErrorMetricValue(t, "base64-converter")
	beforePasswordErrors := mcpToolErrorMetricValue(t, "generate-password")
	logStart := logOutput.Len()

	success, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "generate-password",
		Arguments: map[string]any{
			"length":    16,
			"uppercase": true,
			"lowercase": true,
			"numbers":   true,
			"symbols":   true,
		},
	})
	if err != nil {
		t.Fatalf("call generate-password: %v", err)
	}
	if success.IsError {
		t.Fatal("valid password generation returned an MCP tool error")
	}

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "base64-converter",
		Arguments: map[string]any{
			"input":     "not-base64!",
			"operation": "decode",
			"format":    "standard",
		},
	})
	if err != nil {
		t.Fatalf("call base64-converter with invalid input: %v", err)
	}
	if !result.IsError {
		t.Fatal("invalid Base64 input was not returned as an MCP tool error")
	}

	logs := logOutput.String()[logStart:]
	var mcpRequestID, apiRequestID string
	var passwordRequestID, passwordOutcome, passwordStatus string
	var base64Outcome, base64Status string
	for _, line := range strings.Split(logs, "\n") {
		switch {
		case strings.Contains(line, "msg=mcp-incoming-request") && strings.Contains(line, "tool-name=base64-converter"):
			mcpRequestID = logField(line, "request-id")
		case strings.Contains(line, "msg=mcp-incoming-request") && strings.Contains(line, "tool-name=generate-password"):
			passwordRequestID = logField(line, "request-id")
		case strings.Contains(line, `msg="failed to process base64 conversion"`):
			apiRequestID = logField(line, "request-id")
		case strings.Contains(line, "msg=mcp-tool-completed") && strings.Contains(line, "tool-name=generate-password"):
			passwordOutcome = logField(line, "outcome")
			passwordStatus = logField(line, "status")
			if got := logField(line, "request-id"); got != passwordRequestID {
				t.Errorf("password tool completion request ID = %q, want %q", got, passwordRequestID)
			}
		case strings.Contains(line, "msg=mcp-tool-completed") && strings.Contains(line, "tool-name=base64-converter"):
			base64Outcome = logField(line, "outcome")
			base64Status = logField(line, "status")
			if got := logField(line, "request-id"); got != mcpRequestID {
				t.Errorf("Base64 tool completion request ID = %q, want %q", got, mcpRequestID)
			}
		}
	}
	if mcpRequestID == "" || apiRequestID != mcpRequestID {
		t.Fatalf("MCP request ID %q was not propagated to the API handler log (%q): %s", mcpRequestID, apiRequestID, logs)
	}
	if passwordRequestID == "" || passwordOutcome != "success" || passwordStatus != "200" {
		t.Errorf("successful password tool completion = request-id %q, outcome %q, status %q; logs: %s", passwordRequestID, passwordOutcome, passwordStatus, logs)
	}
	if base64Outcome != "error" || base64Status != "400" {
		t.Errorf("failed Base64 tool completion = outcome %q, status %q; logs: %s", base64Outcome, base64Status, logs)
	}
	if got := apiRequestMetricValue(t, "/api/base64converter"); got != before+1 {
		t.Errorf("base64 API request metric = %v, want %v after one MCP call", got, before+1)
	}
	if got := mcpToolErrorMetricValue(t, "base64-converter"); got != beforeErrors+1 {
		t.Errorf("Base64 MCP tool error metric = %v, want %v after one failed tool call", got, beforeErrors+1)
	}
	if got := mcpToolErrorMetricValue(t, "generate-password"); got != beforePasswordErrors {
		t.Errorf("password MCP tool error metric = %v, want %v after a successful tool call", got, beforePasswordErrors)
	}
}

func connectMCPTestClient(t *testing.T, handler http.Handler) *mcp.ClientSession {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             server.URL + "/mcp",
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect MCP client: %v", err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Errorf("close MCP session: %v", err)
		}
	})
	return session
}

func mcpToolProperties(t *testing.T, tool *mcp.Tool) map[string]any {
	t.Helper()
	if tool == nil {
		t.Fatal("expected MCP tool was not registered")
	}
	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("MCP tool %q input schema has type %T, want map[string]any", tool.Name, tool.InputSchema)
	}
	properties, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("MCP tool %q properties have type %T, want map[string]any", tool.Name, schema["properties"])
	}
	return properties
}

func mcpToolProperty(t *testing.T, properties map[string]any, name string) map[string]any {
	t.Helper()
	property, ok := properties[name].(map[string]any)
	if !ok {
		t.Fatalf("MCP tool property %q has type %T, want map[string]any", name, properties[name])
	}
	return property
}

func assertMCPToolEnum(t *testing.T, property map[string]any, want ...string) {
	t.Helper()
	enum, ok := property["enum"].([]any)
	if !ok || len(enum) != len(want) {
		t.Fatalf("MCP tool enum = %v, want %v", property["enum"], want)
	}
	for i := range want {
		if enum[i] != want[i] {
			t.Errorf("MCP tool enum = %v, want %v", enum, want)
			return
		}
	}
}

func apiRequestMetricValue(t *testing.T, endpoint string) float64 {
	t.Helper()

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, line := range strings.Split(recorder.Body.String(), "\n") {
		if !strings.HasPrefix(line, "go_tooling_portal_api_requests_total{") || !strings.Contains(line, `endpoint="`+endpoint+`"`) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			break
		}
		value, err := strconv.ParseFloat(fields[len(fields)-1], 64)
		if err != nil {
			t.Fatalf("parse API request metric %q: %v", line, err)
		}
		return value
	}
	t.Fatalf("API request metric for %q not found", endpoint)
	return 0
}

func mcpToolErrorMetricValue(t *testing.T, tool string) float64 {
	t.Helper()

	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, line := range strings.Split(recorder.Body.String(), "\n") {
		if !strings.HasPrefix(line, "go_tooling_portal_mcp_tool_errors_total{") || !strings.Contains(line, `tool="`+tool+`"`) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			break
		}
		value, err := strconv.ParseFloat(fields[len(fields)-1], 64)
		if err != nil {
			t.Fatalf("parse MCP tool error metric %q: %v", line, err)
		}
		return value
	}
	t.Fatalf("MCP tool error metric for %q not found", tool)
	return 0
}

func logField(line, name string) string {
	for _, field := range strings.Fields(line) {
		key, value, ok := strings.Cut(field, "=")
		if ok && key == name {
			return value
		}
	}
	return ""
}

func Test_requestMetricsCountAPIEndpointsAndMCPTools(t *testing.T) {
	previousLogger := logger.Logger
	logger.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Cleanup(func() {
		logger.Logger = previousLogger
	})

	handler := loggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	apiRequest := httptest.NewRequest(http.MethodGet, "/api/metrics-test", nil)
	handler.ServeHTTP(httptest.NewRecorder(), apiRequest)

	mcpRequest := httptest.NewRequest(
		http.MethodPost,
		"/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"metrics-test-tool","arguments":{}}}`),
	)
	handler.ServeHTTP(httptest.NewRecorder(), mcpRequest)

	metricsResponse := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(metricsResponse, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if metricsResponse.Code != http.StatusOK {
		t.Fatalf("GET /metrics returned status %d, want %d", metricsResponse.Code, http.StatusOK)
	}
	for _, metric := range []string{
		`go_tooling_portal_api_requests_total{endpoint="/api/metrics-test"`,
		`go_tooling_portal_mcp_tool_calls_total{`,
		`tool="metrics-test-tool"`,
	} {
		if !strings.Contains(metricsResponse.Body.String(), metric) {
			t.Errorf("metrics output missing %q: %s", metric, metricsResponse.Body.String())
		}
	}
	if strings.Contains(metricsResponse.Body.String(), `namespace="go-tooling-portal"`) {
		t.Fatal("metrics output contains the removed namespace label")
	}
}

func Test_setupRouterInitializesCountersForEveryAPIEndpoint(t *testing.T) {
	router := setupRouter()

	openAPIResponse := httptest.NewRecorder()
	router.ServeHTTP(openAPIResponse, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	var document struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(openAPIResponse.Body.Bytes(), &document); err != nil {
		t.Fatalf("decode OpenAPI document: %v", err)
	}

	metricsResponse := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(metricsResponse, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for path := range document.Paths {
		if !strings.HasPrefix(path, "/api/") {
			continue
		}
		series := `endpoint="` + path + `"`
		if !strings.Contains(metricsResponse.Body.String(), series) {
			t.Errorf("metrics output missing endpoint series %q", path)
		}
	}
}

func Test_requestIDCorrelatesHandlerAndCompletionLogs(t *testing.T) {
	previousLogger := logger.Logger
	var logOutput bytes.Buffer
	logger.Logger = slog.New(slog.NewTextHandler(&logOutput, nil))
	t.Cleanup(func() {
		logger.Logger = previousLogger
	})

	router := setupRouter()
	handler := requestIDMiddleware(loggingMiddleware(router))
	req := httptest.NewRequest(http.MethodPost, "/api/formatconverter", strings.NewReader(`{"input":"not: [valid"}`))
	req.Header.Set("Content-Type", "application/json")
	mcpRequestID := "e6512b20-9ec9-4c42-b93b-d7fcf32440e7"
	req.Header.Set("MCP-Request-ID", mcpRequestID)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	requestID := rr.Header().Get("X-Request-ID")
	if requestID == "" {
		t.Fatal("response is missing X-Request-ID")
	}
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("request returned status %d, want %d: %s", rr.Code, http.StatusBadRequest, rr.Body.String())
	}
	if got := rr.Header().Get("MCP-Request-ID"); got != mcpRequestID {
		t.Fatalf("response MCP-Request-ID = %q, want %q", got, mcpRequestID)
	}

	logs := logOutput.String()
	if !strings.Contains(logs, `msg="failed to perform format conversion"`) {
		t.Fatalf("handler error log missing: %s", logs)
	}
	if strings.Contains(logs, `"input"`) || strings.Contains(logs, "not: [valid") {
		t.Fatalf("API logs include the submitted payload: %s", logs)
	}
	if !strings.Contains(logs, `msg=api-request-completed`) {
		t.Fatalf("request completion log missing: %s", logs)
	}
	if !strings.Contains(logs, `msg=api-incoming-request`) {
		t.Fatalf("API incoming request log missing: %s", logs)
	}
	if requestID != mcpRequestID {
		t.Fatalf("API request ID = %q, want propagated MCP request ID %q", requestID, mcpRequestID)
	}
	if count := strings.Count(logs, `request-id=`+requestID); count < 3 {
		t.Fatalf("request ID %q appears in %d log entries, want handler, incoming, and completion logs: %s", requestID, count, logs)
	}
}

func Test_mcpRequestLogsIdentifyMCPComponent(t *testing.T) {
	previousLogger := logger.Logger
	var logOutput bytes.Buffer
	logger.Logger = slog.New(slog.NewTextHandler(&logOutput, nil))
	t.Cleanup(func() {
		logger.Logger = previousLogger
	})

	router := setupRouter()
	handler := requestIDMiddleware(loggingMiddleware(router))
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /mcp returned status %d, want %d", rr.Code, http.StatusMethodNotAllowed)
	}
	logs := logOutput.String()
	if !strings.Contains(logs, `msg=mcp-incoming-request`) || !strings.Contains(logs, `msg=mcp-request-completed`) {
		t.Fatalf("MCP request logs do not identify the component: %s", logs)
	}
	requestID := rr.Header().Get("X-Request-ID")
	if requestID == "" || rr.Header().Get("MCP-Request-ID") != requestID {
		t.Fatalf("MCP response identifiers do not share a request ID: X-Request-ID=%q MCP-Request-ID=%q", requestID, rr.Header().Get("MCP-Request-ID"))
	}
	if count := strings.Count(logs, `request-id=`+requestID); count != 2 {
		t.Fatalf("MCP request ID %q appears in %d log entries, want exactly two transport entries: %s", requestID, count, logs)
	}
	if strings.Contains(logs, `mcp-request-id=`) || strings.Contains(logs, `mcp-http-request-id=`) {
		t.Fatalf("MCP logs contain redundant request ID fields: %s", logs)
	}
}

func Test_directAPIRequestUsesOneRequestIDAcrossLogs(t *testing.T) {
	previousLogger := logger.Logger
	var logOutput bytes.Buffer
	logger.Logger = slog.New(slog.NewTextHandler(&logOutput, nil))
	t.Cleanup(func() {
		logger.Logger = previousLogger
	})

	router := setupRouter()
	handler := requestIDMiddleware(loggingMiddleware(router))
	req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/version returned status %d: %s", rr.Code, rr.Body.String())
	}
	requestID := rr.Header().Get("X-Request-ID")
	if requestID == "" {
		t.Fatal("API response is missing X-Request-ID")
	}
	logs := logOutput.String()
	if count := strings.Count(logs, `request-id=`+requestID); count != 2 {
		t.Fatalf("API request ID %q appears in %d log entries, want exactly two: %s", requestID, count, logs)
	}
	if !strings.Contains(logs, `msg=api-incoming-request`) || !strings.Contains(logs, `msg=api-request-completed`) {
		t.Fatalf("API request logs are missing lifecycle events: %s", logs)
	}
	if strings.Contains(logs, `mcp-request-id=`) {
		t.Fatalf("direct API request unexpectedly has an MCP request ID: %s", logs)
	}
}

func Test_setupRouterOpenAPIDocumentation(t *testing.T) {
	router := setupRouter()
	req := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json returned status %d: %s", rr.Code, rr.Body.String())
	}

	var document struct {
		Info struct {
			Description string `json:"description"`
			Version     string `json:"version"`
		} `json:"info"`
		Tags []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"tags"`
		Paths map[string]map[string]struct {
			Summary     string   `json:"summary"`
			Description string   `json:"description"`
			Tags        []string `json:"tags"`
			Parameters  []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"parameters"`
			RequestBody struct {
				Content map[string]json.RawMessage `json:"content"`
			} `json:"requestBody"`
			Responses map[string]struct {
				Content map[string]json.RawMessage `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &document); err != nil {
		t.Fatalf("decode OpenAPI document: %v", err)
	}

	if document.Info.Description == "" {
		t.Fatal("OpenAPI document is missing its API description")
	}
	if document.Info.Version != version.Version {
		t.Fatalf("OpenAPI version = %q, want application version %q", document.Info.Version, version.Version)
	}
	hasTagDescription := false
	for _, tag := range document.Tags {
		if tag.Name == "URL Decoder" && tag.Description != "" {
			hasTagDescription = true
		}
	}
	if !hasTagDescription {
		t.Fatal("OpenAPI document is missing the URL Decoder tag description")
	}

	gifOperation, ok := document.Paths["/api/gifgenerator"]["post"]
	if !ok {
		t.Fatal("OpenAPI document is missing POST /api/gifgenerator")
	}
	if _, ok := gifOperation.RequestBody.Content["multipart/form-data"]; !ok {
		t.Fatal("GIF Generator does not document its multipart request body")
	}
	if _, ok := gifOperation.Responses["200"].Content["image/gif"]; !ok {
		t.Fatal("GIF Generator does not document its binary GIF response")
	}
	for _, operationPath := range []string{"/api/epubmetadata/inspect", "/api/epubmetadata/edit"} {
		operation, ok := document.Paths[operationPath]["post"]
		if !ok {
			t.Fatalf("OpenAPI document is missing POST %s", operationPath)
		}
		if _, ok := operation.RequestBody.Content["multipart/form-data"]; !ok {
			t.Errorf("EPUB operation %s does not document multipart upload", operationPath)
		}
	}
	if _, ok := document.Paths["/api/epubmetadata/edit"]["post"].Responses["200"].Content["application/epub+zip"]; !ok {
		t.Error("EPUB edit operation does not document its binary EPUB response")
	}

	operation, ok := document.Paths["/api/urldecoder/htmx"]["post"]
	if !ok {
		t.Fatal("OpenAPI document is missing POST /api/urldecoder/htmx")
	}
	if !strings.Contains(operation.Summary, "(HTMX)") || !strings.Contains(operation.Description, "HX-Request: true") {
		t.Fatalf("HTMX endpoint metadata is unclear: summary=%q description=%q", operation.Summary, operation.Description)
	}
	if len(operation.Tags) != 1 || operation.Tags[0] != "URL Decoder" {
		t.Fatalf("HTMX endpoint has unexpected tags: %v", operation.Tags)
	}
	hasHeaderDescription := false
	for _, parameter := range operation.Parameters {
		if parameter.Name == "HX-Request" && parameter.Description != "" {
			hasHeaderDescription = true
		}
	}
	if !hasHeaderDescription {
		t.Fatal("HTMX endpoint is missing the HX-Request parameter description")
	}
	if _, ok := operation.Responses["200"].Content["text/html"]; !ok {
		t.Fatal("HTMX endpoint does not document its HTML response")
	}
	for path, methods := range document.Paths {
		for method, operation := range methods {
			if _, ok := operation.Responses["500"]; !ok {
				t.Errorf("%s %s does not document its possible 500 response", strings.ToUpper(method), path)
			}
			if _, ok := operation.Responses["413"]; !ok {
				t.Errorf("%s %s does not document the request body limit response", strings.ToUpper(method), path)
			} else if _, ok := operation.Responses["413"].Content["text/plain"]; !ok {
				t.Errorf("%s %s does not document the 413 text response", strings.ToUpper(method), path)
			} else if _, ok := operation.Responses["413"].Content["application/problem+json"]; !ok {
				t.Errorf("%s %s does not document the 413 problem response", strings.ToUpper(method), path)
			}
			if strings.EqualFold(method, http.MethodPost) || strings.HasSuffix(path, "/htmx") {
				if _, ok := operation.Responses["422"]; !ok {
					t.Errorf("%s %s does not document request validation failures", strings.ToUpper(method), path)
				} else if _, ok := operation.Responses["422"].Content["application/problem+json"]; !ok {
					t.Errorf("%s %s does not document the 422 problem response body", strings.ToUpper(method), path)
				}
			}
			if strings.EqualFold(method, http.MethodPost) {
				for _, status := range []string{"408", "415"} {
					if response, ok := operation.Responses[status]; !ok {
						t.Errorf("%s %s does not document its possible %s response", strings.ToUpper(method), path, status)
					} else if _, ok := response.Content["application/problem+json"]; !ok {
						t.Errorf("%s %s does not document the %s problem response body", strings.ToUpper(method), path, status)
					}
				}
			}
			for _, status := range []string{"400", "500"} {
				if response, ok := operation.Responses[status]; ok {
					if _, ok := response.Content["application/problem+json"]; !ok {
						t.Errorf("%s %s does not document the %s problem response body", strings.ToUpper(method), path, status)
					}
				}
			}
		}
	}
	gifError := document.Paths["/api/gifgenerator"]["post"].Responses["413"]
	if gifError.Content == nil {
		t.Fatal("GIF Generator 413 response is missing content types")
	} else if _, ok := gifError.Content["application/problem+json"]; !ok {
		t.Fatal("GIF Generator 413 response does not document its problem response body")
	}
}

func Test_setupServer(t *testing.T) {
	tests := []struct {
		name string
		addr string
	}{
		{name: "server config", addr: ":12345"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := http.NewServeMux()
			srv := setupServer(tt.addr, handler)
			if srv == nil {
				t.Fatal("setupServer() returned nil")
			}
			if srv.Addr != tt.addr {
				t.Errorf("setupServer() Addr = [%v], want [%v]", srv.Addr, tt.addr)
			}
			if srv.Handler != handler {
				t.Error("setupServer() Handler does not match input handler")
			}
			if srv.ReadTimeout != serverReadTimeout {
				t.Errorf("setupServer() ReadTimeout = [%v], want [%v]", srv.ReadTimeout, serverReadTimeout)
			}
			if srv.WriteTimeout != serverWriteTimeout {
				t.Errorf("setupServer() WriteTimeout = [%v], want [%v]", srv.WriteTimeout, serverWriteTimeout)
			}
			if srv.IdleTimeout != serverIdleTimeout {
				t.Errorf("setupServer() IdleTimeout = [%v], want [%v]", srv.IdleTimeout, serverIdleTimeout)
			}
		})
	}
}
