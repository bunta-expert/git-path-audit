# Rule Catalog — v0.0.1

## 1. General rule semantics

All Git paths are sequences of raw non-NUL bytes with `/` as the structural separator. Go strings may carry arbitrary bytes, but Unicode operations are permitted only after explicit UTF-8 validation.

A rule finding is deterministic. For a fixed tool version and path multiset, rule IDs, severity, messages, primary/related path selection, and order must not depend on input order, host OS, locale, terminal, or map iteration.

### Severity vocabulary

- **error**: a definite violation of the MVP portability model or a high-confidence collision on common default environments.
- **warning**: a suspicious or heuristic condition that may be intentional or may vary by filesystem implementation.
- **note**: supporting information; no required note-only rule exists in v0.0.1.

### Stable sort order

1. severity rank: error, warning, note;
2. rule ID ascending;
3. primary raw path bytes lexicographically;
4. related raw path bytes lexicographically;
5. component index/code-point offset.

Collision group members are sorted by raw bytes. The first member is primary; all remaining members are related.

Every path-local rule emits at most one finding for a given path. When several
bytes, scalars, or components match the same rule, the finding reports the
total occurrence count, affected-component count, and the deterministic first
component plus an offset/example where meaningful. This keeps diagnostics
actionable without allowing a single long path to amplify report size
quadratically.

## 2. Safe display requirement

Every rule uses the shared safe display encoder.

The encoder must:

- preserve ordinary printable Unicode, including Korean text;
- encode invalid bytes as `\xNN`;
- encode C0 controls, DEL, Unicode C1 controls (U+0080–U+009F), and U+2028/U+2029 line separators rather than emitting them;
- encode ESC as `\x1B` and never emit raw ANSI control sequences;
- encode bidi controls and selected invisible format characters as `\u{XXXX}` or `\U{XXXXXXXX}`;
- encode literal `\` and `"` as `\\` and `\"` so they cannot imitate
  generated escapes or terminate a quoted path field;
- visibly encode trailing U+0020 in a component when relevant;
- keep `/` as the visible Git separator;
- produce valid UTF-8;
- never create additional terminal lines from a path containing newline or carriage return.

## 3. Input-structure rules

### GPA001 — `invalid-utf8`

- **Default severity:** error
- **Applies to:** every source
- **Condition:** raw path bytes are not valid UTF-8.
- **Rationale:** Unicode normalization, common Windows/macOS interfaces, JSON convenience fields, and review tooling cannot interpret the name consistently.
- **Output detail:** first invalid byte offset when practical; always include lossless base64 in machine output.
- **Do not:** replace invalid bytes and continue Unicode analysis as if the replacement were identity. Other Unicode rules skip this path; byte/ASCII-safe structural rules may still run.

Examples supplied through stdin0:

```text
b"docs/\xff.md"
b"a/\xc3\x28"
```

### GPA002 — `invalid-relative-git-path`

- **Default severity:** error
- **Applies to:** primarily stdin0; Git-backed sources should already satisfy it.
- **Condition:** empty path, leading `/`, trailing `/`, empty component (`//`), `.` component, or `..` component.
- **Rationale:** the auditor models repository-relative Git paths; ambiguous traversal-like input must fail safely.
- **Behavior:** report a finding for a structurally parseable record. A malformed source stream or impossible invocation is an operational exit `2`, not this rule.

## 4. Unicode normalization and case rules

### GPA101 — `non-nfc-path`

- **Default severity:** warning
- **Condition:** a valid UTF-8 path differs from its NFC form.
- **Granularity:** one finding per path, with affected component indexes when available.
- **Rationale:** Git documents macOS precomposition behavior, and canonically equivalent names can drift across environments.
- **Caveat:** non-NFC is not universally invalid and may be intentional.

### GPA102 — `unicode-normalization-collision`

- **Default severity:** error
- **Condition:** two or more distinct raw paths share the same NFC key or the same NFD key.
- **Key construction:** split structurally on ASCII `/`, normalize each valid UTF-8 component, then rejoin with `/`.
- **Grouping:** emit one finding per `(normalization form, normalized key)` group. If the exact same member set collides under both NFC and NFD, a single finding may name both forms to reduce duplicate noise, provided output remains deterministic.
- **Examples:** composed/decomposed Hangul; precomposed Latin accent versus base plus combining mark.

### GPA103 — `ascii-case-collision`

- **Default severity:** error
- **Condition:** two or more distinct paths differ under raw identity but become identical after ASCII-only case folding of every byte `A-Z` to `a-z`.
- **Rationale:** high-confidence collision on common case-insensitive Windows and macOS volumes.
- **Scope:** ASCII folding only. Do not mix heuristic non-ASCII case equivalence into this rule.

Examples:

```text
src/Foo.ts
src/foo.ts
```

### GPA104 — `unicode-casefold-collision`

- **Default severity:** warning
- **Condition:** valid UTF-8 paths that are not already an ASCII-only case collision become identical after NFC plus Unicode full case folding using the pinned `golang.org/x/text` behavior.
- **Unicode version:** v0.0.1 deliberately uses Unicode 15.0.0 normalization
  and case-fold tables on every supported Go compiler.
- **Rationale:** some case-insensitive filesystems or tools may treat the names as equal, but exact behavior varies by platform, Unicode version, and API.
- **Caveat:** message must say “may collide”; do not claim exact NTFS/APFS equivalence.

### GPA105 — `bidi-control`

- **Default severity:** warning
- **Condition:** a component contains any of:
  - U+061C ARABIC LETTER MARK;
  - U+200E LEFT-TO-RIGHT MARK;
  - U+200F RIGHT-TO-LEFT MARK;
  - U+202A through U+202E;
  - U+2066 through U+2069.
- **Rationale:** display order can differ from logical order and mislead reviewers or terminals.
- **Output:** one finding per path containing the total occurrence and
  affected-component counts plus the first code point, Unicode name, component
  index, and scalar offset. Never emit the character raw.

### GPA106 — `invisible-format-character`

- **Default severity:** warning
- **MVP set:**
  - U+00AD SOFT HYPHEN;
  - U+034F COMBINING GRAPHEME JOINER;
  - U+180E MONGOLIAN VOWEL SEPARATOR;
  - U+200B ZERO WIDTH SPACE;
  - U+200C ZERO WIDTH NON-JOINER;
  - U+200D ZERO WIDTH JOINER;
  - U+2060 WORD JOINER;
  - U+2061 FUNCTION APPLICATION;
  - U+2062 INVISIBLE TIMES;
  - U+2063 INVISIBLE SEPARATOR;
  - U+2064 INVISIBLE PLUS;
  - U+FEFF ZERO WIDTH NO-BREAK SPACE/BOM.
- **Rationale:** these characters are hard to see and can cause copy, review, and lookup mistakes.
- **Caveat:** ZWJ/ZWNJ and some format characters can be linguistically or emoji-significant. The diagnostic must acknowledge that intentional use is possible.
- **Output:** one finding per path with aggregate counts and the first matching
  code point/component/scalar offset.
- **Non-goal:** do not expand to every Unicode Default_Ignorable or variation selector in v0.0.1 without a false-positive study and spec update.

## 5. Windows compatibility rules

Evaluate each component independently. `/` is the Git separator and is not passed to character checks. A literal backslash byte inside a Git component is a Windows-forbidden character.

### GPA201 — `windows-forbidden-character`

- **Default severity:** error
- **Condition:** a component contains any literal character:

```text
< > : " \ | ? *
```

- **Note:** `/` cannot be a literal component character because it is the Git separator.
- **Output:** one finding per path with total occurrence and
  affected-component counts plus the first byte/component/byte offset.

### GPA202 — `windows-control-character`

- **Default severity:** error
- **Condition:** a component contains an ASCII byte from `0x01` through `0x1F`.
- **NUL:** cannot occur inside a NUL-delimited path record; malformed stream handling belongs to the source layer.
- **Interaction:** safe display must escape the byte, so newline/tab cannot forge output.
- **Output:** one finding per path with total occurrence and
  affected-component counts plus the first byte/component/byte offset.

### GPA203 — `windows-reserved-device-name`

- **Default severity:** error
- **Condition:** after removing trailing U+0020 spaces and periods for evaluation, the portion of a component before its first period matches a reserved name case-insensitively.

Reserved names:

```text
CON PRN AUX NUL
COM1 COM2 COM3 COM4 COM5 COM6 COM7 COM8 COM9
LPT1 LPT2 LPT3 LPT4 LPT5 LPT6 LPT7 LPT8 LPT9
COM¹ COM² COM³
LPT¹ LPT² LPT³
```

Names remain reserved when followed by extensions, including multiple extensions:

```text
CON.txt
NUL.tar.gz
lpt1.log
COM¹.json
```

Use ASCII case-insensitive comparison for letters while preserving the listed superscript characters. Do not broaden to undocumented device aliases in this MVP.

If several components match, emit one path finding with the count of affected
components and the first component index.

### GPA204 — `windows-trailing-dot-or-space`

- **Default severity:** error
- **Condition:** any component ends in U+0020 SPACE or `.`.
- **Output:** visibly escape each unsafe suffix so the diagnostic is unambiguous.
- **Rationale:** Windows shell/UI and many APIs strip or reject these suffixes.
- **Granularity:** one finding per path, with total unsafe suffix-byte and
  affected-component counts plus the first unsafe component/byte offset.

### GPA205 — `windows-canonical-collision`

- **Default severity:** error
- **Condition:** distinct raw paths become equal after this bounded component transformation:
  1. retain structural `/` separators;
  2. trim trailing U+0020 and `.` from every component;
  3. apply ASCII-only case folding.
- **Suppression:** if the complete member group is already equal under ASCII
  folding, `GPA103` is sufficient; suppress duplicate `GPA205` even when every
  member shares the same trim suffix. Emit `GPA205` when trimming adds or
  changes group membership or otherwise establishes the equality.
- **Examples:**

```text
docs/readme
docs/README.

assets/name
assets/name<space>
```

- **Caveat:** this is not exact NTFS canonicalization and does not emulate 8.3 aliases.

## 6. Rule interaction and deduplication

- A path may legitimately receive multiple findings when each explains a distinct risk.
- `GPA001` prevents Unicode rules from decoding that path, but ASCII byte checks may continue safely.
- `GPA102`, `GPA103`, `GPA104`, and `GPA205` use independent documented keys.
- Suppress only the explicit `GPA205` pure-case duplicate described above.
- Never suppress an error merely because a warning mentions the same path.
- Duplicate identical input records should be deduplicated by raw identity before analysis and counted separately only if the source contract later requires occurrence counts. v0.0.1 reports unique paths.

## 7. Rule metadata contract

Each rule implementation exposes static metadata:

- ID;
- machine name;
- default severity;
- short description;
- full help text;
- normative reference label/URI;
- whether it is path-local or set-wide;
- implementation confidence (`definite` or `heuristic`) when useful.

Text, JSON, and SARIF reporters consume the same catalog so descriptions cannot
drift. Every finding exposes the catalog reference; JSON names this required
field `help_uri` and text emits it as a bounded help field.

## 8. Deferred rules

The following are intentionally excluded from v0.0.1 and belong in the roadmap:

- exact Git `core.protectHFS` equivalence to `.git`;
- exact `core.protectNTFS` and 8.3 short-name collisions;
- component and total path length profiles;
- mixed-script and homoglyph skeleton detection;
- full Default_Ignorable coverage;
- filesystem-specific selectable profiles;
- user suppressions and baselines;
- auto-fix or rename plans.
