# ADR 0004: Make Git-backed scans repository-wide

- Status: Accepted
- Date: 2026-07-12

## Context

The repository argument can name a selected worktree's root or a
same-filesystem descendant. Git's default behavior does not give all three
path-listing commands the product's intended scope from a descendant:

- `git ls-files` limits and rewrites names relative to the current directory;
- `git ls-tree` limits its listing to the current directory and emits relative
  names;
- `git diff` can omit paths above the current directory and rewrite names when
  repository or user configuration sets `diff.relative=true`.

As a result, the same repository could produce different path counts, findings,
and exit codes depending only on which directory the caller supplied. A
root-level portability collision could be silently absent from a nested scan.
That violates the product contract: the repository, not the discovery starting
directory, is the unit of analysis.

Primary references:

- [Git 2.45 `git-ls-files` options](https://git-scm.com/docs/git-ls-files/2.45.0)
- [Git 2.45 `git-diff` options and `diff.relative`](https://git-scm.com/docs/git-diff/2.45.0)
- [Git 2.45 `git-ls-tree` options](https://git-scm.com/docs/git-ls-tree/2.45.0)
- [Git 2.45 `top` pathspec magic](https://git-scm.com/docs/gitglossary/2.45.0)
- [Git 2.45 pathspec environment controls](https://git-scm.com/docs/git/2.45.0)
- [Git 2.45 pathspec parsing and `top` prefix reset](https://github.com/git/git/blob/786a3e4b8d754d2b14b1208b98eeb0a554ef19a8/pathspec.c#L429-L486)
- [Git 2.45 empty pathspec-remainder matching](https://github.com/git/git/blob/786a3e4b8d754d2b14b1208b98eeb0a554ef19a8/dir.c#L336-L383)
- [Git 2.45 `--no-relative` option parsing](https://github.com/git/git/blob/786a3e4b8d754d2b14b1208b98eeb0a554ef19a8/diff.c#L5455-L5463)
- [Git 2.45 `ls-tree --full-tree` option handling](https://github.com/git/git/blob/786a3e4b8d754d2b14b1208b98eeb0a554ef19a8/builtin/ls-tree.c#L332-L416)
- [Git 2.45 pathspec environment parsing](https://github.com/git/git/blob/786a3e4b8d754d2b14b1208b98eeb0a554ef19a8/pathspec.c#L256-L322)

## Decision

### One repository-wide invariant

For a selected repository or worktree, index, staged, and tree modes scan the
entire selected repository and emit repository-top-relative raw paths,
regardless of whether the repository argument is its root or a same-filesystem
descendant. Repository or user `diff.relative` configuration cannot narrow or
rewrite staged output. No subtree scan mode exists in v0.0.1.

Git remains responsible for repository discovery. A mount boundary can prevent
ancestor discovery, in which case the caller passes the repository root.
`--stdin0` has no repository scope and is unchanged.

### Exact index command

After the shared hardened prefix, index mode uses this exact argument order:

```text
git --no-lazy-fetch --no-optional-locks -C <repo> -c core.fsmonitor=false ls-files -z --cached --full-name -- ':(top)'
```

The two scope controls have separate jobs. `:(top)` matches from the worktree
root even when `-C <repo>` starts inside a descendant, so entries above that
descendant remain selected. `--full-name` forces the selected names to be
emitted relative to the project top rather than the current directory. The
`--` option terminator keeps the fixed pathspec out of option parsing.

### Exact staged command

After the shared hardened prefix, staged mode uses this exact argument order:

```text
git --no-lazy-fetch --no-optional-locks -C <repo> -c core.fsmonitor=false diff --cached --name-only -z --no-renames --no-ext-diff --no-textconv --diff-filter=AM --ignore-submodules=none --no-relative -- ':(top)'
```

`--no-relative` explicitly counteracts both `diff.relative` configuration and
any prior relative mode, preventing scope reduction and descendant-relative
output. `:(top)` independently selects from the repository root. Keeping both
controls makes the repository-wide selection and root-relative output explicit
under repository and user configuration.

The existing metadata-only controls remain unchanged: rename/copy similarity
is disabled, external diff and text conversion are disabled, deleted paths are
excluded by `--diff-filter=AM`, and repository settings cannot hide a modified
gitlink. An unborn `HEAD` continues to use Git's documented `diff --cached`
behavior and returns all staged additions.

### Exact tree command

Tree mode first resolves the revision exactly as before, then lists the verified
tree object with this argument order:

```text
git --no-lazy-fetch --no-optional-locks -C <repo> -c core.fsmonitor=false rev-parse --verify --end-of-options <revision>^{tree}
git --no-lazy-fetch --no-optional-locks -C <repo> -c core.fsmonitor=false ls-tree -r -z --full-tree --name-only <resolved-object-id>
```

`--full-tree` tells Git not to limit the listing to the current directory and
implies full, repository-top-relative names. Passing only the verified
hexadecimal object ID preserves option safety. Tree mode continues to work in a
bare repository and to honor the selected repository's replacement refs.

### Raw output and hardened boundaries

Every listing remains NUL-delimited. In these command forms, `-z` emits pathname
bytes verbatim instead of applying Git's pathname quoting; the source parser
passes those bytes to the immutable raw path model without cleaning, host path
conversion, prefix removal, or synthetic `../` components.

The implementation does not parse the repository root, rerun Git from another
directory, walk the worktree, read file or blob contents, use a shell, mutate
repository or user state, acquire optional locks, or access the network. The
shared runner continues to disable lazy fetch and repository fsmonitor hooks
and preserves the child-only environment isolation from
[ADR 0003](0003-isolate-repository-local-git-environment.md).

Because index and staged mode now depend on the `:(top)` magic, the runner also
removes every case variant and duplicate of `GIT_LITERAL_PATHSPECS`,
`GIT_GLOB_PATHSPECS`, `GIT_NOGLOB_PATHSPECS`, and `GIT_ICASE_PATHSPECS`.
Inherited process state therefore cannot disable or reinterpret the fixed
pathspec. This is a child-only change; the parent environment is not mutated.

Linked worktrees continue to discover their gitfile, common directory, and own
per-worktree index normally. A linked-worktree descendant selects that complete
worktree, not only the descendant. Bare tree scans and unborn index/staged scans
retain their existing source semantics while adopting the same root-relative
output contract where applicable.

## Consequences

- Root and same-filesystem descendant invocations produce the same raw path set,
  path count, findings, report bytes, and exit policy for the same source state.
- Hazards above a supplied descendant cannot disappear from index, staged, or
  tree analysis, and real nested paths retain their repository-root prefix.
- Repository and user `diff.relative` settings no longer affect staged scope or
  output basis.
- The fix stays in Git plumbing arguments and the child environment; it adds no
  filesystem traversal, path rewriting, content access, network access, or
  mutation surface.
- Users cannot request a subtree-only Git-backed scan in v0.0.1. They must
  derive a path stream separately and use `--stdin0` if they need custom scope.
- Permanent tests compare root and nested raw sets and complete JSON/SARIF
  reports, exercise direct and Git-subcommand CLI entry points, and retain
  linked-worktree, bare-tree, unborn, hostile-environment, and no-mutation
  coverage.
