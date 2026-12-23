package personalagent

import (
	"errors"
	"sort"
	"time"
)

const CurrentTrajectorySchemaVersion = 1

// Trajectory is the provider-neutral execution record used by future ATIF and
// eval adapters. It intentionally carries metadata and ordered events first;
// transcript redaction belongs at the export boundary, not in provider code.
type Trajectory struct {
	SchemaVersion  int              `json:"schema_version"`
	ConversationID string           `json:"conversation_id"`
	TurnID         string           `json:"turn_id"`
	ProviderID     string           `json:"provider_id"`
	ModelID        string           `json:"model_id"`
	Workspace      string           `json:"workspace"`
	Sandbox        string           `json:"sandbox"`
	ApprovalPolicy string           `json:"approval_policy"`
	Status         string           `json:"status"`
	StartedAt      time.Time        `json:"started_at"`
	CompletedAt    *time.Time       `json:"completed_at,omitempty"`
	Usage          *Usage           `json:"usage,omitempty"`
	Steps          []TrajectoryStep `json:"steps"`
}

type TrajectoryStep struct {
	Kind       string               `json:"kind"`
	ID         string               `json:"id,omitempty"`
	Status     string               `json:"status,omitempty"`
	OccurredAt time.Time            `json:"occurred_at"`
	Event      *ExecutionEvent      `json:"event,omitempty"`
	Audit      *AssistantAuditEvent `json:"audit,omitempty"`
}

// BuildTrajectory projects existing conversation state into a stable,
// provider-neutral record without mutating the transcript or inventing data.
func BuildTrajectory(conversation Conversation, turnID string) (Trajectory, error) {
	for _, turn := range conversation.Turns {
		if turn.ID != turnID {
			continue
		}
		trajectory := Trajectory{
			SchemaVersion:  CurrentTrajectorySchemaVersion,
			ConversationID: conversation.ID,
			TurnID:         turn.ID,
			ProviderID:     turn.ProviderID,
			ModelID:        turn.ModelID,
			Workspace:      turn.Workspace,
			Sandbox:        turn.Sandbox,
			ApprovalPolicy: turn.ApprovalPolicy,
			Status:         turn.Status,
			StartedAt:      turn.StartedAt,
			CompletedAt:    turn.CompletedAt,
			Usage:          turn.Usage,
			Steps:          make([]TrajectoryStep, 0, len(turn.Events)+len(conversation.AssistantAudit)),
		}
		for _, event := range turn.Events {
			trajectory.Steps = append(trajectory.Steps, TrajectoryStep{
				Kind: "execution_event", ID: event.ItemID, Status: event.Type,
				OccurredAt: event.OccurredAt, Event: &event,
			})
		}
		for _, audit := range conversation.AssistantAudit {
			if audit.TurnID != turnID {
				continue
			}
			trajectory.Steps = append(trajectory.Steps, TrajectoryStep{
				Kind: "assistant_audit", ID: audit.ActionID, Status: audit.Status,
				OccurredAt: audit.OccurredAt, Audit: &audit,
			})
		}
		// Merge the two event sources chronologically. Missing timestamps are
		// unknown, not ancient events; leave them at the end in source order.
		// Equal timestamps retain projection order, not inferred causality.
		sort.SliceStable(trajectory.Steps, func(i, j int) bool {
			a, b := trajectory.Steps[i].OccurredAt, trajectory.Steps[j].OccurredAt
			if a.IsZero() {
				return false
			}
			if b.IsZero() {
				return true
			}
			return a.Before(b)
		})
		return trajectory, nil
	}
	return Trajectory{}, errors.New("turn was not found")
}
