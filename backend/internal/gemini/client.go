package gemini

import "context"

// Client is the provider-agnostic content generation boundary.
// Implementations may target Gemini or other LLM providers.
type Client interface {
	GenerateContent(ctx context.Context, req GenerateContentRequest) (GenerateContentResponse, error)
}

type Role string

const (
	RoleUser  Role = "user"
	RoleModel Role = "model"
)

type Part struct {
	Text string `json:"text,omitempty"`
}

type Content struct {
	Role  Role   `json:"role,omitempty"`
	Parts []Part `json:"parts,omitempty"`
}

type Schema struct {
	Type        string             `json:"type,omitempty"`
	Description string             `json:"description,omitempty"`
	Properties  map[string]*Schema `json:"properties,omitempty"`
	Items       *Schema            `json:"items,omitempty"`
	Required    []string           `json:"required,omitempty"`
	Enum        []string           `json:"enum,omitempty"`
}

type GenerationConfig struct {
	Temperature      *float64 `json:"temperature,omitempty"`
	MaxOutputTokens  int      `json:"maxOutputTokens,omitempty"`
	ResponseMIMEType string   `json:"responseMimeType,omitempty"`
	ResponseSchema   *Schema  `json:"responseSchema,omitempty"`
}

type GenerateContentRequest struct {
	Model             string            `json:"model,omitempty"`
	SystemInstruction string            `json:"systemInstruction,omitempty"`
	Contents          []Content         `json:"contents,omitempty"`
	GenerationConfig  *GenerationConfig `json:"generationConfig,omitempty"`
}

type GenerateContentResponse struct {
	Model        string `json:"model,omitempty"`
	Text         string `json:"text,omitempty"`
	JSON         string `json:"json,omitempty"`
	FinishReason string `json:"finishReason,omitempty"`
	Candidates   int    `json:"candidates,omitempty"`
}
