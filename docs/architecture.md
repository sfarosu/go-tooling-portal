# Project Architecture

## Runtime entry point

`main.go` parses `-addr` and `-verbosity`, initializes logging, and starts `internal/httpserver.Start`.

`internal/httpserver/server.go` creates the Huma/OpenAPI router, registers JSON and HTMX endpoints, creates the MCP handler, adds metrics and MCP routes, and serves embedded web assets.

## Request flows

```text
Web browser -> HTMX endpoint -> internal/apis/*htmx.go -> internal/service/*.go
API client  -> JSON endpoint -> internal/apis/*.go       -> internal/service/*.go
MCP client  -> /mcp           -> internal/mcpserver      -> local /api/* endpoint
```

Keep business logic in `internal/service`. The API and HTMX handlers validate transport input, call the service, and format JSON or HTML. The MCP server proxies to JSON API endpoints and must not duplicate service logic.

## Tool map

| Tool | Service | JSON API | HTMX API and web page | MCP tool |
| --- | --- | --- | --- | --- |
| Base64 | `base64converter.go` | `base64converter.go` | `base64converterhtmx.go`, `web/base64converter.html` | `base64-converter` |
| Format | `formatconverter.go` | `formatconverter.go` | `formatconverterhtmx.go`, `web/formatconverter.html` | `format-converter` |
| Htpasswd | `htpasswd.go` | `htpasswd.go` | `htpasswdhtmx.go`, `web/htpasswd.html` | `generate-htpasswd` |
| JSON | `jsonpretty.go` | `jsonpretty.go` | `jsonprettyhtmx.go`, `web/jsonpretty.html` | `json-pretty` |
| Password | `passgen.go` | `passgen.go` | `passgenhtmx.go`, `web/passgen.html` | `generate-password` |
| SSH key | `sshgen.go` | `sshgen.go` | `sshgenhtmx.go`, `web/sshgen.html` | `generate-ssh-key` |
| Time | `timeconverter.go` | `timeconverter.go` | `timeconverterhtmx.go`, `web/timeconverter.html` | `time-converter` |
| URL | `urldecoder.go` | `urldecoder.go` | `urldecoderhtmx.go`, `web/urldecoder.html` | `url-decoder` |
| Version | `internal/version/version.go` | `version.go` | `versionhtmx.go`, `web/index.html` | `get-version` |

Service files are in `internal/service/`, transport handlers are in `internal/apis/`, and MCP registrations are in `internal/mcpserver/tools.go`.

## Adding or changing a tool

1. Implement or change behavior in `internal/service`.
2. Add focused service tests in `internal/service/*_test.go`.
3. Update or add the JSON Huma operation in `internal/apis`.
4. Update or add the HTMX operation and web interaction if the UI is affected.
5. Update the MCP input schema, description, HTTP method, and API path in `internal/mcpserver/tools.go`.
6. Add focused tests for each transport path that was changed.

For API behavior exposed through MCP, JSON API and MCP schemas must stay aligned. The existing pattern is to keep enum values, bounds, required fields, defaults, and operation names consistent.

## Web assets

`web/embed.go` embeds HTML, icons, and `web/assets` into the binary. No separate web build step or asset bundler is used. The server uses `http.FileServer(http.FS(webassets.Files))` and disables directory listing.

## Server infrastructure

- Middleware: `internal/httpserver/*middleware.go`
- Structured logging: `internal/logger`
- Request IDs: `internal/requestid`
- Prometheus metrics: `internal/metrics`
- MCP HTTP handler: `internal/mcpserver/server.go`
- MCP tools and JSON API proxying: `internal/mcpserver/tools.go`
- Build version metadata: `internal/version`

## Tests

Each major package has Go tests beside the implementation. The JSON, HTMX, service, HTTP server, middleware, MCP, metrics-adjacent, utility, and request-ID paths should be tested through existing package test patterns.

Run `go test ./...` for the full suite. `make unit-tests` runs uncached tests with a coverage profile.
