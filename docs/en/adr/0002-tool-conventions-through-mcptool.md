# ADR-0002: The tool conventions come from nlink-jp/mcptool

| Item | Value |
|-------|-----|
| Status | **Accepted** (2026-11-29) |
| Date | 2026-11-29 |
| Binds | ask-llm-mcp |
| Decision makers | nlink-jp maintainers |
| Triggered by | Organization ADR-031 (the MCP tool conventions live in one module, and servers stop copying them). Issue nlink-jp/ask-llm-mcp#2 |

> The Japanese text (`docs/ja/adr/0002-tool-conventions-through-mcptool.ja.md`) is the source; this is its translation.

## Context

ADR-0001 moved the protocol layer onto nlink-jp/mcp. The conventions above it stayed as copied from data-toolbox-mcp:
- `internal/mcpserver` (`New`, `RegisterTool`, `Tool`, `ToolHandler`, the mapping of results and errors, the per-call log)
- `internal/transport` (the holder of the streams)
- the strict decode inside the handler (`DisallowUnknownFields`) and `argNames`
- `internal/toolerr`'s `Error` type, `New`, `Newf`, `WithDetails`, `Is`
- the start-up hook (`notifyContext`)

ask-llm-mcp and ask-gemini-mcp are siblings that move in the same shape (mcptool's migration policy §7). Family C, with one tool, `ask_llm`, and no job manager or work_dir.

## Decision

Follow mcptool's migration policy (`docs/en/migration.md`, up to v0.1.6). The items that apply here:

1. **Registering the tools (policy §2.1)**: each `Registration` in `tools.Registry` carries the descriptor (`mcptool.Tool`) and a `Register` that adds it with `mcptool.Add`. The handler receives the decoded `askLLMArgs` and returns the answer as a string. The schema is closed already; the schema's and the struct's sets of names matched (registration checks this). `internal/mcpserver`, `internal/transport` and `argNames` go.
2. **The error type (policy §1)**: `internal/toolerr` becomes a package of code constants only (`CodeInvalidArguments`, `CodeMissingArgument` and `CodeInternalError` name mcptool's constants). Errors are built with `mcptool.NewError`, `Errorf`, `With` and `WithDetails`.
3. **Handlers and errors (policy §2.2)**:

| Failure | Today | From now | details |
|---|---|---|---|
| `prompt` left out or `null` | `invalid_arguments` ("prompt must not be empty") | `missing_argument` (mcptool's `missing required argument "prompt"`) | `argument: "prompt"` |
| `prompt` empty or only whitespace | `invalid_arguments` | `invalid_arguments` (today's message) | `argument: "prompt"` (none today) |
| An unknown name, a name in another case, a wrong type | `invalid_arguments` (`invalid arguments: json: unknown field "…"` and the like) | `invalid_arguments` (mcptool's `unknown argument "…"` / `argument "…" must be …`) | `argument: <name>` (none today) |
| Upstream failures (`upstream_error`, `upstream_timeout`, `internal_error` when a request cannot be built) | unchanged | unchanged | unchanged |
| An error with no code | a plain-text isError without a code | mcptool's `internal_error` as JSON | — |

   - The answer comes back as one plain text block, as before (`mcptool.Text`).
   - The per-call log (the start at Debug, the outcome and latency at Info; today's wording) moves from `internal/mcpserver`'s `call` to `tools`' `answered`. A call mcptool refuses while decoding its arguments (missing, an unknown name, a wrong type) never reaches the handler, so it is no longer logged (it was a `tool call failed` at Info); what the handler receives is logged, an empty prompt's refusal included. Moving the decoding back into the handler would bring the copy back, so it stays out.
4. **Serving (policy §2.3)**: `run` builds the server with `mcptool.New`, registers in `Registry`'s order and runs it with `serve.Run` (the streams are `serveStdin` and `serveStdout`, which tests replace). The signal test uses the `serve.NotifyContext` hook. The log is, as before, the slog (stderr) `run` builds, passed in `mcptool.Options{Logger}`. mcptool's default options (`Workers` 1, `QueueDepth` 256) are the values used until now (ADR-0001 decision 3). No instructions are sent, as before.
5. **Tests (policy §5)**:
   - The tool tests open, through `tooltest`, a server built over a fake upstream.
   - One `tooltest.ProbeMatrix` and one `tooltest.SchemaContract` (no tool returns a path).
   - Seven refusals (empty or whitespace three ways, missing, an unknown name, a name in another case, a wrong type) are compared whole (code, message, details), with nothing reaching the upstream. An upstream failure is compared whole, code, message and details, and an error with no code as `internal_error`. That the answer arrives as plain text, as it came, that the prompt reaches the model as sent, the per-call log (start, outcome, latency, size, error), that a cancellation reaches the model call, and that mcptool's warnings reach `run`'s logger, are compared too.
   - Before and after are compared with `mcpsnap` v0.1.6 (before: v0.3.0 built from its tag, with a placeholder model and a base_url at a closed loopback port; every call it sends is refused while its arguments are read, so nothing reaches an endpoint). The e2e tests (hermetic, against an in-process fake endpoint) pass.
6. **Dependency**: add `github.com/nlink-jp/mcptool` v0.1.6 (the floor is v0.1.1; ADR-031 §3). `github.com/nlink-jp/mcp` becomes v0.4.0 (mcptool requires it).
7. **Version**: a minor bump (v0.4.0).

## What changes outside (from mcptool's detailed design §5.1)

- `<`, `>` and `&` in error texts arrive unescaped: as they are, not as `\u003c`, `\u003e`, `\u0026`. The values are the same. Specifically: the upstream's error text (the endpoint's error body and the like), mcptool's `unknown argument "…"`, which quotes the caller's name, and `internal_error` texts (Go error strings). The answer's value was plain text, delivered as it is (on the wire the old `json.Marshal` escaped the answer's `<` and the like, so the bytes change; any JSON client sees the same value).
- Argument errors carry `details.argument`; a missing `prompt` is `missing_argument`; an unknown name, a wrong type and a missing argument are worded as in 3 above.
- An error with no code is `internal_error` JSON instead of plain text.
- With several problems in one call, the first one reported may change (unknown → missing → type).

These changes are one commit: all of them follow from replacing the shell with mcptool and none can be had apart from the others.

## Defects found (closed by the migration)

- An error with no code came back as unstructured plain text. It is `internal_error` JSON.

## Consequences

- `internal/tools` keeps only the tool, its check and its log; `internal/toolerr` only the list of codes.
- A defect in the conventions is fixed once in mcptool and arrives when the floor is raised.

## Alternatives considered

| Option | Why not |
|---|---|
| Keep `internal/mcpserver` and call mcptool inside it | The copy stays, and ADR-031 §6's check (no `ToolServer` built outside mcptool) fails |
| Leave the per-call log to mcptool's `LogCalls` (Debug) | Today's Info record (latency and size) would vanish at the default level. Operators have relied on it, so it stays in the tool layer with its wording and level |

## References

- Organization ADR-031, ADR-030, ADR-021 §4
- nlink-jp/mcptool v0.1.6: `docs/en/migration.md`, `docs/en/design.md` §5.1
- ADR-0001, ask-gemini-mcp's ADR-0002, data-toolbox-mcp's ADR-0014
- Issue nlink-jp/ask-llm-mcp#2
