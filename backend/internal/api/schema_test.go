package api

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const contractsDir = "../../../contracts"

const validWhiteboardState = `{
  "schema_version": "1.0",
  "board_id": "board-lesson-01",
  "version": 1,
  "lesson_id": "lesson-linear-equations-01",
  "objects": [
    {
      "object_id": "equation-1",
      "type": "equation",
      "position": {"x": 40, "y": 40},
      "visible": true,
      "content": {
        "kind": "equation",
        "equation": {
          "left": {"variable": "x", "coefficient": 1, "constant": 0},
          "right": {"variable": "x", "coefficient": 0, "constant": 7}
        },
        "highlights": [{"side": "left", "term": "constant"}]
      }
    },
    {
      "object_id": "annotation-1",
      "type": "annotation",
      "position": {"x": 24, "y": 120},
      "visible": true,
      "content": {"kind": "annotation", "text": "Subtract 5 from both sides"}
    }
  ]
}`

const validRuntimeEvent = `{"schema_version":"1.0","event_id":"event-1","action_id":"action-1","type":"student_response","response":"Because both sides change equally."}`

func TestLoadSchemasAndFixtures(t *testing.T) {
	validator, err := LoadSchemas(contractsDir)
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}

	lesson, err := os.ReadFile(filepath.Join(contractsDir, "examples", "lesson-linear-equations.json"))
	if err != nil {
		t.Fatalf("read lesson fixture: %v", err)
	}
	if err := validator.ValidateLessonSpec(lesson); err != nil {
		t.Errorf("ValidateLessonSpec: %v", err)
	}

	policy, err := os.ReadFile(filepath.Join(contractsDir, "examples", "evaluation-policy-deterministic-default-v1.json"))
	if err != nil {
		t.Fatalf("read evaluation policy fixture: %v", err)
	}
	if err := validator.ValidateEvaluationPolicy(policy); err != nil {
		t.Errorf("ValidateEvaluationPolicy: %v", err)
	}

	action, err := os.ReadFile(filepath.Join(contractsDir, "examples", "step-1.json"))
	if err != nil {
		t.Fatalf("read action fixture: %v", err)
	}
	if err := validator.ValidateTeachingAction(action); err != nil {
		t.Errorf("ValidateTeachingAction: %v", err)
	}

	for _, name := range []string{
		"adaptive-clarify.json",
		"adaptive-remediate.json",
		"adaptive-ask-follow-up.json",
		"adaptive-proceed.json",
		"solve-original.json",
		"justify-solution.json",
	} {
		adaptive, err := os.ReadFile(filepath.Join(contractsDir, "examples", name))
		if err != nil {
			t.Fatalf("read adaptive fixture %s: %v", name, err)
		}
		if err := validator.ValidateTeachingAction(adaptive); err != nil {
			t.Errorf("ValidateTeachingAction(%s): %v", name, err)
		}
	}

	if err := validator.ValidateWhiteboardState([]byte(validWhiteboardState)); err != nil {
		t.Errorf("ValidateWhiteboardState: %v", err)
	}

	event, err := os.ReadFile(filepath.Join(contractsDir, "examples", "student-response.json"))
	if err != nil {
		t.Fatalf("read runtime event fixture: %v", err)
	}
	if err := validator.ValidateRuntimeEvent(event); err != nil {
		t.Errorf("ValidateRuntimeEvent: %v", err)
	}
}

func TestValidateLessonSpecRejectsOldObjectives(t *testing.T) {
	validator, err := LoadSchemas(contractsDir)
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(contractsDir, "examples", "lesson-linear-equations.json"))
	if err != nil {
		t.Fatalf("read lesson fixture: %v", err)
	}
	oldObjectives := strings.Replace(string(raw), `"id": "obj-equality",`, `"old": true,`, 1)
	if err := validator.ValidateLessonSpec([]byte(oldObjectives)); err == nil {
		t.Fatal("expected lesson validation error for untyped objective")
	}
}

func TestValidateRuntimeEventRejectsInvalidDocuments(t *testing.T) {
	validator, err := LoadSchemas(contractsDir)
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}

	tests := []struct {
		name string
		raw  string
	}{
		{"malformed JSON", `{`},
		{"missing event_id", strings.Replace(validRuntimeEvent, `"event_id":"event-1",`, "", 1)},
		{"missing response", strings.Replace(validRuntimeEvent, `,"response":"Because both sides change equally."`, "", 1)},
		{"empty response", strings.Replace(validRuntimeEvent, `"response":"Because both sides change equally."`, `"response":""`, 1)},
		{"response on presentation_complete", strings.Replace(validRuntimeEvent, `"type":"student_response"`, `"type":"presentation_complete"`, 1)},
		{"unknown type", strings.Replace(validRuntimeEvent, `"type":"student_response"`, `"type":"teacher_response"`, 1)},
		{"wrong schema version", strings.Replace(validRuntimeEvent, `"schema_version":"1.0"`, `"schema_version":"2.0"`, 1)},
		{"extra root property", strings.Replace(validRuntimeEvent, `{"schema_version":`, `{"extra":true,"schema_version":`, 1)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validator.ValidateRuntimeEvent([]byte(tc.raw))
			if err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !errors.Is(err, ErrSchemaValidation) {
				t.Fatalf("expected ErrSchemaValidation, got %v", err)
			}
		})
	}
}

func TestValidateTeachingActionRejectsInvalidDocuments(t *testing.T) {
	validator, err := LoadSchemas(contractsDir)
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}

	valid, err := os.ReadFile(filepath.Join(contractsDir, "examples", "step-1.json"))
	if err != nil {
		t.Fatalf("read action fixture: %v", err)
	}
	base := string(valid)

	tests := []struct {
		name string
		raw  string
	}{
		{"malformed JSON", `{`},
		{"missing action_id", strings.Replace(base, `"action_id": "lesson-01-step-01",`, "", 1)},
		{"unknown command type", strings.Replace(base, `"type": "transform_equation"`, `"type": "teleport"`, 1)},
		{"wrong schema version", strings.Replace(base, `"schema_version": "1.0"`, `"schema_version": "2.0"`, 1)},
		{"invalid completion condition", strings.Replace(base, `"wait_for": "student_response"`, `"wait_for": "teacher_response"`, 1)},
		{"unknown operation scope", strings.Replace(base, `"scope": "both"`, `"scope": "left"`, 1)},
		{"extra root property", strings.Replace(base, `"schema_version": "1.0",`, `"schema_version": "1.0", "javascript": "alert(1)",`, 1)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validator.ValidateTeachingAction([]byte(tc.raw))
			if err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !errors.Is(err, ErrSchemaValidation) {
				t.Fatalf("expected ErrSchemaValidation, got %v", err)
			}
		})
	}
}

func TestValidateEvaluationPolicyRejectsInvalidDocuments(t *testing.T) {
	validator, err := LoadSchemas(contractsDir)
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(contractsDir, "examples", "evaluation-policy-deterministic-default-v1.json"))
	if err != nil {
		t.Fatalf("read evaluation policy fixture: %v", err)
	}
	base := string(raw)

	tests := []struct {
		name string
		raw  string
	}{
		{"malformed JSON", `{`},
		{"wrong schema version", strings.Replace(base, `"schema_version": "1.0"`, `"schema_version": "2.0"`, 1)},
		{"missing policy id", strings.Replace(base, `  "policy_id": "deterministic-default",`, "", 1)},
		{"empty policy id", strings.Replace(base, `"policy_id": "deterministic-default"`, `"policy_id": ""`, 1)},
		{"unknown capability", strings.Replace(base, `"misconception-labeling"`, `"auto-teacher"`, 1)},
		{"invalid decision", strings.Replace(base, `"id": "proceed"`, `"id": "pause"`, 1)},
		{"missing decision message", strings.Replace(base, `"message": "Proceed to the next concept."`, `"message": ""`, 1)},
		{"invalid outcome", strings.Replace(base, `"id": "understood"`, `"id": "mystery"`, 1)},
		{"invalid outcome decision", strings.Replace(base, `"decision": "remediate"`, `"decision": "pause"`, 1)},
		{"extra root property", strings.Replace(base, `"schema_version": "1.0",`, `"schema_version": "1.0", "javascript": "alert(1)",`, 1)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validator.ValidateEvaluationPolicy([]byte(tc.raw))
			if err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !errors.Is(err, ErrSchemaValidation) {
				t.Fatalf("expected ErrSchemaValidation, got %v", err)
			}
		})
	}
}

func TestLoadSchemasMissingDirectory(t *testing.T) {
	if _, err := LoadSchemas(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error for missing contracts directory")
	}
}
