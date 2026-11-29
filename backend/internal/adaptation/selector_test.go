package adaptation

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/teaching"
)

const contractsDir = "../../../contracts"

func adaptiveActionsForTest(t *testing.T) map[lessonv2.Decision]teaching.TeachingAction {
	t.Helper()
	specs := []struct {
		decision lessonv2.Decision
		fixture  string
		actionID string
	}{
		{lessonv2.DecisionClarify, "adaptive-clarify.json", "lesson-01-adaptive-clarify"},
		{lessonv2.DecisionRemediate, "adaptive-remediate.json", "lesson-01-adaptive-remediate"},
		{lessonv2.DecisionAskFollowUp, "adaptive-ask-follow-up.json", "lesson-01-adaptive-ask-follow-up"},
		{lessonv2.DecisionProceed, "adaptive-proceed.json", "lesson-01-adaptive-proceed"},
	}
	actions := make(map[lessonv2.Decision]teaching.TeachingAction, len(specs))
	for _, spec := range specs {
		raw, err := os.ReadFile(filepath.Join(contractsDir, "examples", spec.fixture))
		if err != nil {
			t.Fatalf("read %s: %v", spec.fixture, err)
		}
		action, err := teaching.ParseAction(raw)
		if err != nil {
			t.Fatalf("parse %s: %v", spec.fixture, err)
		}
		if action.ActionID != spec.actionID {
			t.Fatalf("%s action_id = %q, want %q", spec.fixture, action.ActionID, spec.actionID)
		}
		actions[spec.decision] = action
	}
	return actions
}

func TestSelectorMapsDecisionsToActionSetActions(t *testing.T) {
	actions := adaptiveActionsForTest(t)
	selector, err := NewSelector(actions)
	if err != nil {
		t.Fatalf("NewSelector: %v", err)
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
	selector, err := NewSelector(adaptiveActionsForTest(t))
	if err != nil {
		t.Fatalf("NewSelector: %v", err)
	}
	if _, err := selector.Select(evaluation.Decision("unknown")); !errors.Is(err, ErrUnknownDecision) {
		t.Fatalf("expected ErrUnknownDecision, got %v", err)
	}
}

func TestSelectorRequiresCompleteDecisionMappings(t *testing.T) {
	if _, err := NewSelector(nil); !errors.Is(err, ErrInvalidSelector) {
		t.Fatalf("expected ErrInvalidSelector for nil actions, got %v", err)
	}

	actions := adaptiveActionsForTest(t)
	delete(actions, lessonv2.DecisionProceed)
	if _, err := NewSelector(actions); !errors.Is(err, ErrInvalidSelector) {
		t.Fatalf("expected ErrInvalidSelector for missing decision, got %v", err)
	}

	actions = adaptiveActionsForTest(t)
	actions[lessonv2.Decision("unknown")] = actions[lessonv2.DecisionProceed]
	if _, err := NewSelector(actions); !errors.Is(err, ErrInvalidSelector) {
		t.Fatalf("expected ErrInvalidSelector for unsupported decision, got %v", err)
	}
}
