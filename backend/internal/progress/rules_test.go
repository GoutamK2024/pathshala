package progress

import (
	"testing"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
)

func detectWithRule(rule lessonv2.MasteryRule, response string, result evaluation.Result, solution int) (string, bool) {
	detector, ok := masteryDetectors[rule]
	if !ok {
		return "", false
	}
	return detector.detect(response, result, solution)
}

func TestMasteryRegistryCoversDocumentedRules(t *testing.T) {
	want := map[lessonv2.MasteryRule]lessonv2.EvidenceRequirement{
		lessonv2.MasteryRuleEqualitySameValue:    lessonv2.EvidenceSameValueExplanation,
		lessonv2.MasteryRuleSameOperationBalance: lessonv2.EvidenceSameOperationExplanation,
		lessonv2.MasteryRuleNumericSolution:      lessonv2.EvidenceNumericSolution,
		lessonv2.MasteryRuleSubstitutionCheck:    lessonv2.EvidenceSubstitutionVerification,
	}
	if len(masteryDetectors) != len(want) {
		t.Fatalf("registry size = %d, want %d", len(masteryDetectors), len(want))
	}
	for rule, evidenceRequirement := range want {
		detector, ok := masteryDetectors[rule]
		if !ok {
			t.Fatalf("missing detector for %q", rule)
		}
		if detector.evidenceRequirement != evidenceRequirement {
			t.Fatalf("%q evidence requirement = %q, want %q", rule, detector.evidenceRequirement, evidenceRequirement)
		}
	}
}

func TestEqualityAndBalanceEvidenceAreIndependent(t *testing.T) {
	tests := []struct {
		name     string
		response string
		outcome  evaluation.Outcome
		equality bool
		balance  bool
	}{
		{
			name:     "equality only",
			response: "Both sides have the same value.",
			outcome:  evaluation.OutcomeInconclusive,
			equality: true,
			balance:  false,
		},
		{
			name:     "balance only",
			response: "Subtracting 5 from both sides keeps them equal.",
			outcome:  evaluation.OutcomeUnderstood,
			equality: false,
			balance:  true,
		},
		{
			name:     "both concepts",
			response: "Both sides have the same value, and subtracting 5 from both sides keeps them equal.",
			outcome:  evaluation.OutcomeInconclusive,
			equality: true,
			balance:  true,
		},
		{
			name:     "generic understood result does not imply equality",
			response: "Both sides change by the same amount.",
			outcome:  evaluation.OutcomeUnderstood,
			equality: false,
			balance:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := evaluation.Result{Outcome: tc.outcome, Evaluator: evaluation.EvaluatorID}
			_, equality := detectWithRule(lessonv2.MasteryRuleEqualitySameValue, tc.response, result, 7)
			_, balance := detectWithRule(lessonv2.MasteryRuleSameOperationBalance, tc.response, result, 7)
			if equality != tc.equality {
				t.Fatalf("equality = %v, want %v", equality, tc.equality)
			}
			if balance != tc.balance {
				t.Fatalf("balance = %v, want %v", balance, tc.balance)
			}
		})
	}
}

func TestNumericAnswerOnlyDemonstratesSolveRule(t *testing.T) {
	result := evaluation.Result{}
	for _, rule := range []lessonv2.MasteryRule{
		lessonv2.MasteryRuleEqualitySameValue,
		lessonv2.MasteryRuleSameOperationBalance,
		lessonv2.MasteryRuleSubstitutionCheck,
	} {
		if _, ok := detectWithRule(rule, "7", result, 7); ok {
			t.Fatalf("numeric answer demonstrated rule %q", rule)
		}
	}
	if _, ok := detectWithRule(lessonv2.MasteryRuleNumericSolution, "7", result, 7); !ok {
		t.Fatal("numeric answer did not demonstrate numeric_solution")
	}
}

func TestDetectorsDoNotDependOnActionID(t *testing.T) {
	result := evaluation.Result{}
	for _, actionID := range []string{"any-action", "lesson-01-step-03", "lesson-01-adaptive-follow-up"} {
		tracker, err := NewTracker(Config{
			LessonID: "lesson",
			Solution: 7,
			Objectives: []ObjectiveDefinition{{
				ID:                  ObjectiveSolve,
				Text:                "Solve the equation.",
				MasteryRule:         lessonv2.MasteryRuleNumericSolution,
				EvidenceRequirement: lessonv2.EvidenceNumericSolution,
			}},
			ObjectivesByAction: map[string][]ObjectiveID{
				actionID: {ObjectiveSolve},
			},
		})
		if err != nil {
			t.Fatalf("NewTracker: %v", err)
		}
		tracker.RecordResponse(actionID, "event-1", "7", result)
		if statusFor(t, tracker.Snapshot(), ObjectiveSolve) != StatusDemonstrated {
			t.Fatalf("action %q did not demonstrate solve", actionID)
		}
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
