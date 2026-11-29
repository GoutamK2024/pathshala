package evaluation

type Decision string

const (
	DecisionProceed     Decision = "proceed"
	DecisionClarify     Decision = "clarify"
	DecisionRemediate   Decision = "remediate"
	DecisionAskFollowUp Decision = "ask_follow_up"
)

func DecisionFor(outcome Outcome) Decision {
	switch outcome {
	case OutcomeUnderstood:
		return DecisionProceed
	case OutcomePartiallyUnderstood:
		return DecisionClarify
	case OutcomeMisconception:
		return DecisionRemediate
	case OutcomeInconclusive:
		return DecisionAskFollowUp
	default:
		return DecisionAskFollowUp
	}
}

func DecisionMessage(decision Decision) string {
	switch decision {
	case DecisionProceed:
		return "Proceed to the next concept."
	case DecisionClarify:
		return "Ask the learner to explain why the operation preserves equality."
	case DecisionRemediate:
		return "Revisit the idea that the same operation must be applied to both sides."
	case DecisionAskFollowUp:
		return "Ask a short follow-up question before deciding what to teach next."
	default:
		return "Ask a short follow-up question before deciding what to teach next."
	}
}
