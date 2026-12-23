package personalagent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func mustCopyContextContract(t *testing.T, input CopyContextInput, instructions string, tools []map[string]any, model string) CopyTurnContext {
	t.Helper()
	contract, err := copyContextContract(input, instructions, tools, model)
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func TestBuildCopyContextPlans(t *testing.T) {
	selection := CopyContextInput{ProjectID: "demo", TaskID: "T1", UIClientID: "browser012345", NavigationRevision: 3}
	tools := []map[string]any{{"name": "get_task"}}
	base := "trusted developer instruction"
	history := []Message{{ID: "msg-1", Content: "PRIVATE_RECORDED_MESSAGE", Role: "user"}}
	for _, tc := range []struct {
		name         string
		conversation Conversation
		native       string
		mode         string
		recovery     bool
		reject       bool
	}{
		{name: "fresh", mode: "copy_history_tool"},
		{name: "native", conversation: Conversation{NativeSessions: map[string]string{"codex": "native"}, Messages: history}, native: "native", mode: "copy_native_session"},
		{name: "legacy native", conversation: Conversation{Turns: []Turn{{ProviderID: "codex", NativeSessionID: "old"}}, Messages: history}, native: "old", mode: "copy_native_session"},
		{name: "recover local history", conversation: Conversation{Messages: history}, mode: "copy_history_tool", recovery: true},
		{name: "uncertain creation", conversation: Conversation{Messages: history, CopyThreadPending: true}, reject: true},
		{name: "known native with pending", conversation: Conversation{NativeSessions: map[string]string{"codex": "native"}, CopyThreadPending: true}, native: "native", mode: "copy_native_session"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, _ := json.Marshal(tc.conversation)
			plan, err := buildCopyContext(tc.conversation, selection, base, tools, "model")
			if tc.reject {
				if err == nil || !strings.Contains(err.Error(), "sem confirmação") {
					t.Fatalf("uncertain session not rejected: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantContract := mustCopyContextContract(t, selection, base, tools, "model")
			e := plan.Context.Evidence
			if plan.NativeSessionID != tc.native || plan.TransferMode != tc.mode || e == nil || e.SchemaVersion != 1 ||
				e.HistoryRecoveryRequested != tc.recovery || e.LocalHistoryRecords != len(tc.conversation.Messages) ||
				e.ToolCount != len(tools) || plan.Context.Contract != wantContract.Contract ||
				plan.Context.CopyContextInput != selection {
				t.Fatalf("unexpected plan: %+v", plan)
			}
			var wantIDs []string
			for _, m := range tc.conversation.Messages {
				wantIDs = append(wantIDs, m.ID)
			}
			if !reflect.DeepEqual(plan.LocalHistoryMessageIDs, wantIDs) {
				t.Fatalf("local record IDs: got %v want %v", plan.LocalHistoryMessageIDs, wantIDs)
			}
			instructionSum := sha256.Sum256([]byte(plan.DeveloperInstructions))
			catalog, _ := json.Marshal(tools)
			catalogSum := sha256.Sum256(catalog)
			if e.DeveloperInstructionsSHA256 != hex.EncodeToString(instructionSum[:]) || e.ToolCatalogSHA256 != hex.EncodeToString(catalogSum[:]) {
				t.Fatal("evidence does not match the planned adapter inputs")
			}
			if !strings.Contains(plan.DeveloperInstructions, `"task_id":"T1"`) ||
				strings.Contains(plan.DeveloperInstructions, selection.UIClientID) ||
				strings.Contains(plan.DeveloperInstructions, "PRIVATE_RECORDED_MESSAGE") ||
				strings.Contains(plan.DeveloperInstructions, "recupere read_copy_history") != tc.recovery {
				t.Fatalf("incorrect instruction boundary: %s", plan.DeveloperInstructions)
			}
			after, _ := json.Marshal(tc.conversation)
			if string(before) != string(after) {
				t.Fatal("builder mutated conversation")
			}
		})
	}
}

func TestBuildCopyContextEvidenceChangesWithoutForking(t *testing.T) {
	c := Conversation{NativeSessions: map[string]string{"codex": "same-thread"}}
	input := CopyContextInput{ProjectID: "first", UIClientID: "tab-one"}
	tools := []map[string]any{{"name": "get_task"}}
	first, err := buildCopyContext(c, input, "base", tools, "model")
	if err != nil {
		t.Fatal(err)
	}
	input.UIClientID = "tab-two"
	input.NavigationRevision = 9
	browser, err := buildCopyContext(c, input, "base", tools, "model")
	if err != nil {
		t.Fatal(err)
	}
	if first.Context.Contract != browser.Context.Contract || *first.Context.Evidence != *browser.Context.Evidence {
		t.Fatal("browser navigation must not alter adapter fingerprints")
	}
	input.ProjectID = "second"
	second, err := buildCopyContext(c, input, "base", tools, "model")
	if err != nil {
		t.Fatal(err)
	}
	if first.Context.Contract == second.Context.Contract ||
		first.Context.Evidence.DeveloperInstructionsSHA256 == second.Context.Evidence.DeveloperInstructionsSHA256 ||
		first.Context.Evidence.ToolCatalogSHA256 != second.Context.Evidence.ToolCatalogSHA256 ||
		second.NativeSessionID != first.NativeSessionID {
		t.Fatal("project change should change context, not native identity")
	}
	toolChange, err := buildCopyContext(c, input, "base", []map[string]any{{"name": "other"}}, "model")
	if err != nil {
		t.Fatal(err)
	}
	if toolChange.Context.Evidence.ToolCatalogSHA256 == second.Context.Evidence.ToolCatalogSHA256 || toolChange.NativeSessionID != second.NativeSessionID {
		t.Fatal("tool catalog change must be observable without replacing thread")
	}
}

func TestBuildCopyContextRejectsUnserializableToolCatalog(t *testing.T) {
	plan, err := buildCopyContext(Conversation{}, CopyContextInput{}, "base", []map[string]any{{"bad": make(chan int)}}, "model")
	if err == nil || plan.Context.Contract != "" {
		t.Fatalf("invalid schema produced context: %+v %v", plan, err)
	}
}

func TestLegacyCopyContextEvidenceRemainsUnknown(t *testing.T) {
	var context CopyTurnContext
	if err := json.Unmarshal([]byte(`{"project_id":"demo","contract":"legacy"}`), &context); err != nil {
		t.Fatal(err)
	}
	if context.Evidence != nil {
		t.Fatal("legacy turn invented evidence")
	}
}
