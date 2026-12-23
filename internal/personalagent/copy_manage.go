package personalagent

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lleitep3/aicockpit/internal/project"
)

type copyManageInput struct {
	ProjectID          string    `json:"project_id"`
	TaskID             string    `json:"task_id"`
	ExpectedUpdatedAt  time.Time `json:"expected_updated_at"`
	Operation          string    `json:"operation"`
	Title              string    `json:"title"`
	Objective          string    `json:"objective"`
	Deliverable        string    `json:"deliverable"`
	AcceptanceCriteria []string  `json:"acceptance_criteria"`
	WorkflowID         string    `json:"workflow_id"`
	Priority           string    `json:"priority"`
}

func copyPlanEditable(task project.Task) bool {
	if task.Status != "todo" && task.Status != "backlog" {
		return false
	}
	if task.Demand == nil {
		return true
	}
	switch task.Demand.Status {
	case "planned", "waiting_runtime", "paused":
	default:
		return false
	}
	for _, stage := range task.Demand.Stages {
		if stage.Status != "planned" || len(stage.SessionIDs) > 0 {
			return false
		}
	}
	return true
}

func applyCopyPlanChange(task *project.Task, input copyManageInput, workflows []copyWorkflow, assistantID, turnID string, now time.Time) error {
	if input.ExpectedUpdatedAt.IsZero() || !input.ExpectedUpdatedAt.Equal(task.UpdatedAt) {
		return errors.New("a demanda mudou; consulte get_task novamente antes de editar")
	}
	if !copyPlanEditable(*task) {
		return errors.New("demanda já executada ou encerrada; alteração de plano exige reconciliação do runtime")
	}
	if input.Operation != "configure" && task.Demand == nil {
		return errors.New("demanda sem workflow; use configure")
	}
	if input.Operation != "configure" && (input.Title != "" || input.Objective != "" || input.Deliverable != "" || input.AcceptanceCriteria != nil || input.WorkflowID != "" || input.Priority != "") {
		return errors.New("pause, resume e cancel não aceitam campos de configuração")
	}
	change := project.DemandChange{Operation: input.Operation, ConversationID: assistantID, TurnID: turnID, At: now}
	if task.Demand != nil {
		change.PreviousStatus = task.Demand.Status
		change.PreviousWorkflowID = task.Demand.WorkflowID
		change.PreviousWorkflowVersion = task.Demand.WorkflowVersion
	}
	switch input.Operation {
	case "configure":
		// Explicitly replace the pending plan. No run is invalidated or invented.
		if !copyBounded(input.Title, 120) || !copyBounded(input.Objective, 4000) || !copyBounded(input.Deliverable, 4000) || len(input.AcceptanceCriteria) < 1 || len(input.AcceptanceCriteria) > 12 {
			return errors.New("configure exige título, objetivo, entregável e 1–12 critérios")
		}
		for _, criterion := range input.AcceptanceCriteria {
			if !copyBounded(criterion, 1000) {
				return errors.New("critério inválido")
			}
		}
		switch input.Priority {
		case "low", "normal", "high", "urgent":
		default:
			return errors.New("priority deve ser low, normal, high ou urgent")
		}
		var workflow *copyWorkflow
		for i := range workflows {
			if workflows[i].ID == input.WorkflowID {
				workflow = &workflows[i]
				break
			}
		}
		if workflow == nil {
			return errors.New("workflow desconhecido; consulte list_workflows")
		}
		stages := append([]project.DemandStage(nil), workflow.Stages...)
		for i := range stages {
			stages[i].Status = "planned"
			stages[i].SessionIDs = nil
		}
		plan := &project.DemandPlan{
			WorkflowID: workflow.ID, WorkflowVersion: workflow.Version, Objective: strings.TrimSpace(input.Objective),
			Deliverable: strings.TrimSpace(input.Deliverable), AcceptanceCriteria: append([]string(nil), input.AcceptanceCriteria...),
			Status: "planned", Stages: stages, Priority: input.Priority, SourceConversationID: assistantID, SourceTurnID: turnID,
		}
		if previous := task.Demand; previous != nil {
			plan.Changes = append([]project.DemandChange(nil), previous.Changes...)
			plan.SourceConversationID = previous.SourceConversationID
			plan.SourceTurnID = previous.SourceTurnID
		}
		task.Title = strings.TrimSpace(input.Title)
		task.Description = plan.Objective
		task.Demand = plan
	case "pause":
		task.Demand.Status = "paused"
		task.Demand.BlockedReason = "Pausada antes da execução."
	case "resume":
		if task.Demand.Status != "paused" {
			return errors.New("demanda não está pausada")
		}
		task.Demand.Status = "planned"
		task.Demand.StartRequestedAt = nil
		task.Demand.BlockedReason = ""
	case "cancel":
		task.Demand.Status = "cancelled"
		task.Demand.BlockedReason = "Cancelada antes da execução; histórico preservado."
	default:
		return errors.New("operação desconhecida")
	}
	task.Demand.Changes = append(task.Demand.Changes, change)
	task.UpdatedAt = now
	return nil
}

func (s *Service) manageCopyDemand(assistantID, turnID string, arguments json.RawMessage) (string, error) {
	var input copyManageInput
	if err := decodeToolArguments(arguments, &input); err != nil {
		return "", err
	}
	if !validProjectID(input.ProjectID) || !copyBounded(input.TaskID, 160) {
		return "", errors.New("invalid demand identity")
	}
	workflows, err := loadCopyWorkflows()
	if err != nil {
		return "", err
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	manager := project.NewManager(s.store.projectsDir)
	p, err := manager.GetProject(input.ProjectID)
	if err != nil {
		return "", err
	}
	for i := range p.Metadata.Tasks {
		task := &p.Metadata.Tasks[i]
		if task.ID != input.TaskID {
			continue
		}
		if err := applyCopyPlanChange(task, input, workflows, assistantID, turnID, time.Now().UTC()); err != nil {
			return "", err
		}
		if err := manager.SaveProject(p); err != nil {
			return "", fmt.Errorf("persist demand change: %w", err)
		}
		return copyJSON(projectTaskViews([]project.Task{*task})[0])
	}
	return "", errors.New("task was not found")
}
