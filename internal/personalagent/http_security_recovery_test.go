package personalagent

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const recoveryHost = "127.0.0.1:4321"
const recoveryToken = "fixture-token"

func recoveryRequest(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+recoveryHost+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+recoveryToken)
	r.Header.Set("Origin", "http://"+recoveryHost)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHTTPRecoveryAuthorizationAndSecurityHeaders(t *testing.T) {
	s, _ := newRoutingTestService(t)
	h := NewHTTPHandler(s, recoveryToken, recoveryHost)
	for _, tt := range []struct {
		name, method, path, host, auth, origin string
		status                                 int
	}{
		{"host header attack", "GET", "/", "evil.test", "", "", 400},
		{"origin host alias", "GET", "/", "localhost:4321", "", "", 400},
		{"missing token", "GET", "/api/v1/projects", recoveryHost, "", "", 401},
		{"invalid token", "GET", "/api/v1/projects", recoveryHost, "Bearer wrong", "", 401},
		{"same size wrong token", "GET", "/api/v1/projects", recoveryHost, "Bearer fixture-tokex", "", 401},
		{"wrong scheme", "GET", "/api/v1/projects", recoveryHost, "Basic " + recoveryToken, "", 401},
		{"origin required", "POST", "/api/v1/projects", recoveryHost, "Bearer " + recoveryToken, "", 403},
		{"origin cross-site", "POST", "/api/v1/projects", recoveryHost, "Bearer " + recoveryToken, "https://evil.test", 403},
		{"origin scheme mismatch", "POST", "/api/v1/projects", recoveryHost, "Bearer " + recoveryToken, "https://" + recoveryHost, 403},
		{"read only", "GET", "/api/v1/projects", recoveryHost, "Bearer " + recoveryToken, "", 200},
		{"options read only", "OPTIONS", "/api/v1/projects", recoveryHost, "Bearer " + recoveryToken, "", 405},
		{"index", "GET", "/", recoveryHost, "", "", 200},
		{"invalid index method", "POST", "/", recoveryHost, "", "", 404},
		{"health", "GET", "/healthz", recoveryHost, "", "", 200},
		{"health mutation", "POST", "/healthz", recoveryHost, "", "", 405},
		{"missing static path", "GET", "/no-such-route", recoveryHost, "", "", 404},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, "http://"+recoveryHost+tt.path, strings.NewReader(`{"name":"never-created"}`))
			r.Host = tt.host
			r.Header.Set("Authorization", tt.auth)
			r.Header.Set("Origin", tt.origin)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.status {
				t.Fatalf("status=%d want %d body=%s", w.Code, tt.status, w.Body.String())
			}
			if w.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Referrer-Policy") != "no-referrer" {
				t.Fatal("missing security headers")
			}
			if w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("unexpected CORS permission")
			}
			if tt.name == "index" && (!strings.Contains(w.Body.String(), recoveryToken) || w.Header().Get("Cache-Control") != "no-store") {
				t.Fatal("index token/cache policy")
			}
		})
	}
	if projects, err := s.Projects(); err != nil || len(projects) != 0 {
		t.Fatalf("rejected mutation changed store: %v %v", projects, err)
	}
}

func TestHTTPRecoveryAmbiguousRequestBodies(t *testing.T) {
	s, _ := newRoutingTestService(t)
	h := NewHTTPHandler(s, recoveryToken, recoveryHost)
	for _, tt := range []struct{ name, body string }{
		{"null", "null"},
		{"array", "[]"},
		{"unknown key", `{"bad":1}`},
		{"extra value", `{"name":"example"} {}`},
		{"duplicate", `{"name":"example","name":"other"}`},
		{"duplicate case alias", `{"name":"example","NAME":"other"}`},
		{"duplicate escaped key", `{"name":"example","\u006ename":"other"}`},
		{"malformed", `{`},
		{"oversize", `{"name":"example","description":"` + strings.Repeat("x", maximumRequestBodyBytes) + `"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := recoveryRequest(h, "POST", "/api/v1/projects", tt.body)
			if w.Code != 400 || !strings.Contains(w.Body.String(), "invalid_request") {
				t.Fatalf("status=%d response=%s", w.Code, w.Body.String())
			}
		})
	}
	w := recoveryRequest(h, "PUT", "/api/v1/routing", `{"rules":[{"provider_id":"codex","PROVIDER_ID":"evil"}]}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "invalid_request") {
		t.Fatalf("nested duplicate accepted: %d %s", w.Code, w.Body.String())
	}
	if projects, err := s.Projects(); err != nil || len(projects) != 0 {
		t.Fatalf("invalid mutation changed store: %v %v", projects, err)
	}
	w = recoveryRequest(h, "POST", "/api/v1/projects", `{"name":"Projeto válido"}`)
	if w.Code != 201 {
		t.Fatalf("valid mutation rejected: %d %s", w.Code, w.Body.String())
	}
}

func TestHTTPRecoveryRoutes(t *testing.T) {
	s, _ := newRoutingTestService(t)
	h := NewHTTPHandler(s, recoveryToken, recoveryHost)
	for _, tt := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/providers/codex/models", "", 200},
		{"GET", "/providers/missing/models", "", 409},
		{"GET", "/workspace", "", 200},
		{"GET", "/routing", "", 200},
		{"PUT", "/routing", `{}`, 400},
		{"POST", "/routing", `{}`, 405},
		{"POST", "/projects", `{"name":"","provider_id":"missing"}`, 400},
		{"PUT", "/projects", `{}`, 405},
		{"GET", "/projects/missing", "", 404},
		{"PATCH", "/projects/missing", `{}`, 400},
		{"DELETE", "/projects/missing", "", 404},
		{"PUT", "/projects/missing", `{}`, 405},
		{"GET", "/projects/missing/extra", "", 404},
		{"POST", "/projects/ai-draft", `{}`, 400},
		{"GET", "/conversations", "", 200},
		{"GET", "/conversations?summary=true", "", 200},
		{"PUT", "/conversations", `{}`, 405},
		{"POST", "/conversations", `{"provider_id":"unknown"}`, 400},
		{"GET", "/conversations/conv_missing", "", 404},
		{"PATCH", "/conversations/conv_missing/project", `{}`, 400},
		{"PATCH", "/conversations/conv_missing/archive", `{}`, 400},
		{"PATCH", "/conversations/conv_missing/parent", `{}`, 400},
		{"PATCH", "/conversations/conv_missing/selection", `{}`, 409},
		{"POST", "/conversations/conv_missing/messages", `{}`, 409},
		{"POST", "/conversations/conv_missing/turns/missing/cancel", `{}`, 409},
		{"POST", "/conversations/conv_missing/turns/missing/approvals/bad", `{}`, 409},
		{"GET", "/conversations/conv_missing/turns/missing/events", "", 404},
		{"GET", "/conversations/conv_missing/invalid", "", 404},
		{"GET", "/assistant/profile", "", 200},
		{"GET", "/assistant/providers", "", 200},
		{"GET", "/assistant/sessions", "", 200},
		{"PUT", "/assistant/sessions", `{}`, 405},
		{"GET", "/assistant/invalid", "", 404},
		{"GET", "/assistant/sessions/conv_missing", "", 404},
		{"GET", "/transcription", "", 405},
		{"POST", "/transcription", `{"bad":true}`, 400},
		{"GET", "/invalid", "", 404},
	} {
		t.Run(tt.method+tt.path, func(t *testing.T) {
			w := recoveryRequest(h, tt.method, "/api/v1"+tt.path, tt.body)
			if w.Code != tt.status {
				t.Fatalf("status=%d want %d body=%s", w.Code, tt.status, w.Body.String())
			}
		})
	}
	w := recoveryRequest(h, "POST", "/api/v1/conversations", `{"provider_id":"codex","model_id":"model-fast"}`)
	if w.Code != 201 {
		t.Fatalf("conversation creation: %d %s", w.Code, w.Body.String())
	}
	var c Conversation
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "", "", 200},
		{"PATCH", "/archive", `{"archived":true}`, 200},
		{"PATCH", "/archive", `{"archived":false}`, 200},
		{"PATCH", "/project", `{"project_id":""}`, 200},
		{"PATCH", "/parent", `{"parent_conversation_id":""}`, 200},
		{"PATCH", "/selection", `{"provider_id":"codex","model_id":"model-fast"}`, 200},
	} {
		w := recoveryRequest(h, tt.method, "/api/v1/conversations/"+c.ID+tt.path, tt.body)
		if w.Code != tt.status {
			t.Errorf("%s %s status=%d want %d body=%s", tt.method, tt.path, w.Code, tt.status, w.Body.String())
		}
	}
	w = recoveryRequest(h, "GET", "/api/v1/assistant/sessions/"+c.ID, "")
	if w.Code != 404 {
		t.Fatal("regular conversation exposed as assistant session")
	}
}

type recoveryFailWriter struct{}

func (recoveryFailWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestHTTPRecoverySSESerialization(t *testing.T) {
	var buffer bytes.Buffer
	if !writeSSE(&buffer, TurnEvent{ID: 7, Type: "delta", Data: map[string]any{"text": "line\nend"}}) {
		t.Fatal("valid event failed")
	}
	if buffer.String() != "id: 7\nevent: delta\ndata: {\"text\":\"line\\nend\"}\n\n" {
		t.Fatalf("wire event=%q", buffer.String())
	}
	if writeSSE(&buffer, TurnEvent{Data: map[string]any{"bad": make(chan int)}}) {
		t.Fatal("invalid event accepted")
	}
	if writeSSE(recoveryFailWriter{}, TurnEvent{Data: map[string]any{}}) {
		t.Fatal("writer failure ignored")
	}
}

func TestHTTPRecoveryAssistantAndPersistedStream(t *testing.T) {
	s, store := newRoutingTestService(t)
	h := NewHTTPHandler(s, recoveryToken, recoveryHost)
	path := "/api/v1/assistant/sessions"
	if w := recoveryRequest(h, "POST", path, `{"model_id":"invalid"}`); w.Code != 400 {
		t.Fatalf("unknown model: %d %s", w.Code, w.Body.String())
	}
	w := recoveryRequest(h, "POST", path, `{"model_id":"model-fast","new_session":true}`)
	if w.Code != 201 {
		t.Fatalf("assistant creation: %d %s", w.Code, w.Body.String())
	}
	var c Conversation
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	path += "/" + c.ID
	for _, tt := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "", "", 200},
		{"POST", "/messages", `{}`, 409},
		{"POST", "/turns/missing/ui-receipt", `{}`, 409},
		{"POST", "/turns/missing/ui-receipt", `null`, 400},
		{"POST", "/turns/missing/cancel", `{}`, 409},
		{"POST", "/actions/missing/decision", `{"decision":"approve"}`, 409},
		{"POST", "/actions/missing/decision", `null`, 400},
		{"GET", "/turns/missing/events", "", 404},
		{"GET", "/invalid", "", 404},
	} {
		w := recoveryRequest(h, tt.method, path+tt.path, tt.body)
		if w.Code != tt.status {
			t.Errorf("%s%s status=%d want %d body=%s", tt.method, tt.path, w.Code, tt.status, w.Body.String())
		}
	}
	c.Turns = append(c.Turns, Turn{ID: "turn_fixture", Status: "complete"})
	if err := store.Save(c); err != nil {
		t.Fatal(err)
	}
	eventPath := path + "/turns/turn_fixture/events?after=3"
	w = recoveryRequest(h, "GET", eventPath, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "id: 4\nevent: complete") || w.Header().Get("Content-Type") != "text/event-stream" || !w.Flushed {
		t.Fatalf("stream status=%d body=%s", w.Code, w.Body.String())
	}
	r := httptest.NewRequest("GET", "http://"+recoveryHost+eventPath, nil)
	r.Header.Set("Authorization", "Bearer "+recoveryToken)
	r.Header.Set("Last-Event-ID", "11")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "id: 12\nevent: complete") {
		t.Fatalf("Last-Event-ID ignored: %s", w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(struct{ http.ResponseWriter }{w}, r)
	if w.Code != 500 || !strings.Contains(w.Body.String(), "stream_unsupported") {
		t.Fatalf("unflushable stream: %d %s", w.Code, w.Body.String())
	}
}
