# ADR-0003: Two auth schemes — Bearer API key and HMAC-signed URLs

- Status: Accepted
- Date: 2026-07-29 (recorded 2026-11-30, moved from code comments)

## Context

The POST endpoints (`/info`, `/resize`, `/convert`, `/optimize`,
`/thumbnail`) are called server-to-server, so they can carry a secret
header. `GET /process` is meant to be put in an `<img src>` and fetched by
browsers, so a secret cannot ship with it.

## Decision

### Bearer API key for POST endpoints

- `Authorization: Bearer <API_KEY>` is required on every route except a
  fixed public list: `/health` and `/` (liveness and identity for
  orchestrators), `/process` (governed by signing instead),
  `/openapi.yaml`, `/openapi.json`, and `/docs` and `/docs/*` (spec and
  Swagger UI).
- An empty `API_KEY` disables the check. That suits deployments where the
  network or reverse proxy is the auth boundary.

### Signed URLs for `/process`

- `/process` sits outside the Bearer middleware and is wrapped by
  `VerifySign` instead.
- When signing is enabled, a request must carry `exp` (Unix seconds) and
  `sig` (lowercase hex HMAC-SHA256). An `exp` in the past returns
  **410 Gone**. A missing or unparsable `exp`, a missing `sig`, or a bad
  signature returns **401**.
- The MAC covers a canonical string:

  ```
  /process?<url.Values.Encode() of the query with "sig" removed>
  ```

  `url.Values.Encode()` sorts keys lexicographically and uses Go's
  `application/x-www-form-urlencoded` escaping, so spaces become `+`.
- `internal/sign` is the single source of truth for that string and the
  MAC. The verifier, `cmd/gensig`, and the Go and Node snippets in the
  README must all match it.
- Several keys are accepted (`SIGNING_KEYS`, comma-separated, which wins
  over `SIGNING_KEY`), and the first key that validates wins. That allows
  key rotation without downtime. Empty entries are ignored.
- With no non-empty key, signing is disabled and `/process` is open.

### `/process` is open by default, with a loud warning

- Out of the box, `ALLOWED_DOMAINS="*"` and no signing key, so `/process`
  can fetch any public URL. The project chose to keep first-run setup
  free of configuration rather than fail closed.
- When both are true at startup, the server logs
  `SECURITY: /process is open …` and advises setting a signing key and/or
  narrowing `ALLOWED_DOMAINS`.
- Private and reserved destinations stay blocked at dial time either way
  (ADR-0004). Auth and the allowlist are the first line of defence; the
  dial guard is the backstop.

## Consequences

- Operators must make two decisions (API key, signing key) to fully lock a
  public deployment. `SECURITY.md` has the checklist.
- Changing the canonical form breaks every URL already issued.

## Code

- `internal/handler/router.go` (route wiring)
- `cmd/server/main.go` (`warnOpenProcess`)
- `internal/middleware/auth.go`
- `internal/middleware/sign.go`
- `internal/sign/sign.go`
- `internal/config/config.go` (`SigningKeysList`)
- `cmd/gensig/main.go`
