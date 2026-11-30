package evaluation

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func loadTestPolicyContract(t *testing.T) PolicyContract {
	t.Helper()
	raw, err := os.ReadFile("../../../contracts/examples/evaluation-policy-deterministic-default-v1.json")
	if err != nil {
		t.Fatalf("read policy fixture: %v", err)
	}
	var contract PolicyContract
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("unmarshal policy fixture: %v", err)
	}
	return contract
}

func TestCompiledPolicyPreservesDefaultMappings(t *testing.T) {
	policy, err := CompilePolicy(loadTestPolicyContract(t))
	if err != nil {
		t.Fatalf("CompilePolicy: %v", err)
	}
	if policy.EvaluatorID() != EvaluatorID {
		t.Fatalf("evaluator = %q, want %q", policy.EvaluatorID(), EvaluatorID)
	}

	tests := []struct {
		outcome  Outcome
		decision Decision
		message  string
	}{
		{OutcomeUnderstood, DecisionProceed, "Proceed to the next concept."},
		{OutcomePartiallyUnderstood, DecisionClarify, "Ask the learner to explain why the operation preserves equality."},
		{OutcomeMisconception, DecisionRemediate, "Revisit the idea that the same operation must be applied to both sides."},
		{OutcomeInconclusive, DecisionAskFollowUp, "Ask a short follow-up question before deciding what to teach next."},
	}
	for _, tc := range tests {
		decision, err := policy.Decide(tc.outcome)
		if err != nil {
			t.Fatalf("Decide(%q): %v", tc.outcome, err)
		}
		if decision != tc.decision {
			t.Fatalf("Decide(%q) = %q, want %q", tc.outcome, decision, tc.decision)
		}
		message, err := policy.Message(decision)
		if err != nil {
			t.Fatalf("Message(%q): %v", decision, err)
		}
		if message != tc.message {
			t.Fatalf("Message(%q) = %q, want %q", decision, message, tc.message)
		}
	}
	if got := len(policy.Decisions()); got != len(supportedDecisions) {
		t.Fatalf("decision count = %d, want %d", got, len(supportedDecisions))
	}
}

func TestCompiledPolicyRejectsInvalidContracts(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*PolicyContract)
		want   error
	}{
		{
			name:   "unsupported schema version",
			mutate: func(c *PolicyContract) { c.SchemaVersion = "0.1" },
			want:   ErrInvalidPolicy,
		},
		{
			name:   "unknown evaluator",
			mutate: func(c *PolicyContract) { c.Evaluator.ID = "unknown-evaluator" },
			want:   ErrUnknownEvaluator,
		},
		{
			name: "unsupported capability",
			mutate: func(c *PolicyContract) {
				c.Evaluator.Capabilities = append(c.Evaluator.Capabilities, Capability("auto-teacher"))
			},
			want: ErrUnsupportedCapability,
		},
		{
			name:   "unsupported decision entry",
			mutate: func(c *PolicyContract) { c.Decisions[0].ID = Decision("wander") },
			want:   ErrUnsupportedDecision,
		},
		{
			name:   "duplicate decision",
			mutate: func(c *PolicyContract) { c.Decisions[len(c.Decisions)-1].ID = c.Decisions[0].ID },
			want:   ErrDuplicatePolicyMapping,
		},
		{
			name:   "missing decision",
			mutate: func(c *PolicyContract) { c.Decisions = c.Decisions[:len(c.Decisions)-1] },
			want:   ErrMissingPolicyMapping,
		},
		{
			name:   "unsupported outcome",
			mutate: func(c *PolicyContract) { c.Outcomes[0].ID = Outcome("mystery") },
			want:   ErrUnsupportedOutcome,
		},
		{
			name:   "unsupported outcome decision",
			mutate: func(c *PolicyContract) { c.Outcomes[0].Decision = Decision("wander") },
			want:   ErrMissingPolicyMapping,
		},
		{
			name:   "duplicate outcome",
			mutate: func(c *PolicyContract) { c.Outcomes[len(c.Outcomes)-1].ID = c.Outcomes[0].ID },
			want:   ErrDuplicatePolicyMapping,
		},
		{
			name:   "missing outcome",
			mutate: func(c *PolicyContract) { c.Outcomes = c.Outcomes[:len(c.Outcomes)-1] },
			want:   ErrMissingPolicyMapping,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			contract := loadTestPolicyContract(t)
			tc.mutate(&contract)
			if _, err := CompilePolicy(contract); !errors.Is(err, tc.want) {
				t.Fatalf("CompilePolicy error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCompiledPolicyRejectsRuntimeUnknowns(t *testing.T) {
	policy, err := CompilePolicy(loadTestPolicyContract(t))
	if err != nil {
		t.Fatalf("CompilePolicy: %v", err)
	}
	if _, err := policy.Decide(Outcome("unknown")); !errors.Is(err, ErrUnsupportedOutcome) {
		t.Fatalf("Decide unknown error = %v, want %v", err, ErrUnsupportedOutcome)
	}
	if _, err := policy.Message(Decision("unknown")); !errors.Is(err, ErrUnsupportedDecision) {
		t.Fatalf("Message unknown error = %v, want %v", err, ErrUnsupportedDecision)
	}
}

func TestEvaluatorRegistry(t *testing.T) {
	evaluator, err := NewEvaluator(EvaluatorID)
	if err != nil {
		t.Fatalf("NewEvaluator(%q): %v", EvaluatorID, err)
	}
	result := evaluator.Evaluate("action-1", "Why does subtracting 5 from both sides keep the equation balanced?", "Both sides stay equal because the same amount is removed from each side.")
	if result.Outcome != OutcomeUnderstood || result.Evaluator != EvaluatorID {
		t.Fatalf("registered evaluator result = %+v", result)
	}
	if _, err := NewEvaluator("unknown-evaluator"); !errors.Is(err, ErrUnknownEvaluator) {
		t.Fatalf("NewEvaluator unknown error = %v, want %v", err, ErrUnknownEvaluator)
	}
	if _, err := NewEvaluator(AIEvaluatorID); !errors.Is(err, ErrUnknownEvaluator) {
		t.Fatalf("NewEvaluator AI runtime-configured error = %v, want %v", err, ErrUnknownEvaluator)
	}
}

func TestPolicyFixtureRegistry(t *testing.T) {
	fixture, err := PolicyFixtureFor(PolicyReference{PolicyID: DefaultPolicyID, Version: DefaultPolicyVersion})
	if err != nil {
		t.Fatalf("PolicyFixtureFor: %v", err)
	}
	if fixture != DefaultPolicyFixture {
		t.Fatalf("fixture = %q, want %q", fixture, DefaultPolicyFixture)
	}
	if _, err := PolicyFixtureFor(PolicyReference{PolicyID: "other", Version: "1.0"}); !errors.Is(err, ErrInvalidPolicy) {
		t.Fatalf("unknown policy reference error = %v, want %v", err, ErrInvalidPolicy)
	}
}

func TestCompilePolicyForEvaluatorPreservesMappings(t *testing.T) {
	contract := loadTestPolicyContract(t)
	deterministic, err := CompilePolicy(contract)
	if err != nil {
		t.Fatalf("CompilePolicy: %v", err)
	}
	aiPolicy, err := CompilePolicyForEvaluator(contract, AIEvaluatorID)
	if err != nil {
		t.Fatalf("CompilePolicyForEvaluator: %v", err)
	}
	if aiPolicy.EvaluatorID() != AIEvaluatorID {
		t.Fatalf("evaluator = %q", aiPolicy.EvaluatorID())
	}
	outcomes := []Outcome{OutcomeUnderstood, OutcomePartiallyUnderstood, OutcomeMisconception, OutcomeInconclusive}
	for _, outcome := range outcomes {
		d, err := deterministic.Decide(outcome)
		if err != nil {
			t.Fatalf("deterministic Decide(%q): %v", outcome, err)
		}
		a, err := aiPolicy.Decide(outcome)
		if err != nil {
			t.Fatalf("ai Decide(%q): %v", outcome, err)
		}
		if d != a {
			t.Fatalf("outcome %q: deterministic=%q ai=%q", outcome, d, a)
		}
		dm, _ := deterministic.Message(d)
		am, _ := aiPolicy.Message(a)
		if dm != am {
			t.Fatalf("message mismatch for %q: %q vs %q", outcome, dm, am)
		}
	}
}
