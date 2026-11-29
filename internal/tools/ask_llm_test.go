package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/nlink-jp/mcp/client"
	"github.com/nlink-jp/mcptool"
	"github.com/nlink-jp/mcptool/tooltest"

	"github.com/nlink-jp/ask-llm-mcp/internal/toolerr"
)

type fakeAsker struct {
	gotPrompt string
	reply     string
	err       error
}

func (f *fakeAsker) Ask(ctx context.Context, prompt string) (string, error) {
	f.gotPrompt = prompt
	return f.reply, f.err
}

// serverOver builds the MCP server cmd builds, over asker, logging into log.
func serverOver(asker Asker, log *bytes.Buffer) tooltest.NewServer {
	return func(t testing.TB) *mcptool.Server {
		logger := slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
		ms, err := mcptool.New(mcptool.Info{Name: "ask-llm-mcp", Version: "test"}, mcptool.Options{Logger: logger})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range Registry(asker) {
			if err := r.Register(ms, logger); err != nil {
				t.Fatal(err)
			}
		}
		return ms
	}
}

// call sends one ask_llm call and returns its text and isError.
func call(t *testing.T, asker Asker, args string) (string, bool) {
	t.Helper()
	var log bytes.Buffer
	res := tooltest.Call(t, tooltest.Open(t, serverOver(asker, &log)), "ask_llm", args)
	var block struct{ Text string }
	if len(res.Content) != 1 || json.Unmarshal(res.Content[0], &block) != nil {
		t.Fatalf("content = %s", res.Content)
	}
	return block.Text, res.IsError
}

// The answer comes back as one plain text block, exactly as the model gave
// it, and the call is logged with its outcome.
func TestTheAnswerComesBackAsIs(t *testing.T) {
	fa := &fakeAsker{reply: "hello <back> & \"more\""}
	var log bytes.Buffer
	res := tooltest.Call(t, tooltest.Open(t, serverOver(fa, &log)), "ask_llm", `{"prompt":"hi llm"}`)
	var block struct{ Type, Text string }
	if res.IsError || len(res.Content) != 1 || json.Unmarshal(res.Content[0], &block) != nil || block.Type != "text" || block.Text != fa.reply {
		t.Fatalf("result = %s (isError=%v)", res.Content, res.IsError)
	}
	if fa.gotPrompt != "hi llm" {
		t.Errorf("prompt forwarded = %q", fa.gotPrompt)
	}
	if !strings.Contains(log.String(), "tool call ok") || !strings.Contains(log.String(), "tool=ask_llm") {
		t.Errorf("log = %q", log.String())
	}
}

// Every refusal, whole: an empty prompt is the handler's, the rest mcptool's.
// None of them reaches the model.
func TestRefusalsAreAnsweredWhole(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{`{"prompt":""}`, `{"code":"invalid_arguments","message":"prompt must not be empty","details":{"argument":"prompt"}}`},
		{`{"prompt":"   "}`, `{"code":"invalid_arguments","message":"prompt must not be empty","details":{"argument":"prompt"}}`},
		{`{"prompt":"\t\n"}`, `{"code":"invalid_arguments","message":"prompt must not be empty","details":{"argument":"prompt"}}`},
		{`{}`, `{"code":"missing_argument","message":"missing required argument \"prompt\"","details":{"argument":"prompt"}}`},
		{`{"prompt":"x","extra":"oops"}`, `{"code":"invalid_arguments","message":"unknown argument \"extra\"","details":{"argument":"extra"}}`},
		{`{"Prompt":"x"}`, `{"code":"invalid_arguments","message":"unknown argument \"Prompt\"","details":{"argument":"Prompt"}}`},
		{`{"prompt":1}`, `{"code":"invalid_arguments","message":"argument \"prompt\" must be a string","details":{"argument":"prompt"}}`},
	} {
		asker := &fakeAsker{reply: "should not run"}
		if text, isErr := call(t, asker, tc.args); !isErr || text != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.args, text, tc.want)
		}
		if asker.gotPrompt != "" {
			t.Errorf("%s: the model was asked %q", tc.args, asker.gotPrompt)
		}
	}
}

// The model's failure keeps its code, message and details; an error with no
// code is internal_error, its text as it is.
func TestFailuresKeepTheirCode(t *testing.T) {
	up := mcptool.NewError(toolerr.CodeUpstreamTimeout, "llm call exceeded per-request timeout").With("timeout_s", 180)
	if text, isErr := call(t, &fakeAsker{err: up}, `{"prompt":"hi"}`); !isErr ||
		text != `{"code":"upstream_timeout","message":"llm call exceeded per-request timeout","details":{"timeout_s":180}}` {
		t.Errorf("upstream: %s", text)
	}
	if text, isErr := call(t, &fakeAsker{err: errors.New("disk <on> fire")}, `{"prompt":"hi"}`); !isErr ||
		text != `{"code":"internal_error","message":"disk <on> fire"}` {
		t.Errorf("unclassified: %s", text)
	}
}

// ADR-030 §7: the server against the three probe clients, and ADR-021 §10's
// schema contract (no tool returns a path).
func TestTheProbesAndTheSchemaContract(t *testing.T) {
	var log bytes.Buffer
	tooltest.ProbeMatrix(t, serverOver(&fakeAsker{}, &log))
	tooltest.SchemaContract(t, serverOver(&fakeAsker{}, &log)(t), tooltest.Contract{})
}

func TestAskLLMTool_Descriptor(t *testing.T) {
	tool := AskLLMTool()
	if tool.Name != "ask_llm" {
		t.Errorf("name = %q, want ask_llm", tool.Name)
	}
	if tool.InputSchema == nil {
		t.Error("InputSchema empty")
	}
	// Sanity-check the schema parses as JSON so a typo in the literal
	// fails the test instead of the runtime.
	var schema map[string]any
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Fatalf("schema not JSON: %v", err)
	}
	if schema["type"] != "object" {
		t.Errorf("schema type = %v, want object", schema["type"])
	}
}

// Each call the handler sees is logged: its start at Debug, its outcome at
// Info with the latency — the answer's size when it succeeds, the error when
// it fails. The prompt reaches the model exactly as sent.
func TestEachCallIsLogged(t *testing.T) {
	var log bytes.Buffer
	fa := &fakeAsker{reply: "four"}
	tooltest.Call(t, tooltest.Open(t, serverOver(fa, &log)), "ask_llm", `{"prompt":"  two plus two?  "}`)
	if fa.gotPrompt != "  two plus two?  " {
		t.Errorf("prompt forwarded = %q", fa.gotPrompt)
	}
	for _, want := range []string{"level=DEBUG msg=\"tool call begin\" tool=ask_llm", "level=INFO msg=\"tool call ok\" tool=ask_llm latency=", "bytes=4"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("log lacks %q:\n%s", want, log.String())
		}
	}
	log.Reset()
	up := mcptool.NewError(toolerr.CodeUpstreamError, "boom")
	tooltest.Call(t, tooltest.Open(t, serverOver(&fakeAsker{err: up}, &log)), "ask_llm", `{"prompt":"hi"}`)
	if !strings.Contains(log.String(), "level=INFO msg=\"tool call failed\" tool=ask_llm latency=") || !strings.Contains(log.String(), "err=\"upstream_error: boom\"") {
		t.Errorf("a failed call is not logged as before:\n%s", log.String())
	}
}

// blockingAsker waits for its ctx: the call's, which a cancellation ends.
type blockingAsker struct{ ended chan error }

func (b *blockingAsker) Ask(ctx context.Context, _ string) (string, error) {
	select {
	case <-ctx.Done():
		b.ended <- ctx.Err()
		return "", ctx.Err()
	case <-time.After(5 * time.Second):
		b.ended <- nil
		return "late", nil
	}
}

// notifications/cancelled reaches the model call: the ctx the asker gets is
// the call's own, and it ends when the client cancels.
func TestACancelledCallCancelsTheModelCall(t *testing.T) {
	var log bytes.Buffer
	b := &blockingAsker{ended: make(chan error, 1)}
	cl := tooltest.OpenWith(t, serverOver(b, &log), client.Options{CancelNotice: true})
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := cl.CallTool(ctx, "ask_llm", json.RawMessage(`{"prompt":"hi"}`), nil); err == nil {
		t.Fatal("the cancelled call returned a result")
	}
	select {
	case err := <-b.ended:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the model call ended with %v, want context.Canceled", err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("the model call never ended")
	}
}
