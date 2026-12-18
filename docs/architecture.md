# Project Architecture

## Runtime entry point

`main.go` parses `-addr` and `-verbosity`, initializes logging, and starts `internal/httpserver.Start`.

`internal/httpserver/server.go` creates the Huma/OpenAPI router, attaches Huma's MCP handler, registers JSON and HTMX endpoints, adds metrics, and serves embedded web assets.

## Request flows

```text
Web browser -> HTMX endpoint -> internal/apis/*htmx.go -> internal/service/*.go
API client  -> JSON endpoint -> internal/apis/*.go       -> internal/service/*.go
MCP client  -> /mcp           -> Huma MCP -> JSON Huma operation -> internal/service/*.go
GIF page    -> multipart API  -> internal/apis/gifgenerator.go -> internal/service/gifgenerator.go
```

Keep business logic in `internal/service`. The API and HTMX handlers validate transport input, call the service, and format JSON or HTML. Huma exposes the selected JSON operations as MCP tools, so MCP calls share the same validation and service logic. HTMX operations are not MCP tools.

## Tool map

| Tool | Service | API | Web UI | MCP tool |
| --- | --- | --- | --- | --- |
| Base64 | `base64converter.go` | `base64converter.go` | `base64converterhtmx.go`, `web/base64converter.html` | `base64-converter` |
| Format | `formatconverter.go` | `formatconverter.go` | `formatconverterhtmx.go`, `web/formatconverter.html` | `format-converter` |
| EPUB Metadata | `epubmetadata.go` | `epubmetadata.go` | `web/epubmetadata.html`, `web/assets/js/epubmetadata.js` | — |
| GIF | `gifgenerator.go` | `gifgenerator.go` (multipart upload, GIF response) | `web/gifgenerator.html`, `web/assets/js/gifgenerator.js` | — |
| Go struct | `gostructgenerator.go` | `gostructgenerator.go` | `gostructgeneratorhtmx.go`, `web/gostructgenerator.html` | `go-struct-generator` |
| Htpasswd | `htpasswd.go` | `htpasswd.go` | `htpasswdhtmx.go`, `web/htpasswd.html` | `generate-htpasswd` |
| K8s Registry Secret | `k8sregistrysecret.go` | `k8sregistrysecret.go` | `k8sregistrysecrethtmx.go`, `web/k8sregistrysecret.html` | `k8s-registry-secret-generator` |
| K8s Kubeconfig | `k8skubeconfig.go` | `k8skubeconfig.go` | `k8skubeconfightmx.go`, `web/k8skubeconfig.html` | `k8s-kubeconfig-generator` |
| JSON | `jsonpretty.go` | `jsonpretty.go` | `jsonprettyhtmx.go`, `web/jsonpretty.html` | `json-pretty` |
| Password | `passgen.go` | `passgen.go` | `passgenhtmx.go`, `web/passgen.html` | `generate-password` |
| SSH key | `sshgen.go` | `sshgen.go` | `sshgenhtmx.go`, `web/sshgen.html` | `generate-ssh-key` |
| Time | `timeconverter.go` | `timeconverter.go` | `timeconverterhtmx.go`, `web/timeconverter.html`, `web/assets/js/timeconverter.js` | `time-converter` |
| URL | `urldecoder.go` | `urldecoder.go` | `urldecoderhtmx.go`, `web/urldecoder.html` | `url-decoder` |
| Version | `internal/version/version.go` | `version.go` | `versionhtmx.go`, `web/index.html`, `web/assets/js/index.js` | `get-version` |

Service files are in `internal/service/`, transport handlers are in `internal/apis/`, and JSON operations are marked as MCP tools with `withMCPTool` in `internal/apis/mcp.go`.

The GIF Generator uses multipart file uploads and returns a binary download, so its operation is not exposed as an MCP tool.

## Adding or changing a tool

1. Implement or change behavior in `internal/service`.
2. Add focused service tests in `internal/service/*_test.go`.
3. Update or add the JSON Huma operation in `internal/apis`.
4. Update or add the HTMX operation and web interaction if the UI is affected.
5. For a JSON operation exposed through MCP, use `withMCPTool` to set its MCP tool name and description. Huma derives its input schema from the operation schema.
6. Add focused tests for each transport path that was changed.

For API behavior exposed through MCP, keep the Huma operation schema accurate: it defines both the JSON API validation and MCP tool input schema. Avoid adding defaults or constraints that change API behavior just to customize an MCP schema.

## Web assets

`web/*.html` contains pages and HTMX partials. CSS, JavaScript, and the favicon live under `web/assets/` (`css/` and `js/` for code). `web/embed.go` embeds the pages and assets into the binary. No separate web build step or asset bundler is used. The server uses `http.FileServer(http.FS(webassets.Files))` and disables directory listing.

## Server infrastructure

- Middleware: `internal/httpserver/*middleware.go`
- Structured logging: `internal/logger`
- Request IDs: `internal/requestid`
- Prometheus metrics: `internal/metrics`
- MCP transport and tool registration: Huma MCP attachment in `internal/httpserver/server.go`, with tool metadata in `internal/apis/mcp.go`
- Build version metadata: `internal/version`

## Tests

Each major package has Go tests beside the implementation. The JSON, HTMX, service, HTTP server, middleware, MCP, metrics-adjacent, utility, and request-ID paths should be tested through existing package test patterns.

Run `go test ./...` for the full suite. `make unit-tests` runs uncached tests with a coverage profile.
