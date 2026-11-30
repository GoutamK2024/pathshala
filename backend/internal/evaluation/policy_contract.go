package evaluation

import (
	"fmt"
)

const (
	PolicySchemaVersion  = "1.0"
	DefaultPolicyID      = "deterministic-default"
	DefaultPolicyVersion = "1.0"
	DefaultPolicyFixture = "evaluation-policy-deterministic-default-v1.json"
)

type PolicyReference struct {
	PolicyID string `json:"policy_id"`
	Version  string `json:"version"`
}

type PolicyContract struct {
	SchemaVersion string           `json:"schema_version"`
	PolicyID      string           `json:"policy_id"`
	Version       string           `json:"version"`
	Evaluator     PolicyEvaluator  `json:"evaluator"`
	Decisions     []PolicyDecision `json:"decisions"`
	Outcomes      []PolicyOutcome  `json:"outcomes"`
}

type PolicyEvaluator struct {
	ID           string       `json:"id"`
	Capabilities []Capability `json:"capabilities"`
}

type PolicyDecision struct {
	ID      Decision `json:"id"`
	Message string   `json:"message"`
}

type PolicyOutcome struct {
	ID       Outcome  `json:"id"`
	Decision Decision `json:"decision"`
}

type policyFixtureKey struct {
	policyID string
	version  string
}

var policyFixtureRegistry = map[policyFixtureKey]string{
	{policyID: DefaultPolicyID, version: DefaultPolicyVersion}: DefaultPolicyFixture,
}

func PolicyFixtureFor(reference PolicyReference) (string, error) {
	fixture, ok := policyFixtureRegistry[policyFixtureKey{policyID: reference.PolicyID, version: reference.Version}]
	if !ok {
		return "", fmt.Errorf("%w: unknown policy reference %q version %q", ErrInvalidPolicy, reference.PolicyID, reference.Version)
	}
	return fixture, nil
}

type CompiledPolicy struct {
	evaluatorID     string
	messages        map[Decision]string
	outcomeDecision map[Outcome]Decision
	decisions       []Decision
}

func CompilePolicyForEvaluator(contract PolicyContract, evaluatorID string) (*CompiledPolicy, error) {
	contract.Evaluator.ID = evaluatorID
	return CompilePolicy(contract)
}

func CompilePolicy(contract PolicyContract) (*CompiledPolicy, error) {
	if contract.SchemaVersion != PolicySchemaVersion {
		return nil, fmt.Errorf("%w: unsupported schema_version %q", ErrInvalidPolicy, contract.SchemaVersion)
	}
	if contract.PolicyID == "" || contract.Version == "" {
		return nil, fmt.Errorf("%w: policy_id and version are required", ErrInvalidPolicy)
	}
	registration, err := evaluatorRegistration(contract.Evaluator.ID)
	if err != nil {
		return nil, err
	}
	if len(contract.Evaluator.Capabilities) == 0 {
		return nil, fmt.Errorf("%w: evaluator capabilities are required", ErrInvalidPolicy)
	}
	capabilities := make(map[Capability]struct{}, len(contract.Evaluator.Capabilities))
	for _, capability := range contract.Evaluator.Capabilities {
		if _, ok := supportedCapabilities[capability]; !ok {
			return nil, fmt.Errorf("%w: %q", ErrUnsupportedCapability, capability)
		}
		if _, ok := capabilities[capability]; ok {
			return nil, fmt.Errorf("%w: duplicate capability %q", ErrInvalidPolicy, capability)
		}
		capabilities[capability] = struct{}{}
		if !registrationHasCapability(registration, capability) {
			return nil, fmt.Errorf("%w: evaluator %q does not support %q", ErrInvalidPolicy, contract.Evaluator.ID, capability)
		}
	}
	for _, capability := range registration.Capabilities {
		if _, ok := supportedCapabilities[capability]; !ok {
			return nil, fmt.Errorf("%w: registered capability %q is not supported", ErrUnsupportedCapability, capability)
		}
	}

	messages := make(map[Decision]string, len(contract.Decisions))
	for _, decision := range contract.Decisions {
		if !IsSupportedDecision(decision.ID) {
			return nil, fmt.Errorf("%w: %q", ErrUnsupportedDecision, decision.ID)
		}
		if _, ok := messages[decision.ID]; ok {
			return nil, fmt.Errorf("%w: decision %q", ErrDuplicatePolicyMapping, decision.ID)
		}
		if decision.Message == "" {
			return nil, fmt.Errorf("%w: message is required for decision %q", ErrInvalidPolicy, decision.ID)
		}
		messages[decision.ID] = decision.Message
	}
	for _, decision := range supportedDecisions {
		if _, ok := messages[decision]; !ok {
			return nil, fmt.Errorf("%w: decision %q", ErrMissingPolicyMapping, decision)
		}
	}

	outcomeDecision := make(map[Outcome]Decision, len(contract.Outcomes))
	for _, outcome := range contract.Outcomes {
		if !IsSupportedOutcome(outcome.ID) {
			return nil, fmt.Errorf("%w: %q", ErrUnsupportedOutcome, outcome.ID)
		}
		if _, ok := outcomeDecision[outcome.ID]; ok {
			return nil, fmt.Errorf("%w: outcome %q", ErrDuplicatePolicyMapping, outcome.ID)
		}
		if _, ok := messages[outcome.Decision]; !ok {
			return nil, fmt.Errorf("%w: decision %q for outcome %q", ErrMissingPolicyMapping, outcome.Decision, outcome.ID)
		}
		outcomeDecision[outcome.ID] = outcome.Decision
	}
	for _, outcome := range registration.Outcomes {
		if _, ok := outcomeDecision[outcome]; !ok {
			return nil, fmt.Errorf("%w: outcome %q", ErrMissingPolicyMapping, outcome)
		}
	}

	return &CompiledPolicy{
		evaluatorID:     contract.Evaluator.ID,
		messages:        messages,
		outcomeDecision: outcomeDecision,
		decisions:       append([]Decision(nil), supportedDecisions...),
	}, nil
}

func registrationHasCapability(registration EvaluatorRegistration, capability Capability) bool {
	for _, supported := range registration.Capabilities {
		if supported == capability {
			return true
		}
	}
	return false
}

func (p *CompiledPolicy) EvaluatorID() string {
	return p.evaluatorID
}

func (p *CompiledPolicy) Decide(outcome Outcome) (Decision, error) {
	decision, ok := p.outcomeDecision[outcome]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnsupportedOutcome, outcome)
	}
	return decision, nil
}

func (p *CompiledPolicy) Message(decision Decision) (string, error) {
	message, ok := p.messages[decision]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnsupportedDecision, decision)
	}
	return message, nil
}

func (p *CompiledPolicy) Decisions() []Decision {
	return append([]Decision(nil), p.decisions...)
}
