package cmd

import (
	"reflect"
	"testing"
)

func TestAgentBrowserCommand(t *testing.T) {
	address := "http://127.0.0.1:8090"
	for _, tc := range []struct {
		platform, name string
		args           []string
	}{
		{"linux", "xdg-open", []string{address}},
		{"darwin", "open", []string{address}},
		{"windows", "rundll32", []string{"url.dll,FileProtocolHandler", address}},
	} {
		name, args, err := agentBrowserCommand(tc.platform, address)
		if err != nil || name != tc.name || !reflect.DeepEqual(args, tc.args) {
			t.Fatalf("%s: %q %v %v", tc.platform, name, args, err)
		}
	}
	if _, _, err := agentBrowserCommand("other", address); err == nil {
		t.Fatal("expected unsupported platform")
	}
}
