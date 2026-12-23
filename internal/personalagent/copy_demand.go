package personalagent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lleitep3/aicockpit/internal/assets"
	"github.com/lleitep3/aicockpit/internal/project"
	"gopkg.in/yaml.v3"
)

const copyRuntimeBlock = "Agent Runtime isolado em Docker ainda não está integrado; nenhuma sessão de execução foi iniciada."

type copyWorkflow struct {
	ID      string                `yaml:"id" json:"id"`
	Name    string                `yaml:"name" json:"name"`
	Version int                   `yaml:"version" json:"version"`
	Stages  []project.DemandStage `yaml:"stages" json:"stages"`
}

func loadCopyWorkflows() ([]copyWorkflow, error) {
	data, err := assets.ReadDefaultAsset("agents/copy/workflows.yaml")
	if err != nil {
		return nil, fmt.Errorf("read workflow catalog: %w", err)
	}
	var catalog struct {
		Workflows []copyWorkflow `yaml:"workflows"`
	}
	if err := yaml.Unmarshal(data, &catalog); err != nil {
		return nil, fmt.Errorf("decode workflow catalog: %w", err)
	}
	if len(catalog.Workflows) == 0 {
		return nil, errors.New("empty workflow catalog")
	}
	ids := map[string]bool{}
	for _, workflow := range catalog.Workflows {
		if workflow.ID == "" || ids[workflow.ID] || workflow.Version < 1 || len(workflow.Stages) == 0 {
			return nil, errors.New("invalid workflow definition")
		}
		ids[workflow.ID] = true
		stages := map[string]bool{}
		for _, stage := range workflow.Stages {
			if stage.ID == "" || stages[stage.ID] || stage.AgentID == "" || stage.Deliverable == "" {
				return nil, errors.New("invalid workflow stage")
			}
			stages[stage.ID] = true
		}
	}
	return catalog.Workflows, nil
}

type copyDemandInput struct {
	ProjectID          string   `json:"project_id"`
	Title              string   `json:"title"`
	Objective          string   `json:"objective"`
	Deliverable        string   `json:"deliverable"`
	WorkflowID         string   `json:"workflow_id"`
	AcceptanceCriteria []string `json:"acceptance_criteria"`
}

type copyStartInput struct {
	ProjectID string `json:"project_id"`
	TaskID    string `json:"task_id"`
}

func copyBounded(value string, maximum int) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= maximum
}

func (s *Store) createCopyDemand(input copyDemandInput, assistantID, turnID string, workflow copyWorkflow) (ProjectTask, error) {
	if !validProjectID(input.ProjectID) || !copyBounded(input.Title, 120) || !copyBounded(input.Objective, 4000) || !copyBounded(input.Deliverable, 4000) || len(input.AcceptanceCriteria) < 1 || len(input.AcceptanceCriteria) > 12 {
		return ProjectTask{}, errors.New("project, title, objective, deliverable and 1–12 acceptance criteria are required")
	}
	for _, criterion := range input.AcceptanceCriteria {
		if !copyBounded(criterion, 1000) {
			return ProjectTask{}, errors.New("invalid acceptance criterion")
		}
	}
	title := strings.TrimSpace(input.Title)
	hash := sha256.Sum256([]byte(input.ProjectID + "\x00" + assistantID + "\x00" + turnID + "\x00" + strings.ToLower(title)))
	id := "TASK-" + hex.EncodeToString(hash[:12])
	s.mu.Lock()
	defer s.mu.Unlock()
	manager := project.NewManager(s.projectsDir)
	p, err := manager.GetProject(input.ProjectID)
	if err != nil {
		return ProjectTask{}, err
	}
	for _, existing := range p.Metadata.Tasks {
		if existing.ID != id {
			if strings.EqualFold(strings.TrimSpace(existing.Title), title) && existing.Status != "done" && (existing.Demand == nil || existing.Demand.Status != "cancelled") {
				return ProjectTask{}, fmt.Errorf("demanda com este título já existe: %s; consulte get_task e reutilize", existing.ID)
			}
			continue
		}
		if existing.Demand == nil || existing.Demand.WorkflowID != workflow.ID ||
			existing.Demand.WorkflowVersion != workflow.Version ||
			existing.Demand.Objective != strings.TrimSpace(input.Objective) ||
			existing.Demand.Deliverable != strings.TrimSpace(input.Deliverable) ||
			!reflect.DeepEqual(existing.Demand.AcceptanceCriteria, input.AcceptanceCriteria) {
			return ProjectTask{}, errors.New("conflicting demand retry")
		}
		return projectTaskViews([]project.Task{existing})[0], nil
	}
	stages := append([]project.DemandStage(nil), workflow.Stages...)
	for index := range stages {
		stages[index].Status = "planned"
		stages[index].SessionIDs = nil
	}
	status := ""
	for _, column := range p.Metadata.BoardColumns {
		if column == "todo" || column == "backlog" {
			status = column
			break
		}
	}
	if status == "" {
		return ProjectTask{}, errors.New("project board has no todo or backlog column; configure it before creating demands")
	}
	now := time.Now().UTC()
	task := project.Task{ID: id, Title: title, Description: strings.TrimSpace(input.Objective), Status: status, CreatedAt: now, UpdatedAt: now, Demand: &project.DemandPlan{
		WorkflowID: workflow.ID, WorkflowVersion: workflow.Version, Objective: strings.TrimSpace(input.Objective),
		Deliverable: strings.TrimSpace(input.Deliverable), AcceptanceCriteria: input.AcceptanceCriteria,
		Status: "planned", Stages: stages, Priority: "normal", SourceConversationID: assistantID, SourceTurnID: turnID,
	}}
	p.Metadata.Tasks = append(p.Metadata.Tasks, task)
	if err := manager.SaveProject(p); err != nil {
		return ProjectTask{}, fmt.Errorf("persist demand: %w", err)
	}
	return projectTaskViews([]project.Task{task})[0], nil
}

func (s *Store) requestCopyWorkflowStart(input copyStartInput) (ProjectTask, error) {
	if !validProjectID(input.ProjectID) || !copyBounded(input.TaskID, 160) {
		return ProjectTask{}, errors.New("invalid task identity")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	manager := project.NewManager(s.projectsDir)
	p, err := manager.GetProject(input.ProjectID)
	if err != nil {
		return ProjectTask{}, err
	}
	for i := range p.Metadata.Tasks {
		task := &p.Metadata.Tasks[i]
		if task.ID != input.TaskID {
			continue
		}
		if task.Demand == nil {
			return ProjectTask{}, errors.New("task has no workflow plan")
		}
		if task.Demand.Status == "waiting_runtime" {
			return projectTaskViews([]project.Task{*task})[0], nil
		}
		if task.Demand.Status != "planned" || (task.Status != "todo" && task.Status != "backlog") {
			return ProjectTask{}, errors.New("workflow is not in a startable state")
		}
		now := time.Now().UTC()
		task.Demand.Status = "waiting_runtime"
		task.Demand.BlockedReason = copyRuntimeBlock
		task.Demand.StartRequestedAt = &now
		task.UpdatedAt = now
		if err := manager.SaveProject(p); err != nil {
			return ProjectTask{}, fmt.Errorf("persist workflow start request: %w", err)
		}
		return projectTaskViews([]project.Task{*task})[0], nil
	}
	return ProjectTask{}, errors.New("task was not found")
}

func (s *Service) executeDemandTool(assistantID, turnID, name string, arguments json.RawMessage) (string, error) {
	switch name {
	case "list_workflows":
		if err := decodeToolArguments(arguments, &struct{}{}); err != nil {
			return "", err
		}
		workflows, err := loadCopyWorkflows()
		if err != nil {
			return "", err
		}
		return copyJSON(map[string]any{"workflows": workflows, "runtime_ready": false})
	case "create_demand":
		var input copyDemandInput
		if err := decodeToolArguments(arguments, &input); err != nil {
			return "", err
		}
		workflows, err := loadCopyWorkflows()
		if err != nil {
			return "", err
		}
		for _, workflow := range workflows {
			if workflow.ID == input.WorkflowID {
				task, err := s.store.createCopyDemand(input, assistantID, turnID, workflow)
				if err != nil {
					return "", err
				}
				return copyJSON(task)
			}
		}
		return "", errors.New("unknown workflow; call list_workflows")
	case "request_workflow_start":
		var input copyStartInput
		if err := decodeToolArguments(arguments, &input); err != nil {
			return "", err
		}
		task, err := s.store.requestCopyWorkflowStart(input)
		if err != nil {
			return "", err
		}
		return copyJSON(task)
	default:
		return "", errors.New("unknown demand tool")
	}
}
