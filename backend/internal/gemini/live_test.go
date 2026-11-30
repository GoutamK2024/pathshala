//go:build gemini_live

package gemini

import (
	"context"
	"os"
	"testing"
)

func TestLiveGenerateContent(t *testing.T) {
	if os.Getenv(envAPIKey) == "" {
		t.Skipf("%s not set", envAPIKey)
	}
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	client, err := NewGenAIClient(context.Background(), cfg)
	if err != nil {
		t.Fatalf("NewGenAIClient: %v", err)
	}
	resp, err := client.GenerateContent(context.Background(), GenerateContentRequest{
		Contents: []Content{{Role: RoleUser, Parts: []Part{{Text: "Reply with the single word: pong"}}}},
	})
	if err != nil {
		t.Fatalf("GenerateContent: %v", err)
	}
	if resp.Text == "" {
		t.Fatal("expected non-empty response")
	}
}
