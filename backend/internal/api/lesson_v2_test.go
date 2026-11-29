package api

import (
	"testing"

	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/teaching"
)

func TestLoadLessonV2Success(t *testing.T) {
	schemas, err := LoadSchemas(contractsDir)
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}
	loaded, err := LoadLessonV2(lessonv2.DefaultConfig(contractsDir), schemas)
	if err != nil {
		t.Fatalf("LoadLessonV2: %v", err)
	}

	if loaded.Lesson.SchemaVersion != lessonv2.LessonSchemaVersion {
		t.Fatalf("lesson schema version %q, want %q", loaded.Lesson.SchemaVersion, lessonv2.LessonSchemaVersion)
	}
	if loaded.Lesson.LessonID != "lesson-linear-equations-01" {
		t.Fatalf("lesson id %q, want %q", loaded.Lesson.LessonID, "lesson-linear-equations-01")
	}
	if len(loaded.Lesson.LearningObjectives) != 4 {
		t.Fatalf("got %d objectives, want 4", len(loaded.Lesson.LearningObjectives))
	}
	if loaded.ActionSet.ActionSetID != "linear-equations-core" || loaded.ActionSet.Version != 1 {
		t.Fatalf("action set identity %q version %d", loaded.ActionSet.ActionSetID, loaded.ActionSet.Version)
	}

	expectedNormalIDs := []string{"lesson-01-step-01", "lesson-01-step-03", "lesson-01-step-04"}
	if len(loaded.NormalActions) != len(expectedNormalIDs) {
		t.Fatalf("got %d normal actions, want %d", len(loaded.NormalActions), len(expectedNormalIDs))
	}
	for i, actionID := range expectedNormalIDs {
		if loaded.NormalActions[i].ActionID != actionID {
			t.Fatalf("normal action %d is %q, want %q", i, loaded.NormalActions[i].ActionID, actionID)
		}
	}

	expectedAdaptiveIDs := map[lessonv2.Decision]string{
		lessonv2.DecisionClarify:     "lesson-01-adaptive-clarify",
		lessonv2.DecisionRemediate:   "lesson-01-adaptive-remediate",
		lessonv2.DecisionAskFollowUp: "lesson-01-adaptive-ask-follow-up",
		lessonv2.DecisionProceed:     "lesson-01-adaptive-proceed",
	}
	if len(loaded.AdaptiveActions) != len(expectedAdaptiveIDs) {
		t.Fatalf("got %d adaptive actions, want %d", len(loaded.AdaptiveActions), len(expectedAdaptiveIDs))
	}
	for decision, actionID := range expectedAdaptiveIDs {
		action, ok := loaded.AdaptiveActions[decision]
		if !ok {
			t.Fatalf("missing decision %q", decision)
		}
		if action.ActionID != actionID {
			t.Fatalf("decision %q maps to %q, want %q", decision, action.ActionID, actionID)
		}
	}
	if len(loaded.ActionsByID) != 7 {
		t.Fatalf("got %d actions by id, want 7", len(loaded.ActionsByID))
	}
}

func TestNewServerLoadsV2ButKeepsV1Active(t *testing.T) {
	server := newTestServer(t)
	if server.lessonV2 == nil {
		t.Fatal("server did not load v2 lesson")
	}
	if server.lessonV2.Lesson.SchemaVersion != lessonv2.LessonSchemaVersion {
		t.Fatalf("v2 schema version %q, want %q", server.lessonV2.Lesson.SchemaVersion, lessonv2.LessonSchemaVersion)
	}
	if server.lesson.SchemaVersion != teaching.LessonSchemaVersion {
		t.Fatalf("active lesson schema version %q, want %q", server.lesson.SchemaVersion, teaching.LessonSchemaVersion)
	}
}

func TestV1LessonFixtureStillLoadsUnchanged(t *testing.T) {
	lesson, err := teaching.LoadLesson(contractsDir)
	if err != nil {
		t.Fatalf("LoadLesson: %v", err)
	}
	if lesson.SchemaVersion != teaching.LessonSchemaVersion {
		t.Fatalf("v1 schema version %q, want %q", lesson.SchemaVersion, teaching.LessonSchemaVersion)
	}
	if len(lesson.LearningObjectives) != 4 || len(lesson.TeachingActions) != 3 {
		t.Fatalf("unexpected v1 lesson shape: %d objectives, %d actions", len(lesson.LearningObjectives), len(lesson.TeachingActions))
	}
}
