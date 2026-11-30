# ADR-0005: `X-Processing-Time` is stamped at first write

- Status: Accepted
- Date: 2026-07-27 (recorded 2026-11-30, moved from code comments)

## Context

Every response should carry `X-Processing-Time`: milliseconds as a float
with microsecond precision. HTTP headers cannot change once the status line
is sent, so the value must be fixed no later than the first
`WriteHeader` or `Write`.

## Decision

Wrap the `ResponseWriter` and stamp the header on the first `WriteHeader`
or `Write` call. The image handlers encode the whole result before writing
it in a single call, so the first write marks the end of processing.

## Consequences

- A handler that streams its body, or writes headers before processing,
  will under-report.
- A response that never calls `WriteHeader` or `Write` (an implicit empty
  200) gets no header.
- Trailers or buffering the full response would avoid both, at the cost of
  complexity or memory. Not worth it while every handler writes once.

## Code

- `internal/middleware/timing.go`
