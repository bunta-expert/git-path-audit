# Architecture — Git Path Audit v0.0.1

## 1. Architectural goals

The design optimizes for:

- raw path fidelity;
- hostile-input safety;
- deterministic diagnostics;
- testability without creating impossible host filenames;
- clear separation between Git acquisition, rule logic, and presentation;
- a small, auditable dependency surface;
- future extension without pretending to emulate every filesystem.

## 2. Proposed package layout

```text
cmd/git-path-audit/
  main.go                 thin process entry point

internal/app/
  command.go              CLI parsing and orchestration
  exit.go                 finding/operational exit policy

internal/source/
  source.go               Source interface and metadata
  git.go                  safe Git command runner
  index.go                repository-wide git ls-files -z
  staged.go               repository-wide git diff --cached ... -z
  tree.go                 repository-wide git ls-tree -r -z --full-tree --name-only
  stdin0.go               raw NUL-delimited stdin

internal/pathmodel/
  path.go                 immutable raw path model
  split.go                structural '/' components
  display.go              hostile-safe rendering
  uri.go                  percent-encoded SARIF URI

internal/audit/
  analyzer.go             rule execution and aggregation
  finding.go              finding model
  collision.go            deterministic grouped-key engine
  sort.go                 canonical ordering

internal/rules/
  catalog.go              shared metadata
  structure.go
  unicode.go
  case.go
  windows.go
  controls.go

internal/report/
  reporter.go             Reporter interface
  text.go
  json.go
  sarif.go

internal/version/
  version.go              default and linker-overridden metadata

testdata/
  golden/
  corpora/
  repos/

docs/
  decisions/
  audit/
```

Package names may be refined during implementation, but dependency direction must remain one-way from command/orchestration toward pure core packages. Reporters must not reimplement rule logic.

## 3. Data flow

```text
CLI options
   │
   ▼
Source adapter ── raw NUL records ──► Path collector/deduplicator
                                         │
                                         ▼
                                  Immutable raw Path set
                                         │
                    ┌────────────────────┴────────────────────┐
                    ▼                                         ▼
              Local rules                              Set-wide keys
         (bytes/components)                    (normalization/case/windows)
                    │                                         │
                    └────────────────────┬────────────────────┘
                                         ▼
                              Findings + rule catalog
                                         │
                              deterministic sort/group
                                         │
                    ┌────────────────────┼────────────────────┐
                    ▼                    ▼                    ▼
                  Text                  JSON                SARIF
```

## 4. Raw path model

A path must preserve original bytes exactly.

Conceptual shape:

```go
type Path struct {
    Raw []byte
}
```

Implementation requirements:

- construct an owned copy of source bytes;
- expose raw identity through immutable/read-only APIs;
- split only on ASCII byte `/`;
- cache derived values only when doing so cannot lose identity;
- allow Go `string` as an internal map key because it preserves arbitrary bytes, but never confuse it with valid UTF-8;
- use `utf8.Valid` before normalization, code-point iteration, or a convenience JSON `path` field;
- deduplicate exact raw paths before global analysis.

Do not call `filepath.Clean`, `filepath.FromSlash`, `filepath.Abs`, or host filesystem normalization on audited names. Those APIs can reinterpret hostile Git bytes according to the current OS.

## 5. Source abstraction

Conceptual interface:

```go
type Source interface {
    Kind() string
    Read(ctx context.Context, emit func([]byte) error) error
}
```

The implementation may return a slice instead, but source parsing and analyzer logic must stay separate.

### 5.1 Repository scope invariant

For a selected repository or worktree, every Git-backed source scans the
entire selected repository and emits repository-top-relative raw paths. The
repository argument may be the repository root or any same-filesystem
descendant of the selected worktree; the resulting raw path set is identical.
A path above the supplied descendant remains in scope, while a path below it
retains its repository-root prefix instead of becoming descendant-relative.

Repository or user `diff.relative` configuration cannot narrow staged scope or
rewrite staged names. No subtree scan mode exists in v0.0.1. Git's ordinary
ancestor discovery is still subject to mount boundaries, so a caller must pass
the repository root when discovery cannot cross one. `--stdin0` is independent
of repository discovery and is unchanged.

The invariant is implemented with Git's own scope and output controls rather
than by parsing a repository root, changing the runner's `-C` argument, walking
the worktree, or rewriting returned paths. The decision and command-specific
rationale are recorded in
[ADR 0004](decisions/0004-make-git-backed-scans-repository-wide.md).

### 5.2 Git runner

- require Git 2.45 or newer for Git-backed modes;
- use `exec.CommandContext` or equivalent;
- never concatenate a shell command;
- keep repository path and revision as distinct arguments;
- invoke Git with the exact global prefix
  `git --no-lazy-fetch --no-optional-locks -C <repo> -c core.fsmonitor=false ...`;
- build a child-only environment that makes `<repo>` authoritative, following
  [ADR 0003](decisions/0003-isolate-repository-local-git-environment.md);
- use `--` where the Git subcommand supports pathspec termination;
- capture stderr with a bounded, safe operational message;
- when execution fails with empty stderr, preserve the underlying process error
  with `%w` so a missing Git executable remains actionable;
- when the context is canceled or expires, preserve the exact context error for
  `errors.Is` whether or not Git wrote stderr;
- never print raw Git stderr containing hostile path bytes without safe encoding;
- do not globally mutate Git configuration.

#### Child environment isolation

Git 2.45 and current Git define this canonical repository-local set, all of
which is removed before starting a child:

```text
GIT_ALTERNATE_OBJECT_DIRECTORIES
GIT_CONFIG
GIT_CONFIG_PARAMETERS
GIT_CONFIG_COUNT
GIT_OBJECT_DIRECTORY
GIT_DIR
GIT_WORK_TREE
GIT_IMPLICIT_WORK_TREE
GIT_GRAFT_FILE
GIT_INDEX_FILE
GIT_NO_REPLACE_OBJECTS
GIT_REPLACE_REF_BASE
GIT_PREFIX
GIT_SHALLOW_FILE
GIT_COMMON_DIR
```

Four additional application-specific entries are removed because they can
alter ref views or discovery, or represent unsupported receive-hook state:

```text
GIT_NAMESPACE
GIT_CEILING_DIRECTORIES
GIT_DISCOVERY_ACROSS_FILESYSTEM
GIT_QUARANTINE_PATH
```

Four pathspec-control entries are also removed because index and staged modes
use the explicit `:(top)` pathspec to establish repository-wide scope:

```text
GIT_LITERAL_PATHSPECS
GIT_GLOB_PATHSPECS
GIT_NOGLOB_PATHSPECS
GIT_ICASE_PATHSPECS
```

An inherited value must not disable pathspec magic or otherwise reinterpret
the fixed pathspec. These four names are removed with the same case-insensitive,
all-duplicates rule as the repository-routing names.

Every name beginning with `GIT_CONFIG_KEY_` or `GIT_CONFIG_VALUE_` is removed
without parsing the untrusted `GIT_CONFIG_COUNT`. Matching is case-insensitive
for Windows correctness and removes every duplicate or mixed-case variant.
Inherited `GIT_NO_LAZY_FETCH` and `GIT_OPTIONAL_LOCKS` entries are removed by
the same rule before exactly one `GIT_NO_LAZY_FETCH=1` and one
`GIT_OPTIONAL_LOCKS=0` are appended.

The helper allocates a fresh slice, preserves every unrelated entry byte for
byte and in its original order, and never calls a process-global environment
mutator. `PATH` and other process essentials therefore survive, the input slice
does not change, and concurrent callers cannot alter their parent environment.
This is targeted repository-routing isolation, not a sandbox for an otherwise
hostile process environment.

Removing `GIT_DIR`, `GIT_COMMON_DIR`, `GIT_WORK_TREE`, and `GIT_INDEX_FILE`
allows Git to discover ordinary repositories, bare repositories, and linked
worktree gitfiles from `-C <repo>` without inherited relocation. Removing
ceiling and cross-filesystem controls restores Git's default discovery rules;
when a supplied subdirectory is separated from its repository root by a mount
boundary, the caller must pass the repository root. Once discovered from a
same-filesystem descendant, the Git-backed source remains repository-wide and
returns repository-top-relative names; the descendant is never a subtree
selection.

Receive-pack quarantine is intentionally unsupported in v0.0.1. Git exposes
quarantined objects by relocating `GIT_OBJECT_DIRECTORY` and
`GIT_ALTERNATE_OBJECT_DIRECTORIES` and marking the process with
`GIT_QUARANTINE_PATH`; all three are removed. An object that exists only in
quarantine therefore produces an operational source failure. Callers can run
after promotion or provide already-derived paths through `--stdin0`.

The child-only `core.fsmonitor=false` override prevents index operations from
executing a repository-configured fsmonitor hook. The global
`--no-optional-locks` and `--no-lazy-fetch` options establish the process
contract; `GIT_OPTIONAL_LOCKS=0` and `GIT_NO_LAZY_FETCH=1` remain as defense in
depth. Git 2.45 is the minimum version that recognizes `--no-lazy-fetch`, so an
older Git fails closed instead of silently fetching missing promisor objects.
These controls apply centrally to every Git child; they do not write repository
or user configuration. The stdin0 source never invokes Git.

#### Git execution errors

The runner inspects `ctx.Err()` after a failed `cmd.Run`. Cancellation and
deadline failures use a small wrapping error whose `Unwrap` path exposes the
exact `context.Canceled` or `context.DeadlineExceeded` value. A bounded Git
diagnostic is retained when present, but presentation encoding collapses unsafe
bytes and line breaks so the CLI writes one physical stderr line, no stdout
report, and exits `2`. Missing-executable failures continue to wrap
`*exec.Error`; ordinary Git exits retain their actionable bounded diagnostic.

### 5.3 Index source

The exact plumbing, including the central runner arguments, is:

```text
git --no-lazy-fetch --no-optional-locks -C <repo> -c core.fsmonitor=false ls-files -z --cached --full-name -- ':(top)'
```

`:(top)` makes selection begin at the worktree root even when `-C <repo>` names
a descendant. `--full-name` independently forces each selected name to be
emitted relative to the project top. Both are required: scope and output basis
must not inherit the caller's descendant. `-z` returns verbatim name bytes
terminated by NUL, without Git's pathname quoting. Include tracked submodule
entries as path names and ignore untracked files.

### 5.4 Staged source

Use a metadata-only NUL-delimited cached diff that returns current paths for
staged additions and modifications, excluding deleted paths. Rename/copy
similarity detection must remain disabled because it reads blobs; with
`--no-renames`, a rename or copy destination is represented as an addition and
therefore remains in the logical A/C/M/R destination source contract. Handle an
unborn `HEAD` explicitly and test it.

The implementation uses:

```text
git --no-lazy-fetch --no-optional-locks -C <repo> -c core.fsmonitor=false diff --cached --name-only -z --no-renames --no-ext-diff --no-textconv --diff-filter=AM --ignore-submodules=none --no-relative -- ':(top)'
```

`--ignore-submodules=none` prevents repository configuration from hiding a
modified gitlink. The result is parsed as a plain NUL-delimited path stream.
Git's cached diff behavior supplies staged additions for an unborn `HEAD`.
`--no-ext-diff` and `--no-textconv` make the metadata-only boundary explicit
even when repository diff-driver configuration is hostile. `--no-relative`
explicitly counteracts repository or user `diff.relative` configuration and
forces repository-top-relative names; `:(top)` independently selects from the
repository root. The final `--` terminates options before that fixed pathspec.
With `--name-only -z`, the selected names remain raw NUL-delimited bytes.

### 5.5 Tree source

Resolve the user-supplied revision to an object ID before calling `ls-tree`, so a revision beginning with `-` cannot be interpreted as an option. Conceptually:

```text
git --no-lazy-fetch --no-optional-locks -C <repo> -c core.fsmonitor=false rev-parse --verify --end-of-options <revision>^{tree}
git --no-lazy-fetch --no-optional-locks -C <repo> -c core.fsmonitor=false ls-tree -r -z --full-tree --name-only <resolved-object-id>
```

Pass `<revision>^{tree}` as one argument, never as shell text. Feed only the verified hexadecimal object ID to `ls-tree`. An invalid or ambiguous revision is an operational exit `2`.

`--full-tree` prevents the caller's descendant from limiting the listing and
implies full, repository-top-relative names. `-r` still recurses through the
selected root tree, and `-z` emits every name verbatim with a NUL terminator.
Tree mode therefore keeps its bare-repository support without root-path
parsing or a worktree walk.

Tree resolution intentionally honors ordinary replacement refs under
`refs/replace/` in the selected repository, matching Git's default object
semantics. The isolated environment prevents inherited
`GIT_NO_REPLACE_OBJECTS`, `GIT_REPLACE_REF_BASE`, or `GIT_NAMESPACE` values
from disabling replacements, selecting a different replacement base, or
changing the root ref view.

### 5.6 stdin0 source

Read arbitrary NUL-delimited records from stdin.

- Empty final stream is valid and scans zero paths.
- Each non-empty record is one path.
- Empty records are represented to the analyzer so `GPA002` can diagnose them, unless the parser cannot distinguish a terminal delimiter from a record; document and test the chosen contract.
- Do not use `bufio.Scanner` with its default token limit for unbounded path records. Use a reader or custom split with explicit, documented resource handling.
- A non-empty final record not terminated by NUL is accepted. An empty stream contains zero records; a NUL at the start or after another delimiter represents an empty record for GPA002.

## 6. Analyzer and rule APIs

Separate local rules from set-wide collision rules.

Possible interfaces:

```go
type LocalRule interface {
    Metadata() RuleMetadata
    Analyze(path Path) []Finding
}

type SetRule interface {
    Metadata() RuleMetadata
    Analyze(paths []Path) []Finding
}
```

Alternative function-based registration is acceptable if it preserves:

- one authoritative metadata catalog;
- pure, focused tests;
- explicit ordering;
- no reporter-specific logic;
- no hidden global state.

## 7. Collision engine

Collision detection should be generic over a named key function.

Algorithm:

1. Iterate unique raw paths.
2. Ask the key function whether the path is eligible and, if so, return a byte/string key plus details.
3. Group raw identities by key.
4. Discard groups with fewer than two distinct members.
5. Sort members by raw bytes.
6. Emit one finding per group with deterministic metadata.
7. Sort final findings using the product order.

Key functions must be explicit about valid UTF-8 requirements and component-wise behavior. Never use locale-sensitive casing.

Complexity target: O(total path bytes) expected time with O(total path bytes) memory.

## 8. Safe display encoder

The display encoder is a security boundary shared by text output and operational diagnostics.

Requirements:

- process raw bytes without assuming UTF-8;
- emit ordinary printable valid Unicode as UTF-8;
- escape invalid bytes as uppercase hex `\xNN`;
- escape C0/DEL, ESC, newline, carriage return, tab, Unicode C1 controls, and U+2028/U+2029 separators;
- escape bidi and selected invisible code points even when valid Unicode;
- escape a literal backslash as `\\` and a literal quote as `\"` so generated
  escape syntax and quoted fields cannot be forged;
- make trailing U+0020 visible when requested by a diagnostic;
- never emit terminal OSC/CSI sequences from input;
- never emit raw NUL;
- produce a quoted or otherwise clearly bounded path.

Add property/fuzz tests that the result is valid UTF-8 and contains none of the forbidden raw scalars/bytes.

## 9. Reporter architecture

Conceptual interface:

```go
type Reporter interface {
    Write(io.Writer, Report) error
}
```

`Report` is immutable after analysis and includes source kind, unique path count, sorted findings, rule catalog, and version metadata.

### Text

- concise header or findings-first layout;
- stable paths and rule IDs;
- one physical diagnostic record per logical line unless indentation is controlled by the reporter;
- no color when non-TTY, `--no-color`, `NO_COLOR`, JSON, or SARIF;
- summary with counts and exit implication.

### JSON

- dedicated DTOs rather than serializing internal structs accidentally;
- `schema_version: 1`;
- stable field shapes;
- `raw_path_base64` for every path reference;
- a non-empty catalog-derived `help_uri` for every finding, as recorded in
  [ADR 0002](decisions/0002-add-json-finding-help-uri.md);
- valid UTF-8 convenience field only when lossless;
- ASCII-only JSON escaping for non-ASCII scalars and every unsafe control byte,
  including DEL as `\u007F`;
- no HTML escaping requirement unless chosen deliberately and tested;
- no timestamp.

### SARIF

- dedicated minimal SARIF 2.1.0 DTOs;
- rule descriptors generated from the catalog;
- path URI encoder percent-encodes raw bytes and preserves `/` separators;
- related locations for collision members;
- base64 raw bytes in properties;
- deterministic location IDs and result order derived from sorted data, never random.

## 10. CLI parsing

The standard library is preferred. A third-party CLI framework requires an ADR explaining why it is worth the dependency.

Parsing responsibilities:

- default to `scan` when the first argument is not a known subcommand;
- reject mutually exclusive source flags;
- reject repository argument with `--stdin0`;
- validate format values;
- keep report stdout clean;
- provide useful help;
- return exit `1` for errors and for warnings under `--strict`, while note-only
  reports remain exit `0`;
- return errors to `main`, where process exit occurs exactly once.

Avoid `os.Exit` in library code so behavior is testable.

## 11. Error model

Distinguish:

- **findings**: successful analysis results, exit 0/1;
- **usage errors**: invalid flags/combinations, exit 2;
- **source errors**: Git failure, invalid revision, unreadable stdin, exit 2;
- **report errors**: serialization/write failure, exit 2;
- **programming errors**: should be prevented by tests; do not recover broadly in a way that hides corruption. A narrow top-level panic guard is optional only if it emits a safe generic error and remains testable.

Do not turn a Git failure into “zero findings”. Preserve the original execution
error when Git writes no stderr; otherwise retain the bounded, safely encoded
Git diagnostic.

## 12. Determinism contract

Determinism includes:

- raw path deduplication;
- explicit sorting of paths, groups, findings, rule descriptors, and related locations;
- stable JSON/SARIF DTO construction;
- no timestamps or absolute paths;
- no host path separator conversion;
- no locale/environment-dependent messages;
- color disabled for machine output;
- tests that permute the same input and compare bytes.

The pinned Unicode dependency and table version are part of the behavior.
v0.0.1 freezes normalization and full case folding to Unicode 15.0.0 as
recorded in [ADR 0001](decisions/0001-freeze-unicode-15.md). Dependency
upgrades that can change normalization/case results require a changelog
mention, regression review, and a superseding ADR.

## 13. Security model

Threats:

- repository path names designed to execute shell fragments;
- ANSI/OSC terminal injection;
- newline diagnostic forgery;
- bidi display deception;
- invalid UTF-8 crashes or lossy identity;
- huge path records or sets causing memory/CPU pressure;
- repeated hostile bytes or components causing amplified report output;
- revision strings interpreted as options;
- repository configuration executing a Git fsmonitor hook;
- partial-clone object access triggering a lazy fetch;
- inherited Git environment selecting another repository, index, object store,
  worktree, ref view, or discovery policy;
- inherited Git pathspec environment disabling or changing the fixed
  repository-top pathspec;
- receive-hook quarantine state exposing objects outside the explicit
  repository contract;
- similarity detection reading staged blob contents;
- Git stderr echoing hostile names;
- cancellation or deadline errors losing their programmatic identity;
- accidental path mutation.

Controls:

- no shell;
- NUL-delimited parsing;
- raw-byte model;
- shared safe display;
- argument separation and option terminators;
- child-only, case-insensitive repository-environment isolation with stable
  survivor order and no parent mutation;
- case-insensitive removal of every inherited Git pathspec-mode control;
- child-only Git configuration hardening, optional-lock suppression,
  lazy-fetch denial, and external-diff/textconv denial;
- context-identity preservation and bounded one-line diagnostics;
- deterministic, linear-ish algorithms with at most one local finding per path and rule;
- runtime read-only invariant;
- adversarial tests.

## 14. Dependencies and build

Expected runtime dependencies:

- Go standard library;
- `golang.org/x/text` for normalization and locale-independent Unicode case folding.

Go 1.25 is the minimum build version. Git-backed runtime modes require Git 2.45
or newer; stdin0 mode has no Git dependency.

Development-only tools should be pinned or invoked reproducibly. Do not require a globally installed linter for basic contribution unless CI and documentation provide a pinned path.

The binary must build without CGO for common targets where practical. Do not make CGO a requirement.

## 15. Architecture decision triggers

Create an ADR before:

- adding a runtime dependency beyond `x/text`;
- changing raw path identity or JSON/SARIF schema;
- adding automatic mutation/fix behavior;
- adding configuration/suppression semantics;
- claiming exact filesystem emulation;
- changing severity of an existing rule;
- changing minimum Go version;
- changing minimum Git version;
- changing the repository-local Git environment, replacement-ref, namespace,
  discovery, or quarantine contract recorded in
  [ADR 0003](decisions/0003-isolate-repository-local-git-environment.md);
- changing the repository-wide Git source scope or root-relative output
  contract recorded in
  [ADR 0004](decisions/0004-make-git-backed-scans-repository-wide.md);
- making output nondeterministic for presentation reasons.
