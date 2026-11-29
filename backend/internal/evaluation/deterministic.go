package evaluation

import (
	"strings"
	"unicode"
)

type DeterministicBalanceEvaluator struct{}

func (DeterministicBalanceEvaluator) Evaluate(actionID, question, response string) Result {
	result := Result{
		ActionID:  actionID,
		Outcome:   OutcomeInconclusive,
		Evaluator: EvaluatorID,
	}

	if !isBalanceQuestion(question) {
		result.Explanation = "No deterministic rule is registered for this question."
		return result
	}

	normalized := normalize(response)
	if normalized == "" {
		result.Explanation = "No response was provided to evaluate."
		return result
	}

	if isOneSided(normalized) {
		result.Outcome = OutcomeMisconception
		result.Misconception = "one_sided_operation"
		result.Explanation = "Matched cues describing an operation on only one side."
		return result
	}

	if isBalancedReasoning(normalized) {
		result.Outcome = OutcomeUnderstood
		result.Explanation = "Matched same-operation-on-both-sides cues."
		return result
	}

	if isCalculationOnly(normalized) {
		result.Outcome = OutcomePartiallyUnderstood
		result.Explanation = "Matched a correct calculation without explicit balance reasoning."
		return result
	}

	if isMemorisedRule(normalized) {
		result.Explanation = "Matched a memorised rule without a reason."
		return result
	}

	if isBareMove(normalized) {
		result.Explanation = "Matched an ambiguous move phrasing without balance reasoning."
		return result
	}

	result.Explanation = "No deterministic rule matched the response."
	return result
}

func isBalanceQuestion(question string) bool {
	q := normalize(question)
	if q == "why does this keep both sides equal" {
		return true
	}
	if strings.Contains(q, "keep the equation balanced") {
		return true
	}
	return strings.Contains(q, "subtract 5") && strings.Contains(q, "both sides")
}

func isOneSided(normalized string) bool {
	if strings.Contains(normalized, "one side") {
		return true
	}
	sides := strings.Contains(normalized, "left side") || strings.Contains(normalized, "left hand side")
	return sides && (strings.Contains(normalized, "only") || strings.Contains(normalized, "just"))
}

func isBalancedReasoning(normalized string) bool {
	bothSides := strings.Contains(normalized, "both sides") ||
		strings.Contains(normalized, "each side") ||
		strings.Contains(normalized, "two sides")
	balanceCue := strings.Contains(normalized, "same") ||
		strings.Contains(normalized, "equal") ||
		strings.Contains(normalized, "identical") ||
		strings.Contains(normalized, "balanced")
	if bothSides && balanceCue {
		return true
	}
	return strings.Contains(normalized, "subtract") && strings.Contains(normalized, "same") && strings.Contains(normalized, "side")
}

func isCalculationOnly(normalized string) bool {
	if strings.Contains(normalized, "same") || strings.Contains(normalized, "both") || strings.Contains(normalized, "each") || strings.Contains(normalized, "balanced") {
		return false
	}
	return strings.Contains(normalized, "12 minus 5") ||
		strings.Contains(normalized, "12 5 equals 7") ||
		strings.Contains(normalized, "12 5 7") ||
		strings.Contains(normalized, "equals 7") ||
		strings.Contains(normalized, "gives 7") ||
		strings.Contains(normalized, "get 7") ||
		strings.Contains(normalized, "becomes 7")
}

func isMemorisedRule(normalized string) bool {
	return strings.Contains(normalized, "that s the rule") ||
		strings.Contains(normalized, "it is the rule") ||
		strings.Contains(normalized, "we always") ||
		strings.Contains(normalized, "teacher said") ||
		strings.Contains(normalized, "just follow the rule")
}

func isBareMove(normalized string) bool {
	return strings.Contains(normalized, "move 5 to the other side") ||
		strings.Contains(normalized, "move the 5") ||
		strings.Contains(normalized, "move five to the other side")
}

func normalize(value string) string {
	value = strings.ToLower(value)
	value = strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return ' '
		}
		return r
	}, value)
	return strings.Join(strings.Fields(value), " ")
}
