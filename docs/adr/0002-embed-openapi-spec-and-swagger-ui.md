# ADR-0002: Embed the OpenAPI spec and Swagger UI in the binary

- Status: Accepted
- Date: 2026-07-30 (recorded 2026-11-30, moved from code comments)

## Context

GoImager serves its OpenAPI spec at `/openapi.yaml` and `/openapi.json` and
a Swagger UI at `/docs`. The service is self-hosted and privacy-first, so
the docs must work offline and must not pull assets from a CDN.

## Decision

- `api/openapi.yaml` and a vendored copy of Swagger UI (`api/ui/`) are
  compiled into the binary with `//go:embed`. No file IO at runtime, no CDN.
- The embedding code lives in `api/embed.go`, next to the assets, because
  `//go:embed` patterns resolve relative to the declaring package's
  directory and cannot reach `..`. It cannot live under `cmd/server`.
- The spec is kept as raw bytes. `/openapi.yaml` returns them verbatim.
  `/openapi.json`, or any request whose `Accept` contains
  `application/json`, unmarshals the YAML and re-encodes it as JSON.
- The `embed.FS` root is never served. `cmd/server` passes
  `fs.Sub(api.UIFS, "ui")` to the handler. Serving the root would expose
  `openapi.yaml` and the `ui/` prefix under `/docs`.
- A nil spec or nil UI filesystem yields 404, so a build without the
  assets still starts.

## Consequences

- Upgrading Swagger UI means replacing the files in `api/ui/`.
- The binary is larger by the size of the Swagger UI bundle.

## Code

- `api/embed.go`
- `cmd/server/main.go` (`sub`)
- `internal/handler/openapi.go`
