//go:build e2e

package e2e

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nlink-jp/mcp"
)

func TestLifecycle_OpenListCall(t *testing.T) {
	h := Start(t)

	// 1. open — nlink-jp/mcp's client lands in the modern era — and
	// tools/list, which must include ask_llm.
	cl := h.Client()
	if cl.Era() != mcp.EraModern {
		t.Errorf("era = %v, want the modern era", cl.Era())
	}
	if cl.Server().Name != "ask-llm-mcp" {
		t.Errorf("serverInfo.name = %q, want ask-llm-mcp", cl.Server().Name)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	list, err := cl.ListTools(ctx)
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	var foundAsk bool
	for _, tool := range list.Tools {
		if tool.Name == "ask_llm" {
			foundAsk = true
		}
	}
	if !foundAsk {
		t.Fatalf("ask_llm missing from tools/list: %v", list.Tools)
	}

	// 2. tools/call — the dummy upstream replies "pong". We prove the
	// wire path end-to-end: request in, forwarded to the OpenAI-compatible
	// endpoint, response back.
	text, isErr, err := h.CallTool("ask_llm", map[string]any{
		"prompt": "say pong",
	}, 30*time.Second)
	if err != nil {
		t.Fatalf("tools/call: %v", err)
	}
	if isErr {
		t.Fatalf("isError on success path; payload: %s", text)
	}
	if strings.TrimSpace(text) != "pong" {
		t.Fatalf("reply = %q, want pong", text)
	}
}
