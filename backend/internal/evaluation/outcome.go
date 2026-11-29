package evaluation

type Outcome string

const (
	OutcomeUnderstood          Outcome = "understood"
	OutcomePartiallyUnderstood Outcome = "partially_understood"
	OutcomeMisconception       Outcome = "misconception"
	OutcomeInconclusive        Outcome = "inconclusive"
)

const EvaluatorID = "deterministic-balance-v1"

var supportedOutcomes = map[Outcome]struct{}{
	OutcomeUnderstood:          {},
	OutcomePartiallyUnderstood: {},
	OutcomeMisconception:       {},
	OutcomeInconclusive:        {},
}

func IsSupportedOutcome(outcome Outcome) bool {
	_, ok := supportedOutcomes[outcome]
	return ok
}

type Result struct {
	ActionID      string  `json:"action_id"`
	Outcome       Outcome `json:"outcome"`
	Explanation   string  `json:"explanation"`
	Misconception string  `json:"misconception,omitempty"`
	Evaluator     string  `json:"evaluator"`
}

type Evaluator interface {
	Evaluate(actionID, question, response string) Result
}
