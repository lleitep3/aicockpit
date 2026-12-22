package personalagent

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCopyProfile(t *testing.T) {
	profile, err := loadCopyProfile()
	if err != nil || profile.ID != "copy" || profile.Version == "" || profile.RuntimeReady {
		t.Fatalf("profile=%+v, err=%v", profile, err)
	}
	instructions, err := copyDeveloperInstructions()
	if err != nil || !strings.Contains(instructions, "Você é Copy") || !strings.Contains(instructions, "Gerenciamento de estado") {
		t.Fatalf("missing developer instructions: %v", err)
	}
}

func TestCopySessionSeparatesIdentityFromUserInput(t *testing.T) {
	service, adapter := newAssistantTestService(t, "get_cockpit_state", "{}")
	session, err := service.CreateAssistantSession(context.Background(), "model-fast", "")
	if err != nil || session.AgentID != "copy" || len(session.Messages) != 0 {
		t.Fatalf("session identity or initial messages invalid: %v", err)
	}
	if _, err := service.StartTurn(session.ID, "Quais são as demandas?", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case request := <-adapter.requests:
		if request.Prompt != "Quais são as demandas?" || !strings.Contains(request.DeveloperInstructions, "Você é Copy") || request.Sandbox != "read-only" {
			t.Fatal("instructions and user prompt not separated")
		}
		if request.OnNativeThreadStarting == nil || request.OnNativeSession == nil {
			t.Fatal("native session continuity callbacks were not registered")
		}
		seen := map[string]bool{}
		for _, spec := range request.Tools {
			name, ok := spec["name"].(string)
			if !ok || seen[name] {
				t.Fatalf("invalid or duplicate tool: %v", spec["name"])
			}
			seen[name] = true
		}
		for _, spec := range append((ToolRegistry{}).Specs(), copyToolSpecs()...) {
			if !seen[spec["name"].(string)] {
				t.Fatalf("missing tool %s", spec["name"])
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("provider request not received")
	}
	select {
	case <-adapter.toolReply:
	case <-time.After(2 * time.Second):
		t.Fatal("state tool did not reply")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	saved, err := service.Conversation(session.ID)
	if err != nil || len(saved.Messages) != 2 || saved.Messages[0].Content != "Quais são as demandas?" || saved.Turns[0].AgentID != "copy" {
		t.Fatalf("saved session violates message contract: %v", err)
	}
}

func TestCopyUsesDefaultCodexModelWithoutClientSelection(t *testing.T) {
	service, adapter := newAssistantTestService(t, "get_cockpit_state", "{}")
	session, err := service.CreateAssistantSession(context.Background(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if session.Selection.ProviderID != "codex" || session.Selection.ModelID != "model-fast" || session.Selection.ApprovalPolicy != "on-request" {
		t.Fatalf("unexpected Copy defaults: %+v", session.Selection)
	}
	// The fallback is deterministic even if the catalog has no marked default.
	adapter.catalog.Models[0].Default = false
	fallback, err := service.CreateAssistantSession(context.Background(), "", "")
	if err != nil || fallback.Selection.ModelID != "model-fast" {
		t.Fatalf("fallback model=%q, error=%v", fallback.Selection.ModelID, err)
	}
}
