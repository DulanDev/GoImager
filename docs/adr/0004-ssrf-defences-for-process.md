# ADR-0004: SSRF defences for `/process`

- Status: Accepted
- Date: 2026-08-02 (recorded 2026-11-30, moved from code comments)

## Context

`/process?src=` makes the server fetch an arbitrary URL. Unrestricted, it
would let a caller reach internal services and cloud metadata endpoints
(`169.254.169.254`) through GoImager. The default allowlist is `*`
(ADR-0003), so the allowlist alone cannot be relied on.

## Decision

- **Block by resolved IP, even for allowlisted hosts.** The outbound
  dialer refuses these ranges: RFC 1918 (`10/8`, `172.16/12`,
  `192.168/16`), link-local `169.254/16` (AWS/Azure/GCP metadata),
  loopback `127/8`, "this host" `0/8`, CGNAT `100.64/10`, IPv6 loopback
  `::1`, ULA `fc00::/7`, link-local `fe80::/10`, and unspecified `::`.
  IPv4-mapped IPv6 forms are blocked too. An allowlisted hostname that
  resolves into one of them is still refused.
- **Check in `net.Dialer.ControlContext`.** That hook runs after the OS
  resolves the name and before `connect()`. A DNS-rebinding server that
  answers with a public IP on the first lookup and a metadata IP on the
  second cannot slip past a check-then-dial gap, because the check sees the
  address actually being dialled.
- **Dial the hostname, not the IP literal**, so TLS SNI still works for
  virtual-hosted origins.
- **Re-apply the allowlist and scheme check on every redirect**, capped at
  10 hops, so a 302 from an allowed host cannot bounce to an internal one.
- **Mask fetch errors.** Clients get a generic `SRC_FETCH_FAILED`. stdlib
  error strings can name resolved IPs and internal hostnames, which with a
  wildcard allowlist would turn `/process` into a network probe. The real
  cause is logged server-side at debug level. The blocked-IP error itself
  is a fixed string that never contains the address.

## Consequences

- `/process` cannot fetch from a private network, even one the operator
  trusts. Use the POST endpoints for that.
- Operators debugging a failed fetch need debug logging enabled.

## Code

- `internal/service/ssrf.go`
- `internal/service/process.go`
