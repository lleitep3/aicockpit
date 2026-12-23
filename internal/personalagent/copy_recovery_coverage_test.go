package personalagent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lleitep3/aicockpit/internal/project"
)

func TestCopyRecoveryDemandManagementPersistsAndRejectsStaleChanges(t *testing.T) {
	s, c, initial := copyBoundaryFixture(t)
	ctx := context.Background()
	run := func(input copyManageInput) (ProjectTask, error) {
		t.Helper()
		args, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := s.executeCopyTool(ctx, c.ID, "turn", "manage_demand", args)
		if err != nil {
			return ProjectTask{}, err
		}
		var got ProjectTask
		if err = json.Unmarshal([]byte(raw), &got); err != nil {
			t.Fatal(err)
		}
		return got, nil
	}
	input := copyManageInput{ProjectID: "demo", TaskID: initial.ID, ExpectedUpdatedAt: initial.UpdatedAt, Operation: "pause"}
	for _, tc := range []struct {
		name   string
		modify func(*copyManageInput)
		want   string
	}{
		{"invalid identity", func(i *copyManageInput) { i.ProjectID = "../demo" }, "invalid demand identity"},
		{"unknown project", func(i *copyManageInput) { i.ProjectID = "missing" }, ""},
		{"unknown task", func(i *copyManageInput) { i.TaskID = "missing" }, "not found"},
		{"bad operation", func(i *copyManageInput) { i.Operation = "invalid" }, "desconhecida"},
		{"unexpected fields", func(i *copyManageInput) { i.Title = "not allowed" }, "não aceitam"},
		{"resume before pause", func(i *copyManageInput) { i.Operation = "resume" }, "não está pausada"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := input
			tc.modify(&bad)
			if _, err := run(bad); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
	paused, err := run(input)
	if err != nil || paused.Demand.Status != "paused" || len(paused.Demand.Changes) != 1 {
		t.Fatalf("pause: %+v %v", paused, err)
	}
	if _, err = run(input); err == nil || !strings.Contains(err.Error(), "mudou") {
		t.Fatalf("stale update accepted: %v", err)
	}
	input.ExpectedUpdatedAt = paused.UpdatedAt
	input.Operation = "resume"
	resumed, err := run(input)
	if err != nil || resumed.Demand.Status != "planned" || resumed.Demand.BlockedReason != "" || len(resumed.Demand.Changes) != 2 {
		t.Fatalf("resume: %+v %v", resumed, err)
	}
	input = copyManageInput{ProjectID: "demo", TaskID: initial.ID, ExpectedUpdatedAt: resumed.UpdatedAt, Operation: "configure", Title: "Updated title", Objective: "Updated objective", Deliverable: "Updated deliverable", AcceptanceCriteria: []string{"checked"}, WorkflowID: "bugfix", Priority: "high"}
	for _, tc := range []struct {
		name   string
		modify func(*copyManageInput)
	}{
		{"bad priority", func(i *copyManageInput) { i.Priority = "immediate" }},
		{"bad criterion", func(i *copyManageInput) { i.AcceptanceCriteria = []string{" "} }},
		{"unknown workflow", func(i *copyManageInput) { i.WorkflowID = "missing" }},
		{"missing deliverable", func(i *copyManageInput) { i.Deliverable = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := input
			tc.modify(&bad)
			if _, err := run(bad); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	configured, err := run(input)
	if err != nil || configured.Title != "Updated title" || configured.Demand.Priority != "high" || configured.Demand.SourceConversationID != c.ID || len(configured.Demand.Changes) != 3 {
		t.Fatalf("configure: %+v %v", configured, err)
	}
	cancelled, err := run(copyManageInput{ProjectID: "demo", TaskID: initial.ID, ExpectedUpdatedAt: configured.UpdatedAt, Operation: "cancel"})
	if err != nil || cancelled.Demand.Status != "cancelled" {
		t.Fatalf("cancel: %+v %v", cancelled, err)
	}
	if _, err = run(copyManageInput{ProjectID: "demo", TaskID: initial.ID, ExpectedUpdatedAt: cancelled.UpdatedAt, Operation: "resume"}); err == nil {
		t.Fatal("cancelled plan resurrected")
	}
	manager := project.NewManager(s.store.projectsDir)
	p, err := manager.GetProject("demo")
	if err != nil {
		t.Fatal(err)
	}
	got := p.Metadata.Tasks[0]
	if got.Demand.Status != "cancelled" || got.Title != "Updated title" || len(got.Demand.Changes) != 4 || got.Demand.Changes[3].TurnID != "turn" {
		t.Fatalf("persisted plan: %+v", got)
	}
	if _, err = s.manageCopyDemand(c.ID, "turn", json.RawMessage(`{"task_id":"x","unknown":true}`)); err == nil {
		t.Fatal("unknown tool payload field accepted")
	}
}

func TestCopyRecoveryWorkflowInvalidRequests(t *testing.T) {
	s, c, task := copyBoundaryFixture(t)
	for _, tc := range []struct{ name, tool, args, want string }{
		{"unknown workflow", "create_demand", `{"workflow_id":"missing"}`, "unknown workflow"},
		{"missing required", "create_demand", `{"workflow_id":"bugfix"}`, "required"},
		{"invalid criterion", "create_demand", `{"project_id":"demo","title":"Other","objective":"Test","deliverable":"Test","workflow_id":"bugfix","acceptance_criteria":[" "]}`, "invalid acceptance criterion"},
		{"unknown project", "create_demand", `{"project_id":"missing","title":"Other","objective":"Test","deliverable":"Test","workflow_id":"bugfix","acceptance_criteria":["ok"]}`, ""},
		{"invalid start", "request_workflow_start", `{}`, "invalid task identity"},
		{"missing task", "request_workflow_start", `{"project_id":"demo","task_id":"missing"}`, "not found"},
		{"unknown tool", "unknown", `{}`, "unknown demand tool"},
		{"invalid list args", "list_workflows", `{"invalid":true}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.executeDemandTool(c.ID, "turn", tc.tool, json.RawMessage(tc.args)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
	manager := project.NewManager(s.store.projectsDir)
	p, err := manager.GetProject("demo")
	if err != nil {
		t.Fatal(err)
	}
	p.Metadata.Tasks[0].Demand.Status = "paused"
	p.Metadata.Tasks = append(p.Metadata.Tasks, project.Task{ID: "legacy", Title: "Legacy", Status: "todo"})
	if err = manager.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ id, want string }{{task.ID, "not in a startable state"}, {"legacy", "no workflow plan"}} {
		if _, err = s.store.requestCopyWorkflowStart(copyStartInput{ProjectID: "demo", TaskID: tc.id}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", tc.id, err)
		}
	}
}
