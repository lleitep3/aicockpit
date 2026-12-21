package personalagent

import (
	"testing"
	"time"
)

func TestApprovalPolicyNormalizesSupportedPolicies(t *testing.T) {
	policy := ApprovalPolicy{}
	for _, test := range []struct {
		input string
		want  string
	}{
		{input: "", want: ApprovalPolicyOnRequest},
		{input: " on-request ", want: ApprovalPolicyOnRequest},
		{input: ApprovalPolicyNever, want: ApprovalPolicyNever},
	} {
		got, err := policy.Normalize(test.input)
		if err != nil {
			t.Fatalf("Normalize(%q): %v", test.input, err)
		}
		if got != test.want {
			t.Fatalf("Normalize(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestApprovalPolicyRejectsUnsupportedPolicy(t *testing.T) {
	if _, err := (ApprovalPolicy{}).Normalize("always"); err == nil {
		t.Fatal("Normalize(always) unexpectedly succeeded")
	}
}

func TestApprovalPolicyMapsAssistantDecisionsToStatuses(t *testing.T) {
	policy := ApprovalPolicy{}
	for _, test := range []struct {
		decision string
		want     string
	}{
		{decision: "approve", want: AssistantActionApproved},
		{decision: "reject", want: AssistantActionRejected},
	} {
		got, err := policy.AssistantDecisionStatus(test.decision)
		if err != nil {
			t.Fatalf("AssistantDecisionStatus(%q): %v", test.decision, err)
		}
		if got != test.want {
			t.Fatalf("AssistantDecisionStatus(%q) = %q, want %q", test.decision, got, test.want)
		}
	}
	if err := policy.ValidateAssistantDecision("invalid"); err == nil {
		t.Fatal("invalid assistant decision unexpectedly succeeded")
	}
}

func TestApprovalPolicyValidatesToolDecisionsAndExpiry(t *testing.T) {
	policy := ApprovalPolicy{}
	if err := policy.ValidateToolDecision("accept"); err != nil {
		t.Fatalf("ValidateToolDecision(accept): %v", err)
	}
	if err := policy.ValidateToolDecision("approve"); err == nil {
		t.Fatal("approve unexpectedly accepted as tool decision")
	}
	now := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
	if policy.IsExpired(now.Add(time.Minute), now) {
		t.Fatal("future expiry reported as expired")
	}
	if !policy.IsExpired(now.Add(-time.Minute), now) {
		t.Fatal("past expiry reported as pending")
	}
}
