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
