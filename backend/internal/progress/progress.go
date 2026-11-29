package progress

import (
	"fmt"
	"sync"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/lessonv2"
)

type ObjectiveID string

type ObjectiveStatus string

const (
	StatusNotStarted   ObjectiveStatus = "not_started"
	StatusInProgress   ObjectiveStatus = "in_progress"
	StatusDemonstrated ObjectiveStatus = "demonstrated"
)

type Evidence struct {
	ObjectiveID ObjectiveID        `json:"objective_id"`
	ActionID    string             `json:"action_id"`
	EventID     string             `json:"event_id,omitempty"`
	Evaluator   string             `json:"evaluator,omitempty"`
	Outcome     evaluation.Outcome `json:"outcome,omitempty"`
	Detail      string             `json:"detail"`
}

type Objective struct {
	ID       ObjectiveID     `json:"id"`
	Text     string          `json:"text"`
	Status   ObjectiveStatus `json:"status"`
	Evidence []Evidence      `json:"evidence"`
}

type Progress struct {
	LessonID   string      `json:"lesson_id"`
	Objectives []Objective `json:"objectives"`
	Completed  bool        `json:"completed"`
}

type ObjectiveDefinition struct {
	ID                  ObjectiveID
	Text                string
	MasteryRule         lessonv2.MasteryRule
	EvidenceRequirement lessonv2.EvidenceRequirement
}

type Config struct {
	LessonID           string
	Solution           int
	Objectives         []ObjectiveDefinition
	ObjectivesByAction map[string][]ObjectiveID
}

type objectiveState struct {
	Objective
	rule lessonv2.MasteryRule
}

type evidenceKey struct {
	objectiveID ObjectiveID
	actionID    string
	eventID     string
}

type Tracker struct {
	mu                 sync.Mutex
	lessonID           string
	solution           int
	definitions        []objectiveState
	index              map[ObjectiveID]int
	objectivesByAction map[string][]ObjectiveID
	evidenceKeys       map[evidenceKey]struct{}
}

func NewTracker(cfg Config) (*Tracker, error) {
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}

	tracker := &Tracker{
		lessonID:           cfg.LessonID,
		solution:           cfg.Solution,
		index:              make(map[ObjectiveID]int, len(cfg.Objectives)),
		objectivesByAction: make(map[string][]ObjectiveID, len(cfg.ObjectivesByAction)),
		evidenceKeys:       make(map[evidenceKey]struct{}),
	}
	for _, definition := range cfg.Objectives {
		tracker.index[definition.ID] = len(tracker.definitions)
		tracker.definitions = append(tracker.definitions, objectiveState{
			Objective: Objective{
				ID:       definition.ID,
				Text:     definition.Text,
				Status:   StatusNotStarted,
				Evidence: []Evidence{},
			},
			rule: definition.MasteryRule,
		})
	}
	for actionID, objectiveIDs := range cfg.ObjectivesByAction {
		copied := append([]ObjectiveID{}, objectiveIDs...)
		tracker.objectivesByAction[actionID] = copied
	}
	return tracker, nil
}

func validateConfig(cfg Config) error {
	knownObjectives := make(map[ObjectiveID]struct{}, len(cfg.Objectives))
	for _, definition := range cfg.Objectives {
		if definition.ID == "" {
			return fmt.Errorf("objective id is required")
		}
		if _, ok := knownObjectives[definition.ID]; ok {
			return fmt.Errorf("duplicate objective id %q", definition.ID)
		}
		detector, ok := masteryDetectors[definition.MasteryRule]
		if !ok {
			return fmt.Errorf("objective %q has unsupported mastery rule %q", definition.ID, definition.MasteryRule)
		}
		if definition.EvidenceRequirement != detector.evidenceRequirement {
			return fmt.Errorf("objective %q rule %q requires evidence %q, got %q", definition.ID, definition.MasteryRule, detector.evidenceRequirement, definition.EvidenceRequirement)
		}
		knownObjectives[definition.ID] = struct{}{}
	}
	for actionID, objectiveIDs := range cfg.ObjectivesByAction {
		if actionID == "" {
			return fmt.Errorf("action id is required")
		}
		for _, objectiveID := range objectiveIDs {
			if _, ok := knownObjectives[objectiveID]; !ok {
				return fmt.Errorf("action %q references unknown objective %q", actionID, objectiveID)
			}
		}
	}
	return nil
}

func (t *Tracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.evidenceKeys = make(map[evidenceKey]struct{})
	for i := range t.definitions {
		t.definitions[i].Status = StatusNotStarted
		t.definitions[i].Evidence = []Evidence{}
	}
}

func (t *Tracker) MarkActionApplied(actionID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, objectiveID := range uniqueObjectiveIDs(t.objectivesByAction[actionID]) {
		index, ok := t.index[objectiveID]
		if !ok || t.definitions[index].Status != StatusNotStarted {
			continue
		}
		t.definitions[index].Status = StatusInProgress
	}
}

func (t *Tracker) ObjectivesForAction(actionID string) []ObjectiveID {
	t.mu.Lock()
	defer t.mu.Unlock()
	return uniqueObjectiveIDs(t.objectivesByAction[actionID])
}

func (t *Tracker) RecordResponse(actionID, eventID, response string, result evaluation.Result) {
	t.recordResponse(actionID, eventID, response, result, t.objectivesByAction[actionID])
}

func (t *Tracker) RecordResponseForObjectives(actionID, eventID, response string, result evaluation.Result, objectiveIDs []ObjectiveID) {
	t.recordResponse(actionID, eventID, response, result, objectiveIDs)
}

func (t *Tracker) recordResponse(actionID, eventID, response string, result evaluation.Result, objectiveIDs []ObjectiveID) {
	t.mu.Lock()
	defer t.mu.Unlock()

	for _, objectiveID := range uniqueObjectiveIDs(objectiveIDs) {
		index, ok := t.index[objectiveID]
		if !ok {
			continue
		}
		detector, ok := masteryDetectors[t.definitions[index].rule]
		if !ok {
			continue
		}
		detail, demonstrated := detector.detect(response, result, t.solution)
		if !demonstrated {
			if t.definitions[index].Status == StatusNotStarted {
				t.definitions[index].Status = StatusInProgress
			}
			continue
		}

		key := evidenceKey{objectiveID: objectiveID, actionID: actionID, eventID: eventID}
		if _, ok := t.evidenceKeys[key]; ok {
			continue
		}
		t.evidenceKeys[key] = struct{}{}

		evaluator := result.Evaluator
		if evaluator == "" {
			evaluator = EvidenceEvaluatorID
		}
		t.definitions[index].Evidence = append(t.definitions[index].Evidence, Evidence{
			ObjectiveID: objectiveID,
			ActionID:    actionID,
			EventID:     eventID,
			Evaluator:   evaluator,
			Outcome:     result.Outcome,
			Detail:      detail,
		})
		t.definitions[index].Status = StatusDemonstrated
	}
}

func (t *Tracker) Snapshot() Progress {
	t.mu.Lock()
	defer t.mu.Unlock()

	objectives := make([]Objective, len(t.definitions))
	completed := len(t.definitions) > 0
	for i, definition := range t.definitions {
		objectives[i] = Objective{
			ID:       definition.ID,
			Text:     definition.Text,
			Status:   definition.Status,
			Evidence: append([]Evidence{}, definition.Evidence...),
		}
		if definition.Status != StatusDemonstrated {
			completed = false
		}
	}
	return Progress{
		LessonID:   t.lessonID,
		Objectives: objectives,
		Completed:  completed,
	}
}

func uniqueObjectiveIDs(objectiveIDs []ObjectiveID) []ObjectiveID {
	seen := make(map[ObjectiveID]struct{}, len(objectiveIDs))
	unique := make([]ObjectiveID, 0, len(objectiveIDs))
	for _, objectiveID := range objectiveIDs {
		if _, ok := seen[objectiveID]; ok {
			continue
		}
		seen[objectiveID] = struct{}{}
		unique = append(unique, objectiveID)
	}
	return unique
}
