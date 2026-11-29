package evaluation

type Decision string

const (
	DecisionProceed     Decision = "proceed"
	DecisionClarify     Decision = "clarify"
	DecisionRemediate   Decision = "remediate"
	DecisionAskFollowUp Decision = "ask_follow_up"
)

var supportedDecisions = []Decision{
	DecisionProceed,
	DecisionClarify,
	DecisionRemediate,
	DecisionAskFollowUp,
}

func IsSupportedDecision(decision Decision) bool {
	for _, supported := range supportedDecisions {
		if decision == supported {
			return true
		}
	}
	return false
}

type DecisionPolicy interface {
	EvaluatorID() string
	Decide(Outcome) (Decision, error)
	Message(Decision) (string, error)
	Decisions() []Decision
}
