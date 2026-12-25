---
id: EP-002
status: folded
target_spec: docs/specs/calculator.md
---

# EP-002: Configurable `app history` Limit

## Context & Triage (Issue #2)

[Issue #2](https://github.com/pauldruce/agent-native-go/issues/2) reported that `app history` always truncated at 5 entries and suggested either bumping the hardcoded `5` to `100` or reading a `HISTORY_LIMIT` environment variable inside `internal/adaptors/external/filesystems/storage/history`.

### Critique of Suggested Approaches

- **Hardcoding `100` (XY-problem)**: Replaces one arbitrary cutoff with another without giving callers control over the window size, while changing default output volume for existing callers.
- **`HISTORY_LIMIT` inside the storage adaptor (architectural violation)**: `HistoryStore.GetRecent(limit int)` already accepts `limit` explicitly from `internal/usecases/app`. Reading `os.Getenv("HISTORY_LIMIT")` inside the storage adaptor would leak CLI policy into storage, silently override caller-supplied limits, harm test determinism, and introduce host-OS (`os`) I/O into a pure in-memory adaptor.

## Implemented Design

- Kept `HistoryStore.GetRecent(limit int)` and `MemoryStore` unchanged (`limit > 0` returns up to `limit` most recent records; `limit <= 0` returns all records).
- Parsed `--limit <N>` and `--all` flags in `App.runHistory(args []string)` using `flag.NewFlagSet("history", flag.ContinueOnError)` with `SetOutput(io.Discard)`:
  - `app history` defaults to `5` (backwards-compatible).
  - `app history --limit <N>` fetches up to `N` most recent records (`N > 0`).
  - `app history --all` fetches all stored records (`GetRecent(0)`).
  - Fails closed on invalid flags, non-positive `--limit`, combining `--limit` and `--all`, or unexpected positional arguments without querying the store.
- Folded `[HIST-001]` into `docs/specs/calculator.md` and archived this EP (`status: folded`).
