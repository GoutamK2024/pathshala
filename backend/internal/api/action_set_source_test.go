package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"pathshala/backend/internal/lessonv2"
	"pathshala/backend/internal/teaching"
)

func TestNormalEndpointsFollowActionSetOrderNotV1LessonFixtureOrder(t *testing.T) {
	contracts := copyV2ContractsForTest(t)
	writeMutatedV2Fixture(t, contracts, lessonv2.ActionSetFixture, func(doc map[string]interface{}) {
		normal := v2ArrayField(t, doc, "normal_actions")
		second := normal[1].(map[string]interface{})
		third := normal[2].(map[string]interface{})
		normal[1], normal[2] = third, second
		third["sequence"] = float64(3)
		second["sequence"] = float64(4)
	})
	writeMutatedV2Fixture(t, contracts, "justify-solution.json", func(doc map[string]interface{}) {
		doc["sequence"] = float64(3)
		doc["expected_presentation_version"] = float64(2)
	})
	writeMutatedV2Fixture(t, contracts, "solve-original.json", func(doc map[string]interface{}) {
		doc["sequence"] = float64(4)
		doc["expected_presentation_version"] = float64(3)
	})

	server, err := NewServer(DefaultServerConfig(contracts))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if server.lessonV2.NormalActions[1].ActionID != "lesson-01-step-04" || server.lessonV2.NormalActions[2].ActionID != "lesson-01-step-03" {
		t.Fatalf("loaded normal actions = %+v, want step-04 then step-03", server.lessonV2.NormalActions)
	}
	if server.lesson.TeachingActions[1].Fixture != "solve-original.json" {
		t.Fatalf("v1 lesson second action fixture = %q, want solve-original.json", server.lesson.TeachingActions[1].Fixture)
	}

	handler := server.Handler()
	first := request(t, handler, http.MethodGet, pathNextAction, "")
	if first.Code != http.StatusOK {
		t.Fatalf("GET first action: %d %s", first.Code, first.Body.String())
	}
	if applied := request(t, handler, http.MethodPost, pathActions, first.Body.String()); applied.Code != http.StatusOK {
		t.Fatalf("apply first action: %d %s", applied.Code, applied.Body.String())
	}
	response := "Subtracting 5 from both sides keeps the equation balanced because both sides change by the same amount."
	if submitted := eventRequest(t, handler, "event-source-step-1", "lesson-01-step-01", teaching.EventStudentResponse, response); submitted.Code != http.StatusOK {
		t.Fatalf("submit step 1 response: %d %s", submitted.Code, submitted.Body.String())
	}
	evaluated := request(t, handler, http.MethodPost, evaluationPath("lesson-01-step-01"), "")
	if evaluated.Code != http.StatusOK {
		t.Fatalf("evaluate step 1: %d %s", evaluated.Code, evaluated.Body.String())
	}
	adaptive := request(t, handler, http.MethodPost, adaptivePath("lesson-01-step-01"), "")
	if adaptive.Code != http.StatusOK {
		t.Fatalf("apply adaptive action: %d %s", adaptive.Code, adaptive.Body.String())
	}
	var adaptiveResult adaptiveResponse
	if err := json.Unmarshal(adaptive.Body.Bytes(), &adaptiveResult); err != nil {
		t.Fatalf("decode adaptive response: %v", err)
	}
	if submitted := eventRequest(t, handler, "event-source-adaptive", adaptiveResult.Action.ActionID, teaching.EventStudentResponse, "Both sides have the same value."); submitted.Code != http.StatusOK {
		t.Fatalf("submit adaptive response: %d %s", submitted.Code, submitted.Body.String())
	}

	next := request(t, handler, http.MethodGet, pathNextAction, "")
	if next.Code != http.StatusOK {
		t.Fatalf("GET next action: %d %s", next.Code, next.Body.String())
	}
	nextAction := decodeTeachingAction(t, next.Body.Bytes())
	if nextAction.ActionID != "lesson-01-step-04" {
		t.Fatalf("next action_id = %q, want %q from Action Set", nextAction.ActionID, "lesson-01-step-04")
	}

	oldOrderRaw, err := os.ReadFile(filepath.Join(contracts, "examples", "solve-original.json"))
	if err != nil {
		t.Fatalf("read old-order action: %v", err)
	}
	if rejected := request(t, handler, http.MethodPost, pathActions, string(oldOrderRaw)); rejected.Code != http.StatusConflict {
		t.Fatalf("apply old-order action: %d %s", rejected.Code, rejected.Body.String())
	}
	if applied := request(t, handler, http.MethodPost, pathActions, next.Body.String()); applied.Code != http.StatusOK {
		t.Fatalf("apply Action Set-ordered action: %d %s", applied.Code, applied.Body.String())
	}
}
