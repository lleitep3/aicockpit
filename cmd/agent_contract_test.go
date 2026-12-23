package cmd

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestAgentLaunchModeValidation(t *testing.T) {
	checkout := t.TempDir()
	t.Setenv("COCKPIT_PERSONAL_AGENT_DESKTOP_DIR", checkout)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"negative port", []string{"--port=-1"}, "port must be between"},
		{"oversize port", []string{"--port=65536"}, "port must be between"},
		{"conflicting modes", []string{"--desktop", "--watch"}, "separate launch modes"},
		{"watch ephemeral port", []string{"--watch", "--port=0"}, "fixed port"},
		{"watch missing supervisor", []string{"--watch", "--source", checkout}, "development supervisor not found"},
		{"desktop missing electron", []string{"--desktop"}, "Electron binary not found"},
		{"desktop explicit checkout", []string{"--desktop", "--source", checkout}, filepath.Join(checkout, "internal", "personalagent", "desktop")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command := NewAgentCommand()
			command.SetArgs(tc.args)
			command.SilenceErrors = true
			command.SilenceUsage = true
			if err := command.Execute(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v; want %q", err, tc.want)
			}
		})
	}
}

func TestAgentLaunchModesForwardArguments(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses Unix shell scripts")
	}
	checkout, bin := t.TempDir(), t.TempDir()
	workspace := filepath.Join(t.TempDir(), "path with spaces")
	capture := filepath.Join(t.TempDir(), "args")
	t.Setenv("CAPTURE", capture)
	t.Setenv("PATH", bin)
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "python3"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$CAPTURE\"\n")
	write(filepath.Join(bin, "npm"), "#!/bin/sh\nprintf '%s\\n' \"$PWD\" \"$COCKPIT_AGENT_PORT\" \"$COCKPIT_AGENT_WORKSPACE\" \"$@\" > \"$CAPTURE\"\n")
	script := filepath.Join(checkout, "scripts", "agent-dev.py")
	write(script, "fixture")
	desktop := filepath.Join(checkout, "internal", "personalagent", "desktop")
	write(filepath.Join(desktop, "node_modules", ".bin", "electron"), "fixture")
	// The explicit source takes precedence over this deliberately invalid override.
	t.Setenv("COCKPIT_PERSONAL_AGENT_DESKTOP_DIR", filepath.Join(checkout, "invalid"))
	for _, tc := range []struct {
		name       string
		args, want []string
	}{
		{"watch", []string{"--watch", "--source", checkout, "--port=8091", "--workspace", workspace, "--no-open"}, []string{script, "--source", checkout, "--port", "8091", "--workspace", workspace, "--no-open"}},
		{"desktop", []string{"--desktop", "--source", checkout, "--port=8092", "--workspace", workspace}, []string{desktop, "8092", workspace, "start"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command := NewAgentCommand()
			command.SetArgs(tc.args)
			if err := command.Execute(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(capture)
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}
}
