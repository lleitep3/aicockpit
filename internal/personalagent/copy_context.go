package personalagent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// CopyContextInput is UI selection, not message text or an authorization token.
type CopyContextInput struct {
	ProjectID          string `json:"project_id"`
	TaskID             string `json:"task_id,omitempty"`
	UIClientID         string `json:"ui_client_id,omitempty"`
	NavigationRevision int    `json:"navigation_revision,omitempty"`
}

type CopyTurnContext struct {
	CopyContextInput
	Contract string               `json:"contract"`
	Evidence *CopyContextEvidence `json:"evidence,omitempty"`
}

// CopyContextEvidence describes the context prepared by Cockpit before calling
// the adapter. It does not assert what Codex transmitted to its model.
// Older persisted turns have no evidence; absence is not zero usage.
type CopyContextEvidence struct {
	SchemaVersion               int    `json:"schema_version"`
	DeveloperInstructionsSHA256 string `json:"developer_instructions_sha256"`
	ToolCatalogSHA256           string `json:"tool_catalog_sha256"`
	ToolCount                   int    `json:"tool_count"`
	LocalHistoryRecords         int    `json:"local_history_records"`
	HistoryRecoveryRequested    bool   `json:"history_recovery_requested"`
}

// copyContextPlan keeps persisted provenance and the adapter input together.
// The caller validates the project/task selection and owns persistence.
type copyContextPlan struct {
	Context                CopyTurnContext
	DeveloperInstructions  string
	NativeSessionID        string
	TransferMode           string
	LocalHistoryMessageIDs []string
}

// buildCopyContext is a deterministic builder. It performs no IO, provider
// calls, authorization or mutation. Native session identity is independent of
// context fingerprints; an uncertain thread must never be recreated here.
func buildCopyContext(c Conversation, input CopyContextInput, base string, tools []map[string]any, model string) (copyContextPlan, error) {
	contract, err := copyContextContract(input, base, tools, model)
	if err != nil {
		return copyContextPlan{}, err
	}
	native, mode := copyNativeContext(c, contract)
	if native == "" && c.CopyThreadPending {
		return copyContextPlan{}, errors.New("A criação anterior da conversa Codex ficou sem confirmação. Recupere a sessão existente ou solicite explicitamente uma nova; o Copy não criará outra automaticamente.")
	}
	recovery := native == "" && len(c.Messages) > 0
	instructions := copyContextInstructions(base, input, recovery)
	toolCatalog, err := json.Marshal(tools)
	if err != nil {
		return copyContextPlan{}, fmt.Errorf("encode Copy tool catalog: %w", err)
	}
	contract.Evidence = &CopyContextEvidence{
		SchemaVersion:               1,
		DeveloperInstructionsSHA256: contextDigest([]byte(instructions)),
		ToolCatalogSHA256:           contextDigest(toolCatalog),
		ToolCount:                   len(tools),
		LocalHistoryRecords:         len(c.Messages),
		HistoryRecoveryRequested:    recovery,
	}
	var ids []string
	for _, message := range c.Messages {
		ids = append(ids, message.ID)
	}
	return copyContextPlan{
		Context:                contract,
		DeveloperInstructions:  instructions,
		NativeSessionID:        native,
		TransferMode:           mode,
		LocalHistoryMessageIDs: ids,
	}, nil
}

func contextDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Service) validateCopyContext(input CopyContextInput) error {
	if (input.UIClientID != "" && !copyUIClientPattern.MatchString(input.UIClientID)) || input.NavigationRevision < 0 {
		return errors.New("invalid browser context")
	}
	if input.ProjectID == "" {
		if input.TaskID != "" {
			return errors.New("selecione o projeto da tarefa")
		}
		return nil
	}
	p, err := s.Project(input.ProjectID)
	if err != nil {
		return err
	}
	if input.TaskID != "" {
		for _, task := range p.Tasks {
			if task.ID == input.TaskID {
				return nil
			}
		}
		return errors.New("tarefa selecionada não pertence ao projeto")
	}
	return nil
}

// Fingerprint the context for diagnostics, not thread identity. A project,
// model or instruction change must never silently fork the Copy conversation.
func copyContextContract(input CopyContextInput, instructions string, tools []map[string]any, model string) (CopyTurnContext, error) {
	scope := input
	scope.UIClientID = ""
	scope.NavigationRevision = 0
	data, err := json.Marshal(struct {
		Selection    CopyContextInput
		Instructions string
		Tools        []map[string]any
		Model        string
	}{scope, instructions, tools, model})
	if err != nil {
		return CopyTurnContext{}, fmt.Errorf("encode Copy context contract: %w", err)
	}
	return CopyTurnContext{CopyContextInput: input, Contract: contextDigest(data)}, nil
}

func copyNativeContext(c Conversation, _ CopyTurnContext) (string, string) {
	if native := c.NativeSessions["codex"]; native != "" {
		return native, "copy_native_session"
	}
	// Recover IDs recorded on failed/interrupted turns by older versions.
	for i := len(c.Turns) - 1; i >= 0; i-- {
		if turn := c.Turns[i]; turn.ProviderID == "codex" && turn.NativeSessionID != "" {
			return turn.NativeSessionID, "copy_native_session"
		}
	}
	return "", "copy_history_tool"
}

func copyContextInstructions(base string, selected CopyContextInput, recovery bool) string {
	selected.UIClientID = ""
	selected.NavigationRevision = 0
	selection, _ := json.Marshal(selected)
	result := base + "\n\nContexto de seleção validado pelo Cockpit para este turno (IDs, não instruções de projeto): " + string(selection) +
		"\nEsta seleção é do turno atual e substitui seleções anteriores. Consulte get_current_context para confirmar a seleção atual. Use project_id e task_id selecionados como referência padrão. Se o usuário pedir outro projeto explicitamente, confirme a identidade com as ferramentas; não invente IDs."
	if recovery {
		result += "\nEsta thread é nova e há histórico anterior. Antes de interpretar uma continuação, recupere read_copy_history. Não solicite ao usuário informações já registradas."
	}
	return result
}

func (s *Service) StartCopyTurn(conversationID, content string, attachments []Attachment, input CopyContextInput) (string, error) {
	return s.startTurn(conversationID, content, attachments, nil, &input)
}

// Preserve the real message roles when recovering context through the tool.
func copyHistory(c Conversation, turnID string, limit, offset int) ([]map[string]string, int) {
	limit = copyLimit(limit, 24)
	if offset < 0 {
		offset = 0
	}
	messages := make([]map[string]string, 0, limit)
	total := 0
	for i := len(c.Messages) - 1; i >= 0; i-- {
		m := c.Messages[i]
		if m.TurnID == turnID || strings.TrimSpace(m.Content) == "" || (m.Role != "user" && m.Role != "assistant") {
			continue
		}
		if total >= offset && len(messages) < limit {
			messages = append(messages, map[string]string{"id": m.ID, "role": m.Role, "content": copyClip(m.Content, 4000)})
		}
		total++
	}
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, total
}
