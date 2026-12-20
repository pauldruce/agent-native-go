---
id: EP-001
status: folded
target_spec: docs/specs/calculator.md
---

# EP-001: Machine-Readable Output Formats for `app calc`

- **Issue**: [#1](https://github.com/pauldruce/agent-native-go/issues/1)
- **Status**: Folded into [`docs/specs/calculator.md`](../../specs/calculator.md)
- **Target Spec**: [`docs/specs/calculator.md`](../../specs/calculator.md)

## Problem Statement

Calling `app calc` from shell scripts and CI steps currently requires scraping human-formatted `[Result] <value>` output with `sed`/`awk`. This is brittle—particularly when `matlab` or `vibe` backends return multi-word or multi-line text, or when a command fails.

## Critique of Stakeholder Proposals

Issue #1 suggested two approaches; both have significant drawbacks:

1. **`--output-file <path>` (write raw result to disk)** — **XY-problem & architectural violation**
   - POSIX shells already provide stdout redirection (`> /tmp/calc.txt`) and command substitution (`res=$(app calc ...)`). Adding a file-writing flag duplicates shell redirection while introducing temp-file lifecycle, cleanup, and permission hazards, and breaks Unix pipe composability.
   - `internal/usecases/app` is a pure use-case layer with zero filesystem I/O (filesystem operations are isolated to `internal/adaptors/updater/filesystem`). Adding file writes to `calc` would either violate Clean Architecture import boundaries or force a new I/O adaptor solely to replicate `>`.

2. **Auto-drop `[Result]` when `CI=true`** — **Hidden environment coupling & silent breakage**
   - Implicitly changing CLI output based on `CI=true` makes behavior non-deterministic between local developer machines and CI runners, breaks scripts tested locally, and risks breaking CI logs or system tests that assert human output.
   - Dropping the prefix alone still fails to provide unambiguous escaping or structured metadata for multi-word/multi-line backend responses.

## Proposed Design

Add an explicit, opt-in output format flag to `app calc`:

```text
app calc [--output|-o <text|raw|json>] <mode|op> <args...>
```

### Formats

| Format | Flag | Stdout on Success | Stderr & Exit Code on Error |
| :--- | :--- | :--- | :--- |
| **`text`** *(default)* | `--output text` (or omitted) | `[Result] <value>\n` | `Error: <msg>\n`, exit `1` |
| **`raw`** | `--output raw` / `-o raw` | `<value>\n` | `Error: <msg>\n`, exit `1` |
| **`json`** | `--output json` / `-o json` | `{"mode":"<mode>","operation":"<opOrExpr>","result":"<value>"}\n` | `Error: <msg>\n`, exit `1` *(stdout stays empty so `jq` pipelines never parse an error as a result)* |

### Grammar & Parsing Rules

- Flags are parsed **only before** `<mode|op>` (standard Go `flag.FlagSet` behavior, which stops at the first non-flag argument). This prevents flags from colliding with `matlab` expressions or `vibe` natural-language prompts that may contain `--output` or `-o`.
- Unknown format values (anything other than `text`, `raw`, `json`) return a clear usage error before executing any calculation backend.
- History recording behavior (`CALC-006`) is unchanged: integer results are still recorded regardless of output format, and non-integer results still succeed without failing history persistence.

### Shell & CI Examples

```sh
# Capture raw answer directly (no temp file, no sed/awk):
ans=$(app calc -o raw add 10 25)

# Redirect to a file when a script genuinely wants a file:
app calc -o raw add 10 25 > /tmp/calc.txt

# Parse multi-word / multi-line responses safely with jq:
app calc -o json vibe "explain 2+2" | jq -r '.result'
```

### Architecture & Layer Impact

- **Zero new external I/O or adaptors**: Formatting stays pure inside `internal/usecases/app` (using stdlib `encoding/json` and `flag`) and continues to emit through the existing `Displayer.ShowMessage` interface.
- **No Wire DI or C4 changes**: `cmd/app/wire.go` and `docs/arch.yaml` remain untouched.
- **Backwards compatible**: Omitting `--output` preserves `[Result] <value>` verbatim.

## Proposed Spec Delta (`docs/specs/calculator.md`)

- [CALC-007] `app calc` accepts an optional leading `--output`/`-o` flag (`text` default, `raw`, or `json`), emitting `[Result] <value>` for `text`, `<value>` for `raw`, and a JSON object (`mode`, `operation`, `result`) for `json`; invalid format values fail with a usage error before calculation, and errors exit non-zero on stderr without emitting stdout.

## Verification Plan (Once Approved)

1. Unit tests in `internal/usecases/app/app_test.go` tagged `// +ci:spec CALC-007` covering `text` (default), `raw`, `json` (including multi-word/special-character results), invalid format errors, and non-collision with `vibe`/`matlab` prompt text.
2. Black-box system tests in `tests/system/app/fidelity_test.go` verifying stdout/stderr and exit codes of the compiled `app` binary for `--output raw` and `--output json`.
3. Fold `[CALC-007]` into `docs/specs/calculator.md`, archive this EP to `docs/eps/archive/ep-001-calc-output-format.md` (`status: folded`), and verify with `arch:check`, `specs:check`, `lint`, and `test:all`.
