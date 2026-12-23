package personalagent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestServiceRecoveryAttachmentLimits(t *testing.T) {
	text := func(name, content string) Attachment {
		return Attachment{Name: name, MediaType: "text/plain", Content: content}
	}
	img := func(name, media, signature string, size int) Attachment {
		data := make([]byte, size)
		copy(data, signature)
		return Attachment{Name: name, MediaType: media, Content: base64.StdEncoding.EncodeToString(data)}
	}
	maxText := strings.Repeat("x", maximumAttachmentBytes)
	maxImage := img("a.png", "image/png", "\x89PNG\r\n\x1a\n", maximumImageAttachmentBytes)
	for _, tc := range []struct {
		name        string
		attachments []Attachment
		want        string
	}{
		{"too many", make([]Attachment, maximumAttachmentCount+1), "at most"},
		{"exact text limit", []Attachment{text("a.txt", maxText), text("b.md", maxText)}, ""},
		{"text aggregate", []Attachment{text("a.txt", maxText), text("b.md", maxText), text("c.txt", "a")}, "in total"},
		{"per file", []Attachment{text("a.txt", maxText+"x")}, "exceeds"},
		{"path", []Attachment{text("../a.txt", "a")}, "without a path"},
		{"windows path", []Attachment{text("x\\a.txt", "a")}, "without a path"},
		{"executable", []Attachment{text("a.exe", "a")}, "not a supported text file"},
		{"invalid UTF-8", []Attachment{text("a.txt", string([]byte{255}))}, "UTF-8"},
		{"long media type", []Attachment{{Name: "a.txt", MediaType: strings.Repeat("a", 129)}}, "invalid media type"},
		{"exact image limit", []Attachment{maxImage}, ""},
		{"image aggregate", []Attachment{maxImage, img("b.png", "image/png", "\x89PNG\r\n\x1a\n", maximumImageAttachmentsBytes-maximumImageAttachmentBytes+1)}, "in total"},
		{"image individual", []Attachment{img("b.png", "image/png", "\x89PNG\r\n\x1a\n", maximumImageAttachmentBytes+1)}, "exceeds"},
		{"invalid base64", []Attachment{{Name: "a.png", MediaType: "image/png", Content: "!"}}, "base64"},
		{"mismatched extension", []Attachment{img("b.jpg", "image/png", "\x89PNG\r\n\x1a\n", 8)}, "unsupported"},
		{"fake PNG", []Attachment{img("b.png", "image/png", "not png!", 8)}, "does not match"},
		{"GIF", []Attachment{img("b.gif", "image/gif", "GIF87a", 6), img("c.gif", "image/gif", "GIF89a", 6)}, ""},
		{"JPEG", []Attachment{img("b.jpeg", "image/jpeg", "\xff\xd8\xff", 3)}, ""},
		{"WEBP", []Attachment{img("b.webp", "image/webp", "RIFF1234WEBP", 12)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAttachments(tc.attachments)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
	if matchesImageSignature("image/unknown", []byte("GIF89a")) {
		t.Fatal("unknown image accepted")
	}
}

func TestServiceRecoveryLifecycle(t *testing.T) {
	s, _ := newAssistantTestService(t, "", "{}")
	ctx := context.Background()
	c, err := s.CreateConversation(ctx, "codex", "model-fast", "", "on-request", RoutingModeManual)
	if err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	if err := s.store.SaveProject(Project{ID: "recovery", Name: "Recovery", Workspace: workspace}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AssignConversationProject("missing", "recovery"); err == nil {
		t.Fatal("missing conversation accepted")
	}
	if _, err = s.AssignConversationProject(c.ID, "missing"); err == nil {
		t.Fatal("missing project accepted")
	}
	c, err = s.AssignConversationProject(c.ID, " recovery ")
	if err != nil || c.ProjectID != "recovery" || c.Workspace != workspace {
		t.Fatalf("assignment: %+v %v", c, err)
	}
	activeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.active[c.ID] = &activeTurn{turnID: "running-turn", cancel: cancel}
	if _, err = s.AssignConversationProject(c.ID, ""); err == nil {
		t.Fatal("active assignment accepted")
	}
	s.cancelActive(c.ID, "other")
	if activeCtx.Err() != nil {
		t.Fatal("wrong turn cancelled")
	}
	s.cancelActive(c.ID, "running-turn")
	if !errors.Is(activeCtx.Err(), context.Canceled) {
		t.Fatal("matching turn not cancelled")
	}
	delete(s.active, c.ID)
	c, err = s.AssignConversationProject(c.ID, " ")
	if err != nil || c.ProjectID != "" || c.Workspace != s.workspace {
		t.Fatalf("clear project: %+v %v", c, err)
	}
	c.Messages = []Message{{ID: "assistant-msg", Role: "assistant", Content: "partial"}}
	c.Turns = []Turn{{ID: "running-turn", Status: "running"}, {ID: "completed-turn", Status: "completed"}}
	c.AssistantActions = []AssistantAction{{ID: "pending-action", TurnID: "running-turn", Status: "pending", PayloadHash: "hash"}, {ID: "approved-action", TurnID: "running-turn", Status: "approved"}, {ID: "done-action", Status: "queued"}}
	if err = s.store.Save(c); err != nil {
		t.Fatal(err)
	}
	if err = s.persistAssistantProgress(c.ID, "assistant-msg", "more output"); err != nil {
		t.Fatal(err)
	}
	if err = s.persistAssistantProgress(c.ID, "missing", "bad"); err == nil {
		t.Fatal("missing message accepted")
	}
	if err = s.persistAssistantProgress("missing", "assistant-msg", "bad"); err == nil {
		t.Fatal("missing conversation accepted")
	}
	if err = s.recoverInterruptedTurns(); err != nil {
		t.Fatal(err)
	}
	got, err := s.store.Load(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages[0].Content != "more output" || got.Turns[0].Status != "interrupted" || got.Turns[0].CompletedAt == nil || got.Turns[1].Status != "completed" {
		t.Fatalf("bad recovered messages or turns: %+v", got)
	}
	if got.AssistantActions[0].Status != "interrupted" || got.AssistantActions[1].Status != "interrupted" || got.AssistantActions[2].Status != "queued" || len(got.AssistantAudit) != 2 || got.AssistantAudit[0].PayloadHash != "hash" {
		t.Fatalf("bad recovered actions: %+v", got)
	}
	if err = s.recoverInterruptedTurns(); err != nil {
		t.Fatal(err)
	}
	again, err := s.store.Load(c.ID)
	if err != nil || len(again.AssistantAudit) != 2 {
		t.Fatalf("non-idempotent recovery: %+v %v", again, err)
	}
}

func TestServiceRecoveryDraftAndRouting(t *testing.T) {
	s, adapter := newAssistantTestService(t, "", "{}")
	ctx := context.Background()
	for _, brief := range []string{" ", strings.Repeat("x", maximumProjectDescriptionLength+1)} {
		if _, err := s.DraftProjectWithAI(ctx, brief, "", "", ""); err == nil {
			t.Fatalf("accepted invalid brief len %d", len(brief))
		}
	}
	long := strings.Repeat("á", 80) + "\nsegunda linha"
	for _, tc := range []struct{ provider, model string }{{"missing", ""}, {"codex", "missing"}, {"codex", "model-fast"}} {
		draft, err := s.DraftProjectWithAI(ctx, long, tc.provider, tc.model, "unsupported")
		if err != nil || draft.Description != long || utf8.RuneCountInString(draft.Name) > 48 || !strings.Contains(draft.Instructions, long) {
			t.Fatalf("fallback: %+v %v", draft, err)
		}
	}
	if d := s.heuristicProjectDraft("\nbody"); d.Name != "Novo projeto" {
		t.Fatalf("empty title fallback: %q", d.Name)
	}
	if draft, err := extractProjectDraftJSON("prefix {\"name\":\"Model\"} suffix"); err != nil || draft.Name != "Model" {
		t.Fatalf("parse: %+v %v", draft, err)
	}
	if _, err := extractProjectDraftJSON("{oops}"); err == nil {
		t.Fatal("malformed JSON accepted")
	}
	for _, msg := range []string{"USAGE LIMIT", "Quota", "RATE LIMIT", "model_not_found", "not supported when using Codex", "runtime error"} {
		if !isQuotaOrModelError(errors.New(msg)) {
			t.Fatalf("not recognized: %q", msg)
		}
	}
	if isQuotaOrModelError(nil) || isQuotaOrModelError(errors.New("invalid credentials")) {
		t.Fatal("unrelated errors classified as quota")
	}
	s.providers.adapters["copilot"] = adapter
	if p, m, a, ok := s.selectFallbackAdapter(ctx, "codex"); !ok || p != "copilot" || m != "model-fast" || a != adapter {
		t.Fatalf("fallback %q %q %v %v", p, m, a, ok)
	}
	delete(s.providers.adapters, "copilot")
	if p, m, a, ok := s.selectFallbackAdapter(ctx, "codex"); ok || p != "" || m != "" || a != nil {
		t.Fatalf("unexpected fallback %q %q %v %v", p, m, a, ok)
	}
	for p, want := range map[string]string{"antigravity": antigravityAdapterVersion, "copilot": copilotAdapterVersion, "codex": codexAdapterVersion, "devin": devinAdapterVersion, "other": "other-v1"} {
		if got := adapterVersionForProvider(p); got != want {
			t.Fatalf("%s: %s", p, got)
		}
	}
}

func TestServiceRecoveryProjectInput(t *testing.T) {
	s, _ := newAssistantTestService(t, "", "{}")
	ctx := context.Background()
	repositories := make([]string, maximumProjectRepositories+1)
	for i := range repositories {
		repositories[i] = "repo"
	}
	for _, tc := range []struct {
		name  string
		input ProjectInput
	}{
		{"name", ProjectInput{Name: strings.Repeat("x", maximumProjectNameLength+1)}},
		{"description", ProjectInput{Description: strings.Repeat("x", maximumProjectDescriptionLength+1)}},
		{"instructions", ProjectInput{Instructions: strings.Repeat("x", maximumProjectInstructionsLength+1)}},
		{"repository size", ProjectInput{Repositories: []string{strings.Repeat("x", 513)}}},
		{"repository count", ProjectInput{Repositories: repositories}},
		{"approval", ProjectInput{ApprovalPolicy: "invalid"}},
		{"routing", ProjectInput{RoutingMode: "invalid"}},
		{"provider", ProjectInput{ProviderID: "missing"}},
		{"model", ProjectInput{ModelID: "missing"}},
		{"effort", ProjectInput{ReasoningEffort: "invalid"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.normalizeProjectInput(ctx, tc.input); err == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "workspace")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if got, err := resolveWorkspaceDirectory(link); err != nil || got != target {
		t.Fatalf("resolve: %q %v", got, err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveWorkspaceDirectory(file); err == nil {
		t.Fatal("file as workspace accepted")
	}
	input, err := s.normalizeProjectInput(ctx, ProjectInput{Name: " ", Workspace: link, Description: " text ", Repositories: []string{" ", " repo "}, ModelID: "model-fast"})
	if err != nil || input.Name != "Novo projeto" || input.Workspace != target || input.Description != "text" || len(input.Repositories) != 1 || input.Repositories[0] != "repo" || input.ProviderID != "codex" {
		t.Fatalf("normalize: %+v %v", input, err)
	}
}

func TestServiceRecoveryAssistantToolBoundaries(t *testing.T) {
	s, _ := newAssistantTestService(t, "", "{}")
	ctx := context.Background()
	assistant, err := s.CreateAssistantSession(ctx, "model-fast", "")
	if err != nil {
		t.Fatal(err)
	}
	parent, err := s.CreateConversationWithParent(ctx, "", "", "Network diagnostics", "codex", "model-fast", "", "on-request", RoutingModeManual)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maximumAssistantReadMessages+1; i++ {
		parent.Messages = append(parent.Messages, Message{ID: fmt.Sprintf("m-%d", i), Role: "user", Content: fmt.Sprintf("message-%03d", i)})
	}
	parent.Messages[len(parent.Messages)-1].Content = strings.Repeat("x", 8001)
	parent.Messages[len(parent.Messages)-1].Attachments = []Attachment{{Name: "secret.txt", Content: "hidden-attachment-secret"}}
	if err = s.store.Save(parent); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maximumAssistantSearchResults; i++ {
		if _, err = s.CreateConversationWithParent(ctx, "", "", fmt.Sprintf("Other %d", i), "codex", "model-fast", "", "on-request", RoutingModeManual); err != nil {
			t.Fatal(err)
		}
	}
	run := func(name string, args any) (string, error) {
		t.Helper()
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		return s.executeAssistantTool(ctx, assistant.ID, "turn", name, raw)
	}
	raw, err := run("list_conversations", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	var list []struct{ ID string }
	if err = json.Unmarshal([]byte(raw), &list); err != nil || len(list) != maximumAssistantSearchResults {
		t.Fatalf("list limit: %d %v", len(list), err)
	}
	for _, item := range list {
		if item.ID == assistant.ID {
			t.Fatal("assistant session exposed")
		}
	}
	raw, err = run("list_conversations", map[string]string{"query": " NETWORK "})
	if err != nil || !strings.Contains(raw, parent.ID) {
		t.Fatalf("filtered list: %s %v", raw, err)
	}
	if err = json.Unmarshal([]byte(raw), &list); err != nil || len(list) != 1 {
		t.Fatalf("filter list: %d %v", len(list), err)
	}
	raw, err = run("read_conversation", map[string]string{"conversation_id": parent.ID})
	if err != nil || strings.Contains(raw, "message-000") || strings.Contains(raw, "hidden-attachment-secret") || strings.Contains(raw, strings.Repeat("x", 8001)) || !strings.Contains(raw, "truncated") || !strings.Contains(raw, "attachment(s) omitted") {
		t.Fatalf("transcript bounds: %v", err)
	}
	raw, err = run("spawn_conversation", map[string]string{"parent_conversation_id": parent.ID, "title": "Child", "provider_id": "codex", "model_id": "model-fast"})
	if err != nil {
		t.Fatal(err)
	}
	var childInfo map[string]string
	if err = json.Unmarshal([]byte(raw), &childInfo); err != nil {
		t.Fatal(err)
	}
	child, err := s.store.Load(childInfo["id"])
	if err != nil || child.ParentConversationID != parent.ID || child.RootConversationID != parent.ID || child.Selection.ApprovalPolicy != "on-request" || len(child.Turns) != 0 {
		t.Fatalf("spawn: %+v %v", child, err)
	}
	for _, tc := range []struct {
		name, tool string
		args       map[string]string
		want       string
	}{
		{"unknown field", "list_conversations", map[string]string{"unknown": "x"}, ""},
		{"too long query", "list_conversations", map[string]string{"query": strings.Repeat("a", maximumAssistantSearchQueryLength+1)}, "exceeds"},
		{"assistant transcript", "read_conversation", map[string]string{"conversation_id": assistant.ID}, "not found"},
		{"missing transcript", "read_conversation", map[string]string{"conversation_id": "missing"}, "not found"},
		{"malformed read", "read_conversation", map[string]string{"unknown": "x"}, ""},
		{"malformed spawn", "spawn_conversation", map[string]string{"unknown": "x"}, ""},
		{"unknown parent", "spawn_conversation", map[string]string{"parent_conversation_id": "missing"}, "load parent"},
		{"malformed send", "propose_send_message", map[string]string{"unknown": "x"}, ""},
		{"empty send", "propose_send_message", map[string]string{"content": " "}, "message must contain"},
		{"excessive send", "propose_send_message", map[string]string{"content": strings.Repeat("x", maximumAssistantMessageLength+1)}, "message must contain"},
		{"unknown destination", "propose_send_message", map[string]string{"conversation_id": "missing", "content": "test"}, "destination conversation was not found"},
		{"assistant destination", "propose_send_message", map[string]string{"conversation_id": assistant.ID, "content": "test"}, "destination conversation was not found"},
		{"inactive assistant", "propose_send_message", map[string]string{"conversation_id": parent.ID, "content": "test"}, "no longer active"},
		{"unknown tool", "not_a_tool", nil, "unknown Cockpit tool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := run(tc.tool, tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
	s.active[parent.ID] = &activeTurn{turnID: "busy"}
	defer delete(s.active, parent.ID)
	if _, err = run("propose_send_message", map[string]string{"conversation_id": parent.ID, "content": "test"}); err == nil || !strings.Contains(err.Error(), "running turn") {
		t.Fatalf("busy destination: %v", err)
	}
	loaded, err := s.store.Load(assistant.ID)
	if err != nil || len(loaded.AssistantActions) != 0 {
		t.Fatalf("rejected proposals generated action: %+v %v", loaded, err)
	}
}
