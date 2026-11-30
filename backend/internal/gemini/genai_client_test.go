package gemini

import (
	"context"
	"errors"
	"net"
	"testing"

	"google.golang.org/genai"
)

func TestToSDKContentsValidation(t *testing.T) {
	_, err := toSDKContents([]Content{{Role: RoleUser, Parts: []Part{{Text: "  "}}}})
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("err = %v, want ErrInvalidConfig", err)
	}
}

func TestToSDKConfigStructuredJSON(t *testing.T) {
	cfg, err := toSDKConfig(GenerateContentRequest{
		SystemInstruction: "be precise",
		GenerationConfig: &GenerationConfig{
			ResponseMIMEType: "application/json",
			ResponseSchema: &Schema{
				Type: "object",
				Properties: map[string]*Schema{
					"ok": {Type: "boolean"},
				},
				Required: []string{"ok"},
			},
			MaxOutputTokens: 64,
		},
	})
	if err != nil {
		t.Fatalf("toSDKConfig: %v", err)
	}
	if cfg == nil || cfg.SystemInstruction == nil {
		t.Fatal("expected system instruction")
	}
	if cfg.ResponseMIMEType != "application/json" {
		t.Fatalf("ResponseMIMEType = %q", cfg.ResponseMIMEType)
	}
	if cfg.ResponseSchema == nil || cfg.ResponseSchema.Properties["ok"] == nil {
		t.Fatal("expected response schema")
	}
	if cfg.MaxOutputTokens != 64 {
		t.Fatalf("MaxOutputTokens = %d", cfg.MaxOutputTokens)
	}
}

func TestParseSDKResponseStructuredJSON(t *testing.T) {
	resp := &genai.GenerateContentResponse{
		ModelVersion: "gemini-test",
		Candidates: []*genai.Candidate{
			{
				FinishReason: genai.FinishReasonStop,
				Content:      genai.NewContentFromParts([]*genai.Part{genai.NewPartFromText(`{"ok":true}`)}, genai.RoleModel),
			},
		},
	}
	parsed, err := parseSDKResponse(resp, &GenerationConfig{ResponseMIMEType: "application/json"})
	if err != nil {
		t.Fatalf("parseSDKResponse: %v", err)
	}
	if parsed.JSON != `{"ok":true}` {
		t.Fatalf("JSON = %q", parsed.JSON)
	}
	if parsed.FinishReason != string(genai.FinishReasonStop) {
		t.Fatalf("FinishReason = %q", parsed.FinishReason)
	}
}

func TestParseSDKResponseInvalidStructuredJSON(t *testing.T) {
	resp := &genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{
			{Content: genai.NewContentFromParts([]*genai.Part{genai.NewPartFromText("not-json")}, genai.RoleModel)},
		},
	}
	_, err := parseSDKResponse(resp, &GenerationConfig{ResponseMIMEType: "application/json"})
	if !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("err = %v, want ErrInvalidResponse", err)
	}
}

func TestClassifyError(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "unauthorized", err: &genai.APIError{Code: 401, Message: "bad key"}, wantErr: ErrUnauthorized},
		{name: "rate limited", err: &genai.APIError{Code: 429, Message: "slow down"}, wantErr: ErrRateLimited},
		{name: "provider", err: &genai.APIError{Code: 503, Message: "unavailable"}, wantErr: ErrProvider},
		{name: "invalid response", err: &genai.APIError{Code: 400, Message: "bad request"}, wantErr: ErrInvalidResponse},
		{name: "canceled", err: context.Canceled, wantErr: ErrCanceled},
		{name: "deadline", err: context.DeadlineExceeded, wantErr: ErrTimeout},
		{name: "network", err: &net.DNSError{Err: "no such host", Name: "example.invalid"}, wantErr: ErrNetwork},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := classifyError(context.Background(), tc.err)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestGenAIClientNilSafety(t *testing.T) {
	var client *GenAIClient
	_, err := client.GenerateContent(context.Background(), GenerateContentRequest{Contents: []Content{{Role: RoleUser, Parts: []Part{{Text: "hi"}}}}})
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("err = %v, want ErrInvalidConfig", err)
	}
}
