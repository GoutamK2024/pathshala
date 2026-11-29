package resolution

import (
	"errors"
	"testing"

	"pathshala/backend/internal/teaching"
)

func testAction(actionID string, sequence int) teaching.TeachingAction {
	return teaching.TeachingAction{ActionID: actionID, Sequence: sequence}
}

func TestNormalResolverOrdersByActionSetSequence(t *testing.T) {
	resolver, err := NewNormalResolver([]teaching.TeachingAction{
		testAction("lesson-01-step-03", 3),
		testAction("lesson-01-step-01", 1),
		testAction("lesson-01-step-04", 4),
	})
	if err != nil {
		t.Fatalf("NewNormalResolver: %v", err)
	}

	tests := []struct {
		sequence int
		actionID string
	}{
		{1, "lesson-01-step-01"},
		{3, "lesson-01-step-03"},
		{4, "lesson-01-step-04"},
	}
	for _, tc := range tests {
		action, found, err := resolver.Next(tc.sequence)
		if err != nil {
			t.Fatalf("Next(%d): %v", tc.sequence, err)
		}
		if !found {
			t.Fatalf("Next(%d) did not find action", tc.sequence)
		}
		if action.ActionID != tc.actionID {
			t.Fatalf("Next(%d) action_id = %q, want %q", tc.sequence, action.ActionID, tc.actionID)
		}
	}

	first, err := resolver.First()
	if err != nil {
		t.Fatalf("First: %v", err)
	}
	if first.ActionID != "lesson-01-step-01" {
		t.Fatalf("First action_id = %q, want %q", first.ActionID, "lesson-01-step-01")
	}

	ids := resolver.ActionIDs()
	wantIDs := []string{"lesson-01-step-01", "lesson-01-step-03", "lesson-01-step-04"}
	if len(ids) != len(wantIDs) {
		t.Fatalf("ActionIDs = %v, want %v", ids, wantIDs)
	}
	for i := range wantIDs {
		if ids[i] != wantIDs[i] {
			t.Fatalf("ActionIDs = %v, want %v", ids, wantIDs)
		}
	}
}

func TestNormalResolverDetectsCompletionAndGaps(t *testing.T) {
	resolver, err := NewNormalResolver([]teaching.TeachingAction{
		testAction("lesson-01-step-01", 1),
		testAction("lesson-01-step-03", 3),
		testAction("lesson-01-step-04", 4),
	})
	if err != nil {
		t.Fatalf("NewNormalResolver: %v", err)
	}

	if _, found, err := resolver.Next(2); !errors.Is(err, ErrActionNotFound) || found {
		t.Fatalf("Next(2) = found %v, err %v, want ErrActionNotFound", found, err)
	}
	_, found, err := resolver.Next(5)
	if err != nil {
		t.Fatalf("Next(5): %v", err)
	}
	if found {
		t.Fatal("Next(5) should report completion")
	}
	if _, _, err := resolver.Next(0); !errors.Is(err, ErrInvalidResolver) {
		t.Fatalf("Next(0) error = %v, want ErrInvalidResolver", err)
	}
}

func TestNormalResolverRejectsInvalidActions(t *testing.T) {
	tests := []struct {
		name    string
		actions []teaching.TeachingAction
	}{
		{name: "empty"},
		{name: "missing action id", actions: []teaching.TeachingAction{testAction("", 1)}},
		{name: "invalid sequence", actions: []teaching.TeachingAction{testAction("lesson-01-step-01", 0)}},
		{
			name: "duplicate sequence",
			actions: []teaching.TeachingAction{
				testAction("lesson-01-step-01", 1),
				testAction("lesson-01-step-03", 1),
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewNormalResolver(tc.actions); !errors.Is(err, ErrInvalidResolver) {
				t.Fatalf("expected ErrInvalidResolver, got %v", err)
			}
		})
	}
}
