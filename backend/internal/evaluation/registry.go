package evaluation

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidPolicy          = errors.New("invalid evaluation policy")
	ErrUnknownEvaluator       = errors.New("unknown evaluator")
	ErrUnsupportedCapability  = errors.New("unsupported policy capability")
	ErrUnsupportedOutcome     = errors.New("unsupported evaluation outcome")
	ErrUnsupportedDecision    = errors.New("unsupported adaptation decision")
	ErrMissingPolicyMapping   = errors.New("missing policy mapping")
	ErrDuplicatePolicyMapping = errors.New("duplicate policy mapping")
)

type Capability string

const (
	CapabilityOutcomeClassification Capability = "outcome-classification"
	CapabilityMisconceptionLabeling Capability = "misconception-labeling"
)

var supportedCapabilities = map[Capability]struct{}{
	CapabilityOutcomeClassification: {},
	CapabilityMisconceptionLabeling: {},
}

type EvaluatorRegistration struct {
	New          func() Evaluator
	Outcomes     []Outcome
	Capabilities []Capability
}

var evaluatorRegistry = map[string]EvaluatorRegistration{
	EvaluatorID: {
		New: func() Evaluator {
			return DeterministicBalanceEvaluator{}
		},
		Outcomes: []Outcome{
			OutcomeUnderstood,
			OutcomePartiallyUnderstood,
			OutcomeMisconception,
			OutcomeInconclusive,
		},
		Capabilities: []Capability{
			CapabilityOutcomeClassification,
			CapabilityMisconceptionLabeling,
		},
	},
	AIEvaluatorID: {
		New: nil,
		Outcomes: []Outcome{
			OutcomeUnderstood,
			OutcomePartiallyUnderstood,
			OutcomeMisconception,
			OutcomeInconclusive,
		},
		Capabilities: []Capability{
			CapabilityOutcomeClassification,
			CapabilityMisconceptionLabeling,
		},
	},
}

func NewEvaluator(id string) (Evaluator, error) {
	registration, err := evaluatorRegistration(id)
	if err != nil {
		return nil, err
	}
	if registration.New == nil {
		return nil, fmt.Errorf("%w: %q requires runtime configuration", ErrUnknownEvaluator, id)
	}
	return registration.New(), nil
}

func evaluatorRegistration(id string) (EvaluatorRegistration, error) {
	registration, ok := evaluatorRegistry[id]
	if !ok {
		return EvaluatorRegistration{}, fmt.Errorf("%w: %q", ErrUnknownEvaluator, id)
	}
	return registration, nil
}
