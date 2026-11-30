package evaluation

import (
	"errors"
	"testing"
)

func TestResolvePolicyResultForAIEvaluationOutcomes(t *testing.T) {
	policy, err := CompilePolicy(loadTestPolicyContract(t))
	if err != nil {
		t.Fatalf("CompilePolicy: %v", err)
	}

	tests := []struct {
		outcome  Outcome
		decision Decision
	}{
		{outcome: OutcomeUnderstood, decision: DecisionProceed},
		{outcome: OutcomePartiallyUnderstood, decision: DecisionClarify},
		{outcome: OutcomeMisconception, decision: DecisionRemediate},
		{outcome: OutcomeInconclusive, decision: DecisionAskFollowUp},
	}

	for _, tc := range tests {
		t.Run(string(tc.outcome), func(t *testing.T) {
			result := Result{
				ActionID:    "lesson-01-step-01",
				Outcome:     tc.outcome,
				Explanation: "AI-generated evaluation explanation.",
				Evaluator:   AIEvaluatorID,
			}

			decision, message, err := ResolvePolicyResult(policy, result)
			if err != nil {
				t.Fatalf("ResolvePolicyResult: %v", err)
			}
			if decision != tc.decision {
				t.Fatalf("decision = %q, want %q", decision, tc.decision)
			}

			wantMessage, err := policy.Message(tc.decision)
			if err != nil {
				t.Fatalf("policy.Message: %v", err)
			}
			if message != wantMessage {
				t.Fatalf("message = %q, want %q", message, wantMessage)
			}
		})
	}
}

func TestResolvePolicyResultUsesExistingPolicyMessages(t *testing.T) {
	contract := loadTestPolicyContract(t)
	policy, err := CompilePolicy(contract)
	if err != nil {
		t.Fatalf("CompilePolicy: %v", err)
	}

	messagesByDecision := make(map[Decision]string, len(contract.Decisions))
	for _, decision := range contract.Decisions {
		messagesByDecision[decision.ID] = decision.Message
	}

	for _, outcome := range contract.Outcomes {
		result := Result{Outcome: outcome.ID, Evaluator: AIEvaluatorID, Explanation: "ok"}
		decision, message, err := ResolvePolicyResult(policy, result)
		if err != nil {
			t.Fatalf("ResolvePolicyResult(%q): %v", outcome.ID, err)
		}
		if decision != outcome.Decision {
			t.Fatalf("decision for %q = %q, want %q", outcome.ID, decision, outcome.Decision)
		}
		wantMessage, ok := messagesByDecision[outcome.Decision]
		if !ok {
			t.Fatalf("fixture missing decision %q", outcome.Decision)
		}
		if message != wantMessage {
			t.Fatalf("message for %q = %q, want fixture message %q", outcome.ID, message, wantMessage)
		}
	}
}

func TestResolvePolicyResultMatchesPolicyForAnyEvaluator(t *testing.T) {
	policy, err := CompilePolicy(loadTestPolicyContract(t))
	if err != nil {
		t.Fatalf("CompilePolicy: %v", err)
	}

	outcomes := []Outcome{OutcomeUnderstood, OutcomePartiallyUnderstood, OutcomeMisconception, OutcomeInconclusive}
	for _, outcome := range outcomes {
		aiResult := Result{Outcome: outcome, Evaluator: AIEvaluatorID, Explanation: "ai"}
		deterministicResult := Result{Outcome: outcome, Evaluator: EvaluatorID, Explanation: "deterministic"}

		aiDecision, aiMessage, err := ResolvePolicyResult(policy, aiResult)
		if err != nil {
			t.Fatalf("ResolvePolicyResult(ai, %q): %v", outcome, err)
		}
		detDecision, detMessage, err := ResolvePolicyResult(policy, deterministicResult)
		if err != nil {
			t.Fatalf("ResolvePolicyResult(deterministic, %q): %v", outcome, err)
		}
		if aiDecision != detDecision || aiMessage != detMessage {
			t.Fatalf("outcome %q produced different policy outputs: ai=(%q,%q) deterministic=(%q,%q)", outcome, aiDecision, aiMessage, detDecision, detMessage)
		}
	}
}

func TestResolvePolicyResultRejectsUnsupportedOutcomes(t *testing.T) {
	policy, err := CompilePolicy(loadTestPolicyContract(t))
	if err != nil {
		t.Fatalf("CompilePolicy: %v", err)
	}

	for _, outcome := range []Outcome{"", Outcome("unknown"), Outcome("proceed")} {
		_, _, err := ResolvePolicyResult(policy, Result{Outcome: outcome, Evaluator: AIEvaluatorID, Explanation: "ok"})
		if !errors.Is(err, ErrUnsupportedOutcome) {
			t.Fatalf("ResolvePolicyResult(%q) error = %v, want %v", outcome, err, ErrUnsupportedOutcome)
		}
	}
}

func TestResolvePolicyResultRejectsUnsupportedDecisionMessage(t *testing.T) {
	policy, err := CompilePolicy(loadTestPolicyContract(t))
	if err != nil {
		t.Fatalf("CompilePolicy: %v", err)
	}
	if _, err := policy.Message(Decision("unknown")); !errors.Is(err, ErrUnsupportedDecision) {
		t.Fatalf("Message unknown error = %v, want %v", err, ErrUnsupportedDecision)
	}
}

func TestResolvePolicyResultRejectsMissingPolicyMappings(t *testing.T) {
	contract := loadTestPolicyContract(t)
	contract.Outcomes = contract.Outcomes[:len(contract.Outcomes)-1]
	if _, err := CompilePolicy(contract); !errors.Is(err, ErrMissingPolicyMapping) {
		t.Fatalf("CompilePolicy missing outcome mapping error = %v, want %v", err, ErrMissingPolicyMapping)
	}
}

func TestResolvePolicyResultRequiresPolicy(t *testing.T) {
	_, _, err := ResolvePolicyResult(nil, Result{Outcome: OutcomeUnderstood, Evaluator: AIEvaluatorID})
	if !errors.Is(err, ErrInvalidPolicy) {
		t.Fatalf("ResolvePolicyResult nil policy error = %v, want %v", err, ErrInvalidPolicy)
	}
}
