# ADR-0001: Decisions live in ADRs, not code comments

- Status: Accepted
- Date: 2026-11-30

## Context

A 2026-11-30 audit of every Go comment in the repo (65 comment groups,
208 lines) found:

- 43 tautologies that restated the code beneath them;
- 2 stale comments that described behaviour the code no longer has;
- 6 excuses that justified a shortcut (dead code kept "for later", a
  weakened test assertion, a key-length timing leak, an upload size limit
  that was never enforced) so the shortcut survived review;
- 13 decision records with real, non-obvious reasoning, scattered across
  doc comments where nobody looks for them. Several pointed at
  `specs/product-specs.md`, which is not tracked in git.

Comments drift because nothing checks them. Agents and people copy the
patterns they see, so an excuse comment spreads the shortcut it covers.

## Decision

- Go code carries no comments. Names, types and tests carry the meaning.
- A decision that is not obvious from the code goes in an ADR in this
  folder, and the ADR names the code that implements it.
- A shortcut gets a GitHub issue, not a comment. Security-relevant
  shortcuts go through private vulnerability reporting (see `SECURITY.md`).
- Tool directives are not comments and stay: `//go:embed`, `//go:build`,
  `//go:generate`, `//nolint:…`, `//lint:…`, `//export`, `//line`, and
  `// Code generated … DO NOT EDIT.` headers.
- `cmd/commentlint` enforces this in CI as a ratchet. `.comment-baseline`
  records how many comment lines each file may still contain. A file may
  never go above its baseline, files not listed may have none, and the
  baseline must be lowered (`go run ./cmd/commentlint -update`) whenever
  comments are removed, so the count only ever goes down.
- `/delete-comment` (`.claude/skills/delete-comment/SKILL.md`) repeats
  the audit.

## Consequences

- Exported identifiers have no godoc. `pkg.go.dev` shows signatures only.
  The README and these ADRs are the documentation.
- `revive`'s `exported` rule stays disabled, and no linter that demands
  doc comments (`stylecheck` ST1000/ST1020-22, `godot`) may be enabled.
- Explaining a `//nolint` stays allowed on the directive line itself.
