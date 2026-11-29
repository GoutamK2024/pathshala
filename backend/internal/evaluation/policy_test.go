package evaluation

import "testing"

func TestDecisionForOutcome(t *testing.T) {
	tests := []struct {
		outcome Outcome
		want    Decision
	}{
		{OutcomeUnderstood, DecisionProceed},
		{OutcomePartiallyUnderstood, DecisionClarify},
		{OutcomeMisconception, DecisionRemediate},
		{OutcomeInconclusive, DecisionAskFollowUp},
		{Outcome("unknown"), DecisionAskFollowUp},
	}

	for _, tc := range tests {
		got := DecisionFor(tc.outcome)
		if got != tc.want {
			t.Fatalf("DecisionFor(%q) = %q, want %q", tc.outcome, got, tc.want)
		}
		if DecisionMessage(got) == "" {
			t.Fatalf("DecisionMessage(%q) is empty", got)
		}
	}
}
