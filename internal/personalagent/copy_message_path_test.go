package personalagent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A message from the blue dashboard is accepted, scoped, passed to the
// adapter, and returned through SSE. The injected provider deliberately
// does not call a real LLM; the RPC boundary is covered by a separate fixture.
func TestCopyMessagePathHTTPToAdapterAndSSE(t *testing.T) {
	service, adapter := newAssistantTestService(t, "get_current_context", "{}")
	if err := service.store.SaveProject(Project{ID: "demo", Name: "Demo"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	t.Cleanup(func() {
		shutdown, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		if err := service.Shutdown(shutdown); err != nil {
			t.Errorf("shutdown: %v", err)
		}
	})
	const host = "127.0.0.1:4321"
	handler := NewHTTPHandler(service, "test-only-token", host)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+host+"/api/v1"+path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer test-only-token")
		req.Header.Set("Origin", "http://"+host)
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, req)
		return resp
	}
	open := call(http.MethodPost, "/assistant/sessions", `{"model_id":"model-fast"}`)
	var session Conversation
	if open.Code != http.StatusCreated || json.Unmarshal(open.Body.Bytes(), &session) != nil || session.AgentID != "copy" {
		t.Fatalf("open: %d %s", open.Code, open.Body.String())
	}
	path := "/assistant/sessions/" + session.ID
	rejected := call(http.MethodPost, path+"/messages", `{"content":"status","context":{"project_id":"unknown"}}`)
	if rejected.Code != http.StatusConflict {
		t.Fatalf("invalid scope accepted: %d", rejected.Code)
	}
	accepted := call(http.MethodPost, path+"/messages", `{"content":"Qual o status?","context":{"project_id":"demo","ui_client_id":"browser_0123456789","navigation_revision":1}}`)
	var turn map[string]string
	if accepted.Code != http.StatusAccepted || json.Unmarshal(accepted.Body.Bytes(), &turn) != nil || turn["turn_id"] == "" {
		t.Fatalf("accepted: %d %s", accepted.Code, accepted.Body.String())
	}
	var requestEvidence CopyContextEvidence
	select {
	case request := <-adapter.requests:
		if request.Prompt != "Qual o status?" || request.Sandbox != "read-only" ||
			!strings.Contains(request.DeveloperInstructions, `"project_id":"demo"`) ||
			strings.Contains(request.DeveloperInstructions, "browser_0123456789") {
			t.Fatal("incorrect separation of prompt and trusted context")
		}
		catalog, err := json.Marshal(request.Tools)
		if err != nil {
			t.Fatal(err)
		}
		requestEvidence = CopyContextEvidence{
			SchemaVersion:               1,
			DeveloperInstructionsSHA256: contextDigest([]byte(request.DeveloperInstructions)),
			ToolCatalogSHA256:           contextDigest(catalog),
			ToolCount:                   len(request.Tools),
		}
	case <-ctx.Done():
		t.Fatal("adapter request missing")
	}
	select {
	case decision := <-adapter.approvals:
		if decision != "decline" {
			t.Fatalf("Copy approval must decline, got %q", decision)
		}
	case <-ctx.Done():
		t.Fatal("approval decision missing")
	}
	select {
	case reply := <-adapter.toolReply:
		if !strings.Contains(reply, `"project_id":"demo"`) || strings.Contains(reply, `"evidence":`) {
			t.Fatalf("unexpected tool result: %s", reply)
		}
	case <-ctx.Done():
		t.Fatal("tool response missing")
	}
	stream := call(http.MethodGet, path+"/turns/"+turn["turn_id"]+"/events?after=0", "")
	if stream.Code != http.StatusOK || !strings.Contains(stream.Body.String(), "event: delta") || !strings.Contains(stream.Body.String(), "event: complete") {
		t.Fatalf("stream: %d %s", stream.Code, stream.Body.String())
	}
	saved, err := service.Conversation(session.ID)
	if err != nil || len(saved.Turns) != 1 || len(saved.Messages) != 2 ||
		saved.Messages[0].Role != "user" || saved.Messages[1].Role != "assistant" ||
		saved.Messages[1].Content != "done" || saved.Turns[0].Status != "completed" ||
		saved.Turns[0].CopyContext == nil || saved.Turns[0].CopyContext.ProjectID != "demo" {
		t.Fatalf("saved conversation violates message contract: %+v, %v", saved, err)
	}
	if e := saved.Turns[0].CopyContext.Evidence; e == nil || *e != requestEvidence {
		t.Fatalf("persisted context evidence does not match RunRequest: %+v", e)
	}
	reopened := call(http.MethodPost, "/assistant/sessions", `{"model_id":"model-fast"}`)
	var same Conversation
	if reopened.Code != http.StatusOK || json.Unmarshal(reopened.Body.Bytes(), &same) != nil || same.ID != session.ID {
		t.Fatalf("reopening did not preserve Copy identity: %d %s", reopened.Code, reopened.Body.String())
	}
}
