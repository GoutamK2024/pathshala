package resolution

import (
	"errors"
	"fmt"
	"sort"

	"pathshala/backend/internal/teaching"
)

var (
	ErrInvalidResolver = errors.New("invalid action resolver")
	ErrActionNotFound  = errors.New("action not found")
)

type NormalResolver struct {
	bySequence   map[int]teaching.TeachingAction
	sequences    []int
	lastSequence int
}

func NewNormalResolver(actions []teaching.TeachingAction) (*NormalResolver, error) {
	if len(actions) == 0 {
		return nil, fmt.Errorf("%w: normal actions are required", ErrInvalidResolver)
	}

	bySequence := make(map[int]teaching.TeachingAction, len(actions))
	sequences := make([]int, 0, len(actions))
	for _, action := range actions {
		if action.ActionID == "" {
			return nil, fmt.Errorf("%w: action id is required", ErrInvalidResolver)
		}
		if action.Sequence < 1 {
			return nil, fmt.Errorf("%w: action %q has invalid sequence %d", ErrInvalidResolver, action.ActionID, action.Sequence)
		}
		if _, ok := bySequence[action.Sequence]; ok {
			return nil, fmt.Errorf("%w: duplicate normal sequence %d", ErrInvalidResolver, action.Sequence)
		}
		bySequence[action.Sequence] = action
		sequences = append(sequences, action.Sequence)
	}
	sort.Ints(sequences)

	return &NormalResolver{
		bySequence:   bySequence,
		sequences:    sequences,
		lastSequence: sequences[len(sequences)-1],
	}, nil
}

func (r *NormalResolver) Next(sequence int) (teaching.TeachingAction, bool, error) {
	if r == nil {
		return teaching.TeachingAction{}, false, fmt.Errorf("%w: resolver is required", ErrInvalidResolver)
	}
	if sequence < 1 {
		return teaching.TeachingAction{}, false, fmt.Errorf("%w: invalid sequence %d", ErrInvalidResolver, sequence)
	}
	if sequence > r.lastSequence {
		return teaching.TeachingAction{}, false, nil
	}
	action, ok := r.bySequence[sequence]
	if !ok {
		return teaching.TeachingAction{}, false, fmt.Errorf("%w: no normal action for sequence %d", ErrActionNotFound, sequence)
	}
	return action, true, nil
}

func (r *NormalResolver) First() (teaching.TeachingAction, error) {
	if r == nil || len(r.sequences) == 0 {
		return teaching.TeachingAction{}, fmt.Errorf("%w: normal actions are required", ErrInvalidResolver)
	}
	return r.bySequence[r.sequences[0]], nil
}

func (r *NormalResolver) ActionIDs() []string {
	ids := make([]string, 0, len(r.sequences))
	for _, sequence := range r.sequences {
		ids = append(ids, r.bySequence[sequence].ActionID)
	}
	return ids
}

func (r *NormalResolver) Actions() []teaching.TeachingAction {
	actions := make([]teaching.TeachingAction, 0, len(r.sequences))
	for _, sequence := range r.sequences {
		actions = append(actions, r.bySequence[sequence])
	}
	return actions
}
