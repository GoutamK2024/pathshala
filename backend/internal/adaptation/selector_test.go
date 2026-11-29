package adaptation

import (
	"encoding/json"
	"errors"
	"testing"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/teaching"
)

const contractsDir = "../../../contracts"

type recordingValidator struct {
	calls int
}

func (v *recordingValidator) ValidateTeachingAction(raw []byte) error {
	v.calls++
	var value interface{}
	return json.Unmarshal(raw, &value)
}

func TestSelectorMapsDecisionsToFixtures(t *testing.T) {
	validator := &recordingValidator{}
	selector, err := NewSelector(contractsDir, validator)
	if err != nil {
		t.Fatalf("NewSelector: %v", err)
	}
	if validator.calls != 4 {
		t.Fatalf("validator calls = %d, want 4", validator.calls)
	}

	tests := []struct {
		decision evaluation.Decision
		actionID string
	}{
		{evaluation.DecisionClarify, "lesson-01-adaptive-clarify"},
		{evaluation.DecisionRemediate, "lesson-01-adaptive-remediate"},
		{evaluation.DecisionAskFollowUp, "lesson-01-adaptive-ask-follow-up"},
		{evaluation.DecisionProceed, "lesson-01-adaptive-proceed"},
	}
	for _, tc := range tests {
		action, err := selector.Select(tc.decision)
		if err != nil {
			t.Fatalf("Select(%q): %v", tc.decision, err)
		}
		if action.ActionID != tc.actionID {
			t.Fatalf("Select(%q) action_id = %q, want %q", tc.decision, action.ActionID, tc.actionID)
		}
		if action.Sequence != 2 || action.ExpectedPresentationVersion != 1 {
			t.Fatalf("unexpected sequence/version for %q: %d/%d", tc.decision, action.Sequence, action.ExpectedPresentationVersion)
		}
		if action.Interaction == nil || action.Completion.WaitFor != teaching.CompletionStudentResponse {
			t.Fatalf("adaptive action %q must support a student response", tc.decision)
		}
	}
}

func TestSelectorRejectsUnknownDecision(t *testing.T) {
	selector, err := NewSelector(contractsDir, &recordingValidator{})
	if err != nil {
		t.Fatalf("NewSelector: %v", err)
	}
	if _, err := selector.Select(evaluation.Decision("unknown")); !errors.Is(err, ErrUnknownDecision) {
		t.Fatalf("expected ErrUnknownDecision, got %v", err)
	}
}

func TestSelectorRequiresValidator(t *testing.T) {
	if _, err := NewSelector(contractsDir, nil); !errors.Is(err, ErrInvalidSelector) {
		t.Fatalf("expected ErrInvalidSelector, got %v", err)
	}
}
