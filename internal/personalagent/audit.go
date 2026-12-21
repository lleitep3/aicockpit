package personalagent

import (
	"errors"
	"sync"
	"time"
)

// AuditRecorder persists assistant audit events behind the conversation lock.
// The lock provider is injected by Service so audit writes preserve the same
// concurrency boundary as conversation mutations.
type AuditRecorder struct {
	store   *Store
	lockFor func(string) *sync.Mutex
}

func newAuditRecorder(store *Store, lockFor func(string) *sync.Mutex) *AuditRecorder {
	return &AuditRecorder{store: store, lockFor: lockFor}
}

// Record appends an audit event to an assistant conversation and updates its
// timestamp atomically with the conversation save.
func (r *AuditRecorder) Record(assistantID string, event AssistantAuditEvent) error {
	if r == nil || r.store == nil || r.lockFor == nil {
		return errors.New("assistant audit recorder is not configured")
	}
	lock := r.lockFor(assistantID)
	lock.Lock()
	defer lock.Unlock()

	assistant, err := r.store.Load(assistantID)
	if err != nil {
		return err
	}
	if !assistant.AssistantMode {
		return errors.New("assistant session was not found")
	}
	now := event.OccurredAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	event.OccurredAt = now
	assistant.AssistantAudit = append(assistant.AssistantAudit, event)
	assistant.UpdatedAt = now
	return r.store.Save(assistant)
}
