---
name: delete-comment
description: Audit every Go comment, delete it, move decisions into ADRs, file issues for excuses, and lower the comment ratchet.
disable-model-invocation: true
---

# /delete-comment

Drive the repo's comment count toward zero without losing knowledge. The
policy and its reasoning are in
[ADR-0001](../../../docs/adr/0001-decisions-live-in-adrs-not-comments.md).
An optional argument narrows the audit to a path (`/delete-comment internal/service`).
Without one, audit the whole repo.

## Categories

Read the code around each comment before you judge it. A comment is a
claim about the code, and you verify the claim.

- **Tautology**: restates what the names, types or code beneath it already
  say. Also covers duplicated docs, such as a usage block repeated in
  `flag.Usage` or the README.
  → delete. If the comment carried a unit or meaning the code lacks, move
  that into a name first (`rate // per second` → `tokensPerSec`).
- **Stale**: describes behaviour, a file or a caller that no longer exists
  or never matched. Check every path it names with `git ls-files`.
  → delete.
- **Excuse**: justifies a shortcut so it survives review. Typical shapes:
  "unused for now but kept for…", "tolerate…", "simulate…", "acceptable
  because…", or a claim of parity or safety the code does not back up.
  Test the claim. Excuses often hide real bugs.
  → delete, and file an issue that describes the shortcut and the fix.
- **Decision Record**: a non-obvious *why* — a trade-off, a threat, a
  constraint from a tool or protocol — that someone reading the code
  could not reconstruct.
  → move it into an ADR, then delete it.
- **Directive**: `//go:…`, `//nolint…`, `//lint:…`, `//export`, `//line`,
  `// +build`, generated-file headers. Not a comment.
  → keep. `cmd/commentlint` ignores these.

## Steps

1. **Inventory.** Run `go run ./cmd/commentlint -list [path]`. Group
   consecutive lines into comments. Done when you have one row per comment
   with its `file:line`.

2. **Classify.** For each row, read the surrounding code and the callers
   it mentions, then assign exactly one category with a one-line reason.
   Done when every row has a category, and every Stale or Excuse row
   names the evidence (the grep, the test run, the doc quote) behind it.
   Show the user the table, with counts per category, before you change
   anything.

3. **Record decisions.** For each Decision Record, add it to the ADR that
   already covers that area in `docs/adr/`, or write a new
   `NNNN-kebab-title.md` with **Context / Decision / Consequences / Code**
   sections and add it to `docs/adr/README.md`. Write only what the
   comment and the code support. Done when every Decision Record row names
   the ADR that now holds it.

4. **Draft issues for excuses.** Write one issue per root cause, with a
   permalink to the comment at the audited commit, what is wrong, and a
   concrete fix. Sort them by exposure:
   - Security-relevant (auth, SSRF, parsing limits, secrets, DoS): draft
     it for GitHub Private Vulnerability Reporting, as `SECURITY.md`
     requires, and hand it to the user. Do not file it.
   - Everything else: file with `gh issue create` and the matching label
     (`bug` for wrong behaviour or a weak test, `enhancement` for dead
     code or cleanup). Check `gh issue list` for duplicates first.

   Done when every Excuse row has an issue URL or a named private draft.

5. **Delete.** Remove every comment you classified, keeping directives.
   Strip trailing comments without touching the code before them. Run
   `gofmt -w` on the touched files. Done when
   `go run ./cmd/commentlint -list [path]` prints nothing for the audited
   scope.

6. **Lower the ratchet.** Run `go run ./cmd/commentlint -update`, then
   `go run ./cmd/commentlint`. `.comment-baseline` must shrink or stay the
   same, never grow.

7. **Verify.** `go build ./...`, `go vet ./...`, `go test ./...` and
   `gofmt -l .` are all clean. Report the lines removed
   (`git diff --numstat -- '*.go'`), the ADRs touched, the issues filed,
   and the private drafts waiting for the user.
