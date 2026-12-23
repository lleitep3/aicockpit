package personalagent

import "testing"

func TestToolRegistrySpecsDeclareStableAssistantTools(t *testing.T) {
	specs := (ToolRegistry{}).Specs()
	wantNames := []string{"list_conversations", "read_conversation", "propose_send_message", "spawn_conversation"}

	if len(specs) != len(wantNames) {
		t.Fatalf("ToolRegistry.Specs() returned %d tools, want %d", len(specs), len(wantNames))
	}
	for index, wantName := range wantNames {
		if got := specs[index]["name"]; got != wantName {
			t.Fatalf("tool %d name = %v, want %q", index, got, wantName)
		}
		if specs[index]["type"] != "function" {
			t.Fatalf("tool %q type = %v, want function", wantName, specs[index]["type"])
		}
		if specs[index]["inputSchema"] == nil {
			t.Fatalf("tool %q has no input schema", wantName)
		}
	}
}

func TestToolArgumentObjectBoundary(t *testing.T) {
	for _, tc := range []struct {
		name      string
		raw       string
		wantError bool
	}{
		{"object", `{"project_id":"demo"}`, false},
		{"empty object", `{}`, false},
		{"null", `null`, true},
		{"array", `[]`, true},
		{"string", `"demo"`, true},
		{"duplicate", `{"project_id":"first","project_id":"second"}`, true},
		{"case alias", `{"project_id":"first","PROJECT_ID":"second"}`, true},
		{"escaped alias", `{"project_id":"first","project_\u0069d":"second"}`, true},
		{"unicode alias", `{"project_ıd":"first"}`, true},
		{"unknown", `{"unexpected":true}`, true},
		{"trailing", `{} {}`, true},
		{"missing value", `{"project_id":}`, true},
		{"unclosed", `{"project_id":"demo"`, true},
		{"bad key", `{"project_id":"demo",1:2}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var target struct {
				ProjectID string `json:"project_id"`
			}
			err := decodeToolArguments([]byte(tc.raw), &target)
			if (err != nil) != tc.wantError {
				t.Fatalf("error=%v; want failure=%v", err, tc.wantError)
			}
		})
	}
}
