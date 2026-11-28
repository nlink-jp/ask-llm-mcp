//go:build e2e

// Package e2e drives the ask-llm-mcp binary over stdio with
// nlink-jp/mcp's client, as a real MCP client does. These tests are
// excluded from `go test ./...`; run them with:
//
//	make test-e2e
//
// They are hermetic: instead of a real LLM, each test stands up an
// in-process httptest server that speaks the OpenAI /chat/completions
// API and points the spawned binary at it via ASK_LLM_BASE_URL. No
// network, credentials, or running LM Studio are required.
// ASK_LLM_TEST_BINARY must point at the built binary (defaults to
// ./dist/ask-llm-mcp, which `make test-e2e` builds for you).
package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/nlink-jp/mcp"
	"github.com/nlink-jp/mcp/client"
)

// Harness drives a spawned ask-llm-mcp process over stdio.
type Harness struct {
	t     *testing.T
	cmd   *exec.Cmd
	stdin io.WriteCloser
	cl    *client.Client
}

// dummyServer starts an httptest server with the given handler and
// registers cleanup. Returns its base URL (the binary appends
// /chat/completions).
func dummyServer(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

// cannedReply returns a handler that answers /chat/completions with a
// fixed assistant message.
func cannedReply(content string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"role": "assistant", "content": content}},
			},
		})
	}
}

// slowReply answers after d, or bails out early if the client
// disconnects (so the per-request timeout path can be exercised without
// blocking server shutdown).
func slowReply(d time.Duration, content string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(d):
		case <-r.Context().Done():
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"role": "assistant", "content": content}},
			},
		})
	}
}

// Start spawns the binary wired to a default dummy server that replies
// "pong". Use StartWithServer for custom upstream behaviour.
func Start(t *testing.T, args ...string) *Harness {
	url := dummyServer(t, cannedReply("pong"))
	return StartWithServer(t, url, nil, args...)
}

// StartWithServer spawns the binary configured to talk to serverURL.
// extraEnv layers additional env vars (e.g. ASK_LLM_REQUEST_TIMEOUT) on
// top of the hermetic base config.
func StartWithServer(t *testing.T, serverURL string, extraEnv map[string]string, args ...string) *Harness {
	t.Helper()

	binary := os.Getenv("ASK_LLM_TEST_BINARY")
	if binary == "" {
		t.Skip("ASK_LLM_TEST_BINARY not set; run via `make test-e2e`")
	}

	env := map[string]string{
		"ASK_LLM_BASE_URL": serverURL,
		"ASK_LLM_MODEL":    "dummy-model",
	}
	for k, v := range extraEnv {
		env[k] = v
	}

	cmd := exec.Command(binary, args...)
	cmd.Env = buildEnv(env)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	// Server logs go to stderr; surface them with `go test -v`.
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("start binary: %v", err)
	}

	// The binary is opened the way a dual-era MCP client opens it, with
	// nlink-jp/mcp's client (organization ADR-030 §6): nothing here
	// writes the handshake by hand.
	conn, err := client.NewLineConn(stdout, stdin, func() { _ = cmd.Process.Kill() }, client.LineOptions{})
	if err != nil {
		t.Fatalf("line conn: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cl, err := client.Open(ctx, conn, client.Options{Client: mcp.Implementation{Name: "e2e", Version: "0"}})
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("open: %v", err)
	}

	h := &Harness{t: t, cmd: cmd, stdin: stdin, cl: cl}
	t.Cleanup(h.Close)
	return h
}

// buildEnv starts from the process environment, strips any pre-existing
// ASK_LLM_* / OPENAI_* keys so the developer's shell cannot leak into
// the hermetic run, then layers the given overrides.
func buildEnv(overrides map[string]string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "ASK_LLM_") || strings.HasPrefix(kv, "OPENAI_") {
			continue
		}
		env = append(env, kv)
	}
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	return env
}

// Close gracefully shuts the server down by closing stdin and waiting.
func (h *Harness) Close() {
	_ = h.cl.Close()
	_ = h.stdin.Close()
	_ = h.cmd.Wait()
}

// Client is the opened MCP client, for what CallTool does not cover.
func (h *Harness) Client() *client.Client { return h.cl }

// CallTool calls one tool: it returns the inner text from the first
// content block and the isError flag. A protocol error is err.
func (h *Harness) CallTool(name string, arguments any, timeout time.Duration) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	res, err := h.cl.CallTool(ctx, name, arguments, nil)
	if err != nil {
		return "", false, err
	}
	var block struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if len(res.Content) == 0 {
		return "", res.IsError, fmt.Errorf("tools/call returned no content")
	}
	if err := json.Unmarshal(res.Content[0], &block); err != nil {
		return "", res.IsError, fmt.Errorf("parse content block: %w", err)
	}
	return block.Text, res.IsError, nil
}
