---
id: EP-001
status: folded
target_spec: docs/specs/calculator.md
issue: https://github.com/pauldruce/agent-native-go/issues/1
---

# EP-001: Machine-Readable Output for `app calc`

## Problem

Calling `app calc` from shell scripts and CI steps currently requires parsing `[Result] <value>` from stdout (e.g., with `sed` or `awk`), which is brittle when a backend returns multi-word text (such as `vibe` mode) or an error.

## Evaluation of Issue #1 Suggestions

1. **`--output-file <path>`**: Writing the raw result to a file on disk just so a shell script can `cat` it is an XY-problem. It introduces unnecessary filesystem side effects, temp-file cleanup burden, and an extra I/O adaptor dependency in `calc` when shell scripts natively capture `stdout` via command substitution (`RESULT=$(app calc ...)`).
2. **Auto-stripping `[Result]` when `CI=true`**: Implicitly changing CLI output format based on `CI=true` violates determinism and surprises callers/tests that run in CI environments expecting consistent default output.

## Proposed Design

Add an explicit `--format` flag (or `--raw` / `--json` flags—let's align on `--format <text|raw|json>`, default `text`) on `app calc`:

- **`--format text` (default)**: Preserves existing `[Result] <value>` output on stdout.
- **`--format raw`**: Prints `<value>` directly to stdout with no `[Result] ` prefix (e.g., `RESULT=$(app calc --format raw add 1 2)`).
- **`--format json`**: Prints a single-line JSON object `{"result":"<value>"}` to stdout for structured parsing.
- **Errors**: Returned as non-zero exit code with error message on stderr (unchanged), never mixed into `--format raw` stdout.
- **Invalid `--format`**: Returns a clear usage/validation error before invoking any calculation backend.

### Proposed Requirement

- `[CALC-007]` `app calc` supports `--format <text|raw|json>` (default `text`): `text` prints `[Result] <value>`, `raw` prints `<value>` without prefix, and `json` prints `{"result":"<value>"}` to stdout; invalid formats return a validation error.

## Open Questions

1. Do you prefer `--format <text|raw|json>` or a simpler boolean `--raw` flag (or both)?
2. Should this EP be approved and moved to `active` for implementation?
