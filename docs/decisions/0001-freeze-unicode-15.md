# ADR 0001: Freeze Unicode behavior at version 15.0.0

- Status: Accepted
- Date: 2026-07-12

## Context

The rule catalog requires deterministic normalization and full case-fold
results for a fixed product version. `golang.org/x/text v0.40.0` selects
different generated tables according to the compiler: Unicode 15 tables before
Go 1.27 and Unicode 17 tables with Go 1.27. The same `0.0.1` source and
input therefore produced different GPA101, GPA102, and GPA104 findings when
built with Go 1.26 and Go 1.27.

The public build contract permits Go 1.25 or newer. Restricting the compiler to
one patch release would make ordinary builds brittle and would not express the
actual compatibility model.

## Decision

The v0.0.1 rule behavior is frozen to Unicode 15.0.0. The module pins
`golang.org/x/text v0.33.0`, the final release before compiler-selected newer
Unicode tables. Tests assert both `cases.UnicodeVersion` and `norm.Version`, and
include inputs whose normalization or case-fold behavior changed in later
Unicode versions.

An `x/text` upgrade that changes either exported table version is a product
behavior change. It requires explicit rule regression review, a changelog
entry, and a new architecture decision before merge.

## Consequences

- Builds with supported current and future Go compilers use the same Unicode
  15.0.0 normalization and full case-fold data while this pin remains viable.
- The tool does not claim to match the Unicode version used by any particular
  filesystem, operating system, or API.
- Newly assigned characters and mappings from Unicode 16 or later are not
  recognized by GPA101, GPA102, or GPA104 in v0.0.1.
- Security and compatibility fixes in later `x/text` releases must be reviewed
  rather than adopted mechanically. Unicode operations remain gated by valid
  UTF-8, which limits exposure to normalization behavior on malformed input.
