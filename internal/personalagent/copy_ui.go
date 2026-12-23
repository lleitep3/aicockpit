package personalagent

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

// These are application routes, never arbitrary URLs, selectors or scripts.
type CopyViewTarget struct {
	View      string    `json:"view"`
	ProjectID string    `json:"project_id,omitempty"`
	TaskID    string    `json:"task_id,omitempty"`
	SessionID string    `json:"session_id,omitempty"`
	Status    string    `json:"status,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

type CopyUIRequest struct {
	ID                 string         `json:"id"`
	ClientID           string         `json:"client_id"`
	NavigationRevision int            `json:"navigation_revision"`
	Target             CopyViewTarget `json:"target"`
	ExpiresAt          time.Time      `json:"expires_at"`
}

type CopyUIReceipt struct {
	RequestID string         `json:"request_id"`
	ClientID  string         `json:"client_id"`
	Rendered  bool           `json:"rendered"`
	Target    CopyViewTarget `json:"target"`
	Reason    string         `json:"reason,omitempty"`
	Verified  bool           `json:"verified"`
}

type pendingCopyUI struct {
	request CopyUIRequest
	reply   chan CopyUIReceipt
}

var copyUIClientPattern = regexp.MustCompile("^[a-zA-Z0-9_-]{16,80}$")

type copyViewInput struct {
	View      string `json:"view"`
	ProjectID string `json:"project_id"`
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
}

func (s *Service) resolveCopyView(input copyViewInput) (CopyViewTarget, error) {
	target := CopyViewTarget{View: input.View, ProjectID: input.ProjectID, TaskID: input.TaskID, SessionID: input.SessionID}
	if input.View == "session" {
		if !validConversationID(input.SessionID) || input.TaskID != "" {
			return target, errors.New("invalid session target")
		}
		c, err := s.Conversation(input.SessionID)
		if err != nil || c.Archived {
			return target, errors.New("session unavailable")
		}
		if input.ProjectID != "" && input.ProjectID != c.ProjectID {
			return target, errors.New("session belongs to another project")
		}
		target.ProjectID = c.ProjectID
		target.UpdatedAt = c.UpdatedAt
		if len(c.Turns) > 0 {
			target.Status = c.Turns[len(c.Turns)-1].Status
		}
		return target, nil
	}
	if input.SessionID != "" {
		return target, errors.New("session ID requires session view")
	}
	switch input.View {
	case "overview", "tasks", "sessions", "workflows", "agents", "knowledge", "workspaces":
		if input.TaskID != "" {
			return target, errors.New("task ID requires task view")
		}
		if input.ProjectID != "" {
			if _, err := s.Project(input.ProjectID); err != nil {
				return target, err
			}
		}
		return target, nil
	case "task":
		if input.ProjectID == "" || !copyBounded(input.TaskID, 160) {
			return target, errors.New("task view requires project and task IDs")
		}
		p, err := s.Project(input.ProjectID)
		if err != nil {
			return target, err
		}
		for _, t := range p.Tasks {
			if t.ID == input.TaskID {
				target.Status = t.Status
				if t.Demand != nil {
					target.Status = t.Demand.Status
				}
				target.UpdatedAt = t.UpdatedAt
				return target, nil
			}
		}
		return target, errors.New("task not found")
	default:
		return target, errors.New("unknown operations view")
	}
}

func verifyCopyUI(request CopyUIRequest, receipt CopyUIReceipt) CopyUIReceipt {
	receipt.Verified = false
	// Client reports a rendered DOM marker; it is not a security authority,
	// and the receipt does not prove that a human read the screen.
	if !receipt.Rendered {
		switch receipt.Reason {
		case "refresh_failed", "user_navigation_or_inactive", "state_changed_or_stale":
		default:
			receipt.Reason = "view_not_confirmed"
		}
		return receipt
	}
	expected, actual := request.Target, receipt.Target
	if actual.View != expected.View || actual.ProjectID != expected.ProjectID || actual.TaskID != expected.TaskID || actual.SessionID != expected.SessionID {
		receipt.Reason = "view_mismatch"
		return receipt
	}
	if (expected.Status != "" && actual.Status != expected.Status) || (!expected.UpdatedAt.IsZero() && !actual.UpdatedAt.Equal(expected.UpdatedAt)) {
		receipt.Reason = "state_changed_or_stale"
		return receipt
	}
	receipt.Reason = ""
	receipt.Verified = true
	return receipt
}

func (s *Service) requestCopyView(ctx context.Context, assistantID, turnID string, target CopyViewTarget) CopyUIReceipt {
	unavailable := CopyUIReceipt{Target: target, Reason: "no_active_browser"}
	c, err := s.Conversation(assistantID)
	if err != nil || !c.AssistantMode {
		return unavailable
	}
	var selection *CopyTurnContext
	for i := range c.Turns {
		if c.Turns[i].ID == turnID {
			selection = c.Turns[i].CopyContext
			break
		}
	}
	if selection == nil || !copyUIClientPattern.MatchString(selection.UIClientID) {
		return unavailable
	}
	id, err := NewID("view_")
	if err != nil {
		return unavailable
	}
	request := CopyUIRequest{ID: id, ClientID: selection.UIClientID, NavigationRevision: selection.NavigationRevision, Target: target, ExpiresAt: time.Now().UTC().Add(10 * time.Second)}
	pending := &pendingCopyUI{request: request, reply: make(chan CopyUIReceipt, 1)}
	s.mu.Lock()
	active := s.active[assistantID]
	if active == nil || active.turnID != turnID || active.copyUI != nil {
		s.mu.Unlock()
		return unavailable
	}
	active.copyUI = pending
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if active.copyUI == pending {
			active.copyUI = nil
		}
	}()
	s.events.Publish(turnID, "copy_ui_request", map[string]any{"request": request})
	timer := time.NewTimer(time.Until(request.ExpiresAt))
	defer timer.Stop()
	select {
	case reply := <-pending.reply:
		return verifyCopyUI(request, reply)
	case <-ctx.Done():
		unavailable.Reason = "turn_cancelled"
	case <-timer.C:
		unavailable.Reason = "browser_confirmation_timeout"
	}
	unavailable.RequestID = id
	return unavailable
}

func (s *Service) AcknowledgeCopyView(assistantID, turnID string, receipt CopyUIReceipt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	active := s.active[assistantID]
	if active == nil || active.turnID != turnID || active.copyUI == nil {
		return errors.New("no pending view request")
	}
	pending := active.copyUI
	if receipt.RequestID != pending.request.ID || receipt.ClientID != pending.request.ClientID || !time.Now().Before(pending.request.ExpiresAt) {
		return errors.New("view receipt expired or does not match")
	}
	// Consume once; duplicates cannot authorize a second navigation.
	active.copyUI = nil
	receipt.Verified = false
	pending.reply <- receipt
	return nil
}

func (s *Service) showCopyOperationsView(ctx context.Context, assistantID, turnID string, arguments json.RawMessage) (string, error) {
	var input copyViewInput
	if err := decodeToolArguments(arguments, &input); err != nil {
		return "", err
	}
	target, err := s.resolveCopyView(input)
	if err != nil {
		return "", err
	}
	return copyJSON(s.requestCopyView(ctx, assistantID, turnID, target))
}

func (s *Service) confirmCopyMutation(ctx context.Context, assistantID, turnID, name string, arguments json.RawMessage, result string) (string, *CopyUIReceipt) {
	switch name {
	case "create_demand", "manage_demand", "request_workflow_start":
	default:
		return result, nil
	}
	var input struct {
		ProjectID string `json:"project_id"`
	}
	var task struct {
		ID string `json:"id"`
	}
	var payload map[string]any
	if json.Unmarshal(arguments, &input) != nil || json.Unmarshal([]byte(result), &task) != nil || json.Unmarshal([]byte(result), &payload) != nil || task.ID == "" || payload == nil {
		return result, nil
	}
	target, err := s.resolveCopyView(copyViewInput{View: "task", ProjectID: input.ProjectID, TaskID: task.ID})
	receipt := CopyUIReceipt{Target: target, Reason: "state_unavailable"}
	if err == nil {
		receipt = s.requestCopyView(ctx, assistantID, turnID, target)
	}
	payload["ui_receipt"] = receipt
	encoded, err := copyJSON(payload)
	if err != nil {
		return result, &receipt
	}
	return encoded, &receipt
}
