package personalagent

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestCodexProtocolHelper is re-executed by a small script in a temporary
// directory. It only speaks the expected JSON-RPC protocol over stdio; no
// actual provider, credentials, external network or model is used.
func TestCodexProtocolHelper(t *testing.T) {
	mode := os.Getenv("COCKPIT_TEST_CODEX_PROTOCOL")
	if mode == "" {
		return
	}
	if os.Args[len(os.Args)-1] == "--version" {
		fmt.Println("codex test-version")
		os.Exit(0)
	}
	enc := json.NewEncoder(os.Stdout)
	emit := func(value any) {
		if enc.Encode(value) != nil {
			os.Exit(2)
		}
	}
	response := func(id any, result any) { emit(map[string]any{"jsonrpc": "2.0", "id": id, "result": result}) }
	notification := func(method string, params any) {
		emit(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	}
	scanner := bufio.NewScanner(os.Stdin)
	requestedTool, requestedApproval := false, false
	for scanner.Scan() {
		var message struct {
			ID     any            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
			Result map[string]any `json:"result"`
		}
		if json.Unmarshal(scanner.Bytes(), &message) != nil {
			os.Exit(3)
		}
		params := message.Params
		fail := func(reason string) {
			emit(map[string]any{"jsonrpc": "2.0", "id": message.ID, "error": map[string]any{"code": -32000, "message": reason}})
		}
		switch message.Method {
		case "initialize":
			response(message.ID, map[string]any{})
		case "initialized":
		case "model/list":
			if params["cursor"] == "next" {
				response(message.ID, map[string]any{"data": []map[string]any{{"id": "hidden", "hidden": true}}})
			} else {
				response(message.ID, map[string]any{"data": []map[string]any{{"model": "model-fast", "displayName": "Fast", "isDefault": true, "supportedReasoningEfforts": []map[string]string{{"reasoningEffort": "high"}}}, {"displayName": "Missing ID"}}, "nextCursor": "next"})
			}
		case "thread/start":
			if mode == "resume" || mode == "mismatch" {
				fail("resume unexpectedly started new thread")
				continue
			}
			if params["sandbox"] != "read-only" || params["approvalPolicy"] != "on-request" || params["developerInstructions"] != "trusted instructions" || params["dynamicTools"] == nil {
				fail("invalid thread boundary")
				continue
			}
			response(message.ID, map[string]any{"thread": map[string]string{"id": "native"}})
		case "thread/resume":
			if params["threadId"] != "native" {
				fail("unexpected native thread")
				continue
			}
			id := "native"
			if mode == "mismatch" {
				id = "replacement"
			}
			response(message.ID, map[string]any{"thread": map[string]string{"id": id}})
		case "turn/start":
			input, ok := params["input"].([]any)
			if !ok || len(input) != 1 || input[0].(map[string]any)["text"] != "user message" || params["threadId"] != "native" || params["effort"] != "high" {
				fail("invalid turn input")
				continue
			}
			response(message.ID, map[string]any{"turn": map[string]string{"id": "turn-native"}})
			notification("thread/tokenUsage/updated", map[string]any{"threadId": "native", "turnId": "turn-native", "tokenUsage": map[string]any{"last": map[string]int{"totalTokens": 12}, "modelContextWindow": 128}})
			notification("item/agentMessage/delta", map[string]string{"delta": "hello "})
			notification("error", map[string]any{"willRetry": true, "message": "retry"})
			notification("item/started", map[string]string{"itemId": "item"})
			emit(map[string]any{"id": 101, "method": "item/tool/call", "params": map[string]any{"tool": "get_current_context", "arguments": map[string]any{}}})
			emit(map[string]any{"id": 102, "method": "item/commandExecution/requestApproval", "params": map[string]any{"itemId": "cmd", "availableDecisions": []string{"decline"}}})
		case "":
			switch message.ID {
			case float64(101):
				if message.Result["success"] != true {
					os.Exit(4)
				}
				items := message.Result["contentItems"].([]any)
				if items[0].(map[string]any)["text"] != "observed state" {
					os.Exit(4)
				}
				requestedTool = true
			case float64(102):
				if message.Result["decision"] != "decline" {
					os.Exit(5)
				}
				requestedApproval = true
			}
			if requestedTool && requestedApproval {
				notification("item/agentMessage/delta", map[string]string{"delta": "world"})
				status := "completed"
				if mode == "failed" {
					status = "failed"
				}
				notification("turn/completed", map[string]any{"turn": map[string]string{"status": status}})
			}
		default:
			fail("unexpected method: " + message.Method)
		}
	}
	os.Exit(0)
}

func fakeCodexProtocolBinary(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Codex protocol fixture requires POSIX shell")
	}
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "codex-fixture")
	quoted := "'" + strings.ReplaceAll(path, "'", "'\\''") + "'"
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexec "+quoted+" -test.run '^TestCodexProtocolHelper$' -- \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return binary
}

func TestCodexProtocolCatalogPagination(t *testing.T) {
	t.Setenv("COCKPIT_TEST_CODEX_PROTOCOL", "catalog")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	catalog, err := NewCodexAdapter(fakeCodexProtocolBinary(t)).Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Models) != 2 || catalog.Models[0].ID != "model-fast" || !catalog.Models[0].Default || len(catalog.Models[0].ReasoningEfforts) != 1 || catalog.Models[1].Selectable || catalog.CLIVersion != "codex test-version" {
		t.Fatalf("catalog=%+v", catalog)
	}
}

func TestCodexProtocolRunLifecycle(t *testing.T) {
	for _, tc := range []struct{ mode, native, wantError string }{
		{"start", "", ""},
		{"resume", "native", ""},
		{"mismatch", "native", "different thread ID"},
		{"failed", "", "did not complete"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Setenv("COCKPIT_TEST_CODEX_PROTOCOL", tc.mode)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			delta := ""
			var status []string
			starts, checkpoints, tools, approvals := 0, 0, 0, 0
			request := RunRequest{
				ModelID: "model-fast", Workspace: t.TempDir(), Prompt: "user message", ReasoningEffort: "high", ApprovalPolicy: "on-request", Sandbox: "read-only",
				NativeSessionID: tc.native, DeveloperInstructions: "trusted instructions", Tools: []map[string]any{{"name": "get_current_context"}},
				OnNativeThreadStarting: func() error { starts++; return nil },
				OnNativeSession: func(id string) error {
					if id != "native" {
						t.Errorf("unexpected ID=%s", id)
					}
					checkpoints++
					return nil
				},
				OnStatus: func(value string) { status = append(status, value) },
				OnToolCall: func(_ context.Context, tool string, arguments json.RawMessage) (string, error) {
					tools++
					if tool != "get_current_context" || string(arguments) != "{}" {
						t.Errorf("tool=%s arguments=%s", tool, arguments)
					}
					return "observed state", nil
				},
			}
			got, err := NewCodexAdapter(fakeCodexProtocolBinary(t)).RunTurn(ctx, request, func(value string) { delta += value }, func(r ApprovalRequest) (string, error) {
				approvals++
				if r.Method != "item/commandExecution/requestApproval" {
					t.Errorf("approval=%+v", r)
				}
				return "accept", nil
			})
			if tc.wantError == "" && err != nil || tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("result=%+v error=%v", got, err)
			}
			if tc.mode == "mismatch" {
				if starts != 0 || checkpoints != 0 || tools != 0 {
					t.Fatal("replacement thread used")
				}
				return
			}
			wantStarts := 0
			if tc.native == "" {
				wantStarts = 1
			}
			if starts != wantStarts || checkpoints != 1 || tools != 1 || approvals != 1 || delta != "hello world" || got.NativeSessionID != "native" || got.NativeTurnID != "turn-native" || got.ContextUsage == nil || got.ContextUsage.Tokens != 12 || len(got.Events) != 2 || got.Events[1].Decision != "decline" || len(status) != 2 {
				t.Fatalf("result=%+v delta=%q starts=%d checkpoints=%d tools=%d approval=%d status=%v", got, delta, starts, checkpoints, tools, approvals, status)
			}
		})
	}
}
