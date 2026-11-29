package adaptation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/teaching"
)

const (
	ClarifyFixture     = "adaptive-clarify.json"
	RemediateFixture   = "adaptive-remediate.json"
	AskFollowUpFixture = "adaptive-ask-follow-up.json"
	ProceedFixture     = "adaptive-proceed.json"
)

var (
	ErrInvalidSelector = errors.New("invalid action selector")
	ErrUnknownDecision = errors.New("unknown teaching decision")
)

type ActionValidator interface {
	ValidateTeachingAction(raw []byte) error
}

type Selector struct {
	actions map[evaluation.Decision]teaching.TeachingAction
}

func NewSelector(contractsDir string, validator ActionValidator) (*Selector, error) {
	if validator == nil {
		return nil, fmt.Errorf("%w: action validator is required", ErrInvalidSelector)
	}

	specs := []struct {
		decision evaluation.Decision
		fixture  string
	}{
		{evaluation.DecisionClarify, ClarifyFixture},
		{evaluation.DecisionRemediate, RemediateFixture},
		{evaluation.DecisionAskFollowUp, AskFollowUpFixture},
		{evaluation.DecisionProceed, ProceedFixture},
	}

	actions := make(map[evaluation.Decision]teaching.TeachingAction, len(specs))
	for _, spec := range specs {
		raw, err := os.ReadFile(filepath.Join(contractsDir, "examples", spec.fixture))
		if err != nil {
			return nil, fmt.Errorf("%w: read %s: %v", ErrInvalidSelector, spec.fixture, err)
		}
		if err := validator.ValidateTeachingAction(raw); err != nil {
			return nil, fmt.Errorf("%w: %s: %v", ErrInvalidSelector, spec.fixture, err)
		}
		action, err := teaching.ParseAction(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %v", ErrInvalidSelector, spec.fixture, err)
		}
		actions[spec.decision] = action
	}
	return &Selector{actions: actions}, nil
}

func (s Selector) Select(decision evaluation.Decision) (teaching.TeachingAction, error) {
	action, ok := s.actions[decision]
	if !ok {
		return teaching.TeachingAction{}, fmt.Errorf("%w: %q", ErrUnknownDecision, decision)
	}
	return action, nil
}

func (s Selector) ActionIDs() []string {
	ids := make([]string, 0, len(s.actions))
	for _, action := range s.actions {
		ids = append(ids, action.ActionID)
	}
	sort.Strings(ids)
	return ids
}
