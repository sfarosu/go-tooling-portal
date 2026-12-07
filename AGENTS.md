# Repository Guide

## Project
Go Tooling Portal is a self-hosted web app with developer utilities and an HTTP API. It uses Go and Huma for the API, HTMX for interactive pages, and Bootstrap for the UI. A stateless Streamable HTTP MCP server exposes tools by proxying to the JSON API. Web pages and assets are embedded in the Go binary.

## Layout
- `internal/service/`: tool logic
- `internal/apis/`: JSON API and HTMX handlers
- `internal/httpserver/`: routing, middleware, and server lifecycle
- `internal/mcpserver/`: MCP tools that proxy to the JSON API
- `internal/`: metrics, logging, request IDs, versioning, and shared utilities
- `web/`: embedded HTML, CSS, JavaScript, and other static assets
- `docs/`: developer and release guides
- `bruno-collection/`: local HTTP API request collection
- `deployments/`: Docker Compose and Kubernetes manifests

See `docs/architecture.md` for the request flow and the file map for each tool.

## Request paths
- Keep business logic in `internal/service/`; API, HTMX, and MCP layers should handle transport and presentation without duplicating tool logic.
- JSON API handlers call the tool logic in `internal/service/` and return JSON for API clients. Keep Huma schemas and descriptions accurate when API inputs, outputs, or behavior change.
- HTMX handlers return HTML fragments for the web UI. When a change affects a web interaction, update its handler or embedded page and relevant tests in the same change.
- MCP tools proxy to the JSON API. Keep MCP input schemas and tool descriptions aligned with the API behavior they expose.
- When adding or changing a JSON API operation exposed through MCP, update its MCP tool, input schema, and description in the same change. Add or update tests for both paths.
- Web pages and assets are embedded in the binary through `web/embed.go`.

## Development
- Use the Go version declared in `go.mod`.
- Run locally with `go run .`; the default address is `:8100`.
- Run relevant package tests while iterating, then run all tests with `go test ./...`.
- Every change that introduces Go code must include corresponding Go unit tests in the same change.
- Add or update focused tests when changing behavior.
- Before changing a tool, trace the affected service, JSON API, HTMX, and MCP paths; update the applicable paths and tests together.
- Update `docs/developer-guide.md` when changing setup, runtime behavior, or API/MCP usage instructions.

See `docs/developer-guide.md` for setup, testing, and API documentation.

## Common task locations
- Add or change tool behavior: start in `internal/service/<tool>.go`, then update its JSON API, HTMX API, web page, and MCP registration as applicable.
- Change routing or middleware: `internal/httpserver/server.go` and `internal/httpserver/*middleware.go`.
- Change an MCP schema or description: `internal/mcpserver/tools.go`; MCP tools proxy to `/api/*` and must remain aligned with the JSON API.
- Change embedded UI assets: `web/*.html` and `web/assets/*`; `web/embed.go` controls embedded files.
- Change metrics or logging: `internal/metrics/`, `internal/logger/`, and the relevant HTTP middleware.
- Change version/build metadata: `internal/version/version.go` and `.goreleaser.yaml`.

## Validation
- Run the smallest relevant package tests first, for example `go test ./internal/service ./internal/apis ./internal/mcpserver`.
- Run `go test ./...` before completing a change.
- Run `go run .` for an end-to-end check; the local server listens on `:8100` by default.
- Never run release targets or publish Git tags without an explicit release request.

## Safety
- Never commit secrets, credentials, tokens, or real user data. Do not print secrets in logs or command output.
- Do not log user-provided input values; capture useful operational context without exposing passwords, private keys, or other sensitive data.
- Inspect the worktree before editing and preserve changes you did not make.
- Do not create, delete, move, or push Git tags, or push commits, unless explicitly asked.
- Do not run `make all`, `make gitpushtags`, or `goreleaser release` unless explicitly asked to perform a release. These can change Git refs or publish artifacts.
- Treat `make all` as a release operation; see `docs/release-guide.md` before release-related work.
- Do not run destructive Docker, Kubernetes, or filesystem commands unless their exact targets and effects are clear and authorized.
- Keep changes focused; change dependencies, release configuration, or deployment manifests only when required for the task.

See `docs/release-guide.md` before performing release-related work.
