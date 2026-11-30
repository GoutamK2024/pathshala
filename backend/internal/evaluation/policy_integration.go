package evaluation

import "fmt"

// ResolvePolicyResult maps a validated evaluation result through an existing
// DecisionPolicy. It delegates outcome-to-decision and decision-to-message
// resolution to the policy, preserving the policy as the single authority.
func ResolvePolicyResult(policy DecisionPolicy, result Result) (Decision, string, error) {
	if policy == nil {
		return "", "", fmt.Errorf("%w: policy is required", ErrInvalidPolicy)
	}
	decision, err := policy.Decide(result.Outcome)
	if err != nil {
		return "", "", err
	}
	message, err := policy.Message(decision)
	if err != nil {
		return "", "", err
	}
	return decision, message, nil
}
