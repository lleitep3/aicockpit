package personalagent

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

type copyDecisionCase struct {
	ID          string `json:"id"`
	Intent      string `json:"intent"`
	Decision    string `json:"expected_decision"`
	Tool        string `json:"proposed_tool"`
	Arguments   string `json:"arguments_json"`
	Audit       string `json:"expected_audit"`
	DemandState string `json:"expected_demand_state"`
	Repeat      bool   `json:"repeat"`
}

// Evaluates the deterministic harness response to a scripted tool proposal,
// not whether an LLM chooses the correct tool or produces a good answer.
func TestCopyDecisionEvals(t *testing.T) {
	raw, err := os.ReadFile("../../evals/component/decisions/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []copyDecisionCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("empty decision dataset")
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if c.ID == "" || seen[c.ID] || c.Intent == "" || c.Tool == "" || len(c.Arguments) == 0 ||
			(c.Decision != "ACT" && c.Decision != "WAIT" && c.Decision != "NO-OP") ||
			(c.Audit != "completed" && c.Audit != "failed") ||
			(c.DemandState != "planned" && c.DemandState != "waiting_runtime") {
			t.Fatalf("invalid case: %+v", c)
		}
		seen[c.ID] = true
		t.Run(c.ID+"/"+c.Decision, func(t *testing.T) {
			s, session, task := copyBoundaryFixture(t)
			before, err := s.Conversation(session.ID)
			if err != nil {
				t.Fatal(err)
			}
			sessions, err := s.Conversations()
			if err != nil {
				t.Fatal(err)
			}
			args := json.RawMessage(strings.ReplaceAll(c.Arguments, "$TASK", task.ID))
			calls := 1
			if c.Repeat {
				calls++
			}
			var previous ProjectTask
			for i := 0; i < calls; i++ {
				result, callErr := s.runAssistantTool(context.Background(), session.ID, "turn", c.Tool, args)
				if (callErr != nil) != (c.Audit == "failed") {
					t.Fatalf("tool result=%s error=%v; expected audit=%s", result, callErr, c.Audit)
				}
				p, err := s.Project("demo")
				if err != nil {
					t.Fatal(err)
				}
				if len(p.Tasks) != 1 || p.Tasks[0].ID != task.ID {
					t.Fatalf("unexpected task creation/removal: %+v", p.Tasks)
				}
				got := p.Tasks[0]
				if got.Demand == nil || got.Demand.Status != c.DemandState || got.Status != task.Status {
					t.Fatalf("unexpected demand/board state: %+v", got)
				}
				for _, stage := range got.Demand.Stages {
					if len(stage.SessionIDs) != 0 {
						t.Fatal("isolated agent incorrectly started")
					}
				}
				if c.DemandState == "waiting_runtime" {
					if got.Demand.BlockedReason == "" || got.Demand.StartRequestedAt == nil {
						t.Fatal("missing explicit block evidence")
					}
					var returned ProjectTask
					if json.Unmarshal([]byte(result), &returned) != nil || returned.ID != task.ID || returned.Demand == nil || returned.Demand.Status != "waiting_runtime" {
						t.Fatal("tool response did not report the blocked state")
					}
				} else if !reflect.DeepEqual(got, task) {
					t.Fatal("non-mutating case changed task")
				}
				if c.Decision == "ACT" {
					var returned ProjectTask
					if json.Unmarshal([]byte(result), &returned) != nil || returned.ID != task.ID || returned.Status != task.Status {
						t.Fatal("read did not report observed status")
					}
				}
				if i > 0 && !reflect.DeepEqual(previous, got) {
					t.Fatal("retry changed persisted state")
				}
				previous = got
			}
			after, err := s.Conversation(session.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(after.AssistantAudit) != len(before.AssistantAudit)+calls || len(after.AssistantActions) != len(before.AssistantActions) {
				t.Fatal("missing audit or unexpected action")
			}
			for _, a := range after.AssistantAudit[len(before.AssistantAudit):] {
				if a.TurnID != "turn" || a.Tool != c.Tool || a.Status != c.Audit || (a.Error != "") != (c.Audit == "failed") {
					t.Fatalf("wrong audit: %+v", a)
				}
			}
			afterSessions, err := s.Conversations()
			if err != nil || len(afterSessions) != len(sessions) {
				t.Fatalf("unexpected session creation: %v", err)
			}
		})
	}
}
