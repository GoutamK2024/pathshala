package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v5"

	"pathshala/backend/internal/lessonv2"
)

const (
	lessonV2SchemaFile   = "lesson-spec-v2.schema.json"
	actionSetSchemaFile  = "action-set.schema.json"
	lessonV2FixtureFile  = "lesson-linear-equations-v2.json"
	actionSetFixtureFile = "linear-equations-actions-v1.json"
	policyFixtureFile    = "evaluation-policy-deterministic-default-v1.json"
)

var expectedV2ActionFixtures = map[string]string{
	"step-1.json":                 "lesson-01-step-01",
	"solve-original.json":         "lesson-01-step-03",
	"justify-solution.json":       "lesson-01-step-04",
	"adaptive-clarify.json":       "lesson-01-adaptive-clarify",
	"adaptive-remediate.json":     "lesson-01-adaptive-remediate",
	"adaptive-ask-follow-up.json": "lesson-01-adaptive-ask-follow-up",
	"adaptive-proceed.json":       "lesson-01-adaptive-proceed",
}

type v2ActionSetRefDoc struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Fixture string `json:"fixture"`
}

type v2EvaluationPolicyRefDoc struct {
	PolicyID string `json:"policy_id"`
	Version  string `json:"version"`
}

type v2MasteryDoc struct {
	Rule                string `json:"rule"`
	EvidenceRequirement string `json:"evidence_requirement"`
}

type v2LearningObjectiveDoc struct {
	ID      string       `json:"id"`
	Mastery v2MasteryDoc `json:"mastery"`
}

type v2PresentationPreferencesDoc struct {
	Required   []string `json:"required"`
	Preferred  []string `json:"preferred"`
	Restricted []string `json:"restricted"`
}

type v2LessonDoc struct {
	LessonID                string                       `json:"lesson_id"`
	LearningObjectives      []v2LearningObjectiveDoc     `json:"learning_objectives"`
	PresentationPreferences v2PresentationPreferencesDoc `json:"presentation_preferences"`
	EvaluationPolicy        v2EvaluationPolicyRefDoc     `json:"evaluation_policy"`
	ActionSet               v2ActionSetRefDoc            `json:"action_set"`
}

type v2ActionDoc struct {
	ActionID   string   `json:"action_id"`
	Fixture    string   `json:"fixture"`
	Sequence   int      `json:"sequence"`
	Objectives []string `json:"objectives"`
	Decision   string   `json:"decision"`
}

type v2ActionSetDoc struct {
	ActionSetID     string        `json:"action_set_id"`
	Version         int           `json:"version"`
	NormalActions   []v2ActionDoc `json:"normal_actions"`
	AdaptiveActions []v2ActionDoc `json:"adaptive_actions"`
}

func compileV2Schema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(contractsDir, name))
	if err != nil {
		t.Fatalf("read schema %s: %v", name, err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(name, bytes.NewReader(raw)); err != nil {
		t.Fatalf("register schema %s: %v", name, err)
	}
	schema, err := compiler.Compile(name)
	if err != nil {
		t.Fatalf("compile schema %s: %v", name, err)
	}
	return schema
}

func readV2Fixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(contractsDir, "examples", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return raw
}

func mutateV2Document(t *testing.T, raw []byte, mutate func(map[string]interface{})) []byte {
	t.Helper()
	var doc map[string]interface{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal document: %v", err)
	}
	mutate(doc)
	mutated, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal document: %v", err)
	}
	return mutated
}

func v2ObjectField(t *testing.T, doc map[string]interface{}, key string) map[string]interface{} {
	t.Helper()
	field, ok := doc[key].(map[string]interface{})
	if !ok {
		t.Fatalf("field %q is not an object", key)
	}
	return field
}

func v2ArrayField(t *testing.T, doc map[string]interface{}, key string) []interface{} {
	t.Helper()
	field, ok := doc[key].([]interface{})
	if !ok {
		t.Fatalf("field %q is not an array", key)
	}
	return field
}

func v2FirstObject(t *testing.T, values []interface{}) map[string]interface{} {
	t.Helper()
	if len(values) == 0 {
		t.Fatal("expected at least one object")
	}
	value, ok := values[0].(map[string]interface{})
	if !ok {
		t.Fatal("first array item is not an object")
	}
	return value
}

func assertV2FixtureReference(t *testing.T, fixture string) string {
	t.Helper()
	path, err := resolveV2Fixture(contractsDir, fixture)
	if err != nil {
		t.Fatalf("resolve fixture %q: %v", fixture, err)
	}
	return path
}

func assertV2TeachingFixture(t *testing.T, fixture, actionID string, sequence int) {
	t.Helper()
	schemas, err := LoadSchemas(contractsDir)
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}
	if _, err := validateV2ActionFixture(contractsDir, schemas, fixture, actionID, sequence); err != nil {
		t.Fatalf("validate teaching action fixture %q: %v", fixture, err)
	}
}

func TestLessonSpecV2FixtureValidates(t *testing.T) {
	schema := compileV2Schema(t, lessonV2SchemaFile)
	raw := readV2Fixture(t, lessonV2FixtureFile)
	if err := validate(schema, "lesson spec v2", raw); err != nil {
		t.Fatalf("ValidateLessonSpecV2: %v", err)
	}
	if strings.Contains(string(raw), "minimum_evidence") {
		t.Fatal("lesson spec v2 must not use minimum_evidence")
	}
}

func TestLessonSpecV2RejectsInvalidDocuments(t *testing.T) {
	schema := compileV2Schema(t, lessonV2SchemaFile)
	base := readV2Fixture(t, lessonV2FixtureFile)

	type invalidCase struct {
		name string
		raw  string
	}

	tests := []invalidCase{}
	for _, field := range []string{
		"schema_version",
		"lesson_id",
		"subject",
		"grade",
		"topic",
		"title",
		"teaching_strategy",
		"evaluation_policy",
		"adaptation_freedom",
		"prerequisites",
		"learning_objectives",
		"boundaries",
		"presentation_preferences",
		"assessment",
		"constraints",
		"initial_equation",
		"action_set",
	} {
		field := field
		tests = append(tests, invalidCase{
			name: "missing " + field,
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				delete(doc, field)
			})),
		})
	}

	tests = append(tests,
		invalidCase{name: "malformed JSON", raw: "{"},
		invalidCase{
			name: "wrong schema version",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				doc["schema_version"] = "1.1"
			})),
		},
		invalidCase{
			name: "invalid teaching strategy",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				doc["teaching_strategy"] = "free_form"
			})),
		},
		invalidCase{
			name: "invalid adaptation freedom",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				doc["adaptation_freedom"] = "unlimited"
			})),
		},
		invalidCase{
			name: "missing evaluation policy id",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				delete(v2ObjectField(t, doc, "evaluation_policy"), "policy_id")
			})),
		},
		invalidCase{
			name: "empty evaluation policy version",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				v2ObjectField(t, doc, "evaluation_policy")["version"] = ""
			})),
		},
		invalidCase{
			name: "extra evaluation policy property",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				v2ObjectField(t, doc, "evaluation_policy")["unexpected"] = true
			})),
		},
		invalidCase{
			name: "invalid gap handling",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				prerequisite := v2FirstObject(t, v2ArrayField(t, doc, "prerequisites"))
				prerequisite["gap_handling"] = "ignore"
			})),
		},
		invalidCase{
			name: "recommend lesson without recommended id",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				prerequisite := v2FirstObject(t, v2ArrayField(t, doc, "prerequisites"))
				prerequisite["gap_handling"] = "recommend_lesson"
			})),
		},
		invalidCase{
			name: "inline refresher with recommended id",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				prerequisite := v2FirstObject(t, v2ArrayField(t, doc, "prerequisites"))
				prerequisite["recommended_lesson_id"] = "lesson-algebra-basics"
			})),
		},
		invalidCase{
			name: "invalid mastery rule",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
				v2ObjectField(t, objective, "mastery")["rule"] = "always_correct"
			})),
		},
		invalidCase{
			name: "missing mastery rule",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
				delete(v2ObjectField(t, objective, "mastery"), "rule")
			})),
		},
		invalidCase{
			name: "missing evidence requirement",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
				delete(v2ObjectField(t, objective, "mastery"), "evidence_requirement")
			})),
		},
		invalidCase{
			name: "invalid mastery rule naming",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
				v2ObjectField(t, objective, "mastery")["rule"] = "Bad-Rule"
			})),
		},
		invalidCase{
			name: "invalid evidence requirement",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
				v2ObjectField(t, objective, "mastery")["evidence_requirement"] = "minimum_evidence"
			})),
		},
		invalidCase{
			name: "mismatched mastery evidence",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
				mastery := v2ObjectField(t, objective, "mastery")
				mastery["rule"] = "numeric_solution"
				mastery["evidence_requirement"] = "same_value_explanation"
			})),
		},
		invalidCase{
			name: "invalid assessment method",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
				objective["formative_assessment_methods"] = []interface{}{"lecture"}
			})),
		},
		invalidCase{
			name: "teaching action command as presentation method",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				preferences := v2ObjectField(t, doc, "presentation_preferences")
				preferences["required"] = []interface{}{"display_equation"}
			})),
		},
		invalidCase{
			name: "presentation method required and restricted",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				preferences := v2ObjectField(t, doc, "presentation_preferences")
				preferences["restricted"] = []interface{}{"worked_example"}
			})),
		},
		invalidCase{
			name: "path traversal in action set fixture",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				v2ObjectField(t, doc, "action_set")["fixture"] = "../step-1.json"
			})),
		},
		invalidCase{
			name: "extra root property",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				doc["unexpected"] = true
			})),
		},
		invalidCase{
			name: "extra objective property",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
				objective["unexpected"] = true
			})),
		},
	)

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			err := validate(schema, "lesson spec v2", []byte(tc.raw))
			if err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !errors.Is(err, ErrSchemaValidation) {
				t.Fatalf("expected ErrSchemaValidation, got %v", err)
			}
		})
	}
}

func TestActionSetFixtureValidates(t *testing.T) {
	schema := compileV2Schema(t, actionSetSchemaFile)
	raw := readV2Fixture(t, actionSetFixtureFile)
	if err := validate(schema, "action set", raw); err != nil {
		t.Fatalf("ValidateActionSet: %v", err)
	}
}

func TestActionSetRejectsInvalidDocuments(t *testing.T) {
	schema := compileV2Schema(t, actionSetSchemaFile)
	base := readV2Fixture(t, actionSetFixtureFile)

	type invalidCase struct {
		name string
		raw  string
	}

	tests := []invalidCase{}
	for _, field := range []string{
		"schema_version",
		"action_set_id",
		"version",
		"normal_actions",
		"adaptive_actions",
	} {
		field := field
		tests = append(tests, invalidCase{
			name: "missing " + field,
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				delete(doc, field)
			})),
		})
	}

	tests = append(tests,
		invalidCase{name: "malformed JSON", raw: "{"},
		invalidCase{
			name: "wrong schema version",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				doc["schema_version"] = "2.0"
			})),
		},
		invalidCase{
			name: "invalid normal action role",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
				action["role"] = "adaptive_alternative"
			})),
		},
		invalidCase{
			name: "invalid adaptive decision",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				action := v2FirstObject(t, v2ArrayField(t, doc, "adaptive_actions"))
				action["decision"] = "pause"
			})),
		},
		invalidCase{
			name: "missing adaptive decision",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				action := v2FirstObject(t, v2ArrayField(t, doc, "adaptive_actions"))
				delete(action, "decision")
			})),
		},
		invalidCase{
			name: "empty normal action objectives",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
				action["objectives"] = []interface{}{}
			})),
		},
		invalidCase{
			name: "path traversal in normal action fixture",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
				action["fixture"] = "..\\step-1.json"
			})),
		},
		invalidCase{
			name: "extra root property",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				doc["unexpected"] = true
			})),
		},
		invalidCase{
			name: "extra action property",
			raw: string(mutateV2Document(t, base, func(doc map[string]interface{}) {
				action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
				action["unexpected"] = true
			})),
		},
	)

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			err := validate(schema, "action set", []byte(tc.raw))
			if err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !errors.Is(err, ErrSchemaValidation) {
				t.Fatalf("expected ErrSchemaValidation, got %v", err)
			}
		})
	}
}

func TestV2FixturesAreConsistent(t *testing.T) {
	lessonSchema := compileV2Schema(t, lessonV2SchemaFile)
	actionSetSchema := compileV2Schema(t, actionSetSchemaFile)
	policySchema := compileV2Schema(t, evaluationPolicySchemaFile)
	lessonRaw := readV2Fixture(t, lessonV2FixtureFile)
	lessonRefPath := assertV2FixtureReference(t, "lesson-linear-equations-v2.json")
	if lessonRefPath != filepath.Join(contractsDir, "examples", lessonV2FixtureFile) {
		t.Fatalf("unexpected lesson fixture path %s", lessonRefPath)
	}

	if err := validate(lessonSchema, "lesson spec v2", lessonRaw); err != nil {
		t.Fatalf("ValidateLessonSpecV2: %v", err)
	}
	assertV2FixtureReference(t, actionSetFixtureFile)
	actionSetRaw, err := os.ReadFile(filepath.Join(contractsDir, "examples", actionSetFixtureFile))
	if err != nil {
		t.Fatalf("read action set fixture: %v", err)
	}
	if err := validate(actionSetSchema, "action set", actionSetRaw); err != nil {
		t.Fatalf("ValidateActionSet: %v", err)
	}
	assertV2FixtureReference(t, policyFixtureFile)
	policyRaw, err := os.ReadFile(filepath.Join(contractsDir, "examples", policyFixtureFile))
	if err != nil {
		t.Fatalf("read evaluation policy fixture: %v", err)
	}
	if err := validate(policySchema, "evaluation policy", policyRaw); err != nil {
		t.Fatalf("ValidateEvaluationPolicy: %v", err)
	}

	var lesson v2LessonDoc
	if err := json.Unmarshal(lessonRaw, &lesson); err != nil {
		t.Fatalf("unmarshal lesson fixture: %v", err)
	}
	var actionSet v2ActionSetDoc
	if err := json.Unmarshal(actionSetRaw, &actionSet); err != nil {
		t.Fatalf("unmarshal action set fixture: %v", err)
	}
	var policyDoc v2EvaluationPolicyRefDoc
	if err := json.Unmarshal(policyRaw, &policyDoc); err != nil {
		t.Fatalf("unmarshal evaluation policy fixture: %v", err)
	}

	if lesson.EvaluationPolicy.PolicyID != policyDoc.PolicyID {
		t.Fatalf("policy id mismatch: lesson %q, policy %q", lesson.EvaluationPolicy.PolicyID, policyDoc.PolicyID)
	}
	if lesson.EvaluationPolicy.Version != policyDoc.Version {
		t.Fatalf("policy version mismatch: lesson %q, policy %q", lesson.EvaluationPolicy.Version, policyDoc.Version)
	}
	if lesson.ActionSet.ID != actionSet.ActionSetID {
		t.Fatalf("action set id mismatch: lesson %q, action set %q", lesson.ActionSet.ID, actionSet.ActionSetID)
	}
	if lesson.ActionSet.Version != actionSet.Version {
		t.Fatalf("action set version mismatch: lesson %d, action set %d", lesson.ActionSet.Version, actionSet.Version)
	}
	if lesson.ActionSet.Fixture != actionSetFixtureFile {
		t.Fatalf("lesson references action set fixture %q, want %q", lesson.ActionSet.Fixture, actionSetFixtureFile)
	}

	objectiveIDs := make(map[string]struct{}, len(lesson.LearningObjectives))
	for _, objective := range lesson.LearningObjectives {
		if objective.ID == "" {
			t.Fatal("empty objective id")
		}
		if _, ok := objectiveIDs[objective.ID]; ok {
			t.Fatalf("duplicate objective id %q", objective.ID)
		}
		objectiveIDs[objective.ID] = struct{}{}
	}

	validator, err := LoadSchemas(contractsDir)
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}
	loaded, err := LoadLessonV2(lessonv2.DefaultConfig(contractsDir), validator)
	if err != nil {
		t.Fatalf("LoadLessonV2: %v", err)
	}
	if len(loaded.NormalActions) != len(actionSet.NormalActions) {
		t.Fatalf("got %d loaded normal actions, want %d", len(loaded.NormalActions), len(actionSet.NormalActions))
	}
	if len(loaded.AdaptiveActions) != len(actionSet.AdaptiveActions) {
		t.Fatalf("got %d loaded adaptive actions, want %d", len(loaded.AdaptiveActions), len(actionSet.AdaptiveActions))
	}

	seenActionIDs := make(map[string]struct{})
	checkAction := func(action v2ActionDoc, normal bool) {
		t.Helper()
		if action.ActionID == "" {
			t.Fatal("empty action id")
		}
		if _, ok := seenActionIDs[action.ActionID]; ok {
			t.Fatalf("duplicate action id %q", action.ActionID)
		}
		seenActionIDs[action.ActionID] = struct{}{}
		assertV2TeachingFixture(t, action.Fixture, action.ActionID, action.Sequence)
		if expectedActionID := expectedV2ActionFixtures[action.Fixture]; action.ActionID != expectedActionID {
			t.Fatalf("fixture %q declares action_id %q, want %q", action.Fixture, action.ActionID, expectedActionID)
		}
		if normal && len(action.Objectives) == 0 {
			t.Fatalf("normal action %q has no objectives", action.ActionID)
		}
		for _, objectiveID := range action.Objectives {
			if _, ok := objectiveIDs[objectiveID]; !ok {
				t.Fatalf("action %q references unknown objective %q", action.ActionID, objectiveID)
			}
		}
	}

	expectedNormalSequences := map[string]int{
		"lesson-01-step-01": 1,
		"lesson-01-step-03": 3,
		"lesson-01-step-04": 4,
	}
	if len(actionSet.NormalActions) != len(expectedNormalSequences) {
		t.Fatalf("got %d normal actions, want %d", len(actionSet.NormalActions), len(expectedNormalSequences))
	}
	normalSequences := make(map[int]struct{}, len(actionSet.NormalActions))
	for _, action := range actionSet.NormalActions {
		checkAction(action, true)
		if _, ok := normalSequences[action.Sequence]; ok {
			t.Fatalf("duplicate normal action sequence %d", action.Sequence)
		}
		normalSequences[action.Sequence] = struct{}{}
		if want, ok := expectedNormalSequences[action.ActionID]; !ok || want != action.Sequence {
			t.Fatalf("normal action %q has sequence %d, want %d", action.ActionID, action.Sequence, want)
		}
	}

	expectedAdaptiveActions := map[string]string{
		"clarify":       "lesson-01-adaptive-clarify",
		"remediate":     "lesson-01-adaptive-remediate",
		"ask_follow_up": "lesson-01-adaptive-ask-follow-up",
		"proceed":       "lesson-01-adaptive-proceed",
	}
	expectedAdaptiveObjectives := map[string][]string{
		"lesson-01-adaptive-clarify":       {"obj-balance"},
		"lesson-01-adaptive-remediate":     {"obj-balance"},
		"lesson-01-adaptive-ask-follow-up": {},
		"lesson-01-adaptive-proceed":       {"obj-balance", "obj-solve"},
	}
	decisions := make(map[string][]string, len(expectedAdaptiveActions))
	if len(actionSet.AdaptiveActions) != len(expectedAdaptiveActions) {
		t.Fatalf("got %d adaptive actions, want %d", len(actionSet.AdaptiveActions), len(expectedAdaptiveActions))
	}
	for _, action := range actionSet.AdaptiveActions {
		checkAction(action, false)
		if action.Sequence != 2 {
			t.Fatalf("adaptive action %q has sequence %d, want 2", action.ActionID, action.Sequence)
		}
		if action.Decision == "" {
			t.Fatalf("adaptive action %q has no decision", action.ActionID)
		}
		expected, ok := expectedAdaptiveObjectives[action.ActionID]
		if !ok {
			t.Fatalf("unexpected adaptive action %q", action.ActionID)
		}
		if got, want := strings.Join(action.Objectives, ","), strings.Join(expected, ","); got != want {
			t.Fatalf("adaptive action %q objectives %q, want %q", action.ActionID, got, want)
		}
		decisions[action.Decision] = append(decisions[action.Decision], action.ActionID)
	}
	for decision, expectedActionID := range expectedAdaptiveActions {
		got := decisions[decision]
		if len(got) != 1 {
			t.Fatalf("decision %q maps to %d actions, want 1", decision, len(got))
		}
		if got[0] != expectedActionID {
			t.Fatalf("decision %q maps to %q, want %q", decision, got[0], expectedActionID)
		}
	}
}
