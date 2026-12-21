package personalagent

import (
	"testing"
	"time"
)

func TestBuildTrajectoryProjectsTurnAndOrderedSources(t *testing.T) {
	started := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
	conversation := Conversation{
		ID: "conv_trajectory",
		Turns: []Turn{{
			ID: "turn_1", ProviderID: "codex", ModelID: "model-1",
			Workspace: "/workspace", Sandbox: "docker", ApprovalPolicy: ApprovalPolicyOnRequest,
			Status: "completed", StartedAt: started,
			Events: []ExecutionEvent{{Type: "tool_call", ItemID: "item_1", OccurredAt: started.Add(time.Second)}},
		}},
		AssistantAudit: []AssistantAuditEvent{{
			TurnID: "turn_1", ActionID: "action_1", Status: "approved", OccurredAt: started.Add(2 * time.Second),
		}},
	}
	trajectory, err := BuildTrajectory(conversation, "turn_1")
	if err != nil {
		t.Fatalf("BuildTrajectory(): %v", err)
	}
	if trajectory.SchemaVersion != CurrentTrajectorySchemaVersion || trajectory.ProviderID != "codex" {
		t.Fatalf("trajectory metadata = %+v", trajectory)
	}
	if len(trajectory.Steps) != 2 || trajectory.Steps[0].Kind != "execution_event" || trajectory.Steps[1].Kind != "assistant_audit" {
		t.Fatalf("trajectory steps = %+v", trajectory.Steps)
	}
}

func TestBuildTrajectoryDoesNotInventMissingTurn(t *testing.T) {
	if _, err := BuildTrajectory(Conversation{ID: "conv_trajectory"}, "missing"); err == nil {
		t.Fatal("BuildTrajectory unexpectedly succeeded for missing turn")
	}
}
