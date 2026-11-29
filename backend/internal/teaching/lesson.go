package teaching

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"pathshala/backend/internal/equation"
)

const (
	LessonSchemaVersion = "1.1"
	LessonFixture       = "lesson-linear-equations.json"
	DemoActionFixture   = "step-1.json"
)

type Constraints struct {
	Operations           []string `json:"operations"`
	AllowNegativeNumbers bool     `json:"allow_negative_numbers"`
	Variable             string   `json:"variable"`
}

type Assessment struct {
	Prompt           string `json:"prompt"`
	RequireReasoning bool   `json:"require_reasoning"`
}

type LearningObjective struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type TeachingActionRef struct {
	Fixture string `json:"fixture"`
}

type LessonSpec struct {
	SchemaVersion      string              `json:"schema_version"`
	LessonID           string              `json:"lesson_id"`
	Topic              string              `json:"topic"`
	Grade              int                 `json:"grade"`
	LearningObjectives []LearningObjective `json:"learning_objectives"`
	TeachingActions    []TeachingActionRef `json:"teaching_actions"`
	Prerequisites      []string            `json:"prerequisites"`
	Constraints        Constraints         `json:"constraints"`
	Assessment         Assessment          `json:"assessment"`
	InitialEquation    equation.Equation   `json:"initial_equation"`
}

func LoadLesson(contractsDir string) (LessonSpec, error) {
	var lesson LessonSpec
	raw, err := os.ReadFile(filepath.Join(contractsDir, "examples", LessonFixture))
	if err != nil {
		return LessonSpec{}, fmt.Errorf("read lesson fixture: %w", err)
	}
	if err := json.Unmarshal(raw, &lesson); err != nil {
		return LessonSpec{}, fmt.Errorf("%w: invalid lesson JSON: %v", ErrInvalidLesson, err)
	}
	if err := lesson.Validate(); err != nil {
		return LessonSpec{}, err
	}
	return lesson, nil
}

func (l LessonSpec) Validate() error {
	if l.SchemaVersion != LessonSchemaVersion {
		return fmt.Errorf("%w: unsupported schema_version %q", ErrInvalidLesson, l.SchemaVersion)
	}
	if l.LessonID == "" || l.Topic == "" {
		return fmt.Errorf("%w: lesson_id and topic are required", ErrInvalidLesson)
	}
	if l.Grade < 1 {
		return fmt.Errorf("%w: grade must be at least 1", ErrInvalidLesson)
	}
	if len(l.LearningObjectives) == 0 || len(l.TeachingActions) == 0 || len(l.Prerequisites) == 0 {
		return fmt.Errorf("%w: objectives, teaching actions, and prerequisites are required", ErrInvalidLesson)
	}
	objectiveIDs := make(map[string]struct{}, len(l.LearningObjectives))
	for _, objective := range l.LearningObjectives {
		if objective.ID == "" || objective.Text == "" {
			return fmt.Errorf("%w: objective id and text are required", ErrInvalidLesson)
		}
		if _, ok := objectiveIDs[objective.ID]; ok {
			return fmt.Errorf("%w: duplicate objective id %q", ErrInvalidLesson, objective.ID)
		}
		objectiveIDs[objective.ID] = struct{}{}
	}
	fixtures := make(map[string]struct{}, len(l.TeachingActions))
	for _, action := range l.TeachingActions {
		if action.Fixture == "" {
			return fmt.Errorf("%w: teaching action fixture is required", ErrInvalidLesson)
		}
		if _, ok := fixtures[action.Fixture]; ok {
			return fmt.Errorf("%w: duplicate teaching action fixture %q", ErrInvalidLesson, action.Fixture)
		}
		fixtures[action.Fixture] = struct{}{}
	}
	if l.Constraints.Variable != equation.Variable {
		return fmt.Errorf("%w: only variable %q is supported", ErrInvalidLesson, equation.Variable)
	}
	if l.Constraints.AllowNegativeNumbers {
		return fmt.Errorf("%w: negative numbers must not be enabled", ErrInvalidLesson)
	}
	if l.Assessment.Prompt == "" || !l.Assessment.RequireReasoning {
		return fmt.Errorf("%w: assessment must require reasoning", ErrInvalidLesson)
	}
	if err := l.InitialEquation.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidLesson, err)
	}
	return nil
}

func LoadAction(contractsDir, name string) (TeachingAction, error) {
	raw, err := os.ReadFile(filepath.Join(contractsDir, "examples", name))
	if err != nil {
		return TeachingAction{}, fmt.Errorf("read action fixture %s: %w", name, err)
	}
	return ParseAction(raw)
}
