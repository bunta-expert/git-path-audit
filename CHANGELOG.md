# Changelog

All notable changes to this project are documented here. The format follows Keep a Changelog.

## [Unreleased]

## [0.0.1] - 2026-07-12

### Added

- Read-only index, staged, tree/revision, and NUL-delimited stdin sources.
- Raw-byte path identity and hostile-safe presentation encoding.
- GPA001–GPA205 portability rules with grouped deterministic collisions.
- Deterministic text, schema-versioned JSON, and SARIF 2.1.0 reports.
- Cross-platform Go 1.25 and current-stable CI, race tests, coverage, and self-audit.
- Help URIs in every analyzer finding and every human or machine report.
- Architecture decisions freezing Unicode 15.0.0 behavior and documenting the additive JSON help field.
- An architecture decision defining repository-local Git child-environment
  isolation, replacement-ref behavior, and the receive-hook quarantine
  boundary.
- An architecture decision defining repository-wide, root-relative Git-backed
  scans from worktree descendants.

### Changed

- Bound path-local rules to one aggregated finding per path and rule so hostile repeated bytes or components cannot produce quadratic report output.
- Suppress GPA205 when the complete collision group is already explained by GPA103, while retaining trim-dependent Windows collisions.
- Escape literal quotes and backslashes at the shared display boundary.
- Treat help/version stdout failures as operational errors.
- Require Git 2.45 or newer for Git-backed modes and pass explicit global lazy-fetch and optional-lock protections to every Git child.
- Keep note-only scans successful under `--strict`; strict mode promotes warnings, while errors always fail.

### Fixed

- Escape DEL in JSON and SARIF while preserving exact valid UTF-8 and base64 path round trips.
- Preserve the underlying process error when Git cannot be executed and produces no stderr diagnostic.
- Make index, staged, and tree scans repository-wide and emit
  repository-root-relative paths whether the repository argument names the
  worktree root or a same-filesystem descendant.
- Override repository and user `diff.relative` configuration during staged
  acquisition so it cannot hide changes outside a descendant or rewrite their
  path names.
- Make explicit repository arguments authoritative over inherited Git
  repository, index, object, worktree, ref-namespace, discovery, quarantine,
  replacement, and command-configuration environment state.
- Preserve cancellation and deadline identity for Git children while retaining
  a bounded, safely encoded, one-line operational diagnostic.
- Ignore the documented Windows build artifact at repository root.

### Security

- Git is invoked directly without a shell and only NUL-delimited path output is parsed.
- Invalid UTF-8, C0/C1 terminal controls, DEL, Unicode line separators, bidi controls, and selected invisible characters are preserved losslessly while escaped for presentation.
- Git children disable repository fsmonitor hooks, optional locks, and lazy object fetching; Git 2.45 is the minimum version for the fail-closed lazy-fetch guarantee.
- Git children remove repository-routing variables case-insensitively, remove
  every duplicate and command-configuration companion, preserve unrelated
  entries in stable order, and never mutate the parent environment.
- Git-backed acquisition anchors path selection and emitted names at the
  repository top and removes inherited `GIT_LITERAL_PATHSPECS`,
  `GIT_GLOB_PATHSPECS`, `GIT_NOGLOB_PATHSPECS`, and `GIT_ICASE_PATHSPECS` so
  the explicit top-level pathspec cannot be reinterpreted.
- Tree scans honor standard local replacement refs; scans that require
  unpromoted receive-hook quarantine objects fail closed.
- Staged acquisition disables content-based similarity detection, external diff/textconv helpers, and repository-configured submodule suppression.
- Unicode normalization and case folding are frozen to Unicode 15.0.0 across supported Go compilers.
