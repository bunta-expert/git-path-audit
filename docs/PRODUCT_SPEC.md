# Product Specification — Git Path Audit v0.0.1

## 1. Product definition

`git-path-audit` is a read-only command-line auditor for path names stored in Git. It identifies names that can collide, change interpretation, mislead reviewers, or fail to check out across common Windows, macOS, and Linux development environments.

Primary promise:

> Find Git-tracked paths that are unsafe or ambiguous across platforms before another developer discovers the problem during clone, checkout, build, or review.

The installed executable is named `git-path-audit`, which also allows Git-style invocation as `git path-audit` when it is on `PATH`.

## 2. Target users

- maintainers of cross-platform open-source repositories;
- teams with mixed Windows, macOS, and Linux development environments;
- monorepo and CI maintainers;
- projects containing non-ASCII path names, including Korean Hangul;
- security reviewers concerned about hidden or bidirectional characters in file names.

## 3. Core user stories

1. As a maintainer, I can audit every tracked path in the current Git index.
2. As a contributor, I can audit only staged paths before committing.
3. As a reviewer or CI job, I can audit a named Git tree/revision without trusting working-tree traversal.
4. As a test harness, I can feed arbitrary NUL-delimited raw paths through stdin, including names the host OS cannot create.
5. As a human, I receive readable diagnostics that cannot inject terminal controls or fake extra lines.
6. As a CI system, I receive deterministic JSON or SARIF and a meaningful exit code.
7. As a user, I am assured the tool never renames or modifies repository files.
8. As a contributor working in a repository subdirectory, I can run any
   Git-backed scan without silently narrowing the audit to that subtree.

## 4. MVP command contract

### 4.1 Primary command

```text
git-path-audit scan [repository] [flags]
```

`scan` is the default command, so this is equivalent:

```text
git-path-audit [repository] [flags]
```

The repository defaults to `.`.

### 4.2 Sources

Exactly one source mode is active.

| Mode | Invocation | Meaning |
|---|---|---|
| Index | default | All tracked paths in the selected repository's index |
| Staged | `--staged` | Repository-wide destination/current paths from staged added, copied, modified, or renamed entries; deleted paths are excluded |
| Tree | `--tree <revision>` | All recursive paths from the named Git tree-ish |
| stdin0 | `--stdin0` | NUL-delimited raw paths from standard input; no repository argument |

Source flags are mutually exclusive. Invalid combinations exit `2`.

For index, staged, and tree modes, the repository argument may name the selected
worktree's root or any descendant that Git can discover on the same filesystem.
The scan scope is always the complete selected repository or tree, and every
raw path is emitted relative to the repository root. A descendant is a
repository selector, not a subtree selector; v0.0.1 provides no subtree mode.
Given unchanged repository state and options, root and descendant invocations
must yield the same raw path records, findings, exit code, and deterministic
JSON or SARIF report.

For example, the following commands select the same repository-wide index:

```text
git-path-audit scan /work/project
git-path-audit scan /work/project/packages/widget
```

Both invocations report root-level paths, and a path below the descendant is
named `packages/widget/file.go`, never `file.go` or a path containing `../`.
Staged acquisition must override repository and user `diff.relative`
configuration so it cannot exclude changes outside the descendant or rewrite
their names. Index and tree acquisition must likewise force repository-top
scope and repository-root-relative names.

Git-backed modes must invoke metadata-only Git plumbing with NUL-delimited
output and without a shell. They must not traverse the working directory as
the source of truth. Child Git processes must disable repository fsmonitor
hooks, optional locks, content-based rename/copy similarity detection, external
diff/textconv helpers, and lazy object fetching. Missing objects in a partial
clone are an offline source failure, not permission to contact a remote.
Git-backed modes require Git 2.45 or newer. Every Git child receives the global
prefix
`--no-lazy-fetch --no-optional-locks -C <repository> -c core.fsmonitor=false`,
plus hardened `GIT_NO_LAZY_FETCH=1` and
`GIT_OPTIONAL_LOCKS=0` environment values. Git versions that do not recognize
the global lazy-fetch option fail closed.

The explicit repository argument is authoritative. Before each Git child is
started, the program removes every inherited entry whose name matches one of
Git's repository-local variables, case-insensitively:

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

The same policy removes the application-specific routing/context variables
`GIT_NAMESPACE`, `GIT_CEILING_DIRECTORIES`,
`GIT_DISCOVERY_ACROSS_FILESYSTEM`, and `GIT_QUARANTINE_PATH`, plus every name
beginning case-insensitively with `GIT_CONFIG_KEY_` or
`GIT_CONFIG_VALUE_`. It also removes the pathspec-interpretation controls
`GIT_LITERAL_PATHSPECS`, `GIT_GLOB_PATHSPECS`, `GIT_NOGLOB_PATHSPECS`, and
`GIT_ICASE_PATHSPECS`, so inherited state cannot disable or reinterpret the
fixed repository-top pathspec. All duplicates and mixed-case variants are
removed.
Inherited `GIT_NO_LAZY_FETCH` and `GIT_OPTIONAL_LOCKS` entries are also removed
before the two safe values are appended exactly once. Other entries, including
`PATH`, survive unchanged and in stable order. The input environment and parent
process environment are not mutated.

Tree scans use the root ref namespace and intentionally honor ordinary
`refs/replace/` replacements stored in the selected repository. Inherited
replacement controls cannot disable or redirect them. Git-backed scans do not
support objects available only through a receive-hook quarantine; such access
fails as an operational source error rather than preserving unsafe object-store
relocation variables. Repository discovery from a descendant follows Git's
default single-filesystem rule; callers with a mount boundary should pass the
worktree root. The complete rationale is recorded in
[ADR 0003](decisions/0003-isolate-repository-local-git-environment.md) and
[ADR 0004](decisions/0004-make-git-backed-scans-repository-wide.md).

`--stdin0` remains independent from Git, its version, repository discovery, and
all Git environment handling. It consumes the supplied raw path records
unchanged by the Git-backed repository-scope contract.

### 4.3 Report format

```text
--format text|json|sarif
```

Default: `text`.

- `text`: concise human diagnostics and summary.
- `json`: deterministic schema-versioned report with lossless raw-path representation.
- `sarif`: SARIF 2.1.0 JSON suitable for code-scanning ingestion.

All report payloads go to stdout. Operational errors go to stderr.
If a Git child is canceled or exceeds its deadline, the source error preserves
the exact `context.Canceled` or `context.DeadlineExceeded` identity for
programmatic inspection. The CLI emits no partial report, exits `2`, and writes
at most one bounded, safely encoded logical line to stderr, whether or not Git
produced a diagnostic.

### 4.4 Strict mode

```text
--strict
```

Without strict mode, warnings do not make the process fail. With strict mode,
any warning or error finding exits `1`. Note-only reports exit `0` in both
modes.

### 4.5 Color

Text output may use color only when stdout is an interactive terminal. Support `--no-color`; also honor the conventional `NO_COLOR` environment variable. Machine formats never contain ANSI sequences.

### 4.6 Version and help

```text
git-path-audit version
git-path-audit --version
git-path-audit help
git-path-audit --help
```

The release reports `0.0.1` by default. Build-time linker flags may override
version, commit, and build date, but product reports must not include build date
unless the user explicitly asks for version metadata.

## 5. Exit codes

| Code | Meaning |
|---:|---|
| `0` | Scan completed and no error finding exists; warnings are permitted unless strict mode is active |
| `1` | Scan completed and error findings exist, or strict mode promoted warnings |
| `2` | Invalid arguments, Git/source failure, malformed source stream, reporter failure, or internal operational failure |

The same input and options must produce the same findings and exit code on every supported host, except where a documented source operation itself is unavailable.

## 6. Finding model

Every finding contains at least:

- stable `rule_id`;
- severity: `error`, `warning`, or `note`;
- short title;
- explanatory message;
- primary raw path represented losslessly;
- safe display path;
- zero or more related paths for collisions;
- optional component index and code-point/byte detail;
- help text or documentation URI derived from the local rule catalog.

Collision findings represent a group, not an arbitrary pair. A three-way collision produces one deterministic finding with one primary and sorted related paths.

## 7. JSON contract

Top-level shape, subject to additive fields before 1.0:

```json
{
  "schema_version": 1,
  "tool": {
    "name": "git-path-audit",
    "version": "0.0.1"
  },
  "source": {
    "kind": "index"
  },
  "summary": {
    "paths_scanned": 0,
    "errors": 0,
    "warnings": 0,
    "notes": 0
  },
  "findings": []
}
```

Path objects must include `raw_path_base64`. A valid UTF-8 `path` field may be
included for convenience; it must be omitted or null when decoding would be
lossy. `display_path` is always safe for presentation but is not a lossless
identity. JSON and SARIF must escape DEL and every other unsafe control byte;
machine output never contains a raw DEL byte.

Each JSON finding includes a non-empty `help_uri` derived from the local rule
catalog. This is an additive schema-version 1 field under the pre-1.0 contract,
as recorded in [ADR 0002](decisions/0002-add-json-finding-help-uri.md).

No timestamps, absolute repository paths, random identifiers, or unstable ordering appear in JSON.

## 8. SARIF contract

- SARIF version `2.1.0`.
- One run with tool driver name `git-path-audit`.
- Every emitted rule has a rule descriptor.
- `error` maps to SARIF `error`; `warning` maps to `warning`; `note` maps to `note`.
- Artifact URIs are relative and percent-encode raw bytes safely while preserving `/` as the Git path separator.
- Collision peers appear as `relatedLocations`.
- Lossless raw bytes appear in result properties as base64.
- Output is deterministic and valid JSON.

## 9. Functional MVP requirements

The release implements every rule marked MVP in `RULE_CATALOG.md`, including:

- invalid UTF-8 detection;
- invalid relative Git path structure for stdin0 input;
- NFC deviation warning;
- NFC/NFD normalization collision detection;
- ASCII case-insensitive collision detection;
- non-ASCII Unicode full-case-fold collision warning;
- Windows forbidden characters;
- Windows ASCII control characters;
- Windows reserved device names, including superscript variants;
- Windows trailing period/space;
- Windows canonical collisions caused by trimming and ASCII case behavior;
- bidi control warning;
- selected invisible format-character warning.

## 10. Non-functional requirements

### Safety

- Read-only operation.
- No shell command construction.
- No file-content reads.
- No runtime network.
- Hostile path bytes never reach terminal output unescaped.
- No panic for malformed or adversarial input.
- At most one finding per path-local rule and path; repeated matching bytes,
  scalars, or components are summarized with bounded aggregate detail.

### Determinism

- Findings and collision groups have a documented stable sort order.
- Machine reports exclude nondeterministic metadata.
- Map iteration order never influences output.
- Unicode normalization and full case folding are frozen to Unicode 15.0.0 for
  v0.0.1 across supported Go compiler versions.

### Performance

- Target: audit 100,000 paths on a normal developer machine without pathological delay or excessive allocations.
- O(total path bytes) storage is acceptable for global collision detection.
- Sources should stream path records into the collector rather than rely on line-oriented scanners with small token limits.

### Portability

- Build and test on current GitHub-hosted macOS, Ubuntu, and Windows runners.
- Go module minimum version is documented in `go.mod`.
- Git-backed modes require Git 2.45 or newer; `--stdin0` has no Git dependency.
- Output uses `/` as the Git path separator on every host.

## 11. Explicit non-goals for v0.0.1

- automatic rename or fix mode;
- scanning untracked files by default;
- reading or analyzing file contents;
- exact emulation of APFS, HFS+, NTFS, FAT, SMB, or every locale/case table;
- exact Git `core.protectHFS` or `core.protectNTFS` 8.3 alias behavior;
- whole-path or component length blocking;
- fuzzy homoglyph/confusable detection;
- repository configuration/allowlist file;
- baseline suppression;
- package-manager publication;
- GitHub release creation;
- subtree-limited Git-backed scans (a descendant selects the complete
  repository);
- receive-hook scans that require unpromoted quarantine objects;
- inherited Git ref-namespace or cross-filesystem discovery semantics;
- server, GUI, telemetry, or network service.

Limitations must be visible in README. The tool reports a conservative portability model, not a proof that checkout succeeds on every filesystem.

## 12. Representative acceptance examples

### Korean normalization collision

Two Git paths that render similarly but use composed and decomposed Hangul must produce `GPA102`:

```text
docs/한글.md
docs/한글.md
```

### ASCII case collision

```text
src/Foo.ts
src/foo.ts
```

Must produce `GPA103` as an error.

### Windows reserved name

```text
assets/CON.txt
logs/LPT¹.csv
```

Each must produce `GPA203`.

### Windows trailing character

A component ending in U+0020 or `.` must produce `GPA204`, with the unsafe suffix visibly escaped.

### Bidi control

A path containing U+202E must produce `GPA105`. Text output must show the code point escape, not apply its bidirectional effect.

### Invalid bytes

A stdin0 path containing invalid UTF-8 must produce `GPA001`; JSON must preserve the original bytes in base64 and remain valid UTF-8 JSON.

### Repository-wide descendant scans

Given a repository whose root index contains `RootCase.txt`, `rootcase.txt`, and
`nested/anchor.txt`, index scans invoked at the worktree root and at `nested/`
must both scan all three repository-root-relative paths and produce the same
`GPA103` finding. A tree scan of the corresponding tree must satisfy the same
root/descendant equivalence.

After both root-level collision paths are changed in the index, staged scans
from the root and `nested/` must produce the same `GPA103` finding even when
`diff.relative=true` is configured at repository or user scope. Their JSON and
SARIF outputs must remain byte-for-byte deterministic for equivalent options.
No emitted Git-backed path may be descendant-relative or contain `../`.

## 13. Normative references

Implementation decisions should be checked against primary documentation:

- Git `git-config`: `core.precomposeUnicode`, `core.protectHFS`, and `core.protectNTFS`.
- Git `git-ls-files`, `git-diff`, and `git-ls-tree` NUL-delimited output.
- Git `git-rev-parse --local-env-vars`, hook environment guidance, namespace,
  worktree, replacement-ref, and receive-pack quarantine documentation, as
  applied by [ADR 0003](decisions/0003-isolate-repository-local-git-environment.md).
- Git repository-top pathspec, `git-ls-files --full-name`,
  `git-diff --no-relative`, and `git-ls-tree --full-tree` behavior, as applied
  by [ADR 0004](decisions/0004-make-git-backed-scans-repository-wide.md).
- Microsoft “Naming Files, Paths, and Namespaces”.
- Unicode Standard Annex #15, “Unicode Normalization Forms”.
- Unicode Technical Standard #39, “Unicode Security Mechanisms”.
- OASIS SARIF 2.1.0 specification.

References define inputs and risks; this MVP intentionally implements the bounded model documented above rather than claiming full filesystem equivalence.
