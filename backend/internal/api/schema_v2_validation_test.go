package api

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pathshala/backend/internal/lessonv2"
)

func copyV2JSONFiles(t *testing.T, source, target string) {
	t.Helper()
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatalf("read directory %s: %v", source, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(target, entry.Name()), raw, 0o644); err != nil {
			t.Fatalf("write %s: %v", entry.Name(), err)
		}
	}
}

func copyV2ContractsForTest(t *testing.T) string {
	t.Helper()
	target := t.TempDir()
	copyV2JSONFiles(t, contractsDir, target)
	examplesDir := filepath.Join(target, "examples")
	if err := os.MkdirAll(examplesDir, 0o755); err != nil {
		t.Fatalf("create examples directory: %v", err)
	}
	copyV2JSONFiles(t, filepath.Join(contractsDir, "examples"), examplesDir)
	return target
}

func writeMutatedV2Fixture(t *testing.T, dir, name string, mutate func(map[string]interface{})) {
	t.Helper()
	path := filepath.Join(dir, "examples", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	mutated := mutateV2Document(t, raw, mutate)
	if err := os.WriteFile(path, mutated, 0o644); err != nil {
		t.Fatalf("write fixture %s: %v", name, err)
	}
}

func loadV2FromDir(t *testing.T, dir string, cfg lessonv2.Config) error {
	t.Helper()
	schemas, err := LoadSchemas(dir)
	if err != nil {
		t.Fatalf("LoadSchemas: %v", err)
	}
	_, err = LoadLessonV2(cfg, schemas)
	return err
}

func TestLoadLessonV2RejectsMutatedDocuments(t *testing.T) {
	mutations := []struct {
		name   string
		mutate func(t *testing.T, dir string)
	}{
		{
			name: "invalid lesson schema",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.LessonFixture, func(doc map[string]interface{}) {
					doc["schema_version"] = "1.1"
				})
			},
		},
		{
			name: "invalid action set schema",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					doc["schema_version"] = "2.0"
				})
			},
		},
		{
			name: "action set id mismatch",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					doc["action_set_id"] = "other"
				})
			},
		},
		{
			name: "action set version mismatch",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					doc["version"] = 2
				})
			},
		},
		{
			name: "lesson action set id mismatch",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.LessonFixture, func(doc map[string]interface{}) {
					v2ObjectField(t, doc, "action_set")["id"] = "other"
				})
			},
		},
		{
			name: "lesson action set version mismatch",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.LessonFixture, func(doc map[string]interface{}) {
					v2ObjectField(t, doc, "action_set")["version"] = 2
				})
			},
		},
		{
			name: "lesson action set fixture mismatch",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.LessonFixture, func(doc map[string]interface{}) {
					v2ObjectField(t, doc, "action_set")["fixture"] = "missing-actions.json"
				})
			},
		},
		{
			name: "presentation overlap",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.LessonFixture, func(doc map[string]interface{}) {
					v2ObjectField(t, doc, "presentation_preferences")["restricted"] = []interface{}{"worked_example"}
				})
			},
		},
		{
			name: "missing mastery rule",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.LessonFixture, func(doc map[string]interface{}) {
					objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
					delete(v2ObjectField(t, objective, "mastery"), "rule")
				})
			},
		},
		{
			name: "undocumented mastery rule",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.LessonFixture, func(doc map[string]interface{}) {
					objective := v2FirstObject(t, v2ArrayField(t, doc, "learning_objectives"))
					v2ObjectField(t, objective, "mastery")["rule"] = "custom_rule"
				})
			},
		},
		{
			name: "duplicate normal action id",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					actions := v2ArrayField(t, doc, "normal_actions")
					first := v2FirstObject(t, actions)["action_id"]
					actions[1].(map[string]interface{})["action_id"] = first
				})
			},
		},
		{
			name: "duplicate normal sequence",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					actions := v2ArrayField(t, doc, "normal_actions")
					first := v2FirstObject(t, actions)["sequence"]
					actions[1].(map[string]interface{})["sequence"] = first
				})
			},
		},
		{
			name: "duplicate adaptive decision",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					actions := v2ArrayField(t, doc, "adaptive_actions")
					first := v2FirstObject(t, actions)["decision"]
					actions[1].(map[string]interface{})["decision"] = first
				})
			},
		},
		{
			name: "unknown objective reference",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
					action["objectives"] = []interface{}{"obj-unknown"}
				})
			},
		},
		{
			name: "empty normal objectives",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
					action["objectives"] = []interface{}{}
				})
			},
		},
		{
			name: "unsafe fixture reference",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
					action["fixture"] = "../step-1.json"
				})
			},
		},
		{
			name: "missing fixture reference",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
					action["fixture"] = "missing.json"
				})
			},
		},
		{
			name: "invalid teaching action fixture",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
					action["fixture"] = lessonv2.LessonFixture
				})
			},
		},
		{
			name: "normal action sequence mismatch",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					action := v2FirstObject(t, v2ArrayField(t, doc, "normal_actions"))
					action["sequence"] = 2
				})
			},
		},
		{
			name: "adaptive action sequence mismatch",
			mutate: func(t *testing.T, dir string) {
				writeMutatedV2Fixture(t, dir, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
					action := v2FirstObject(t, v2ArrayField(t, doc, "adaptive_actions"))
					action["sequence"] = 3
				})
			},
		},
		{
			name: "missing action set fixture file",
			mutate: func(t *testing.T, dir string) {
				if err := os.Remove(filepath.Join(dir, "examples", lessonv2.ActionSetFixture)); err != nil {
					t.Fatalf("remove action set fixture: %v", err)
				}
			},
		},
		{
			name: "missing teaching action fixture file",
			mutate: func(t *testing.T, dir string) {
				if err := os.Remove(filepath.Join(dir, "examples", "step-1.json")); err != nil {
					t.Fatalf("remove teaching action fixture: %v", err)
				}
			},
		},
	}

	for _, tc := range mutations {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			dir := copyV2ContractsForTest(t)
			tc.mutate(t, dir)
			err := loadV2FromDir(t, dir, lessonv2.DefaultConfig(dir))
			if err == nil {
				t.Fatal("expected loader error, got nil")
			}
			if !errors.Is(err, ErrInvalidLessonV2) {
				t.Fatalf("expected ErrInvalidLessonV2, got %v", err)
			}
		})
	}
}

func TestLoadLessonV2RejectsMutatedTeachingFixtureSequence(t *testing.T) {
	dir := copyV2ContractsForTest(t)
	writeMutatedV2Fixture(t, dir, "step-1.json", func(doc map[string]interface{}) {
		doc["sequence"] = 9
	})
	if err := loadV2FromDir(t, dir, lessonv2.DefaultConfig(dir)); err == nil {
		t.Fatal("expected sequence mismatch error, got nil")
	}
}

func TestLoadLessonV2RejectsUnsafeConfiguredFixtures(t *testing.T) {
	dir := copyV2ContractsForTest(t)
	tests := []lessonv2.Config{
		{
			ContractsDir:     dir,
			LessonFixture:    "../lesson-linear-equations-v2.json",
			ActionSetFixture: lessonv2.ActionSetFixture,
		},
		{
			ContractsDir:     dir,
			LessonFixture:    lessonv2.LessonFixture,
			ActionSetFixture: "../linear-equations-actions-v1.json",
		},
	}
	for _, cfg := range tests {
		err := loadV2FromDir(t, dir, cfg)
		if err == nil {
			t.Fatalf("expected loader error for config %+v, got nil", cfg)
		}
		if !errors.Is(err, ErrInvalidLessonV2) {
			t.Fatalf("expected ErrInvalidLessonV2, got %v", err)
		}
	}
}

func TestLoadLessonV2RejectsConfiguredFixtureMismatch(t *testing.T) {
	dir := copyV2ContractsForTest(t)
	cfg := lessonv2.DefaultConfig(dir)
	cfg.ActionSetFixture = "step-1.json"
	err := loadV2FromDir(t, dir, cfg)
	if err == nil {
		t.Fatal("expected configured fixture mismatch error, got nil")
	}
	if !errors.Is(err, ErrInvalidLessonV2) {
		t.Fatalf("expected ErrInvalidLessonV2, got %v", err)
	}
}
