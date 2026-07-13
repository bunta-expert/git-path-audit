# Contributing

This project treats path names as hostile byte input. Behavioral changes must
preserve the product contract in `docs/PRODUCT_SPEC.md`, the rule catalog,
architecture, and test plan.

## Development setup

- Go 1.25 or newer
- Git 2.45 or newer for Git-backed development and integration tests

`--stdin0` tests do not require Git.

```bash
go mod download
go test ./...
go build ./cmd/git-path-audit
```

## Required checks

Run these before opening or updating a pull request:

```bash
test -z "$(gofmt -l .)"
git diff --check
go vet ./...
go test ./...
go test -race ./...
go test -coverprofile=coverage.out ./...
go build ./cmd/git-path-audit
go run ./cmd/git-path-audit scan .
```

On Windows, use the PowerShell equivalent for the formatting check. Generated
`coverage.out` is ignored and must not be committed.

## Change rules

- Add table-driven or regression coverage for every rule branch or bug fix.
- Use `--stdin0` integration tests for names that cannot exist on every host.
- Do not parse human-quoted Git path output or invoke Git through a shell.
- Keep the global prefix
  `--no-lazy-fetch --no-optional-locks -C <repository> -c core.fsmonitor=false`
  and the hardened Git environment on every Git-backed source. Preserve the
  exact child-environment policy in
  [ADR 0003](docs/decisions/0003-isolate-repository-local-git-environment.md):
  case-insensitive removal of all repository-routing and pathspec
  interpretation entries and duplicates, stable retention of unrelated
  entries, exactly one safe lazy-fetch and optional-lock value, and no
  parent-environment mutation.
- A repository argument may be the root or a same-filesystem directory inside
  the selected worktree. Keep every Git-backed source repository-wide and
  repository-root-relative; do not add an implicit subtree mode. Require the
  root when repository discovery would cross a mount boundary. `--stdin0`
  remains independent of this repository contract. Preserve the exact scope
  decision in
  [ADR 0004](docs/decisions/0004-make-git-backed-scans-repository-wide.md).
- Test root and same-filesystem nested worktree invocations for index, staged,
  and tree modes. Their raw paths, findings, counts, ordering, and exit policy
  must be equivalent, including with `diff.relative=true` and root-only
  hazards.
- Verify that duplicate and mixed-case forms of `GIT_LITERAL_PATHSPECS`,
  `GIT_GLOB_PATHSPECS`, `GIT_NOGLOB_PATHSPECS`, and
  `GIT_ICASE_PATHSPECS` cannot narrow or reinterpret the top-level pathspec.
- Test cancellation and deadline identity with and without Git stderr, and
  keep the resulting public diagnostic bounded, safely encoded, and on one
  physical line.
- Do not read file contents, access the network at runtime, or mutate audited
  paths.
- Keep output order explicit and machine schemas deterministic.
- Update the specification, README, changelog, and an ADR when the
  source-of-truth documents require it.
- A runtime dependency beyond `golang.org/x/text` requires an architecture
  decision record.

Keep commits focused and review golden-file changes for semantic correctness.
Do not regenerate fixtures blindly.
