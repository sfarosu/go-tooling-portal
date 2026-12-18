package httpserver

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	humamcp "github.com/danielgtaylor/huma/v2/mcp"
	"github.com/sfarosu/go-tooling-portal/internal/apis"
	"github.com/sfarosu/go-tooling-portal/internal/logger"
	"github.com/sfarosu/go-tooling-portal/internal/metrics"
	"github.com/sfarosu/go-tooling-portal/internal/requestid"
	"github.com/sfarosu/go-tooling-portal/internal/util/generalutil"
	"github.com/sfarosu/go-tooling-portal/internal/version"
	webassets "github.com/sfarosu/go-tooling-portal/web"
	"go.uber.org/automaxprocs/maxprocs"
)

// server timeouts and configuration values.
const (
	serverReadTimeout     = 30 * time.Second
	serverWriteTimeout    = 70 * time.Second
	serverIdleTimeout     = 120 * time.Second
	serverShutdownTimeout = 10 * time.Second
	mcpPath               = "/mcp"
)

// Start initializes and runs the HTTP server, sets up routing, logging, and handles graceful shutdown
func Start(addr string) {
	// GOMAXPROCS - respect K8S cpu quota
	_, errMax := maxprocs.Set()
	if errMax != nil {
		logger.Logger.Error("error setting maxprocs", "error", errMax)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Logger.Error("error starting the server", "address", addr, "error", err)
		os.Exit(1)
	}

	router := setupRouter()

	srv := setupServer(addr, requestBodyLimitMiddleware(requestIDMiddleware(loggingMiddleware(router))))

	err = startupLogging(addr)
	if err != nil {
		_ = listener.Close()
		logger.Logger.Error("error during startup logging", "error", err)
		os.Exit(1)
	}

	// Channel to listen for interrupt or terminate signals
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	// Run server in a goroutine
	go func() {
		err := srv.Serve(listener)
		if err != nil && err != http.ErrServerClosed {
			logger.Logger.Error("error starting the server", "address", addr, "error", err)
			os.Exit(1)
		}
	}()

	<-stop
	logger.Logger.Info("shutting-down-server")
	waitForShutdown(srv)
}

// setupRouter configures the HTTP router, registers the API endpoints, and static file serving
func setupRouter() http.Handler {
	router := http.NewServeMux()

	// Register API endpoints
	humaConfig := huma.DefaultConfig("Go Tooling API", version.Version)
	humaConfig.Info.Description = "API for the Go Tooling Portal's generators, converters, formatters, and time utilities. JSON endpoints are intended for API clients; HTMX endpoints return HTML fragments and require the HX-Request: true header."
	humaConfig.Tags = []*huma.Tag{
		{Name: "Base64 Converter", Description: "Encode and decode standard or URL-safe Base64."},
		{Name: "Format Converter", Description: "Convert data between JSON and YAML."},
		{Name: "GIF Generator", Description: "Create an animated GIF from JPEG or PNG images."},
		{Name: "EPUB Metadata Editor", Description: "Inspect and edit EPUB metadata and cover images."},
		{Name: "Go Struct Generator", Description: "Generate nested Go structs from JSON or YAML."},
		{Name: "Htpasswd Generator", Description: "Generate Apache htpasswd entries."},
		{Name: "K8s Registry Secret Generator", Description: "Generate Kubernetes image pull Secret manifests for container registries."},
		{Name: "K8s Kubeconfig Generator", Description: "Generate kubeconfig YAML from an API server address and an existing service account token."},
		{Name: "Password Generator", Description: "Generate random passwords with selected character sets."},
		{Name: "JSON Prettifier", Description: "Format or minify JSON."},
		{Name: "SSH Key Generator", Description: "Generate SSH key pairs."},
		{Name: "Time Converter", Description: "Convert between epoch timestamps and local date/time values."},
		{Name: "URL Decoder", Description: "Parse URLs and decode their components and query parameters."},
		{Name: "API Version", Description: "Retrieve the running application version."},
	}
	humaAPI, _ := humamcp.Attach(humago.New(router, humaConfig), humamcp.Options{
		Name:           "go-tooling-portal",
		Version:        version.Version,
		Path:           mcpPath,
		ForwardHeaders: []string{"X-Request-ID", "MCP-Request-ID"},
	})
	humaAPI.UseMiddleware(propagateRequestIDs)
	apis.RegisterBase64Converter(humaAPI)
	apis.RegisterBase64ConverterHtmx(humaAPI)
	apis.RegisterFormatConverter(humaAPI)
	apis.RegisterFormatConverterHtmx(humaAPI)
	apis.RegisterGIFGenerator(humaAPI)
	apis.RegisterEPUBMetadata(humaAPI)
	apis.RegisterGoStructGenerator(humaAPI)
	apis.RegisterGoStructGeneratorHTMX(humaAPI)
	apis.RegisterHtpasswd(humaAPI)
	apis.RegisterHtpasswdHtmx(humaAPI)
	apis.RegisterK8sRegistrySecret(humaAPI)
	apis.RegisterK8sRegistrySecretHTMX(humaAPI)
	apis.RegisterK8sKubeconfig(humaAPI)
	apis.RegisterK8sKubeconfigHTMX(humaAPI)
	apis.RegisterPassgen(humaAPI)
	apis.RegisterPassgenHtmx(humaAPI)
	apis.RegisterJsonPretty(humaAPI)
	apis.RegisterJsonPrettyHtmx(humaAPI)
	apis.RegisterSSHGen(humaAPI)
	apis.RegisterSSHGenHtmx(humaAPI)
	apis.RegisterTimeConverter(humaAPI)
	apis.RegisterTimeConverterHtmx(humaAPI)
	apis.RegisterURLDecoder(humaAPI)
	apis.RegisterURLDecoderHtmx(humaAPI)
	apis.RegisterVersion(humaAPI)
	apis.RegisterVersionHtmx(humaAPI)
	documentHTTPErrorResponses(humaAPI.OpenAPI())

	apiEndpoints := make([]string, 0, len(humaAPI.OpenAPI().Paths))
	for path := range humaAPI.OpenAPI().Paths {
		apiEndpoints = append(apiEndpoints, path)
	}
	metrics.InitializeAPIEndpoints(apiEndpoints)

	router.Handle("/metrics", metrics.Handler())

	// Serve embedded static files and disable directory listing.
	router.Handle("/", generalutil.DisableDirListing(webassets.Files)(http.FileServer(http.FS(webassets.Files))))

	return explainMCPGET(apis.WrapHTMXValidationErrors(router))
}

func documentHTTPErrorResponses(openAPI *huma.OpenAPI) {
	for path, pathItem := range openAPI.Paths {
		for _, operation := range []*huma.Operation{
			pathItem.Get, pathItem.Post, pathItem.Put, pathItem.Delete,
			pathItem.Options, pathItem.Head, pathItem.Patch, pathItem.Trace,
		} {
			if operation == nil {
				continue
			}
			for _, status := range []string{"400", "500"} {
				if response := operation.Responses[status]; response != nil {
					if response.Content == nil {
						response.Content = make(map[string]*huma.MediaType)
					}
					response.Content["application/problem+json"] = &huma.MediaType{
						Schema: &huma.Schema{Ref: "#/components/schemas/ErrorModel"},
					}
				}
			}

			response := operation.Responses["413"]
			if response == nil {
				description := "Request body exceeds a configured request-size limit."
				if path == "/api/gifgenerator" {
					description = "Upload exceeds a configured request-body or combined image-data limit."
				}
				response = &huma.Response{Description: description}
				operation.Responses["413"] = response
			} else if path == "/api/gifgenerator" {
				response.Description = "Upload exceeds a configured request-body or combined image-data limit."
			}
			if response.Content == nil {
				response.Content = make(map[string]*huma.MediaType)
			}
			response.Content["text/plain"] = &huma.MediaType{Schema: &huma.Schema{Type: "string"}}
			response.Content["application/problem+json"] = &huma.MediaType{
				Schema: &huma.Schema{Ref: "#/components/schemas/ErrorModel"},
			}

			if path == "/api/gifgenerator" {
				if response := operation.Responses["500"]; response != nil {
					response.Content["text/plain"] = &huma.MediaType{Schema: &huma.Schema{Type: "string"}}
				}
			}
		}
	}
}

func explainMCPGET(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == mcpPath && r.Method == http.MethodGet {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(
				w,
				"This is an MCP Streamable HTTP endpoint, not a web page. Use an MCP client that sends JSON-RPC POST requests with Content-Type: application/json and Accept: application/json, text/event-stream. MCP-Protocol-Version is required after initialization.",
				http.StatusMethodNotAllowed,
			)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type humaContext interface {
	huma.Context
}

type humaContextWithRequestIDs struct {
	humaContext
	requestContext context.Context
}

func (c humaContextWithRequestIDs) Context() context.Context {
	return c.requestContext
}

func propagateRequestIDs(ctx huma.Context, next func(huma.Context)) {
	started := time.Now()
	requestContext := ctx.Context()
	requestID := requestid.FromContext(requestContext)
	mcpRequestID := requestid.MCPFromContext(requestContext)
	internalMCPCall := requestID == "" && mcpRequestID == "" && ctx.Header("MCP-Request-ID") != ""
	if requestID == "" {
		if id := ctx.Header("X-Request-ID"); id != "" {
			requestID = id
			requestContext = requestid.WithContext(requestContext, id)
		}
	}
	if mcpRequestID == "" {
		if id := ctx.Header("MCP-Request-ID"); id != "" {
			requestContext = requestid.WithMCPContext(requestContext, id)
		}
	}

	next(humaContextWithRequestIDs{
		humaContext:    ctx,
		requestContext: requestContext,
	})

	if internalMCPCall {
		if strings.HasPrefix(ctx.Operation().Path, "/api/") {
			metrics.RecordAPIRequest(ctx.Operation().Path)
		}
		logMCPToolCompletion(ctx, requestID, started)
	}
}

func logMCPToolCompletion(ctx huma.Context, requestID string, started time.Time) {
	operation := ctx.Operation()
	status := ctx.Status()
	outcome := "success"
	if status >= http.StatusBadRequest {
		outcome = "error"
		metrics.RecordMCPToolError(operation.OperationID)
	}

	args := []any{
		"request-id", requestID,
		"tool-name", operation.OperationID,
		"endpoint", operation.Path,
		"status", status,
		"outcome", outcome,
		"duration", time.Since(started).String(),
	}
	switch {
	case status >= http.StatusInternalServerError:
		logger.Logger.Error("mcp-tool-completed", args...)
	case status >= http.StatusBadRequest:
		logger.Logger.Warn("mcp-tool-completed", args...)
	default:
		logger.Logger.Info("mcp-tool-completed", args...)
	}
}

// setupServer creates and configures the HTTP server.
func setupServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:         addr,
		Handler:      handler,
		ReadTimeout:  serverReadTimeout,
		WriteTimeout: serverWriteTimeout,
		IdleTimeout:  serverIdleTimeout,
	}
}

// startupLogging logs startup information about the server and binary file
func startupLogging(addr string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("error establishing current working directory: %v", err)
	}

	logger.Logger.Info(
		"server-started",
		"address", addr,
		"gomaxprocs", runtime.GOMAXPROCS(0),
		"verbosity", logger.CurrentLevel,
	)
	logger.Logger.Info(
		"binary-info",
		"binary-path", cwd,
		"version", version.Version,
		"build-date", version.BuildDate,
		"git-short-hash", version.GitShortHash,
		"go-version", runtime.Version(),
	)

	return nil
}

// waitForShutdown gracefully shuts down the HTTP server on interrupt
func waitForShutdown(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), serverShutdownTimeout)
	defer cancel()
	err := srv.Shutdown(ctx)
	if err != nil {
		logger.Logger.Error("server forced to shutdown due to context timeout", "error", err)
		os.Exit(1)
	}
	logger.Logger.Info("server-exited-gracefully")
}
