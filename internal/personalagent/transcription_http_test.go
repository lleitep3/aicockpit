package personalagent

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTranscriptionRequiresLocalAuthAndDevConfiguration(t *testing.T) {
	t.Setenv("COCKPIT_TRANSCRIBE_DEV_ACCOUNT_ID", "")
	handler := NewHTTPHandler(nil, "test-token", "127.0.0.1:8090")
	for _, tc := range []struct {
		name, method, token, origin, body string
		want                              int
	}{
		{"unauthorized", "POST", "", "http://127.0.0.1:8090", "{}", 401},
		{"origin", "POST", "test-token", "http://other.invalid", "{}", 403},
		{"method", "GET", "test-token", "", "", 405},
		{"bad input", "POST", "test-token", "http://127.0.0.1:8090", `{"region":"us-east-1"}`, 400},
		{"disabled", "POST", "test-token", "http://127.0.0.1:8090", "{}", 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://127.0.0.1:8090/api/v1/transcription", strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer "+tc.token)
			req.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("status=%d, want=%d", w.Code, tc.want)
			}
			if !strings.Contains(w.Header().Get("Content-Security-Policy"), "wss://transcribestreaming.sa-east-1.amazonaws.com:8443") {
				t.Fatal("AWS WebSocket not allowed")
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("cache protection missing")
			}
		})
	}
}
