package personalagent

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	ApprovalPolicyOnRequest = "on-request"
	ApprovalPolicyNever     = "never"

	AssistantActionPending     = "pending"
	AssistantActionApproved    = "approved"
	AssistantActionRejected    = "rejected"
	AssistantActionExpired     = "expired"
	AssistantActionInvalidated = "invalidated"
)

// ApprovalPolicy centralizes provider-neutral approval rules. It has no storage,
// event, or provider dependencies so the harness can test its transitions alone.
type ApprovalPolicy struct{}

func (ApprovalPolicy) Normalize(policy string) (string, error) {
	policy = strings.TrimSpace(policy)
	if policy == "" || policy == ApprovalPolicyOnRequest {
		return ApprovalPolicyOnRequest, nil
	}
	if policy == ApprovalPolicyNever {
		return policy, nil
	}
	return "", fmt.Errorf("approval policy %q is not supported", policy)
}

func (ApprovalPolicy) AssistantDecisionStatus(decision string) (string, error) {
	switch decision {
	case "approve":
		return AssistantActionApproved, nil
	case "reject":
		return AssistantActionRejected, nil
	default:
		return "", errors.New("decision must be approve or reject")
	}
}

func (ApprovalPolicy) ValidateAssistantDecision(decision string) error {
	_, err := ApprovalPolicy{}.AssistantDecisionStatus(decision)
	return err
}

func (ApprovalPolicy) ValidateToolDecision(decision string) error {
	if decision == "accept" || decision == "decline" {
		return nil
	}
	return errors.New("approval decision must be accept or decline")
}

func (ApprovalPolicy) IsExpired(expiresAt, now time.Time) bool {
	return now.After(expiresAt)
}
