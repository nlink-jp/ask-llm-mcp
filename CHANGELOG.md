# Changelog

All notable changes to this project are documented here. The format is
based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.4.1] - 2026-12-31

### Fixed

- Release archives no longer contain the absolute paths of the machine that built
  them (`go build -trimpath`), and `make verify-release` refuses an
  archive that does.
- Linux archives record `root:root` as the owner of every file. They named the
  account that built them.
- Built with Go 1.27.5, which `go.mod` now requires (it was 1.26.2). The
  published binaries were built with Go 1.27.4, whose standard library has
  GO-2026-7038, GO-2026-7049, GO-2026-7051 and GO-2026-7052.

## [0.4.0] - 2026-11-29

### Changed

- **The MCP tool runs on the organization's tool-conventions module,
  nlink-jp/mcptool** (ADR-0002, organization ADR-031): arguments are decoded
  before the tool runs, the server is run by mcptool's `serve.Run`, and the
  error type is mcptool's. What a client sees:
  - **Argument errors name the argument** in `details.argument`. A `prompt`
    left out (or `null`) is `missing_argument`, worded `missing required
    argument "prompt"` (it was `invalid_arguments`, "prompt must not be
    empty"); an empty or blank one stays `invalid_arguments` with today's
    message. An unknown name, a name in another case or a wrong type is
    worded `unknown argument "…"` / `argument "…" must be …` (in place of
    `invalid arguments: json: …`).
  - `<`, `>` and `&` in error texts arrive unescaped (the upstream's error
    text, the names an error quotes). The values are the same; the answer
    was plain text before and is now.
  - With several problems in one call, the first one reported may change
    (unknown → missing → type).
  - A call refused while its arguments are read (missing, an unknown name,
    a wrong type) is no longer in the per-call log, which records what
    reaches the tool; it was logged as `tool call failed`.

### Fixed

- An error with no code came back as unstructured plain text. It is
  `internal_error` JSON.

## [0.3.0] - 2026-11-28

### Added

- **The MCP server speaks both eras of the protocol** (ADR-0001): the
  2026-07-28 revision, whose clients probe with `server/discover`, as well as
  the earlier `initialize` handshake (2025-11-25, 2025-06-18, 2024-11-05; it was
  fixed at 2024-11-05). The protocol layer is now the organization's shared
  module nlink-jp/mcp (organization ADR-030); the tool, its results and the
  per-call log lines are unchanged.

### Changed

- Protocol details now follow the module:
  - an unknown tool is -32602 (it was -32601); `ping` is answered `{}` (it was
    -32601);
  - `tools/list`, `tools/call` and unknown methods before `initialize` are
    refused with -32602;
  - `arguments` that is not an object is refused with -32602;
  - a request with `"id":null` gets -32600 (it was silent, as a notification);
  - a line may be up to 16 MiB (it was 1 MiB); a longer one gets -32600 and
    reading goes on (it stopped the server); a blank line is skipped (it got
    -32700); a batch gets -32600; a line that is not JSON is answered
    "parse error";
  - a failed write to stdout stops the server (it was logged and reading went
    on);
  - a panic in the tool is answered -32603 and the server goes on (it ended
    the process);
  - up to 256 calls wait behind a running one; more are refused with -32603
    "server busy";
  - `notifications/cancelled` now cancels the call: the request to the endpoint in flight stops, nothing is
    retried, and the call is not answered;
  - SIGINT and SIGTERM end the server even while it waits for input: the
    running call is cancelled and the server exits within the module's
    shutdown grace (5 s).

  Requests piped in are still all answered before the server exits at end of
  input.

- `make package` runs `govulncheck ./...` first (`make vuln`) and stops on a
  finding, so a release cannot be built past one.
- `make vuln` — and so `make package` — scans every platform in `PLATFORMS`,
  with the environment `build-all` builds each with. It scanned the host's
  build alone, so an advisory in a Linux- or Windows-only package could not
  stop a release.

### Fixed

- A call cancelled part-way through a response was reported as a response
  that failed to decode; it is now the cancellation.
- A declared argument spelt in another case (`Prompt` for `prompt`) was taken
  and sent to the model; `ask_llm` now refuses it by name (organization
  ADR-021 §4).

## [0.2.2] - 2026-11-04

### Changed

- **The config file is read by nlink-jp/toml** (v0.1.1) instead of the
  third-party `BurntSushi/toml`, so the server carries no TOML code from
  outside the organization. The file reads as before: unknown keys are still
  refused, each named in the error.

### Fixed

- **`make verify-release` now fails closed.** Its last block chained unzip, the
  packaged binary's `--version` and `spctl` with `&&` and ended the whole chain
  in `|| true`, so a zip that did not unpack or a binary that did not run exited
  0 and the upload proceeded. Each step is now judged on its own, the packaged
  binary's `--version` must contain the tag being released, and only the
  informational `spctl` line may be ignored. Matches the org template
  (CONVENTIONS.md §Code Signing → Verifying a release).
- **The Linux archives no longer carry macOS file metadata.** macOS `tar` wrote
  each bundled file's extended attributes (`com.apple.provenance`, and a Dropbox
  attribute where the tree is synced) into the `.tar.gz` twice: as AppleDouble
  `._` members, which GNU tar extracts as stray `._<name>` files beside the real
  ones, and as `LIBARCHIVE.xattr.*` / `SCHILY.xattr.*` pax headers, which it
  reports as unknown keywords. `make package` now archives with
  `COPYFILE_DISABLE=1 tar --no-xattrs`; each setting stops one of the two.
  Archives already published still carry them; the files themselves are
  unaffected.

### Internal

- `make verify-release` also judges each Linux archive: no AppleDouble or other
  macOS metadata members — listed with `--options 'tar:!mac-ext'`, because a
  plain macOS listing folds `._` members away — no extended attributes as pax
  headers, and exactly the canonical binary, `README.md` and `LICENSE`, compared
  in the C locale.
- The Linux-archive check in `make verify-release` reads each archive's pax
  headers with Python's `tarfile` instead of grepping the decompressed stream,
  which also matched file text that names the keywords (a bundled CHANGELOG,
  for one).

## [0.2.1] - 2026-09-21

### Added

- `TestEveryToolSchemaIsClosed` — the arch test organization ADR-021 §10
  requires: every registered tool's input schema must set
  `additionalProperties: false`. `ask_llm` already set it, so no schema
  changed; the test is what keeps it set and what covers the next tool.
- `tools.Registry` — one list pairing each tool descriptor with its handler.
  `cmd` now registers from it and the arch test walks it, so the two cannot
  disagree about which tools exist, and a tool added there needs no change in
  either caller.

## [0.2.0] - 2026-07-12

### Removed

- **darwin/amd64 (Intel) pre-built binary.** macOS releases now ship
  **arm64 only**, per the org-wide policy (darwin is Apple-Silicon only; no
  universal binaries). Intel Mac users can build from source.

### Changed

- **Linux release archives are now `.tar.gz`** (darwin/windows remain `.zip`),
  per `nlink-jp/.github` CONVENTIONS.md §Release Archive Standard.
- **`LICENSE` is now bundled** in every release archive alongside `README.md`.
- **darwin code-signature identifier** is now the canonical `ask-llm-mcp`.

### Fixed

- Notarization surfaces the real `notarytool` error (e.g. an expired Apple
  Developer agreement / HTTP 403) instead of a misleading "profile not found".

No change to the binary's behaviour — a packaging / build-config release.

## [0.1.0] - 2026-07-02

### Added

- Initial implementation: MCP stdio server exposing a single tool
  `ask_llm(prompt)` that forwards prompts to an OpenAI API-compatible
  chat-completions endpoint (primary target: local LM Studio) and returns
  the response.
- Configuration via `~/.config/ask-llm-mcp/config.toml` (or `-c`) with
  env-var overrides (`ASK_LLM_*` > `OPENAI_*`): `base_url`, `model`,
  `api_key`, `request_timeout`, `system_prompt`, `temperature`,
  `max_tokens`, log level. Strict TOML decode.
- OpenAI-compatible client: optional Bearer auth, per-request timeout,
  retry with exponential backoff on 429 / 5xx / transport errors, and
  structured `{code, message, details}` tool errors.
- Reasoning stripping: inline `<think>…</think>` / `<thinking>…</thinking>`
  blocks are removed from the response; out-of-band `reasoning_content`
  is not surfaced.
- Hermetic e2e harness (`//go:build e2e`) driving the binary over stdio
  against an in-process OpenAI-compatible dummy server.
- Generalized from `ask-gemini-mcp`: OpenAI-compatible backend only; the
  genai / Google Cloud dependency tree is removed.

[0.4.1]: https://github.com/nlink-jp/ask-llm-mcp/releases/tag/v0.4.1
[0.4.0]: https://github.com/nlink-jp/ask-llm-mcp/releases/tag/v0.4.0
[0.3.0]: https://github.com/nlink-jp/ask-llm-mcp/releases/tag/v0.3.0
[0.2.2]: https://github.com/nlink-jp/ask-llm-mcp/releases/tag/v0.2.2
[0.2.1]: https://github.com/nlink-jp/ask-llm-mcp/releases/tag/v0.2.1
[0.2.0]: https://github.com/nlink-jp/ask-llm-mcp/releases/tag/v0.2.0
[0.1.0]: https://github.com/nlink-jp/ask-llm-mcp/releases/tag/v0.1.0
