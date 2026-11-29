package progress

import (
	"testing"

	"pathshala/backend/internal/evaluation"
)

func TestEqualityAndBalanceEvidenceAreIndependent(t *testing.T) {
	tests := []struct {
		name     string
		actionID string
		response string
		outcome  evaluation.Outcome
		equality bool
		balance  bool
	}{
		{
			name:     "equality only",
			actionID: Step1ActionID,
			response: "Both sides have the same value.",
			outcome:  evaluation.OutcomeInconclusive,
			equality: true,
			balance:  false,
		},
		{
			name:     "balance only",
			actionID: Step1ActionID,
			response: "Subtracting 5 from both sides keeps them equal.",
			outcome:  evaluation.OutcomeUnderstood,
			equality: false,
			balance:  true,
		},
		{
			name:     "both concepts",
			actionID: Step1ActionID,
			response: "Both sides have the same value, and subtracting 5 from both sides keeps them equal.",
			outcome:  evaluation.OutcomeInconclusive,
			equality: true,
			balance:  true,
		},
		{
			name:     "generic understood result does not imply equality",
			actionID: Step1ActionID,
			response: "Both sides change by the same amount.",
			outcome:  evaluation.OutcomeUnderstood,
			equality: false,
			balance:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := evaluation.Result{Outcome: tc.outcome, Evaluator: evaluation.EvaluatorID}
			_, equality := evidenceForObjective(ObjectiveEquality, tc.actionID, tc.response, result, 7)
			_, balance := evidenceForObjective(ObjectiveBalance, tc.actionID, tc.response, result, 7)
			if equality != tc.equality {
				t.Fatalf("equality = %v, want %v", equality, tc.equality)
			}
			if balance != tc.balance {
				t.Fatalf("balance = %v, want %v", balance, tc.balance)
			}
		})
	}
}

func TestNumericAnswerOnlyDemonstratesSolveObjective(t *testing.T) {
	result := evaluation.Result{}
	for _, objectiveID := range []ObjectiveID{ObjectiveEquality, ObjectiveBalance, ObjectiveJustify} {
		if _, ok := evidenceForObjective(objectiveID, SolveActionID, "7", result, 7); ok {
			t.Fatalf("numeric answer demonstrated %s", objectiveID)
		}
	}
	if _, ok := evidenceForObjective(ObjectiveSolve, SolveActionID, "7", result, 7); !ok {
		t.Fatal("numeric answer did not demonstrate objective solve")
	}
}

func TestJustificationRequiresExplicitSubstitutionRelationship(t *testing.T) {
	tests := []struct {
		name     string
		response string
		want     bool
	}{
		{"words", "7 plus 5 equals 12", true},
		{"symbols", "Check: 7 + 5 = 12", true},
		{"reversed", "12 is 7 plus 5", true},
		{"numbers and keyword", "7, 5, and 12 are correct.", false},
		{"numbers and because", "7 and 5 make 12 because it is correct.", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := hasSubstitutionExplanation(tc.response, 7)
			if got != tc.want {
				t.Fatalf("hasSubstitutionExplanation = %v, want %v", got, tc.want)
			}
		})
	}
}
