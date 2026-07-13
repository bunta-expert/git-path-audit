# ADR 0003: Isolate repository-local Git child environment

- Status: Accepted
- Date: 2026-07-12

## Context

Every Git-backed source accepts an explicit repository argument and invokes Git
with `-C <repository>`. `-C` changes Git's starting directory, but inherited
environment variables can still select a different Git directory, index,
worktree, object store, history view, or command configuration. This is common
inside Git hooks, where Git exports repository-local variables for child
commands. Git's hook documentation says those variables must be cleared before
operating on a different repository.

Repository-wide index and staged scans also use the fixed `:(top)` pathspec.
Git exposes four environment variables that can globally change pathspec
interpretation, including disabling pathspec magic entirely. Inherited values
must not turn that fixed scope control into a literal or otherwise change its
meaning.

Git 2.45 defines its repository-local set in `local_repo_env`. The set is
unchanged in current Git source. `git rev-parse --local-env-vars` exposes the
names, but running a preliminary Git command would itself cross the untrusted
child-environment boundary and is unnecessary for a versioned application
contract.

Primary references:

- [Git 2.45 repository-local environment table](https://github.com/git/git/blob/786a3e4b8d754d2b14b1208b98eeb0a554ef19a8/environment.c#L124-L144)
- [Git repository-local clearing contract](https://github.com/git/git/blob/786a3e4b8d754d2b14b1208b98eeb0a554ef19a8/environment.h#L20-L88)
- [`git rev-parse --local-env-vars`](https://git-scm.com/docs/git-rev-parse/2.45.0)
- [Git hook guidance for a foreign repository](https://git-scm.com/docs/githooks/2.45.0)
- [Command-scope configuration environment](https://git-scm.com/docs/git-config/2.45.0)
- [Git 2.45 pathspec environment controls](https://git-scm.com/docs/git/2.45.0)
- [Git namespace semantics](https://git-scm.com/docs/gitnamespaces/2.45.0)
- [Default replacement-ref semantics](https://git-scm.com/docs/git-replace/2.45.0)
- [Receive-pack quarantine](https://git-scm.com/docs/git-receive-pack/2.45.0)
- [Repository, bare, gitfile, and linked-worktree layout](https://git-scm.com/docs/gitrepository-layout/2.45.0)
- [Git for Windows environment-key comparison](https://github.com/git/git/blob/786a3e4b8d754d2b14b1208b98eeb0a554ef19a8/compat/mingw.c#L1375-L1465)

## Decision

### The repository argument is authoritative

Every Git-backed source uses one shared runner. Before starting each child, the
runner removes every inherited entry whose name equals one of the following
Git 2.45 repository-local names:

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

The runner also removes four application-specific routing or repository-context
variables:

```text
GIT_NAMESPACE
GIT_CEILING_DIRECTORIES
GIT_DISCOVERY_ACROSS_FILESYSTEM
GIT_QUARANTINE_PATH
```

`GIT_NAMESPACE` can define another logical ref view over one object store, so
v0.0.1 fixes scans to the selected repository's root ref view.
`GIT_CEILING_DIRECTORIES` and `GIT_DISCOVERY_ACROSS_FILESYSTEM` alter ancestor
repository discovery; removing them restores Git's default discovery policy.
`GIT_QUARANTINE_PATH` marks receive-pack-only state that is outside the v0.0.1
contract.

The runner additionally removes all instances of these pathspec-control names:

```text
GIT_LITERAL_PATHSPECS
GIT_GLOB_PATHSPECS
GIT_NOGLOB_PATHSPECS
GIT_ICASE_PATHSPECS
```

`GIT_LITERAL_PATHSPECS` can disable the magic in `:(top)`; the other controls
can add literal, glob, or case-insensitive semantics to every pathspec. All four
are hostile scope inputs for the application's fixed Git commands. Exact-name
matching is case-insensitive and removes every duplicate and mixed-case
variant, just like the repository-routing entries.

Git reads command-scope configuration from `GIT_CONFIG_COUNT` paired with
numbered `GIT_CONFIG_KEY_<n>` and `GIT_CONFIG_VALUE_<n>` entries. The runner
does not parse the inherited count. It removes every environment name beginning
with `GIT_CONFIG_KEY_` or `GIT_CONFIG_VALUE_`, including malformed or orphaned
companions.

All exact-name and prefix comparisons are case-insensitive. This removes all
duplicates and mixed-case variants before Windows can collapse environment
names with last-entry-wins behavior. Matching is applied consistently on every
host.

### Safe controls and survivor order

Inherited `GIT_NO_LAZY_FETCH` and `GIT_OPTIONAL_LOCKS` entries are removed along
with every case variant and duplicate. The runner appends exactly:

```text
GIT_NO_LAZY_FETCH=1
GIT_OPTIONAL_LOCKS=0
```

These values reinforce the global `--no-lazy-fetch` and `--no-optional-locks`
arguments and propagate the safety intent to Git subprocesses. Git-backed
modes continue to require Git 2.45 or newer; an older Git that does not
recognize the global lazy-fetch option fails closed.

Every unrelated environment entry, including `PATH`, is copied unchanged and
in its original relative order. The helper allocates a new slice and never
changes its input or calls a process-global environment mutator. The parent
environment therefore remains unchanged and concurrent scans cannot interfere
with one another. The policy is targeted repository-routing isolation, not a
sandbox for an otherwise hostile process environment.

### Replacement refs

Tree scans intentionally honor standard replacement refs under `refs/replace/`
in the selected repository, matching Git's default object semantics. Removing
`GIT_NO_REPLACE_OBJECTS`, `GIT_REPLACE_REF_BASE`, and `GIT_NAMESPACE` prevents
the parent environment from disabling replacements, selecting another
replacement base, or changing the root ref view. The runner does not pass
`--no-replace-objects`.

### Receive-pack quarantine

Git receive-pack makes unpromoted objects visible by setting
`GIT_OBJECT_DIRECTORY` to a quarantine directory,
`GIT_ALTERNATE_OBJECT_DIRECTORIES` to the normal object store, and
`GIT_QUARANTINE_PATH` as a marker. Those entries conflict with the rule that the
explicit repository supplies its object store and are removed.

Git-backed scans that require an object available only in quarantine are not
supported in v0.0.1 and fail as operational source errors. A caller can run the
scan after Git promotes the objects or provide already-derived NUL-delimited
paths through `--stdin0`. Future quarantine support requires a separate,
explicit, validated interface; unsafe inherited relocation variables will not
be retained for convenience.

### Repository layouts and errors

Ordinary repositories, bare repositories, and linked worktrees remain
supported. Git discovers a linked worktree's gitfile and `commondir` after
hostile inherited overrides are removed. Same-filesystem repository
subdirectories remain valid discovery starting points. Index, staged, and tree
scans are still repository-wide and emit repository-top-relative raw names;
the supplied descendant never selects a subtree. When a mount boundary
separates the supplied subdirectory from its repository root, the caller passes
the repository root rather than relying on inherited cross-filesystem
discovery. The scope decision is recorded separately in
[ADR 0004](0004-make-git-backed-scans-repository-wide.md).

The shared runner also preserves failure identity. If `cmd.Run` fails after its
context is canceled or expires, the returned error unwraps to the exact
`context.Canceled` or `context.DeadlineExceeded` value. A bounded Git diagnostic
is retained when present, then safely encoded into one physical CLI stderr
line. The CLI emits no partial report and exits `2`. Missing executables remain
discoverable as `*exec.Error`, and ordinary Git failures retain an actionable
bounded diagnostic.

`--stdin0` does not construct a Git runner and remains independent from Git,
Git versions, and every Git environment variable.

## Consequences

- An explicit repository cannot be silently replaced by hook or shell state
  pointing at another repository, index, worktree, object store, or ref view.
- Inherited pathspec-mode controls cannot narrow, disable, or reinterpret the
  application's fixed repository-top pathspec.
- Index, staged, and tree sources share one auditable policy, including future
  calls added through the central runner.
- User-wide and unrelated process environment remains available; environment
  isolation does not replace ordinary trust in `PATH` and the selected Git
  executable.
- Namespaced repository views, cross-mount ancestor discovery, and unpromoted
  receive-pack quarantine objects require the explicit alternatives described
  above.
- Tests must cover the complete environment table, companion prefixes, all four
  pathspec controls, mixed-case duplicates, survivor order, parent immutability,
  ordinary/bare/linked-worktree layouts, local replacement refs, quarantine
  failure, and context identity with and without Git stderr.
