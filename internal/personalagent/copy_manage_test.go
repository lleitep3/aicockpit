package personalagent

import (
	"testing"
	"time"

	"github.com/lleitep3/aicockpit/internal/project"
)

func TestManagePendingDemandStateMachine(t *testing.T) {
	now := time.Now().UTC()
	w := []copyWorkflow{{ID: "feature", Version: 1, Stages: []project.DemandStage{{ID: "inception", AgentID: "architect", Deliverable: "plan"}}}}
	task := project.Task{ID: "t", Status: "todo", UpdatedAt: now}
	input := copyManageInput{ExpectedUpdatedAt: now, Operation: "configure", Title: "Feature", Objective: "Goal", Deliverable: "Delivery", AcceptanceCriteria: []string{"test"}, WorkflowID: "feature", Priority: "high"}
	next := now.Add(time.Second)
	if err := applyCopyPlanChange(&task, input, w, "s", "turn", next); err != nil {
		t.Fatal(err)
	}
	if task.Demand.Status != "planned" || task.Demand.Priority != "high" || len(task.Demand.Changes) != 1 {
		t.Fatalf("bad plan: %+v", task.Demand)
	}
	input = copyManageInput{ExpectedUpdatedAt: now, Operation: "pause"}
	if err := applyCopyPlanChange(&task, input, w, "s", "turn", next); err == nil {
		t.Fatal("accepted stale revision")
	}
	input.ExpectedUpdatedAt = task.UpdatedAt
	if err := applyCopyPlanChange(&task, input, w, "s", "turn", next.Add(time.Second)); err != nil || task.Demand.Status != "paused" {
		t.Fatalf("pause: %v", err)
	}
	input.ExpectedUpdatedAt = task.UpdatedAt
	input.Operation = "resume"
	if err := applyCopyPlanChange(&task, input, w, "s", "turn", next.Add(2*time.Second)); err != nil || task.Demand.Status != "planned" {
		t.Fatalf("resume: %v", err)
	}
	task.Demand.Stages[0].SessionIDs = []string{"existing"}
	input.ExpectedUpdatedAt = task.UpdatedAt
	input.Operation = "cancel"
	if err := applyCopyPlanChange(&task, input, w, "s", "turn", next.Add(3*time.Second)); err == nil {
		t.Fatal("cancelled active plan")
	}
	task.Demand.Stages[0].SessionIDs = nil
	if err := applyCopyPlanChange(&task, input, w, "s", "turn", next.Add(3*time.Second)); err != nil || task.Demand.Status != "cancelled" {
		t.Fatalf("cancel: %v", err)
	}
}
