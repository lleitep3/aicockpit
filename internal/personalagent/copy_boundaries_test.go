package personalagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func copyBoundaryFixture(t *testing.T) (*Service, Conversation, ProjectTask) {
	t.Helper()
	s, _ := newAssistantTestService(t, "get_cockpit_state", "{}")
	if err := s.store.SaveProject(Project{ID: "demo", Name: "Demo"}); err != nil {
		t.Fatal(err)
	}
	c, err := s.CreateAssistantSession(context.Background(), "model-fast", "")
	if err != nil {
		t.Fatal(err)
	}
	arguments := json.RawMessage(`{"project_id":"demo","title":"Corrigir login","objective":"Corrigir erro","deliverable":"Correção validada","workflow_id":"bugfix","acceptance_criteria":["Sem regressão"]}`)
	raw, err := s.executeCopyTool(context.Background(), c.ID, "turn", "create_demand", arguments)
	if err != nil {
		t.Fatal(err)
	}
	var task ProjectTask
	if err := json.Unmarshal([]byte(raw), &task); err != nil {
		t.Fatal(err)
	}
	c.Turns = []Turn{{ID: "turn", Status: "running", CopyContext: &CopyTurnContext{CopyContextInput: CopyContextInput{ProjectID: "demo", TaskID: task.ID}}}}
	c.Messages = []Message{{ID: "earlier", Role: "user", Content: "previous request"}, {ID: "hidden", Role: "system", Content: "not for recovery"}, {ID: "empty", Role: "assistant", Content: " "}, {ID: "current", TurnID: "turn", Role: "user", Content: "current request"}}
	if err := s.store.Save(c); err != nil {
		t.Fatal(err)
	}
	return s, c, task
}

func TestCopyValidatedSelectionBoundary(t *testing.T) {
	s, _, task := copyBoundaryFixture(t)
	for _, tc := range []struct {
		name    string
		input   CopyContextInput
		wantErr bool
	}{
		{"empty", CopyContextInput{}, false},
		{"invalid browser", CopyContextInput{UIClientID: "bad"}, true},
		{"negative revision", CopyContextInput{NavigationRevision: -1}, true},
		{"task without project", CopyContextInput{TaskID: task.ID}, true},
		{"unknown project", CopyContextInput{ProjectID: "unknown"}, true},
		{"project only", CopyContextInput{ProjectID: "demo"}, false},
		{"wrong task", CopyContextInput{ProjectID: "demo", TaskID: "unknown"}, true},
		{"known task", CopyContextInput{ProjectID: "demo", TaskID: task.ID, UIClientID: "browser_0123456789"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := s.validateCopyContext(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("input=%+v, error=%v", tc.input, err)
			}
		})
	}
	instructions := copyContextInstructions("base", CopyContextInput{ProjectID: "demo", UIClientID: "private_browser_id", NavigationRevision: 17}, true)
	if !strings.Contains(instructions, "read_copy_history") || strings.Contains(instructions, "private_browser_id") {
		t.Fatalf("instructions=%s", instructions)
	}
}

func TestCopyReadToolsRespectScopeAndPagination(t *testing.T) {
	s, c, task := copyBoundaryFixture(t)
	session, err := s.CreateConversation(context.Background(), "codex", "model-fast", "", "on-request", RoutingModeManual)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 13; i++ {
		session.Turns = append(session.Turns, Turn{ID: fmt.Sprintf("turn-%d", i), Status: "completed"})
	}
	if err := s.store.Save(session); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, tool, args, want string
		wantErr                bool
	}{
		{"project", "get_project", `{"project_id":"demo"}`, `"task_count":1`, false},
		{"missing project", "get_project", `{"project_id":"missing"}`, "", true},
		{"context", "get_current_context", `{}`, `"project_id":"demo"`, false},
		{"task", "get_task", fmt.Sprintf(`{"project_id":"demo","task_id":%q}`, task.ID), task.ID, false},
		{"missing task", "get_task", `{"project_id":"demo","task_id":"missing"}`, "", true},
		{"filtered task", "list_tasks", `{"project_id":"demo","query":"LOGIN","offset":-1}`, `"total":1`, false},
		{"nonmatching task", "list_tasks", `{"project_id":"demo","query":"no match","offset":99}`, `"total":0`, false},
		{"sessions", "list_sessions", `{"limit":1}`, `"active_in_process":false`, false},
		{"filtered sessions", "list_sessions", `{"project_id":"demo"}`, `[]`, false},
		{"missing session project", "list_sessions", `{"project_id":"missing"}`, "", true},
		{"session", "get_agent_session", fmt.Sprintf(`{"conversation_id":%q}`, session.ID), `"turn_count":13`, false},
		{"assistant not an agent session", "get_agent_session", fmt.Sprintf(`{"conversation_id":%q}`, c.ID), "", true},
		{"recovery", "read_copy_history", `{"offset":-1}`, `"content":"previous request"`, false},
		{"empty knowledge query", "search_knowledge", `{"query":" "}`, "", true},
		{"unsupported tool", "not_a_tool", `{}`, "", true},
		{"unknown args", "get_current_context", `{"extraneous":true}`, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.executeCopyTool(context.Background(), c.ID, "turn", tc.tool, json.RawMessage(tc.args))
			if (err != nil) != tc.wantErr || (!tc.wantErr && !strings.Contains(got, tc.want)) {
				t.Fatalf("output=%s error=%v", got, err)
			}
			if tc.tool == "read_copy_history" && (strings.Contains(got, "not for recovery") || strings.Contains(got, "current request")) {
				t.Fatalf("leaked context: %s", got)
			}
			if tc.tool == "get_agent_session" && !tc.wantErr && strings.Contains(got, `"id":"turn-0"`) {
				t.Fatalf("old turn outside bound: %s", got)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.executeCopyTool(ctx, c.ID, "turn", "get_current_context", json.RawMessage(`{}`)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled tool error=%v", err)
	}
	if _, err := s.executeCopyTool(context.Background(), c.ID, "missing", "get_current_context", json.RawMessage(`{}`)); err == nil {
		t.Fatal("unknown turn accepted")
	}
}

func TestCopyViewRejectsUnscopedTargets(t *testing.T) {
	s, c, task := copyBoundaryFixture(t)
	for _, tc := range []struct {
		name    string
		input   copyViewInput
		wantErr bool
	}{
		{"overview", copyViewInput{View: "overview", ProjectID: "demo"}, false},
		{"unrecognized route", copyViewInput{View: "https://example.org"}, true},
		{"session ID on overview", copyViewInput{View: "overview", SessionID: c.ID}, true},
		{"task ID on overview", copyViewInput{View: "overview", TaskID: task.ID}, true},
		{"missing project", copyViewInput{View: "overview", ProjectID: "missing"}, true},
		{"missing task scope", copyViewInput{View: "task", TaskID: task.ID}, true},
		{"unknown task", copyViewInput{View: "task", ProjectID: "demo", TaskID: "missing"}, true},
		{"valid task", copyViewInput{View: "task", ProjectID: "demo", TaskID: task.ID}, false},
		{"invalid session", copyViewInput{View: "session", SessionID: "invalid"}, true},
		{"valid session", copyViewInput{View: "session", SessionID: c.ID}, false},
		{"foreign project", copyViewInput{View: "session", SessionID: c.ID, ProjectID: "demo"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.resolveCopyView(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("target=%+v, err=%v", got, err)
			}
		})
	}
	result, err := s.showCopyOperationsView(context.Background(), c.ID, "turn", json.RawMessage(`{"view":"overview"}`))
	if err != nil || !strings.Contains(result, `"reason":"no_active_browser"`) || strings.Contains(result, `"verified":true`) {
		t.Fatalf("unconfirmed view: %s %v", result, err)
	}
}
func TestRuntimeApprovalGateWaitsForMatchingDecision(t *testing.T) {
	for _, decision := range []string{"accept", "decline", "cancel"} {
		t.Run(decision, func(t *testing.T) {
			s, _ := newAssistantTestService(t, "get_cockpit_state", "{}")
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			s.active["session"] = &activeTurn{turnID: "turn", cancel: cancel, approval: make(map[string]chan string)}
			_, events, unsubscribe := s.Subscribe("turn", 0)
			defer unsubscribe()
			type reply struct {
				decision string
				err      error
			}
			replies := make(chan reply, 1)
			go func() {
				d, e := s.awaitApproval(ctx, "session", "turn", ApprovalRequest{RequestID: "request", Method: "tool"})
				replies <- reply{d, e}
			}()
			select {
			case e := <-events:
				if e.Type != "approval_required" {
					t.Fatalf("event=%+v", e)
				}
			case <-ctx.Done():
				t.Fatal("no approval required event")
			}
			if err := s.DecideApproval("session", "old", "request", "accept"); err == nil {
				t.Fatal("stale turn accepted")
			}
			if err := s.DecideApproval("session", "turn", "old", "accept"); err == nil {
				t.Fatal("unknown request accepted")
			}
			if err := s.DecideApproval("session", "turn", "request", "approve"); err == nil {
				t.Fatal("invalid decision accepted")
			}
			if decision == "cancel" {
				cancel()
			} else if err := s.DecideApproval("session", "turn", "request", decision); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-replies:
				if decision == "cancel" {
					if got.decision != "decline" || !errors.Is(got.err, context.Canceled) {
						t.Fatalf("reply=%+v", got)
					}
				} else if got.decision != decision || got.err != nil {
					t.Fatalf("reply=%+v", got)
				}
			case <-time.After(time.Second):
				t.Fatal("approval did not resolve")
			}
			if err := s.DecideApproval("session", "turn", "request", "accept"); err == nil {
				t.Fatal("consumed request accepted")
			}
		})
	}
}
