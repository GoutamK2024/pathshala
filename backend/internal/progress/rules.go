package progress

import (
	"strconv"
	"strings"
	"unicode"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
)

const EvidenceEvaluatorID = "deterministic-progress-v1"

const (
	ObjectiveEquality ObjectiveID = "obj-equality"
	ObjectiveBalance  ObjectiveID = "obj-balance"
	ObjectiveSolve    ObjectiveID = "obj-solve"
	ObjectiveJustify  ObjectiveID = "obj-justify"
)

type masteryDetector struct {
	evidenceRequirement lessonv2.EvidenceRequirement
	detect              func(response string, result evaluation.Result, solution int) (string, bool)
}

var masteryDetectors = map[lessonv2.MasteryRule]masteryDetector{
	lessonv2.MasteryRuleEqualitySameValue: {
		evidenceRequirement: lessonv2.EvidenceSameValueExplanation,
		detect: func(response string, _ evaluation.Result, _ int) (string, bool) {
			if hasEqualityMeaning(normalize(response)) {
				return "Response described what equality means.", true
			}
			return "", false
		},
	},
	lessonv2.MasteryRuleSameOperationBalance: {
		evidenceRequirement: lessonv2.EvidenceSameOperationExplanation,
		detect: func(response string, result evaluation.Result, _ int) (string, bool) {
			if result.Outcome == evaluation.OutcomeUnderstood {
				return "Accepted reasoning evaluation matched same-operation-on-both-sides cues.", true
			}
			if hasSameOperationReasoning(normalize(response)) {
				return "Response described applying the same operation to both sides.", true
			}
			return "", false
		},
	},
	lessonv2.MasteryRuleNumericSolution: {
		evidenceRequirement: lessonv2.EvidenceNumericSolution,
		detect: func(response string, _ evaluation.Result, solution int) (string, bool) {
			if hasToken(normalize(response), strconv.Itoa(solution)) {
				return "Response matched the solution to the original equation.", true
			}
			return "", false
		},
	},
	lessonv2.MasteryRuleSubstitutionCheck: {
		evidenceRequirement: lessonv2.EvidenceSubstitutionVerification,
		detect: func(response string, _ evaluation.Result, solution int) (string, bool) {
			if hasSubstitutionExplanation(response, solution) {
				return "Response substituted the solution and checked the original equation.", true
			}
			return "", false
		},
	},
}

func EvidenceRequirementForRule(rule lessonv2.MasteryRule) (lessonv2.EvidenceRequirement, bool) {
	detector, ok := masteryDetectors[rule]
	if !ok {
		return "", false
	}
	return detector.evidenceRequirement, true
}

func hasEqualityMeaning(normalized string) bool {
	bothSides := strings.Contains(normalized, "both sides") ||
		strings.Contains(normalized, "each side") ||
		strings.Contains(normalized, "two sides")
	equalityCue := strings.Contains(normalized, "same value") ||
		strings.Contains(normalized, "equal value") ||
		strings.Contains(normalized, "worth the same") ||
		strings.Contains(normalized, "are equal") ||
		strings.Contains(normalized, "same on both") ||
		strings.Contains(normalized, "equal on both")
	return bothSides && equalityCue
}

func hasSameOperationReasoning(normalized string) bool {
	bothSides := strings.Contains(normalized, "both sides") ||
		strings.Contains(normalized, "each side") ||
		strings.Contains(normalized, "two sides")
	sameOperation := strings.Contains(normalized, "same operation") ||
		strings.Contains(normalized, "same number") ||
		strings.Contains(normalized, "same amount") ||
		strings.Contains(normalized, "same thing")
	operation := strings.Contains(normalized, "subtract") ||
		strings.Contains(normalized, "add") ||
		strings.Contains(normalized, "remove") ||
		strings.Contains(normalized, "take away")
	preservesEquality := strings.Contains(normalized, "same") ||
		strings.Contains(normalized, "equal") ||
		strings.Contains(normalized, "balanced") ||
		strings.Contains(normalized, "balance") ||
		strings.Contains(normalized, "level") ||
		strings.Contains(normalized, "preserv")
	return bothSides && (sameOperation || operation) && preservesEquality
}

func hasSubstitutionExplanation(response string, solution int) bool {
	value := strconv.Itoa(solution)
	normalized := normalizeExpression(response)
	forms := []string{
		value + " plus 5 equals 12",
		value + " plus 5 is 12",
		value + " plus 5 gives 12",
		value + " add 5 equals 12",
		value + " add 5 is 12",
		"12 equals " + value + " plus 5",
		"12 is " + value + " plus 5",
	}
	for _, form := range forms {
		if strings.Contains(normalized, form) {
			return true
		}
	}
	return false
}

func hasToken(normalized, token string) bool {
	for _, field := range strings.Fields(normalized) {
		if field == token {
			return true
		}
	}
	return false
}

func normalize(value string) string {
	return normalizeWithReplacer(value, nil)
}

func normalizeExpression(value string) string {
	return normalizeWithReplacer(value, strings.NewReplacer(
		"=", " equals ",
		"+", " plus ",
		"-", " minus ",
	))
}

func normalizeWithReplacer(value string, replacer *strings.Replacer) string {
	value = strings.ToLower(value)
	if replacer != nil {
		value = replacer.Replace(value)
	}
	value = strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return ' '
		}
		return r
	}, value)
	return strings.Join(strings.Fields(value), " ")
}
