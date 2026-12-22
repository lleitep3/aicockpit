package personalagent

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lleitep3/aicockpit/internal/project"
)

func TestProjectTaskViews(t *testing.T) {
	now := time.Now().UTC()
	tests := []struct {
		name string
		in   []project.Task
		want string
	}{
		{name: "empty is an array", want: "[]"},
		{name: "board data is projected", in: []project.Task{{ID: "T-1", Title: "Fix", Status: "inProgress", Assignees: []string{"dev"}, CreatedAt: now}}, want: `"status":"inProgress"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			views := projectTaskViews(tc.in)
			if len(views) != len(tc.in) {
				t.Fatalf("got %d tasks; want %d", len(views), len(tc.in))
			}
			data, err := json.Marshal(views)
			if err != nil || !strings.Contains(string(data), tc.want) {
				t.Fatalf("projection %s: %v", data, err)
			}
		})
	}
}

func TestConvertCockpitProjectExposesBoardTasks(t *testing.T) {
	item := &project.Project{ID: "demo", Metadata: project.Metadata{
		Tasks: []project.Task{{ID: "T-1", Title: "Fix", Status: "todo"}},
	}}
	result := convertCockpitProject(item, time.Now())
	if result.TaskCount != 1 || len(result.Tasks) != 1 || result.Tasks[0].ID != "T-1" || result.Tasks[0].Status != "todo" {
		t.Fatalf("project board projection mismatch: %+v", result.Tasks)
	}
}
