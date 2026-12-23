package personalagent

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestOpenCopySessionReusesUntilExplicitNew(t *testing.T) {
	s, _ := newAssistantTestService(t, "get_cockpit_state", "{}")
	ctx := context.Background()
	first, created, err := s.OpenAssistantSession(ctx, "model-fast", "", false)
	if err != nil || !created {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	again, created, err := s.OpenAssistantSession(ctx, "", "", false)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("unexpected replacement: %v", err)
	}
	next, created, err := s.OpenAssistantSession(ctx, "model-fast", "", true)
	if err != nil || !created || next.ID == first.ID {
		t.Fatalf("explicit new: %v", err)
	}
	if _, err := s.Conversation(first.ID); err != nil {
		t.Fatal("old history lost")
	}
	again, created, err = s.OpenAssistantSession(ctx, "", "", false)
	if err != nil || created || again.ID != next.ID {
		t.Fatalf("new session not reused: %v", err)
	}
}

func TestCopyNativeSessionCheckpoint(t *testing.T) {
	s, _ := newAssistantTestService(t, "get_cockpit_state", "{}")
	c, err := s.CreateAssistantSession(context.Background(), "model-fast", "")
	if err != nil {
		t.Fatal(err)
	}
	c.Turns = append(c.Turns, Turn{ID: "turn", Status: "running", ProviderID: "codex", StartedAt: time.Now().UTC()})
	if err := s.store.Save(c); err != nil {
		t.Fatal(err)
	}
	if err := s.markCopyThreadStarting(c.ID, "turn"); err != nil {
		t.Fatal(err)
	}
	saved, err := s.Conversation(c.ID)
	if err != nil || !saved.CopyThreadPending {
		t.Fatalf("missing creation checkpoint: %v", err)
	}
	if err := s.markCopyThreadStarting(c.ID, "turn"); err == nil {
		t.Fatal("duplicate thread start permitted")
	}
	if err := s.persistCopyNativeSession(c.ID, "turn", "native"); err != nil {
		t.Fatal(err)
	}
	saved, err = s.Conversation(c.ID)
	if err != nil || saved.CopyThreadPending || saved.NativeSessions["codex"] != "native" || saved.Turns[0].NativeSessionID != "native" {
		t.Fatalf("missing ID checkpoint: %v", err)
	}
	if err := s.persistCopyNativeSession(c.ID, "turn", "different"); err == nil {
		t.Fatal("native identity changed")
	}
	if err := s.markCopyThreadStarting(c.ID, "turn"); err == nil {
		t.Fatal("existing ID replaced")
	}
}

func TestCodexContextUsageUsesLastNotCumulative(t *testing.T) {
	raw := json.RawMessage(`{"threadId":"native","turnId":"turn","tokenUsage":{"total":{"totalTokens":999999},"last":{"totalTokens":96000},"modelContextWindow":128000}}`)
	u := parseCodexContextUsage(raw, "native", "turn")
	if u == nil || u.Tokens != 96000 || u.Window != 128000 {
		t.Fatalf("usage=%+v", u)
	}
	if parseCodexContextUsage(raw, "another", "turn") != nil || parseCodexContextUsage(raw, "native", "old") != nil || parseCodexContextUsage(json.RawMessage("{}"), "native", "turn") != nil {
		t.Fatal("invalid context usage accepted")
	}
}
