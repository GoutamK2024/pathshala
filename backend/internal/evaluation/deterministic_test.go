package evaluation

import "testing"

func TestDeterministicBalanceEvaluator(t *testing.T) {
	shortQuestion := "Why does this keep both sides equal?"
	longQuestion := "Why does subtracting 5 from both sides keep the equation balanced?"

	tests := []struct {
		name        string
		question    string
		response    string
		wantOutcome Outcome
		wantMistake string
	}{
		{
			name:        "same amount on both sides",
			question:    shortQuestion,
			response:    "Because we subtract the same amount from both sides.",
			wantOutcome: OutcomeUnderstood,
		},
		{
			name:        "same operation on each side",
			question:    longQuestion,
			response:    "Both sides stay equal because we do the same operation on each side.",
			wantOutcome: OutcomeUnderstood,
		},
		{
			name:        "normalized case punctuation and whitespace",
			question:    shortQuestion,
			response:    "  BOTH sides remain equal!!! We subtract the SAME value from each side.  ",
			wantOutcome: OutcomeUnderstood,
		},
		{
			name:        "left side only",
			question:    shortQuestion,
			response:    "We only subtract 5 from the left side.",
			wantOutcome: OutcomeMisconception,
			wantMistake: "one_sided_operation",
		},
		{
			name:        "one side only",
			question:    longQuestion,
			response:    "You just subtract it from one side.",
			wantOutcome: OutcomeMisconception,
			wantMistake: "one_sided_operation",
		},
		{
			name:        "calculation only",
			question:    shortQuestion,
			response:    "Because 12 minus 5 is 7.",
			wantOutcome: OutcomePartiallyUnderstood,
		},
		{
			name:        "compact calculation only",
			question:    longQuestion,
			response:    "12-5=7",
			wantOutcome: OutcomePartiallyUnderstood,
		},
		{
			name:        "memorised rule",
			question:    shortQuestion,
			response:    "Because that's the rule.",
			wantOutcome: OutcomeInconclusive,
		},
		{
			name:        "bare move phrasing",
			question:    longQuestion,
			response:    "Move 5 to the other side.",
			wantOutcome: OutcomeInconclusive,
		},
		{
			name:        "empty response",
			question:    shortQuestion,
			response:    "",
			wantOutcome: OutcomeInconclusive,
		},
		{
			name:        "unknown response",
			question:    shortQuestion,
			response:    "The sky is blue.",
			wantOutcome: OutcomeInconclusive,
		},
		{
			name:        "unsupported question",
			question:    "What is 2 plus 2?",
			response:    "We do the same to both sides.",
			wantOutcome: OutcomeInconclusive,
		},
	}

	evaluator := DeterministicBalanceEvaluator{}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := evaluator.Evaluate("lesson-01-step-01", tc.question, tc.response)
			if result.ActionID != "lesson-01-step-01" {
				t.Fatalf("unexpected action_id: %q", result.ActionID)
			}
			if result.Outcome != tc.wantOutcome {
				t.Fatalf("outcome = %q, want %q; explanation: %s", result.Outcome, tc.wantOutcome, result.Explanation)
			}
			if result.Misconception != tc.wantMistake {
				t.Fatalf("misconception = %q, want %q", result.Misconception, tc.wantMistake)
			}
			if result.Evaluator != EvaluatorID {
				t.Fatalf("evaluator = %q, want %q", result.Evaluator, EvaluatorID)
			}
			if result.Explanation == "" {
				t.Fatal("explanation is required")
			}
		})
	}
}

func TestDeterministicBalanceEvaluatorIsRepeatable(t *testing.T) {
	evaluator := DeterministicBalanceEvaluator{}
	first := evaluator.Evaluate("lesson-01-step-01", "Why does this keep both sides equal?", "We subtract the same amount from both sides.")
	second := evaluator.Evaluate("lesson-01-step-01", "Why does this keep both sides equal?", "We subtract the same amount from both sides.")
	if first != second {
		t.Fatalf("evaluation is not deterministic: %+v != %+v", first, second)
	}
}
