package project

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestProjectManagerReorderAndFileBoundary(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(filepath.Join(dir, "projects"))
	if list, err := m.ListProjects(); err != nil || len(list) != 0 {
		t.Fatalf("missing directory: %v %v", list, err)
	}
	p, err := m.CreateProject("board", "Board", "")
	if err != nil {
		t.Fatal(err)
	}
	p.Metadata.Tasks = []Task{{ID: "a", Title: "A"}, {ID: "b", Title: "B"}, {ID: "c", Title: "C"}}
	if err := m.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id    string
		index int
		want  []string
	}{
		{"a", 99, []string{"b", "c", "a"}},
		{"a", -4, []string{"a", "b", "c"}},
		{"a", 1, []string{"b", "a", "c"}},
		{"a", 1, []string{"b", "a", "c"}},
	} {
		if err := m.ReorderTask("board", tc.id, tc.index); err != nil {
			t.Fatal(err)
		}
		current, err := m.GetProject("board")
		if err != nil {
			t.Fatal(err)
		}
		var order []string
		for _, task := range current.Metadata.Tasks {
			order = append(order, task.ID)
		}
		if !reflect.DeepEqual(order, tc.want) {
			t.Fatalf("order=%v want=%v", order, tc.want)
		}
	}
	if err := m.ReorderTask("board", "missing", 0); err == nil {
		t.Fatal("missing task accepted")
	}
	if err := m.ReorderTask("missing", "a", 0); err == nil {
		t.Fatal("missing project accepted")
	}
	if err := os.Chmod(p.Path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p.Path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("permission not preserved: %v %v", info, err)
	}
	bad := filepath.Join(m.ProjectsDir, "bad.md")
	if err := os.WriteFile(bad, []byte("---\ninvalid: [\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(m.ProjectsDir, "dir.md"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := m.GetProject("dir"); err == nil {
		t.Fatal("directory not rejected")
	}
	if list, err := m.ListProjects(); err != nil || len(list) != 1 {
		t.Fatalf("list bad files: %v %v", list, err)
	}
	link := filepath.Join(m.ProjectsDir, "target.md")
	if err := os.Symlink(p.Path, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	p.Path = link
	if err := m.SaveProject(p); err == nil {
		t.Fatal("symlink replacement accepted")
	}
	p.Path = filepath.Join(dir, "unavailable", "project.md")
	if err := m.SaveProject(p); err == nil {
		t.Fatal("missing parent accepted")
	}
	badDir := filepath.Join(dir, "blocked")
	if err := os.WriteFile(badDir, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	badManager := NewManager(badDir)
	if _, err := badManager.CreateProject("test", "Title", ""); err == nil {
		t.Fatal("file as directory accepted")
	}
	if _, err := badManager.ListProjects(); err == nil {
		t.Fatal("file as directory listed")
	}
}

// A fake transport makes GitHub issue operations observable without a network
// call, credentials or effects on real repositories.
type projectFixtureTransport func(*http.Request) (*http.Response, error)

func (f projectFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProjectManagerGitHubContract(t *testing.T) {
	m := NewManager(t.TempDir())
	p, err := m.CreateProject("demo", "Demo", "")
	if err != nil {
		t.Fatal(err)
	}
	p.Metadata.Tasks = []Task{{ID: "task", Title: "Changed", Description: "New body", State: "closed", Repository: "https://github.com/fixture/repo.git"}}
	if err := m.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_TOKEN", "")
	if _, err := m.SyncGitHubIssue("missing", "task"); err == nil {
		t.Fatal("missing project accepted")
	}
	if _, err := m.SyncGitHubIssue("demo", "missing"); err == nil {
		t.Fatal("missing task accepted")
	}
	if _, err := m.SyncGitHubIssue("demo", "task"); err == nil {
		t.Fatal("missing token accepted")
	}
	if err := m.deleteGitHubIssue(&Task{IssueNumber: 1}); err == nil {
		t.Fatal("missing repository accepted")
	}
	if err := m.deleteGitHubIssue(&Task{IssueNumber: 1, Repository: "fixture/repo"}); err == nil {
		t.Fatal("missing credential accepted")
	}

	t.Setenv("GITHUB_TOKEN", "fixture-token")
	originalTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = originalTransport })
	var requests []string
	fail := false
	http.DefaultTransport = projectFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer fixture-token" {
			t.Errorf("wrong host/authorization: %s", r.URL.Host)
		}
		requests = append(requests, r.Method+" "+r.URL.Path)
		status, body := 200, `{"number":42,"html_url":"https://github.com/fixture/repo/issues/42","title":"Old","body":"Old body","state":"open"}`
		if fail {
			status, body = 500, `{"message":"synthetic failure"}`
		} else if r.Method == "POST" || r.Method == "PATCH" {
			var data map[string]any
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
				t.Error(err)
			}
			if r.Method == "POST" {
				status = 201
				if data["title"] != "Changed" || data["body"] != "New body" {
					t.Errorf("creation payload=%v", data)
				}
			} else if !reflect.DeepEqual(data, map[string]any{"title": "Changed", "body": "New body", "state": "closed"}) && !reflect.DeepEqual(data, map[string]any{"state": "closed"}) {
				t.Errorf("unexpected update payload=%v", data)
			}
			body = `{"number":42,"html_url":"https://github.com/fixture/repo/issues/42","title":"Changed","body":"New body","state":"closed"}`
		}
		return &http.Response{StatusCode: status, Status: fmt.Sprintf("%d %s", status, http.StatusText(status)), Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})
	task, err := m.SyncGitHubIssue("demo", "task")
	if err != nil || task.IssueNumber != 42 || task.IssueURL == "" {
		t.Fatalf("creation: %+v %v", task, err)
	}
	task, err = m.SyncGitHubIssue("demo", "task")
	if err != nil || task.Title != "Changed" || task.State != "closed" {
		t.Fatalf("sync: %+v %v", task, err)
	}
	fail = true
	if _, err := m.SyncGitHubIssue("demo", "task"); err == nil {
		t.Fatal("failed fetch accepted")
	}
	if err := m.DeleteTask("demo", "task", true); err == nil {
		t.Fatal("failed remote close accepted")
	}
	current, err := m.GetProject("demo")
	if err != nil || len(current.Metadata.Tasks) != 1 {
		t.Fatalf("task lost despite failed close: %+v %v", current, err)
	}
	fail = false
	if err := m.DeleteTask("demo", "task", true); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /repos/fixture/repo/issues", "GET /repos/fixture/repo/issues/42", "PATCH /repos/fixture/repo/issues/42", "GET /repos/fixture/repo/issues/42", "PATCH /repos/fixture/repo/issues/42", "PATCH /repos/fixture/repo/issues/42"}
	if !reflect.DeepEqual(requests, want) {
		t.Fatalf("requests=%v want=%v", requests, want)
	}
}

func TestProjectManagerRejectsPathEscape(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(filepath.Join(dir, "projects"))
	p, err := m.CreateProject("Projeto antigo 1", "Legacy", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.GetProject(p.ID); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(dir, "outside.md")
	const sentinel = "outside secret"
	if err := os.WriteFile(outside, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"", ".", "..", "../outside", filepath.Join(dir, "outside"), `..\outside`, "sub/child", "C:outside", "bad\x00id", "newline\nid"} {
		if _, err := m.CreateProject(slug, "Unsafe", ""); err == nil {
			t.Fatalf("create accepted slug %q", slug)
		}
		if _, err := m.GetProject(slug); err == nil {
			t.Fatalf("read accepted slug %q", slug)
		}
		if err := m.AddTracking(slug, "unsafe write"); err == nil {
			t.Fatalf("tracking accepted slug %q", slug)
		}
	}
	forged := *p
	forged.Path = outside
	if err := m.SaveProject(&forged); err == nil {
		t.Fatal("save accepted external path")
	}
	forged.ID = "../outside"
	if err := m.SaveProject(&forged); err == nil {
		t.Fatal("save accepted external slug")
	}
	if err := m.SaveProject(nil); err == nil {
		t.Fatal("save accepted nil project")
	}
	if err := os.Symlink(outside, filepath.Join(m.ProjectsDir, "alias.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(dir, "absent.md"), filepath.Join(m.ProjectsDir, "dangling.md")); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"alias", "dangling"} {
		if _, err := m.GetProject(slug); err == nil {
			t.Fatalf("read accepted symlink %q", slug)
		}
		if _, err := m.CreateProject(slug, "Unsafe", ""); err == nil {
			t.Fatalf("create accepted symlink %q", slug)
		}
		forged.ID, forged.Path = slug, filepath.Join(m.ProjectsDir, slug+".md")
		if err := m.SaveProject(&forged); err == nil {
			t.Fatalf("save accepted symlink %q", slug)
		}
	}
	if list, err := m.ListProjects(); err != nil || len(list) != 1 || list[0].ID != p.ID {
		t.Fatalf("list exposed symlink projects: %v %v", list, err)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != sentinel {
		t.Fatalf("external file changed: %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "absent.md")); !os.IsNotExist(err) {
		t.Fatalf("external file created: %v", err)
	}
}
