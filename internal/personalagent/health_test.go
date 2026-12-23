package personalagent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAgentHealth(t *testing.T) {
	service := &Service{active: map[string]*activeTurn{"a": {turnID: "t"}}}
	handler := NewHTTPHandler(service, "test-token", "127.0.0.1:8090")
	for _, tc := range []struct {
		method, host string
		want         int
	}{
		{"GET", "127.0.0.1:8090", 200},
		{"GET", "other.invalid", 400},
		{"POST", "127.0.0.1:8090", 405},
	} {
		req := httptest.NewRequest(tc.method, "http://"+tc.host+"/healthz", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatalf("status %d != %d", w.Code, tc.want)
		}
		if w.Code == http.StatusOK {
			var state struct {
				Service  string
				Revision string
				Active   int `json:"active_turns"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil || state.Service != "cockpit-agent" || state.Revision != agentBuildRevision || state.Active != 1 || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected health: %+v %v", state, err)
			}
		}
	}
}
