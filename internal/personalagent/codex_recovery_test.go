package personalagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestCodexRecoveryProtocolDecoding(t *testing.T) {
	for _, parse := range []func(json.RawMessage) (string, error){parseThreadID, parseTurnID} {
		for _, body := range []string{"{", "{}", "null"} {
			if _, err := parse(json.RawMessage(body)); err == nil {
				t.Errorf("accepted invalid identity %q", body)
			}
		}
	}
	models, next, err := parseModelPage(json.RawMessage(`{"data":[{},{"id":"fallback","hidden":true},{"model":"primary","id":"ignored","supportedReasoningEfforts":[{"reasoningEffort":"high"}]}],"nextCursor":"next"}`))
	if err != nil || len(models) != 2 || next != "next" || models[0].ID != "fallback" || models[0].Selectable || models[1].ID != "primary" || !models[1].Selectable || len(models[1].ReasoningEfforts) != 1 {
		t.Fatalf("model page=%+v %s %v", models, next, err)
	}
	if _, _, err := parseModelPage(json.RawMessage("{")); err == nil {
		t.Fatal("malformed catalog accepted")
	}
	for _, raw := range []string{"{", `{"threadId":"wrong","turnId":"t","tokenUsage":{"last":{"totalTokens":2},"modelContextWindow":20}}`, `{"threadId":"s","turnId":"wrong","tokenUsage":{"last":{"totalTokens":2},"modelContextWindow":20}}`, `{"threadId":"s","turnId":"t","tokenUsage":{"last":{"totalTokens":2},"modelContextWindow":0}}`, `{"threadId":"s","turnId":"t","tokenUsage":{"last":{"totalTokens":0},"modelContextWindow":20}}`} {
		if got := parseCodexContextUsage(json.RawMessage(raw), "s", "t"); got != nil {
			t.Fatalf("invalid usage accepted: %s => %+v", raw, got)
		}
	}
	if got := parseCodexContextUsage(json.RawMessage(`{"threadId":"s","turnId":"t","tokenUsage":{"last":{"totalTokens":2},"modelContextWindow":20}}`), "s", "t"); got == nil || got.Tokens != 2 || got.Window != 20 {
		t.Fatalf("usage=%+v", got)
	}
	if decisionAvailable(nil, "accept", "item/commandExecution/requestApproval") || !decisionAvailable(nil, "accept", "item/fileChange/requestApproval") || decisionAvailable(map[string]any{"availableDecisions": "accept"}, "accept", "item/fileChange/requestApproval") || !decisionAvailable(map[string]any{"availableDecisions": []any{"accept", "decline"}}, "accept", "command") || decisionAvailable(map[string]any{"availableDecisions": []any{"decline"}}, "accept", "command") {
		t.Fatal("decision policy mismatch")
	}
}

type recoveryWriteCloser struct{ io.Writer }

func (recoveryWriteCloser) Close() error { return nil }

func recoveryRPCClient(writer io.Writer) *appServerClient {
	return &appServerClient{stdin: recoveryWriteCloser{writer}, messages: make(chan rpcMessage, 10), readErrors: make(chan error, 2)}
}

func TestCodexRecoveryRPCFailuresAndQueue(t *testing.T) {
	var b bytes.Buffer
	c := recoveryRPCClient(&b)
	c.read(strings.NewReader("{\"method\":\"note\"}\n{\"id\":2,\"result\":{}}\n{\"id\":\"1\",\"error\":{\"code\":-32000,\"message\":\"denied\"}}\n"))
	if _, err := c.Call(context.Background(), "fixture", nil); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("RPC error=%v", err)
	}
	if got, err := c.Next(context.Background()); err != nil || got.Method != "note" {
		t.Fatalf("queued note=%+v %v", got, err)
	}
	if got, err := c.Next(context.Background()); err != nil || string(got.ID) != "2" {
		t.Fatalf("queued reply=%+v %v", got, err)
	}
	if _, err := c.Next(context.Background()); err == nil || !strings.Contains(err.Error(), "closed its output") {
		t.Fatalf("closed output error=%v", err)
	}
	c = recoveryRPCClient(&b)
	c.read(strings.NewReader("invalid\n"))
	if _, err := c.Next(context.Background()); err == nil || !strings.Contains(err.Error(), "decode JSON-RPC") {
		t.Fatalf("malformed output error=%v", err)
	}
	c = recoveryRPCClient(&b)
	c.read(strings.NewReader(strings.Repeat("x", 4*1024*1024+1)))
	if _, err := c.Next(context.Background()); err == nil || !strings.Contains(err.Error(), "token too long") {
		t.Fatalf("oversize output error=%v", err)
	}
	c = recoveryRPCClient(&b)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Call(ctx, "fixture", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error=%v", err)
	}
	if err := c.Notify("fixture", make(chan int)); err == nil {
		t.Fatal("invalid RPC value encoded")
	}
	if err := c.RespondError(json.RawMessage("invalid"), 1, "denied"); err == nil {
		t.Fatal("invalid RPC ID encoded")
	}
	if err := c.RespondError(json.RawMessage("7"), 1, "denied"); err != nil {
		t.Fatal(err)
	}
	if mustJSON(make(chan int)) != "null" {
		t.Fatal("unsupported fallback")
	}
	c = recoveryRPCClient(recoveryFailWriter{})
	if _, err := c.Call(context.Background(), "fixture", nil); err == nil {
		t.Fatal("write failure ignored")
	}
}
