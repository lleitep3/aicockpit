// Package trajectory evaluates the canonical execution record against synthetic,
// versioned cases. It never calls a model, provider, shell or real tool.
package trajectory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/lleitep3/aicockpit/internal/personalagent"
)

type expectedStep struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Status string `json:"status"`
}

type evalCase struct {
	ID           string                     `json:"id"`
	Conversation personalagent.Conversation `json:"conversation"`
	TurnID       string                     `json:"turn_id"`
	WantStatus   string                     `json:"want_status"`
	WantSteps    []expectedStep             `json:"want_steps"`
	WantError    bool                       `json:"want_error"`
}

func TestTrajectoryCases(t *testing.T) {
	paths, err := filepath.Glob("testdata/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no eval fixtures: %v", err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var c evalCase
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		if c.ID == "" || c.TurnID == "" {
			t.Fatalf("invalid fixture: %s", path)
		}
		t.Run(c.ID, func(t *testing.T) {
			got, err := personalagent.BuildTrajectory(c.Conversation, c.TurnID)
			if c.WantError {
				if err == nil {
					t.Fatal("expected unknown turn to be rejected")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.SchemaVersion != personalagent.CurrentTrajectorySchemaVersion || got.ConversationID != c.Conversation.ID || got.TurnID != c.TurnID || got.Status != c.WantStatus {
				t.Fatalf("unexpected trajectory metadata: %+v", got)
			}
			steps := make([]expectedStep, 0, len(got.Steps))
			for _, step := range got.Steps {
				steps = append(steps, expectedStep{step.Kind, step.ID, step.Status})
			}
			if !reflect.DeepEqual(steps, c.WantSteps) {
				t.Fatalf("steps: got %+v, want %+v", steps, c.WantSteps)
			}
		})
	}
}
