package personalagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func recoveryStoreWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStoreRecoveryInvalidRecordsFailClosed(t *testing.T) {
	_, s := newRoutingTestService(t)
	id, err := NewID("conv_")
	if err != nil {
		t.Fatal(err)
	}
	c := Conversation{ID: id, SchemaVersion: CurrentSchemaVersion}
	for _, invalid := range []string{"../sentinel", "conv_123", "conv_" + strings.Repeat("z", 32)} {
		bad := c
		bad.ID = invalid
		if s.Save(bad) == nil {
			t.Errorf("saved invalid ID %q", invalid)
		}
		if _, err := s.Load(invalid); err == nil {
			t.Errorf("loaded invalid ID %q", invalid)
		}
	}
	bad := c
	bad.SchemaVersion = 9999
	if s.Save(bad) == nil {
		t.Fatal("saved unsupported schema")
	}
	if _, err := s.Load(id); err == nil {
		t.Fatal("missing record loaded")
	}
	if err := s.Save(c); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(s.filePath(id))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("conversation permissions: %v %v", info, err)
	}
	for _, tt := range []struct {
		name, body   string
		summaryFails bool
	}{
		{"malformed", "{", true},
		{"identity", `{"id":"wrong","schema_version":3}`, true},
		{"future schema", `{"id":"` + id + `","schema_version":9999}`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			recoveryStoreWrite(t, s.filePath(id), []byte(tt.body))
			if _, err := s.Load(id); err == nil {
				t.Fatal("invalid conversation loaded")
			}
			if _, err := s.List(); err == nil {
				t.Fatal("invalid conversation listed")
			}
			_, err := s.ListConversationSummaries()
			if tt.summaryFails && err == nil {
				t.Fatal("invalid conversation summary listed")
			}
		})
	}
	if err := s.Save(c); err != nil {
		t.Fatal(err)
	}
	recoveryStoreWrite(t, filepath.Join(s.directory, "unrelated.json"), []byte("invalid"))
	if err := os.Mkdir(filepath.Join(s.directory, "ignored.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := s.List(); err != nil || len(got) != 1 {
		t.Fatalf("ignored files affected listing: %v %v", got, err)
	}
	if got, err := s.ListConversationSummaries(); err != nil || len(got) != 1 {
		t.Fatalf("ignored files affected summaries: %v %v", got, err)
	}
}

func TestStoreRecoverySummaryLegacyParentAndStatus(t *testing.T) {
	_, s := newRoutingTestService(t)
	parent, err := NewID("conv_")
	if err != nil {
		t.Fatal(err)
	}
	for _, rootOnly := range []bool{false, true} {
		id, err := NewID("conv_")
		if err != nil {
			t.Fatal(err)
		}
		c := Conversation{ID: id, SchemaVersion: CurrentSchemaVersion, Turns: []Turn{{Status: "complete"}, {Status: "running"}}}
		if rootOnly {
			c.RootConversationID = parent
		} else {
			c.ParentConversationID = parent
		}
		if err := s.Save(c); err != nil {
			t.Fatal(err)
		}
	}
	summaries, err := s.ListConversationSummaries()
	if err != nil || len(summaries) != 2 {
		t.Fatalf("summaries=%v err=%v", summaries, err)
	}
	for _, summary := range summaries {
		if summary.ParentConversationID != parent || summary.RootConversationID != parent || summary.LatestTurnStatus != "running" {
			t.Fatalf("summary=%+v", summary)
		}
	}
}

func TestStoreRecoveryFilesystemFailureAndAtomicCleanup(t *testing.T) {
	_, s := newRoutingTestService(t)
	id, err := NewID("conv_")
	if err != nil {
		t.Fatal(err)
	}
	c := Conversation{ID: id, SchemaVersion: CurrentSchemaVersion}
	if err := os.Mkdir(s.filePath(id), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(c); err == nil {
		t.Fatal("save unexpectedly replaced directory")
	}
	if err := os.Mkdir(filepath.Join(s.directory, "routing.config"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadRouting(); err == nil {
		t.Fatal("routing directory treated as config")
	}
	if err := s.SaveRouting(RoutingConfig{}); err == nil {
		t.Fatal("routing save replaced directory")
	}
	entries, err := os.ReadDir(s.directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("temporary file leaked: %s", entry.Name())
		}
	}
	if err := os.Remove(filepath.Join(s.directory, "routing.config")); err != nil {
		t.Fatal(err)
	}
	recoveryStoreWrite(t, filepath.Join(s.directory, "routing.config"), []byte("{"))
	if _, err := s.LoadRouting(); err == nil {
		t.Fatal("corrupt routing configuration accepted")
	}
	if err := os.RemoveAll(s.directory); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(c); err == nil {
		t.Fatal("save succeeded with missing directory")
	}
	if _, err := s.List(); err == nil {
		t.Fatal("list succeeded with missing directory")
	}
	if _, err := s.ListConversationSummaries(); err == nil {
		t.Fatal("summary succeeded with missing directory")
	}
	if err := s.SaveRouting(RoutingConfig{}); err == nil {
		t.Fatal("routing save succeeded with missing directory")
	}
	blocker := filepath.Join(t.TempDir(), "file")
	recoveryStoreWrite(t, blocker, []byte("x"))
	if _, err := NewStoreWithProjectsDir(blocker, t.TempDir()); err == nil {
		t.Fatal("file accepted as conversation directory")
	}
	if _, err := NewStoreWithProjectsDir(t.TempDir(), blocker); err == nil {
		t.Fatal("file accepted as project directory")
	}
}

func TestStoreRecoveryProjectPersistenceSlugAndMigration(t *testing.T) {
	_, s := newRoutingTestService(t)
	for _, invalid := range []string{"../bad", "_bad", "", strings.Repeat("a", 81)} {
		if s.SaveProject(Project{ID: invalid}) == nil {
			t.Fatalf("invalid project saved: %q", invalid)
		}
		if _, err := s.LoadProject(invalid); err == nil {
			t.Fatalf("invalid project loaded: %q", invalid)
		}
		if s.DeleteProject(invalid) == nil {
			t.Fatalf("invalid project deleted: %q", invalid)
		}
	}
	if _, err := s.LoadProject("missing"); err == nil {
		t.Fatal("missing project loaded")
	}
	if s.DeleteProject("missing") == nil {
		t.Fatal("missing project deleted")
	}
	if got := s.NextProjectSlug("  Á É Í Ó Ú Ç / Foo__Bar... "); got != "a-e-i-o-u-c-foo-bar" {
		t.Fatalf("slug=%s", got)
	}
	if got := s.NextProjectSlug("!!!"); got != "novo-projeto" {
		t.Fatalf("empty slug=%s", got)
	}
	if got := s.NextProjectSlug(strings.Repeat("a", 100)); len(got) != 64 {
		t.Fatalf("long slug length=%d", len(got))
	}
	p := Project{ID: "project-1", Name: "Project", Workspace: "/one", Workspaces: []string{"", "/one", "/two"}, Repositories: []string{"repo"}, KnowledgeBases: []string{"docs"}, Tags: []string{"test"}}
	if err := s.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	if got := s.NextProjectSlug("Project 1"); got != "project-1-2" {
		t.Fatalf("collision slug=%s", got)
	}
	if got, err := s.LoadProject(p.ID); err != nil || len(got.Workspaces) != 2 || got.Workspace != "/one" || len(got.Tags) != 1 || len(got.KnowledgeBases) != 1 {
		t.Fatalf("project=%+v err=%v", got, err)
	}
	p.Name = "Updated"
	p.Tags = nil
	p.KnowledgeBases = nil
	p.Repositories = nil
	if err := s.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	if got, err := s.LoadProject(p.ID); err != nil || got.Name != "Updated" || len(got.Tags) != 1 || len(got.KnowledgeBases) != 1 || len(got.Repositories) != 1 {
		t.Fatalf("updated project=%+v err=%v", got, err)
	}
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	legacy := Project{ID: "proj_legacy", Name: "Legacy", CreatedAt: time.Now().UTC()}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	recoveryStoreWrite(t, s.filePath(legacy.ID), raw)
	recoveryStoreWrite(t, s.filePath("proj_bad"), []byte("{"))
	if err := s.migrateLegacyJSONProjects(); err != nil {
		t.Fatal(err)
	}
	if got, err := s.LoadProject(legacy.ID); err != nil || got.Name != "Legacy" {
		t.Fatalf("migrated=%+v err=%v", got, err)
	}
	if _, err := os.Stat(s.filePath(legacy.ID)); !os.IsNotExist(err) {
		t.Fatal("legacy source not removed")
	}
	if _, err := os.Stat(s.filePath("proj_bad")); err != nil {
		t.Fatal("corrupt legacy source lost")
	}
}
