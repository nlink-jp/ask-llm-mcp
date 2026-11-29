// Package toolerr holds the stable codes of ask-llm-mcp's tool errors. The
// error type itself is nlink-jp/mcptool's (mcptool.NewError, Errorf, With,
// WithDetails; organization ADR-031, ADR-0002): this package is the list of
// codes only, which stays with each server.
package toolerr

import "github.com/nlink-jp/mcptool"

// Stable error codes used across the ask-llm-mcp tool. Adding a new
// code is a no-op for older clients (they fall back to inspecting
// Message), but renaming an existing code is a breaking change.
const (
	// CodeInvalidArguments is returned when tool arguments fail
	// validation (missing prompt, wrong type, etc.).
	CodeInvalidArguments = mcptool.CodeInvalidArguments
	// CodeMissingArgument is mcptool's answer to a prompt left out;
	// details.argument names it.
	CodeMissingArgument = mcptool.CodeMissingArgument
	// CodeUpstreamError is returned when the upstream LLM responds with
	// an error or with an unusable result (empty response, HTTP 4xx/5xx,
	// unreachable endpoint, etc.).
	CodeUpstreamError = "upstream_error"
	// CodeUpstreamTimeout is returned when the upstream call exceeds
	// the configured per-request timeout.
	CodeUpstreamTimeout = "upstream_timeout"
	// CodeInternalError is returned for failures inside the server
	// itself (marshalling bugs, internal state corruption).
	CodeInternalError = mcptool.CodeInternal
)
