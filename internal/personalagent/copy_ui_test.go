package personalagent

import (
	"encoding/json"
	"testing"
	"time"
)

func TestVerifyCopyUI(t *testing.T) {
	now := time.Now().UTC()
	target := CopyViewTarget{View: "task", ProjectID: "p", TaskID: "t", Status: "planned", UpdatedAt: now}
	request := CopyUIRequest{Target: target}
	for _, tc := range []struct {
		name     string
		rendered bool
		target   CopyViewTarget
		want     bool
	}{
		{"matching", true, target, true},
		{"not rendered", false, target, false},
		{"wrong page", true, CopyViewTarget{View: "overview", ProjectID: "p"}, false},
		{"stale", true, CopyViewTarget{View: "task", ProjectID: "p", TaskID: "t", Status: "planned", UpdatedAt: now.Add(-time.Second)}, false},
		{"wrong status", true, CopyViewTarget{View: "task", ProjectID: "p", TaskID: "t", Status: "completed", UpdatedAt: now}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := verifyCopyUI(request, CopyUIReceipt{Rendered: tc.rendered, Target: tc.target, Verified: true})
			if got.Verified != tc.want {
				t.Fatalf("receipt=%+v", got)
			}
		})
	}
}
func TestCopyViewReceiptIsScopedAndConsumed(t *testing.T) {
	request := CopyUIRequest{ID: "view", ClientID: "browser", ExpiresAt: time.Now().Add(time.Minute)}
	pending := &pendingCopyUI{request: request, reply: make(chan CopyUIReceipt, 1)}
	s := &Service{active: map[string]*activeTurn{"assistant": {turnID: "turn", copyUI: pending}}}
	receipt := CopyUIReceipt{RequestID: "view", ClientID: "other"}
	if err := s.AcknowledgeCopyView("assistant", "turn", receipt); err == nil {
		t.Fatal("accepted wrong browser")
	}
	receipt.ClientID = "browser"
	if err := s.AcknowledgeCopyView("assistant", "old", receipt); err == nil {
		t.Fatal("accepted old turn")
	}
	if err := s.AcknowledgeCopyView("assistant", "turn", receipt); err != nil {
		t.Fatal(err)
	}
	if err := s.AcknowledgeCopyView("assistant", "turn", receipt); err == nil {
		t.Fatal("accepted duplicate")
	}
	select {
	case <-pending.reply:
	default:
		t.Fatal("no receipt delivered")
	}
}
func TestCopyUIClientDoesNotBreakContinuity(t *testing.T) {
	a := mustCopyContextContract(t, CopyContextInput{ProjectID: "p", UIClientID: "one", NavigationRevision: 1}, "instructions", nil, "model")
	b := mustCopyContextContract(t, CopyContextInput{ProjectID: "p", UIClientID: "two", NavigationRevision: 5}, "instructions", nil, "model")
	if a.Contract != b.Contract {
		t.Fatal("browser identity changes provider context")
	}
}

func TestOverviewReceiptWithoutRevision(t *testing.T) {
	var receipt CopyUIReceipt
	if err := json.Unmarshal([]byte(`{"request_id":"view","client_id":"browser","rendered":true,"target":{"view":"overview","project_id":"p"}}`), &receipt); err != nil {
		t.Fatal(err)
	}
	if !verifyCopyUI(CopyUIRequest{Target: CopyViewTarget{View: "overview", ProjectID: "p"}}, receipt).Verified {
		t.Fatal("overview receipt rejected")
	}
	receipt.Rendered = false
	receipt.Reason = "user_navigation_or_inactive"
	if got := verifyCopyUI(CopyUIRequest{}, receipt); got.Verified || got.Reason != "user_navigation_or_inactive" {
		t.Fatalf("receipt=%+v", got)
	}
}
