package personalagent

import (
	"context"
	"errors"
	"fmt"
)

// Opening the Copy is not a request to create a new conversation. Serialize
// initialization across tabs in this service. Explicit new sessions are kept
// alongside previous sessions; no history is deleted or merged.
func (s *Service) OpenAssistantSession(ctx context.Context, modelID, reasoningEffort string, newSession bool) (Conversation, bool, error) {
	s.copySessionMu.Lock()
	defer s.copySessionMu.Unlock()
	sessions, err := s.AssistantSessions()
	if err != nil {
		return Conversation{}, false, err
	}
	var latest Conversation
	foundCopy := false
	for _, c := range sessions {
		if c.AgentID != copyAgentID {
			continue
		}
		foundCopy = true
		if newSession && s.isActive(c.ID) {
			return Conversation{}, false, errors.New("conclua a conversa ativa do Copy antes de abrir outra")
		}
		if !c.Archived && (latest.ID == "" || c.CreatedAt.After(latest.CreatedAt) || (c.CreatedAt.Equal(latest.CreatedAt) && c.ID > latest.ID)) {
			latest = c
		}
	}
	if !newSession {
		if latest.ID != "" {
			return latest, false, nil
		}
		if foundCopy {
			return Conversation{}, false, errors.New("as conversas do Copy estão arquivadas; reabra uma no histórico ou solicite uma nova")
		}
	}
	c, err := s.CreateAssistantSession(ctx, modelID, reasoningEffort)
	return c, err == nil, err
}

func (s *Service) markCopyThreadStarting(conversationID, turnID string) error {
	lock := s.conversationLock(conversationID)
	lock.Lock()
	defer lock.Unlock()
	c, err := s.store.Load(conversationID)
	if err != nil {
		return err
	}
	if !c.AssistantMode || c.Archived || c.CopyThreadPending || len(c.Turns) == 0 || c.Turns[len(c.Turns)-1].ID != turnID || c.Turns[len(c.Turns)-1].Status != "running" {
		return errors.New("Copy thread creation is not permitted in the current state")
	}
	if id, _ := copyNativeContext(c, CopyTurnContext{}); id != "" {
		return errors.New("Copy already has a native conversation; resume it instead")
	}
	// Persist intent before the RPC. If the process dies or the reply is
	// lost, do not retry a non-idempotent thread/start automatically.
	c.CopyThreadPending = true
	return s.store.Save(c)
}

func (s *Service) persistCopyNativeSession(conversationID, turnID, nativeID string) error {
	if nativeID == "" {
		return errors.New("Codex returned no native conversation ID")
	}
	lock := s.conversationLock(conversationID)
	lock.Lock()
	defer lock.Unlock()
	c, err := s.store.Load(conversationID)
	if err != nil {
		return err
	}
	if !c.AssistantMode || len(c.Turns) == 0 || c.Turns[len(c.Turns)-1].ID != turnID || c.Turns[len(c.Turns)-1].Status != "running" {
		return errors.New("Copy turn is no longer active")
	}
	if id, _ := copyNativeContext(c, CopyTurnContext{}); id != "" && id != nativeID {
		return fmt.Errorf("Codex attempted to change the Copy conversation ID; refusing automatic replacement")
	}
	if c.NativeSessions == nil {
		c.NativeSessions = make(map[string]string)
	}
	c.NativeSessions["codex"] = nativeID
	c.Turns[len(c.Turns)-1].NativeSessionID = nativeID
	c.CopyThreadPending = false
	return s.store.Save(c)
}
