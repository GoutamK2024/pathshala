package teaching

import (
	"errors"
	"fmt"
	"sync"

	"pathshala/backend/internal/whiteboard"
)

type ExecutionResult struct {
	ActionID        string `json:"action_id"`
	Applied         bool   `json:"applied"`
	Idempotent      bool   `json:"idempotent"`
	TeacherMessage  string `json:"teacher_message"`
	CommandsApplied int    `json:"commands_applied"`
	Version         int    `json:"version"`
}

type seenAction struct {
	fingerprint       string
	teacherMessage    string
	interactionPrompt string
}

type pendingAction struct {
	actionID string
	waitFor  string
}

type seenEvent struct {
	fingerprint string
	result      EventResult
}

type Processor struct {
	mu                sync.Mutex
	engine            *whiteboard.Engine
	sequence          int
	seen              map[string]seenAction
	pending           *pendingAction
	completed         map[string]struct{}
	events            map[string]seenEvent
	responsesByAction map[string]RuntimeEvent
}

func NewProcessor(engine *whiteboard.Engine) (*Processor, error) {
	if engine == nil {
		return nil, fmt.Errorf("%w: whiteboard engine is required", ErrInvalidProcessor)
	}
	return &Processor{
		engine:            engine,
		seen:              make(map[string]seenAction),
		completed:         make(map[string]struct{}),
		events:            make(map[string]seenEvent),
		responsesByAction: make(map[string]RuntimeEvent),
	}, nil
}

func (p *Processor) Process(action TeachingAction) (ExecutionResult, whiteboard.State, error) {
	if err := action.Validate(); err != nil {
		return ExecutionResult{}, whiteboard.State{}, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if seen, ok := p.seen[action.ActionID]; ok {
		if seen.fingerprint != action.fingerprint() {
			return ExecutionResult{}, whiteboard.State{}, fmt.Errorf("%w: %q", ErrActionConflict, action.ActionID)
		}
		state := p.engine.Snapshot()
		return ExecutionResult{
			ActionID:       action.ActionID,
			Applied:        false,
			Idempotent:     true,
			TeacherMessage: seen.teacherMessage,
			Version:        state.Version,
		}, state, nil
	}

	if p.pending != nil {
		return ExecutionResult{}, whiteboard.State{}, fmt.Errorf("%w: action %q is waiting for %s", ErrCompletionRequired, p.pending.actionID, p.pending.waitFor)
	}

	if action.Sequence != p.sequence+1 {
		return ExecutionResult{}, whiteboard.State{}, fmt.Errorf("%w: expected %d, got %d", ErrSequenceMismatch, p.sequence+1, action.Sequence)
	}

	state, err := p.engine.Apply(action.ExpectedPresentationVersion, action.Presentation.Commands)
	if err != nil {
		if errors.Is(err, whiteboard.ErrVersionConflict) {
			return ExecutionResult{}, whiteboard.State{}, fmt.Errorf("%w: %v", ErrVersionConflict, err)
		}
		return ExecutionResult{}, whiteboard.State{}, err
	}

	p.sequence = action.Sequence
	interactionPrompt := ""
	if action.Interaction != nil {
		interactionPrompt = action.Interaction.Prompt
	}
	p.seen[action.ActionID] = seenAction{
		fingerprint:       action.fingerprint(),
		teacherMessage:    action.Teacher.Message,
		interactionPrompt: interactionPrompt,
	}
	p.pending = &pendingAction{actionID: action.ActionID, waitFor: action.Completion.WaitFor}
	return ExecutionResult{
		ActionID:        action.ActionID,
		Applied:         true,
		TeacherMessage:  action.Teacher.Message,
		CommandsApplied: len(action.Presentation.Commands),
		Version:         state.Version,
	}, state, nil
}

func (p *Processor) SubmitEvent(event RuntimeEvent) (EventResult, error) {
	if err := event.Validate(); err != nil {
		return EventResult{}, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	fingerprint := event.fingerprint()
	if seen, ok := p.events[event.EventID]; ok {
		if seen.fingerprint != fingerprint {
			return EventResult{}, fmt.Errorf("%w: %q", ErrEventConflict, event.EventID)
		}
		return seen.result, nil
	}

	if _, ok := p.completed[event.ActionID]; ok {
		return EventResult{}, fmt.Errorf("%w: %q", ErrActionCompleted, event.ActionID)
	}
	if p.pending == nil {
		if _, ok := p.seen[event.ActionID]; ok {
			return EventResult{}, fmt.Errorf("%w: %q", ErrActionNotPending, event.ActionID)
		}
		return EventResult{}, fmt.Errorf("%w: %q", ErrUnknownAction, event.ActionID)
	}
	if p.pending.actionID != event.ActionID {
		if _, ok := p.seen[event.ActionID]; ok {
			return EventResult{}, fmt.Errorf("%w: %q", ErrActionNotPending, event.ActionID)
		}
		return EventResult{}, fmt.Errorf("%w: %q", ErrUnknownAction, event.ActionID)
	}
	if event.Type != p.pending.waitFor {
		return EventResult{}, fmt.Errorf("%w: expected %s, got %s", ErrEventTypeMismatch, p.pending.waitFor, event.Type)
	}

	p.completed[event.ActionID] = struct{}{}
	p.pending = nil
	if event.Type == EventStudentResponse {
		p.responsesByAction[event.ActionID] = event
	}
	result := EventResult{
		EventID:         event.EventID,
		ActionID:        event.ActionID,
		Applied:         true,
		Idempotent:      false,
		ActionCompleted: true,
	}
	p.events[event.EventID] = seenEvent{
		fingerprint: fingerprint,
		result: EventResult{
			EventID:         event.EventID,
			ActionID:        event.ActionID,
			Applied:         false,
			Idempotent:      true,
			ActionCompleted: true,
		},
	}
	return result, nil
}

func (p *Processor) AcceptedResponse(actionID string) (RuntimeEvent, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	event, ok := p.responsesByAction[actionID]
	return event, ok
}

func (p *Processor) HasAction(actionID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.seen[actionID]
	return ok
}

func (p *Processor) InteractionPrompt(actionID string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	seen, ok := p.seen[actionID]
	if !ok || seen.interactionPrompt == "" {
		return "", false
	}
	return seen.interactionPrompt, true
}

func (p *Processor) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sequence = 0
	p.seen = make(map[string]seenAction)
	p.pending = nil
	p.completed = make(map[string]struct{})
	p.events = make(map[string]seenEvent)
	p.responsesByAction = make(map[string]RuntimeEvent)
}

func (p *Processor) Sequence() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sequence
}

func (p *Processor) HasPending() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pending != nil
}

func (p *Processor) HasAppliedAction(actionID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.seen[actionID]
	return ok
}

func (p *Processor) HasPendingAction(actionID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pending != nil && p.pending.actionID == actionID
}

func (p *Processor) HasCompletedAction(actionID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.completed[actionID]
	return ok
}

func (p *Processor) EventResult(eventID string) (EventResult, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	seen, ok := p.events[eventID]
	if !ok {
		return EventResult{}, false
	}
	return seen.result, true
}
