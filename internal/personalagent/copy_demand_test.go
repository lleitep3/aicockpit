package personalagent

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestCopyDemandPersistsPlan(t *testing.T) {
	service, _ := newAssistantTestService(t, "get_cockpit_state", "{}")
	if err := service.store.SaveProject(Project{ID: "demo", Name: "Demo", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	args := json.RawMessage(`{"project_id":"demo","title":"Corrigir login","objective":"Corrigir erro","deliverable":"Correção validada","workflow_id":"bugfix","acceptance_criteria":["Sem regressão"]}`)
	ctx := context.Background()
	result, err := service.executeCopyTool(ctx, "copy-session", "turn-1", "create_demand", args)
	if err != nil {
		t.Fatal(err)
	}
	var task ProjectTask
	if err := json.Unmarshal([]byte(result), &task); err != nil || task.Demand == nil || task.Demand.Status != "planned" || len(task.Demand.Stages) != 6 || task.Demand.Stages[4].ID != "monitoring" {
		t.Fatalf("task=%+v, err=%v", task, err)
	}
	if _, err := service.executeCopyTool(ctx, "copy-session", "turn-1", "create_demand", args); err != nil {
		t.Fatal(err)
	}
	p, err := service.Project("demo")
	if err != nil || len(p.Tasks) != 1 {
		t.Fatalf("project=%+v, err=%v", p, err)
	}
	start, err := json.Marshal(copyStartInput{ProjectID: "demo", TaskID: task.ID})
	if err != nil {
		t.Fatal(err)
	}
	result, err = service.executeCopyTool(ctx, "copy-session", "turn-1", "request_workflow_start", start)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(result), &task); err != nil || task.Demand.Status != "waiting_runtime" || task.Demand.StartRequestedAt == nil || task.Status != "todo" {
		t.Fatalf("task=%+v, err=%v", task, err)
	}
	for _, stage := range task.Demand.Stages {
		if stage.Status != "planned" || len(stage.SessionIDs) != 0 {
			t.Fatalf("invented execution: %+v", stage)
		}
	}
}
