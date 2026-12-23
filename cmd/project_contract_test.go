package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lleitep3/aicockpit/internal/project"
)

func TestProjectCommandWorkflow(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GITHUB_TOKEN", "")
	run := func(args ...string) error {
		t.Helper()
		cmd := NewProjectCommand(nil, nil, nil)
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		cmd.SetArgs(args)
		return cmd.Execute()
	}
	must := func(args ...string) {
		t.Helper()
		if err := run(args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	manager := project.NewManager(filepath.Join(home, ".cockpit", "workspace", "projects"))
	must("list")
	must("create", "demo", "--title", "Demo project", "--description", "Synthetic project")
	must("create", "other")
	must("list")
	must("info", "demo")
	must("tag-add", "demo", "fixture")
	must("tag-add", "demo", "fixture")
	must("board", "column-add", "demo", "validation")
	must("repo", "add", "demo", "owner/repo")
	must("workspace", "add", "demo", home)
	must("kb", "link", "demo", "knowledge")
	must("link", "add", "demo", "https://example.invalid", "Documentation")
	must("track", "demo", "Scope checked")
	must("task", "add", "demo", "first")
	must("task", "add", "demo", "second")
	proj, err := manager.GetProject("demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(proj.Metadata.Tasks) != 2 {
		t.Fatal("task add did not persist")
	}
	first, second := proj.Metadata.Tasks[0].ID, proj.Metadata.Tasks[1].ID
	must("task", "move", "demo", first, "validation")
	must("task", "reorder", "demo", second, "0")
	must("task", "list", "demo")
	proj, err = manager.GetProject("demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(proj.Metadata.Tags) != 1 || proj.Metadata.Tags[0] != "fixture" ||
		len(proj.Metadata.Repositories) != 1 || proj.Metadata.Repositories[0] != "owner/repo" ||
		len(proj.Metadata.Workspaces) != 1 || proj.Metadata.Workspaces[0] != home ||
		len(proj.Metadata.KnowledgeBases) != 1 || proj.Metadata.KnowledgeBases[0] != "knowledge" ||
		len(proj.Metadata.Links) != 1 || proj.Metadata.Links[0].Title != "Documentation" ||
		proj.Metadata.Tasks[0].ID != second || proj.Metadata.Tasks[1].Status != "validation" ||
		!strings.Contains(proj.Content, "Scope checked") {
		t.Fatalf("unexpected project state: %+v", proj)
	}
	must("task", "delete", "demo", first)
	must("task", "delete", "demo", second, "--delete-issue")
	proj, err = manager.GetProject("demo")
	if err != nil || len(proj.Metadata.Tasks) != 0 {
		t.Fatalf("tasks remain: %+v, %v", proj, err)
	}
	for _, args := range [][]string{
		{"create", "demo"}, {"info", "missing"}, {"tag-add", "missing", "tag"},
		{"board", "column-add", "missing", "col"}, {"repo", "add", "missing", "repo"},
		{"workspace", "add", "missing", home}, {"kb", "link", "missing", "kb"},
		{"link", "add", "missing", "url", "title"}, {"track", "missing", "msg"},
		{"task", "add", "missing", "task"}, {"task", "move", "demo", "missing", "done"},
		{"task", "reorder", "demo", "missing", "NaN"}, {"task", "reorder", "demo", "missing", "0"},
		{"task", "delete", "demo", "missing"}, {"task", "list", "missing"},
		{"task", "sync", "demo", "missing"},
	} {
		if err := run(args...); err == nil {
			t.Errorf("expected error for %v", args)
		}
	}
	// A file instead of a project directory must fail, not be treated as empty.
	badHome := t.TempDir()
	t.Setenv("HOME", badHome)
	t.Setenv("USERPROFILE", badHome)
	if err := os.MkdirAll(filepath.Join(badHome, ".cockpit", "workspace"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badHome, ".cockpit", "workspace", "projects"), []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run("list"); err == nil {
		t.Fatal("broken list directory accepted")
	}
}
