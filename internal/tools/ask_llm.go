// Package tools registers the MCP tools exposed by ask-llm-mcp.
//
// The server exposes exactly one tool, ask_llm, that forwards a single
// prompt to the configured OpenAI-compatible endpoint and returns the
// response. Use-case-specific tools (review / discuss / factcheck …)
// were deliberately not added — keeping the tool surface minimal matches
// the project's stateless transparent-pipe model. Which model/endpoint
// answers is fixed by config, so switching backends means running a
// second server with a different --config file, not a second tool.
package tools

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/nlink-jp/mcptool"

	"github.com/nlink-jp/ask-llm-mcp/internal/toolerr"
)

// Asker is the abstraction the handler depends on. Production wires it
// to *openai.Client; tests substitute a fake.
type Asker interface {
	Ask(ctx context.Context, prompt string) (string, error)
}

// askLLMInputSchema is the MCP inputSchema advertised in tools/list.
// Clients validate arguments against this before calling.
var askLLMInputSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "prompt": {
      "type": "string",
      "description": "The question or consultation to send to the LLM. Free-form text. Include relevant context, background, and your current thinking — the LLM does not see the surrounding conversation."
    }
  },
  "required": ["prompt"],
  "additionalProperties": false
}`)

const askLLMDescription = `Ask a local (or OpenAI-compatible) LLM for a second opinion. ` +
	`Forwards the prompt to the configured chat-completions endpoint ` +
	`(e.g. a local LM Studio server) and returns its response. ` +
	`Stateless: each call is independent. Include any context needed in the prompt itself.`

// AskLLMTool returns the MCP tool descriptor.
func AskLLMTool() mcptool.Tool {
	return mcptool.Tool{
		Name:        "ask_llm",
		Description: askLLMDescription,
		InputSchema: askLLMInputSchema,
	}
}

// Registration is one tool: its descriptor and how it registers.
type Registration struct {
	Tool     mcptool.Tool
	Register func(ms *mcptool.Server, logger *slog.Logger) error
}

// Registry is every tool this server exposes. cmd registers from this list and
// the schema arch test walks it, so neither can be looking at a different set
// of tools than the other — a tool added here is registered and asserted over
// without touching either caller.
//
// asker may be nil when only the descriptors are wanted (the arch test does
// that); handlers are not invoked by tools/list.
func Registry(asker Asker) []Registration {
	return []Registration{{
		Tool: AskLLMTool(),
		Register: func(ms *mcptool.Server, logger *slog.Logger) error {
			return mcptool.Add(ms, AskLLMTool(), answered(logger, "ask_llm", AskLLMHandler(asker)))
		},
	}}
}

// askLLMArgs is the JSON shape of the tool arguments. mcptool decodes them
// strictly before the handler runs: an unknown name, a name in another case
// and a wrong type are refused by name, never ignored (organization ADR-021
// §4, ADR-0002).
type askLLMArgs struct {
	Prompt string `json:"prompt"`
}

// AskLLMHandler returns the handler bound to asker: it refuses an empty
// prompt by name and returns the model's answer as it came.
func AskLLMHandler(asker Asker) func(ctx context.Context, a askLLMArgs) (string, error) {
	return func(ctx context.Context, a askLLMArgs) (string, error) {
		if strings.TrimSpace(a.Prompt) == "" {
			return "", mcptool.NewError(toolerr.CodeInvalidArguments, "prompt must not be empty").With("argument", "prompt")
		}
		return asker.Ask(ctx, a.Prompt)
	}
}

// answered turns a handler's answer into one plain text block, and logs each
// call with its latency: begin at Debug, the outcome at Info.
func answered[A any](logger *slog.Logger, name string, h func(context.Context, A) (string, error)) func(context.Context, A) (any, error) {
	return func(ctx context.Context, a A) (any, error) {
		start := time.Now()
		logger.Debug("tool call begin", "tool", name)
		out, err := h(ctx, a)
		latency := time.Since(start).Round(time.Millisecond)
		if err != nil {
			logger.Info("tool call failed", "tool", name, "latency", latency, "err", err)
			return nil, err
		}
		logger.Info("tool call ok", "tool", name, "latency", latency, "bytes", len(out))
		return mcptool.Text(out), nil
	}
}
