# ADR 0002: Add a help URI to JSON findings

- Status: Accepted
- Date: 2026-07-12

## Context

The product finding contract requires help text or a documentation URI on every
finding. SARIF descriptors already used the authoritative rule catalog
reference, but the internal finding model, text reporter, and JSON reporter did
not expose it.

The JSON contract explicitly permits additive fields before 1.0. Incrementing
`schema_version` for a backward-compatible addition would imply a breaking
shape change that has not occurred.

## Decision

Every analyzer-produced finding carries the catalog reference as `HelpURI`.
JSON findings expose it as the required string field `help_uri`; text findings
append a clearly delimited help field. SARIF continues to generate `helpUri`
from the same catalog metadata.

`schema_version` remains `1`. Consumers of this pre-1.0 interface must tolerate
additive fields as already documented.

## Consequences

- Human and machine consumers can reach the same rule documentation from every
  report format.
- Rule constructors and regression tests must prevent missing help metadata
  from silently drifting from the catalog.
- Existing schema-version 1 consumers that correctly ignore unknown fields
  continue to work; consumers that reject additive fields must update before a
  public release.
