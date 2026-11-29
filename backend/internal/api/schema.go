package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/santhosh-tekuri/jsonschema/v5"
)

var ErrSchemaValidation = errors.New("schema validation failed")

const (
	lessonSpecSchemaFile       = "lesson-spec.schema.json"
	lessonSpecV2SchemaFile     = "lesson-spec-v2.schema.json"
	actionSetSchemaFileV2      = "action-set.schema.json"
	evaluationPolicySchemaFile = "evaluation-policy.schema.json"
	teachingActionSchemaFile   = "teaching-action.schema.json"
	whiteboardStateSchemaFile  = "whiteboard-state.schema.json"
	runtimeEventSchemaFile     = "runtime-event.schema.json"
)

type SchemaValidator struct {
	lessonSpec       *jsonschema.Schema
	lessonSpecV2     *jsonschema.Schema
	actionSet        *jsonschema.Schema
	evaluationPolicy *jsonschema.Schema
	teachingAction   *jsonschema.Schema
	whiteboardState  *jsonschema.Schema
	runtimeEvent     *jsonschema.Schema
}

func LoadSchemas(dir string) (*SchemaValidator, error) {
	names := []string{
		lessonSpecSchemaFile,
		lessonSpecV2SchemaFile,
		actionSetSchemaFileV2,
		evaluationPolicySchemaFile,
		teachingActionSchemaFile,
		whiteboardStateSchemaFile,
		runtimeEventSchemaFile,
	}
	compiler := jsonschema.NewCompiler()

	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read schema %s: %w", name, err)
		}
		if err := compiler.AddResource(name, bytes.NewReader(data)); err != nil {
			return nil, fmt.Errorf("register schema %s: %w", name, err)
		}
	}

	compiled := make(map[string]*jsonschema.Schema, len(names))
	for _, name := range names {
		schema, err := compiler.Compile(name)
		if err != nil {
			return nil, fmt.Errorf("compile schema %s: %w", name, err)
		}
		compiled[name] = schema
	}

	return &SchemaValidator{
		lessonSpec:       compiled[lessonSpecSchemaFile],
		lessonSpecV2:     compiled[lessonSpecV2SchemaFile],
		actionSet:        compiled[actionSetSchemaFileV2],
		evaluationPolicy: compiled[evaluationPolicySchemaFile],
		teachingAction:   compiled[teachingActionSchemaFile],
		whiteboardState:  compiled[whiteboardStateSchemaFile],
		runtimeEvent:     compiled[runtimeEventSchemaFile],
	}, nil
}

func (v *SchemaValidator) ValidateLessonSpec(raw []byte) error {
	return validate(v.lessonSpec, "lesson spec", raw)
}

func (v *SchemaValidator) ValidateLessonSpecV2(raw []byte) error {
	return validate(v.lessonSpecV2, "lesson spec v2", raw)
}

func (v *SchemaValidator) ValidateActionSet(raw []byte) error {
	return validate(v.actionSet, "action set", raw)
}

func (v *SchemaValidator) ValidateEvaluationPolicy(raw []byte) error {
	return validate(v.evaluationPolicy, "evaluation policy", raw)
}

func (v *SchemaValidator) ValidateTeachingAction(raw []byte) error {
	return validate(v.teachingAction, "teaching action", raw)
}

func (v *SchemaValidator) ValidateWhiteboardState(raw []byte) error {
	return validate(v.whiteboardState, "whiteboard state", raw)
}

func (v *SchemaValidator) ValidateRuntimeEvent(raw []byte) error {
	return validate(v.runtimeEvent, "runtime event", raw)
}

func validate(schema *jsonschema.Schema, label string, raw []byte) error {
	var value interface{}
	if err := json.Unmarshal(raw, &value); err != nil {
		return fmt.Errorf("%w: %s is not valid JSON: %v", ErrSchemaValidation, label, err)
	}
	if err := schema.Validate(value); err != nil {
		return fmt.Errorf("%w: invalid %s: %v", ErrSchemaValidation, label, err)
	}
	return nil
}
