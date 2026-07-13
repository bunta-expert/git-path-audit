# AGENTS.md

## Mission

Build and maintain `git-path-audit`, a read-only Go CLI that audits Git-tracked path names for cross-platform checkout collisions, Windows-incompatible names, Unicode normalization hazards, and deceptive control characters.

The tool must be safe to run against untrusted repositories. Path names are hostile input.

## Source of truth

Read these files before changing behavior:

1. `docs/PRODUCT_SPEC.md`
2. `docs/RULE_CATALOG.md`
3. `docs/ARCHITECTURE.md`
4. `docs/TEST_PLAN.md`

If behavior changes, update the relevant specification, tests, README, and changelog in the same change. Record non-trivial architectural decisions in `docs/decisions/`.

## Core invariants

- Never modify, rename, normalize, delete, or create audited repository paths.
- Never read file contents for analysis.
- Never require runtime network access.
- Require Git 2.45 or newer for Git-backed modes, pass
  `--no-lazy-fetch` and `--no-optional-locks` to every Git child, and retain the
  hardened environment values as defense in depth.
- Treat the explicit repository argument as authoritative. Every Git child
  must receive the case-insensitive, duplicate-safe repository environment
  isolation defined in
  [ADR 0003](docs/decisions/0003-isolate-repository-local-git-environment.md),
  without mutating the parent environment.
- A repository argument may identify the repository root or a same-filesystem
  directory inside the selected worktree. Every Git-backed mode must still
  scan the whole repository and emit repository-root-relative paths; there is
  no subtree mode. If discovery would cross a mount boundary, require the
  repository root. This contract does not change `--stdin0`; preserve
  [ADR 0004](docs/decisions/0004-make-git-backed-scans-repository-wide.md).
- Preserve raw Git path bytes until a rule explicitly requires valid UTF-8.
- Invoke Git directly with argument arrays; never through a shell.
- Consume NUL-delimited Git output. Never parse quoted human-readable path output.
- Never emit raw untrusted control characters, bidi controls, ANSI escape bytes, or invalid UTF-8 to a terminal.
- Machine output must be deterministic for the same tool version, arguments, and path set.
- Invalid input must produce a controlled finding or operational error, not a panic.
- A warning is not silently promoted to a definite filesystem claim. Explain heuristics.
- Keep runtime dependencies minimal. `golang.org/x/text` is expected; any additional runtime dependency needs an ADR.

## Expected repository layout

```text
cmd/git-path-audit/       executable entry point
internal/app/             command orchestration and exit policy
internal/source/          index, staged, tree, and stdin0 path sources
internal/pathmodel/       raw path representation and safe display
internal/audit/           analyzer and deterministic aggregation
internal/rules/           rule implementations and metadata
internal/report/          text, JSON, and SARIF reporters
internal/version/         build/version metadata
testdata/                 golden files and synthetic fixtures
docs/                     product, architecture, rules, tests, and decisions
```

Adapt names only when the resulting boundaries are clearer; document material deviations.

## Developer commands

The implementation must keep these commands accurate. Update this file if the project adopts an equivalent command.

Use Go 1.25 or newer. Git-backed development and integration tests require Git
2.45 or newer; `--stdin0` tests do not require Git.

```bash
gofmt -w .
git diff --check
go vet ./...
go test ./...
go test -race ./...
go test -coverprofile=coverage.out ./...
go build ./cmd/git-path-audit
go run ./cmd/git-path-audit scan .
```

For a non-mutating formatting check in CI:

```bash
test -z "$(gofmt -l .)"
```

On Windows CI, use a portable equivalent rather than assuming a POSIX shell.

## Testing rules

- Add focused table-driven tests for every new rule branch.
- Add a regression test before or with every bug fix.
- Use `--stdin0` integration tests for names that cannot be created on the host filesystem.
- Golden tests must be reviewed for semantic correctness, not blindly regenerated.
- Randomized or fuzz tests must use reproducible seed corpora in normal CI.
- Test three-or-more-way collisions and input-order permutations, not only pairs.
- Independently parse JSON and SARIF output in tests.
- Assert that safe display contains no raw C0, DEL, ESC, bidi control, selected invisible format, or invalid UTF-8 bytes.
- Test Git environment isolation with duplicate and mixed-case names, hostile
  alternate repository state, bare repositories, subdirectories, and linked
  worktrees.
- For index, staged, and tree sources, require root and same-filesystem nested
  worktree invocations to produce equivalent repository-root-relative raw
  paths, findings, counts, ordering, and exit policy. Include root-only hazards
  and `diff.relative=true`, and reject `../`-relative output.
- Treat `GIT_LITERAL_PATHSPECS`, `GIT_GLOB_PATHSPECS`,
  `GIT_NOGLOB_PATHSPECS`, and `GIT_ICASE_PATHSPECS` as hostile scope inputs.
  Test that their duplicate and mixed-case forms cannot reinterpret the
  repository-wide top pathspec.
- Preserve `context.Canceled` and `context.DeadlineExceeded` identity through
  Git runner errors, while keeping the public diagnostic bounded, safely
  encoded, and on one physical stderr line.

## CLI and output discipline

- stdout: requested report only.
- stderr: usage errors, Git/source failures, and human operational diagnostics.
- Exit `0`: no error findings; warnings are allowed unless `--strict`, and
  note-only reports remain successful.
- Exit `1`: at least one error finding, or at least one warning under `--strict`.
- Exit `2`: invalid invocation, source failure, Git failure, or internal operational failure.
- Do not include timestamps, random IDs, absolute local paths, or map-order-dependent content in product reports.
- JSON and SARIF schemas are public interfaces. Change them deliberately and document compatibility.

## Git and GitHub rules

- Develop changes on focused topic branches and submit them through pull
  requests to `main`.
- Keep commits small, coherent, and reviewable.
- Never force-push or rewrite shared history without explicit maintainer
  coordination.
- Tags, releases, repository settings, and package publication are maintainer
  operations and require explicit authorization.
- Never commit credentials, local caches, generated binaries, coverage output,
  or external runbooks.
- Confirm required CI checks before declaring a change complete.

## Definition of done for a change

A change is done only when:

- specification and implementation agree;
- focused and regression tests pass;
- full test, vet, formatting, and build gates pass;
- outputs remain deterministic and safe for hostile paths;
- relevant README/changelog/docs are updated;
- the diff has been reviewed for scope creep and security regressions;
- Git status is clean after committing;
- remote CI is green when the change affects code or workflows.
