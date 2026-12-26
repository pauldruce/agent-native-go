# Calculator Living Specification

> Keep this document concise (`<= 250` lines) and behavior-focused. Condense superseded sections rather than appending indefinitely; never link into `docs/eps/archive/`.

## Abstract

`app calc` provides a single CLI entry point for four calculation modes — `basic`, `scientific`, `matlab`, and `vibe` — with uniform result formatting, history recording, and clean error reporting across local and external-CLI backends.

## Motivation, Pain Points & Users

- **CLI Operator / Engineer**: Needs fast, offline integer math (`basic`, `scientific`) without spinning up external runtimes, while still being able to escalate complex expressions (`matlab`) or natural-language queries (`vibe`) from the same CLI.
- **CI / Template Maintainer**: Needs deterministic local calculation paths for fast unit/system tests alongside isolated external-CLI adaptors (`matlab`, `claude`, `agy`) that can be mocked cleanly and fail explicitly when external binaries are unavailable.

## Non-Goals

- No interactive REPL or streaming session mode.
- No arbitrary-precision or floating-point arithmetic engine (local modes operate on integers).
- No cross-process persistent history database (history is stored in-memory per invocation unless extended).

## Requirements

- [CALC-001] Basic integer arithmetic supports `add`, `multiply`, and `divide`, returning an explicit error on divide-by-zero.
- [CALC-002] Scientific integer exponentiation supports `pow` for non-negative exponents (`b >= 0`) and returns an error on negative exponents.
- [CALC-003] MATLAB calculation mode delegates expressions to an isolated external CLI client and surfaces binary or execution errors without silent fallback.
- [CALC-004] Vibe (LLM) calculation mode routes natural-language prompts to the default backend (`agy`) or an explicitly prefixed backend (`claude:` / `agy:`), surfacing execution errors.
- [CALC-005] CLI `calc` routing supports explicit mode subcommands (`calc <basic|scientific|matlab|vibe> ...`) and shorthand basic operations (`calc <add|mul|div> <a> <b>`), returning clear usage or unknown-mode errors on invalid arguments.
- [CALC-006] Result display and history recording print `[Result] <value>` on success (default `text` format); integer results are saved to history (propagating save errors), while non-integer outputs display without failing history persistence.
- [CALC-007] `app calc` accepts an optional leading `--output`/`-o` flag (`text` default, `raw`, or `json`), emitting `[Result] <value>` for `text`, `<value>` for `raw`, and a JSON object (`mode`, `operation`, `result`) for `json`; invalid format values fail with a usage error before calculation, and errors exit non-zero on stderr without emitting stdout.
- [HIST-001] `app history` displays up to the 5 most recent records by default (formatted as `[<i>] <operation> = <result>`), supports `--limit <N>` (`N > 0`) and `--all` (`GetRecent(0)`), propagates storage errors, and fails closed on invalid flags, non-positive `--limit`, conflicting `--limit`/`--all`, or unexpected positional arguments.

## Functional Design

### Command Grammar

All `calc` invocations accept an optional leading `--output|-o <text|raw|json>` flag before `<mode|op>` (flag parsing stops at the first positional argument so backend expressions/prompts never collide with flags).

| Invocation | Mode | Arguments |
| :--- | :--- | :--- |
| `calc [--output\|-o <fmt>] basic <add\|mul\|div> <a> <b>` | `basic` | Operation + 2 integer operands |
| `calc [--output\|-o <fmt>] <add\|mul\|div> <a> <b>` | `basic` | Shorthand operation + 2 integer operands |
| `calc [--output\|-o <fmt>] scientific <pow> <a> <b>` | `scientific` | Operation + 2 integer operands |
| `calc [--output\|-o <fmt>] matlab "<expression>"` | `matlab` | Expression string joined from remaining args |
| `calc [--output\|-o <fmt>] vibe [claude\|agy] "<prompt>"` | `vibe` | Optional backend prefix + prompt text |
| `history [--limit <n>\|--all]` | `history` | Optional entry limit (`> 0`, default `5`) or `--all` |

### Dispatch & Error Flow

```text
args ─▶ parse leading --output|-o & mode/operands ─(invalid)─▶ usage / format / unknown-mode error
          │
          ▼ (valid)
     Calculator.Calculate(mode, opOrExpr, operands...)
          │
          ├─(err != nil)──▶ return backend error (skip history & display; stderr only)
          └─(resStr)──────▶ if strconv.Atoi(resStr) succeeds ─▶ HistoryStore.Save(...)
                             └─▶ Displayer.ShowMessage(format(text|raw|json, mode, opOrExpr, resStr))
```

### External Backend Isolation Contract

External calculation tools (`matlab`, `claude`, `agy`) are isolated behind consumer-defined interfaces and external CLI adaptors so unit tests run offline via generated mocks and never invoke live external binaries during standard `go test` runs.
