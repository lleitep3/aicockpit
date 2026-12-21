package personalagent

import (
	"sync"
	"testing"
	"time"
)

func TestAuditRecorderPersistsAssistantEvent(t *testing.T) {
	base := t.TempDir()
	store, err := NewStoreWithProjectsDir(base+"/conversations", base+"/projects")
	if err != nil {
		t.Fatalf("NewStoreWithProjectsDir() error = %v", err)
	}
	now := time.Date(2026, time.December, 21, 15, 0, 0, 0, time.UTC)
	assistant := Conversation{SchemaVersion: CurrentSchemaVersion, AssistantMode: true, ID: "conv_00000000000000000000000000000001", UpdatedAt: now}
	if err := store.Save(assistant); err != nil {
		t.Fatalf("store.Save() error = %v", err)
	}
	locks := make(map[string]*sync.Mutex)
	recorder := newAuditRecorder(store, func(id string) *sync.Mutex {
		if locks[id] == nil {
			locks[id] = &sync.Mutex{}
		}
		return locks[id]
	})

	if err := recorder.Record(assistant.ID, AssistantAuditEvent{Tool: "read_conversation", Status: "completed", OccurredAt: now}); err != nil {
		t.Fatalf("AuditRecorder.Record() error = %v", err)
	}
	loaded, err := store.Load(assistant.ID)
	if err != nil {
		t.Fatalf("store.Load() error = %v", err)
	}
	if len(loaded.AssistantAudit) != 1 || loaded.AssistantAudit[0].Tool != "read_conversation" {
		t.Fatalf("audit = %+v, want one read_conversation event", loaded.AssistantAudit)
	}
}

func TestAuditRecorderRejectsNonAssistantConversation(t *testing.T) {
	base := t.TempDir()
	store, err := NewStoreWithProjectsDir(base+"/conversations", base+"/projects")
	if err != nil {
		t.Fatalf("NewStoreWithProjectsDir() error = %v", err)
	}
	if err := store.Save(Conversation{SchemaVersion: CurrentSchemaVersion, ID: "conv_00000000000000000000000000000002"}); err != nil {
		t.Fatalf("store.Save() error = %v", err)
	}
	recorder := newAuditRecorder(store, func(string) *sync.Mutex { return &sync.Mutex{} })

	if err := recorder.Record("conv_00000000000000000000000000000002", AssistantAuditEvent{Tool: "read_conversation"}); err == nil {
		t.Fatal("AuditRecorder.Record() accepted a non-assistant conversation")
	}
}
