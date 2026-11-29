package adaptation

import (
	"errors"
	"fmt"
	"sort"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/teaching"
)

var (
	ErrInvalidSelector = errors.New("invalid action selector")
	ErrUnknownDecision = errors.New("unknown teaching decision")
)

var supportedSelectorDecisions = []lessonv2.Decision{
	lessonv2.DecisionClarify,
	lessonv2.DecisionRemediate,
	lessonv2.DecisionAskFollowUp,
	lessonv2.DecisionProceed,
}

type Selector struct {
	actions map[evaluation.Decision]teaching.TeachingAction
}

func NewSelector(actions map[lessonv2.Decision]teaching.TeachingAction) (*Selector, error) {
	if len(actions) != len(supportedSelectorDecisions) {
		return nil, fmt.Errorf("%w: expected %d decision mappings, got %d", ErrInvalidSelector, len(supportedSelectorDecisions), len(actions))
	}

	mapped := make(map[evaluation.Decision]teaching.TeachingAction, len(supportedSelectorDecisions))
	for _, decision := range supportedSelectorDecisions {
		action, ok := actions[decision]
		if !ok {
			return nil, fmt.Errorf("%w: missing action for %q", ErrInvalidSelector, decision)
		}
		if action.ActionID == "" {
			return nil, fmt.Errorf("%w: action id is required for %q", ErrInvalidSelector, decision)
		}
		mapped[evaluation.Decision(decision)] = action
	}
	return &Selector{actions: mapped}, nil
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
