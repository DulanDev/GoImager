# Architecture Decision Records

Non-obvious decisions about GoImager live here, not in code comments
(see [ADR-0001](0001-decisions-live-in-adrs-not-comments.md)).

| ADR                                                     | Title                                          | Status   |
| ------------------------------------------------------- | ---------------------------------------------- | -------- |
| [0001](0001-decisions-live-in-adrs-not-comments.md)     | Decisions live in ADRs, not code comments      | Accepted |
| [0002](0002-embed-openapi-spec-and-swagger-ui.md)       | Embed the OpenAPI spec and Swagger UI          | Accepted |
| [0003](0003-two-auth-schemes-bearer-and-signed-urls.md) | Two auth schemes: Bearer key and signed URLs   | Accepted |
| [0004](0004-ssrf-defences-for-process.md)               | SSRF defences for `/process`                   | Accepted |
| [0005](0005-processing-time-stamped-at-first-write.md)  | `X-Processing-Time` is stamped at first write  | Accepted |

## Writing a new ADR

Copy the shape of an existing one: **Context**, **Decision**,
**Consequences**, and a **Code** section naming the files that implement it.
Number sequentially, never renumber, and supersede rather than edit an
accepted decision that has changed.
