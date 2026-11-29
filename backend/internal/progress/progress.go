package progress

import (
	"fmt"
	"sync"

	"pathshala/backend/internal/evaluation"
	"pathshala/backend/internal/teaching"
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

type Tracker struct {
	mu           sync.Mutex
	lessonID     string
	solution     int
	definitions  []Objective
	index        map[ObjectiveID]int
	evidenceKeys map[string]struct{}
}

func NewTracker(lesson teaching.LessonSpec) (*Tracker, error) {
	solution, err := lesson.InitialEquation.Solution()
	if err != nil {
		return nil, fmt.Errorf("lesson solution: %w", err)
	}

	tracker := &Tracker{
		lessonID:     lesson.LessonID,
		solution:     solution,
		index:        make(map[ObjectiveID]int, len(lesson.LearningObjectives)),
		evidenceKeys: make(map[string]struct{}),
	}
	for _, objective := range lesson.LearningObjectives {
		id := ObjectiveID(objective.ID)
		if _, ok := tracker.index[id]; ok {
			return nil, fmt.Errorf("duplicate objective id %q", objective.ID)
		}
		tracker.index[id] = len(tracker.definitions)
		tracker.definitions = append(tracker.definitions, Objective{
			ID:       id,
			Text:     objective.Text,
			Status:   StatusNotStarted,
			Evidence: []Evidence{},
		})
	}
	return tracker, nil
}

func ValidateMappings(lesson teaching.LessonSpec, actionIDs []string) error {
	lessonObjectives := make(map[ObjectiveID]struct{}, len(lesson.LearningObjectives))
	for _, objective := range lesson.LearningObjectives {
		lessonObjectives[ObjectiveID(objective.ID)] = struct{}{}
	}
	for _, objectiveID := range MappedObjectiveIDs() {
		if _, ok := lessonObjectives[objectiveID]; !ok {
			return fmt.Errorf("mapped objective %q is missing from lesson", objectiveID)
		}
	}
	for objectiveID := range lessonObjectives {
		found := false
		for _, mapped := range MappedObjectiveIDs() {
			if mapped == objectiveID {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("lesson objective %q has no progress mapping", objectiveID)
		}
	}

	knownActions := make(map[string]struct{}, len(actionIDs))
	for _, actionID := range actionIDs {
		knownActions[actionID] = struct{}{}
	}
	for _, actionID := range MappedActionIDs() {
		if _, ok := knownActions[actionID]; !ok {
			return fmt.Errorf("mapped action %q is not in lesson", actionID)
		}
	}
	return nil
}

func (t *Tracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.evidenceKeys = make(map[string]struct{})
	for i := range t.definitions {
		t.definitions[i].Status = StatusNotStarted
		t.definitions[i].Evidence = []Evidence{}
	}
}

func (t *Tracker) MarkActionApplied(actionID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, objectiveID := range objectivesForAction(actionID) {
		index, ok := t.index[objectiveID]
		if !ok || t.definitions[index].Status != StatusNotStarted {
			continue
		}
		t.definitions[index].Status = StatusInProgress
	}
}

func (t *Tracker) RecordResponse(actionID, eventID, response string, result evaluation.Result) {
	t.mu.Lock()
	defer t.mu.Unlock()

	for _, objectiveID := range objectivesForAction(actionID) {
		index, ok := t.index[objectiveID]
		if !ok {
			continue
		}
		detail, demonstrated := evidenceForObjective(objectiveID, actionID, response, result, t.solution)
		if !demonstrated {
			if t.definitions[index].Status == StatusNotStarted {
				t.definitions[index].Status = StatusInProgress
			}
			continue
		}

		key := string(objectiveID) + "|" + actionID + "|" + eventID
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
