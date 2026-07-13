# Test and Verification Plan — v0.0.1

## 1. Quality strategy

The product deals with adversarial byte strings and filesystem edge cases that cannot be represented uniformly on every host. Most semantic coverage therefore uses pure unit tests and NUL-delimited synthetic inputs; real Git repositories validate source integration.

No single green test layer is sufficient. Completion requires unit, set-wide, integration, golden, adversarial, determinism, race, build, and cross-platform CI evidence.

Git-backed tests require Git 2.45 or newer. Stdin0 and pure analysis/reporting
tests remain runnable without Git.

## 2. Required local gates

The final implementation must document and pass equivalent commands:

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

On macOS, `go test -race` is expected to work. CI may run race testing on Ubuntu if it is more reliable or efficient.

Coverage is evidence, not the objective. Target at least 85% statement coverage in core packages (`pathmodel`, `audit`, `rules`, and `report`) and explain meaningful gaps. Do not add empty assertions or test implementation trivia to inflate coverage.

## 3. Unit test matrix

### Raw model and splitting

- empty bytes;
- ordinary ASCII and Korean UTF-8;
- invalid leading, middle, and truncated UTF-8;
- multiple components;
- leading/trailing slash and double slash;
- `.` and `..` components;
- exact raw identity and copy/immutability behavior.

### Safe display

- every C0 byte `0x00` through `0x1F` where representable by direct unit input;
- DEL `0x7F`;
- ESC followed by CSI/OSC-looking bytes;
- newline, carriage return, and tab;
- all GPA105 bidi controls;
- all GPA106 invisible characters;
- valid Korean and emoji text;
- invalid UTF-8;
- trailing spaces and periods;
- quotes, backticks, percent signs, and backslashes;
- output is valid UTF-8;
- output contains no raw unsafe character;
- one hostile input cannot create an extra physical diagnostic line.

### GPA001/GPA002

- each invalid UTF-8 shape;
- valid multibyte boundaries;
- empty, absolute, trailing slash, empty component, dot, and dot-dot;
- Git-backed valid names do not false-positive.

### GPA101/GPA102

- NFC path no warning;
- decomposed Hangul warning;
- composed/decomposed Hangul collision;
- Latin precomposed/combining collision;
- nested component collision;
- three-way group;
- exact duplicate input is not self-collision;
- invalid UTF-8 is skipped safely;
- input permutation produces identical group and output.

### GPA103/GPA104

- ASCII case pair and multi-way group;
- ASCII case across nested components;
- non-ASCII full-case-fold example;
- heuristic rule does not duplicate pure ASCII rule;
- normalization plus case interaction;
- deterministic behavior under dependency version pinned in `go.sum`.
- explicit `cases.UnicodeVersion` and `norm.Version` assertions for Unicode
  15.0.0, including inputs whose mapping changes in Unicode 16/17.

### GPA105/GPA106

- every listed code point;
- multiple characters in one component;
- legitimate surrounding Unicode;
- safe code-point names/escapes;
- no raw control in message.
- many matches in one long path still produce one bounded finding per rule.

### GPA201-GPA205

- every forbidden character;
- every ASCII control byte 1-31;
- every standard reserved name in lower, upper, and mixed case;
- every reserved name with single and multiple extensions;
- COM/LPT superscript 1, 2, 3 variants;
- non-reserved lookalikes (`COM0`, `COM10`, `LPT0`, `CONSOLE`);
- trailing one/multiple spaces and periods;
- leading period allowed;
- literal backslash in a Git component;
- Windows canonical collision requiring trim;
- pure ASCII case collision suppresses duplicate GPA205;
- three-way canonical collision;
- invalid UTF-8 path still receives byte-safe Windows checks where applicable.
- many forbidden/control bytes and many reserved/trailing components still
  produce at most one finding per path and local rule.

## 4. Source integration tests

Create temporary repositories with deterministic local Git identity.

### Shared Git runner

- a cross-platform fake Git executable records exact argv and the complete
  child environment for index, staged, tree `rev-parse`, and tree `ls-tree`;
- every call begins with
  `--no-lazy-fetch --no-optional-locks -C <repository> -c core.fsmonitor=false`;
- after that prefix, exact argv and ordering are:
  - index: `ls-files -z --cached --full-name -- :(top)`;
  - staged: `diff --cached --name-only -z --no-renames --no-ext-diff --no-textconv --diff-filter=AM --ignore-submodules=none --no-relative -- :(top)`;
  - tree resolution: `rev-parse --verify --end-of-options <revision>^{tree}`;
  - tree listing: `ls-tree -r -z --full-tree --name-only <resolved-object-id>`;
- every canonical and application-specific entry enumerated in
  [ADR 0003](decisions/0003-isolate-repository-local-git-environment.md)
  is absent from every child, as are all `GIT_CONFIG_KEY_` and
  `GIT_CONFIG_VALUE_` companion entries and the four Git pathspec-control
  variables;
- environment matching removes every duplicate and mixed-case variant;
- `PATH` and unrelated entries remain unchanged and in stable order, the input
  slice is unchanged, and the parent process retains its original values after
  each child;
- inherited lazy-fetch and optional-lock environment entries are replaced by
  exactly one safe value each;
- a Git implementation that does not recognize `--no-lazy-fetch` fails closed;
- when Git is absent and stderr is empty, the returned error preserves the
  underlying `*exec.Error` and the CLI emits one safe diagnostic line;
- cancellation before launch preserves `context.Canceled` through
  `errors.Is`;
- a synchronized fake child that is canceled or exceeds a deadline preserves
  the exact context error with both empty and non-empty stderr;
- hostile, multiline Git stderr is bounded and safely encoded into one
  physical CLI line, stdout remains empty, and the exit code is `2`;
- ordinary non-context Git failures retain an actionable bounded diagnostic.

### Repository-wide root/descendant matrix

The permanent matrix constructs a root-only ASCII case-collision through Git
index plumbing, so it does not depend on a case-sensitive host filesystem. It
also creates a nested directory that can be supplied as the repository
argument. For every Git-backed source, the selected repository is the unit of
analysis; the nested directory is only a discovery starting point.
The exact invariant is fixed by
[ADR 0004](decisions/0004-make-git-backed-scans-repository-wide.md).

- index root and nested reads return identical ordered raw path sets;
- staged root and nested reads return identical ordered raw path sets with
  `diff.relative=true` in repository configuration and, where practical, in
  isolated user/global configuration;
- tree root and nested reads return identical ordered raw path sets;
- every returned name is repository-top-relative, retains any real nested
  prefix, contains no synthetic `../`, and includes hazards above the supplied
  nested directory;
- root and nested in-process JSON reports are valid and byte-identical, and the
  equivalent SARIF reports are valid and byte-identical;
- the root-only collision produces the same `GPA103` finding, path count, and
  exit policy from root and nested invocations;
- a built `git-path-audit` invoked directly from a nested working directory and
  discovered as `git path-audit` from that directory both detect the root-only
  collision and match the root invocation;
- default and explicit `scan`, default repository selection, an explicit nested
  repository argument, and strict exit behavior are covered;
- a linked-worktree nested directory selects that worktree's own index and
  staged state while still returning repository-top-relative names;
- index and staged modes remain repository-wide on an unborn branch, and tree
  mode continues to read a bare repository;
- raw-byte/NUL parsing, hardened environment, partial-clone fail-closed,
  fsmonitor suppression, external-diff/textconv denial, and no-similarity
  behavior remain covered alongside this matrix;
- source and subprocess tests verify no repository, index, worktree, object, or
  path content is mutated.

The same-filesystem descendant cases are required on every supported host.
Mount-boundary behavior is a documented discovery limitation rather than a
portable automated fixture; callers pass the repository root in that case.

### Repository environment isolation

- repo A contains a known clean index/tree and repo B contains distinguishable
  paths, including an ASCII case-collision pair created without relying on the
  host filesystem;
- inherited `GIT_DIR` cannot redirect index, staged, or tree scans from repo A
  to repo B;
- inherited `GIT_INDEX_FILE` cannot substitute repo B's index for index or
  staged scans and is also absent from tree children;
- object/common directory, worktree, shallow/graft, prefix, replacement,
  command-configuration, namespace, ceiling, discovery, and quarantine state
  cannot override the explicit repository contract;
- duplicate and mixed-case entries are exercised through the pure helper on
  every OS and through the real child environment wherever the OS permits;
- inherited `GIT_LITERAL_PATHSPECS`, `GIT_GLOB_PATHSPECS`,
  `GIT_NOGLOB_PATHSPECS`, and `GIT_ICASE_PATHSPECS` cannot reinterpret or
  disable the fixed `:(top)` pathspec;
- ordinary repository roots and same-filesystem subdirectory arguments produce
  the same repository-wide, repository-top-relative results;
- a linked worktree uses its own index and per-worktree state while finding the
  shared common directory normally;
- tree mode reads a bare repository;
- tree mode honors a standard `refs/replace/` entry in repo A even when the
  parent attempts to disable or redirect replacements;
- an object available only through receive-pack-style quarantine relocation is
  not silently used and produces a controlled operational failure;
- `--stdin0` remains fully functional with Git absent and with hostile Git
  environment entries present.

### Index

- empty repository/index;
- ordinary tracked files;
- nested files;
- staged but uncommitted additions;
- submodule/gitlink path if practical;
- no untracked path inclusion;
- spaces and leading dash in names;
- NUL parsing without quote interpretation.
- `:(top)` includes index paths above a supplied descendant and `--full-name`
  emits every selected path relative to the repository top.
- repository `core.fsmonitor` command is never executed.
- an explicit repository index wins over inherited repository and alternate
  index variables.

### Staged

- added path included;
- modified path behavior matches documented contract;
- rename and copy destinations are included as additions with similarity
  detection disabled and without reading blobs;
- deleted path excluded;
- repository diff/textconv helper configuration cannot execute a command;
- repository and per-submodule ignore settings cannot hide a modified gitlink;
- repository `core.fsmonitor` command is never executed;
- unborn HEAD handled;
- no staged changes produces zero paths.
- repository and user `diff.relative=true` cannot omit paths above a supplied
  descendant or rewrite repository-top-relative names.
- an explicit repository and its index win over inherited repository, index,
  object, worktree, and command-configuration variables.

### Tree

- `HEAD` and explicit commit SHA;
- older revision differs from index;
- invalid revision exits 2 with safe stderr;
- revision beginning with dash cannot become an option;
- bare repository if practical.
- `--full-tree` prevents a supplied descendant from limiting the recursive
  listing and emits repository-top-relative raw names.
- selected-repository standard replacement refs are honored, while inherited
  replacement and namespace controls are ignored;
- missing promisor objects fail with lazy fetching disabled and do not invoke a
  fetch helper or increase the object count.

### stdin0

- zero records;
- one terminated record;
- multiple records;
- accepted non-terminated final record per documented contract;
- empty record behavior;
- invalid UTF-8;
- very long record beyond `bufio.Scanner` default capacity;
- broken reader error through an injected test reader.

## 5. CLI contract tests

Run the command in-process where possible and as a built subprocess for exit behavior.

- default scan command;
- explicit `scan`;
- repository default and explicit path;
- mutually exclusive source flags rejected;
- repository with stdin0 rejected;
- invalid format rejected;
- help/version on stdout with exit 0;
- help/version stdout write failure exits 2;
- operational error on stderr with no partial machine report;
- warnings: exit 0 normally, exit 1 under strict;
- note-only reports: exit 0 normally and under strict;
- errors: exit 1;
- source failure: exit 2;
- cancellation and deadline source failures: exit 2 with empty stdout, one
  safe stderr line, and preserved context identity in the in-process API;
- `NO_COLOR` and `--no-color`;
- machine output never colored;
- root and same-filesystem nested invocations have identical path counts,
  findings, and JSON/SARIF bytes for each Git-backed source;
- executable works as `git-path-audit`; Git subcommand discovery from a nested
  directory is required and must still detect a root-only portability hazard.

## 6. Reporter and golden tests

Maintain reviewed golden fixtures for:

- clean text summary;
- mixed errors/warnings text;
- hostile display text;
- JSON with valid and invalid UTF-8 paths;
- JSON and SARIF collision paths containing DEL, with `\u007F` in machine
  output and exact parsed/base64 round trips;
- collision JSON with related paths;
- SARIF with all rule levels;
- SARIF collision related locations;
- empty report.

Every golden update must be accompanied by a human-readable reason in the commit.

Independent checks:

- `encoding/json` parses JSON and SARIF;
- required SARIF keys and version exist;
- every emitted rule ID has a descriptor;
- artifact URI percent-decoding round-trips to raw bytes under the project’s URI contract;
- base64 round-trips exactly;
- no timestamp or absolute temporary directory appears;
- report bytes are identical across repeated runs and input permutations.
- JSON and SARIF bytes are identical between repository-root and nested
  invocation for the same Git-backed source state.
- every finding has a non-empty catalog help URI in text and JSON.
- literal quotes and backslashes cannot close or imitate a displayed path field.

## 7. Fuzz/property tests

Commit seed corpora and ensure normal `go test ./...` executes them as regression cases.

Suggested fuzz targets:

1. NUL record parser never panics or loops.
2. Safe display always returns valid UTF-8 and never returns forbidden raw controls/bidi/invisible scalars.
3. Path component splitter/rejoin preserves raw identity for structurally valid paths.
4. JSON raw-path base64 round-trips and the complete report remains ASCII-safe,
   including inputs containing DEL.
5. URI encode/decode contract round-trips arbitrary non-NUL bytes.
6. Analyzer output is invariant under deterministic permutations of the same unique path set.
7. Collision grouping never emits a self-collision or duplicate member.

A bounded fuzz-time job may be added later; v0.0.1 CI must at least run committed fuzz seeds.

## 8. Performance and resource tests

Non-blocking benchmark targets:

- 100,000 short ASCII paths;
- 100,000 Unicode paths;
- many paths sharing a prefix;
- one large collision group;
- long components.

Record baseline benchmark results in the release verification record. Do not
make fragile wall-clock thresholds a required CI gate. Add allocation
assertions only where stable and meaningful.

Ensure no quadratic pairwise collision algorithm. Code review should confirm hash-grouping behavior.
Long single-path regression cases must also prove that repeated local matches
do not cause quadratic report amplification.

## 9. Cross-platform CI

Required jobs:

### Cross-platform test

Matrix:

- `ubuntu-latest`
- `macos-latest`
- `windows-latest`

Use the Go version from `go.mod`. Run tests and build. Use commands that work in the selected shell; do not paste POSIX-only checks into Windows PowerShell unchanged.
Git-backed jobs require Git 2.45 or newer and should record `git --version` in
their diagnostic output.

### Current stable compatibility

On Ubuntu, use the current stable Go toolchain in addition to the minimum version.

### Quality

On Ubuntu:

- formatting check;
- `go vet ./...`;
- `go test -race ./...`;
- coverage generation;
- self-audit built binary against the repository;
- parse a generated JSON and SARIF report.

Workflow requirements:

- `permissions: contents: read` unless a narrower explicit need appears;
- timeouts on every job;
- no secrets required;
- third-party actions pinned to immutable full commit SHAs, with comments indicating the release tag;
- dependency caching through the official setup action;
- no release or visibility-changing job.

## 10. Security regression corpus

Maintain a machine-generated or source-code-constructed corpus containing:

- `ESC [ 31 m`-style ANSI bytes;
- OSC title/clipboard-looking sequences;
- CR/LF/tab;
- bidi override and isolates;
- zero-width space/joiners;
- invalid UTF-8;
- Windows reserved names and forbidden characters;
- leading dash and Git-option-looking names;
- percent-encoded and URI-delimiter characters;
- composed/decomposed Korean names;
- case collision groups;
- trailing period/space.
- duplicate and mixed-case Git repository-routing variables;
- multiline, invalid-UTF-8, control-byte, and oversized Git diagnostics.

Do not require the host filesystem to materialize these names. Feed them through stdin0 or pure APIs.

## 11. Manual release smoke checklist

Before a release:

1. Build the binary from a clean checkout.
2. Run `scan` on its own repository.
3. Run staged mode after adding a temporary safe file, then restore without destructive commands.
4. Run tree mode on `HEAD`.
5. Pipe a hostile stdin0 corpus into text, JSON, and SARIF.
6. Confirm report safety visually and with byte-level assertions.
7. Confirm exit codes for clean, warning, error, and operational failure.
8. Confirm README commands match actual behavior.
9. Confirm the worktree is clean and `--version` prints the intended release.

## 12. Release verification record

- toolchain versions;
- exact verification commands;
- pass/fail results;
- core coverage percentage;
- benchmark snapshot;
- CI workflow and run URLs;
- known platform limitations;
- remaining warnings or deferred tests;
- full audited commit SHA.
