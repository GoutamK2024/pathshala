package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"

	"google.golang.org/genai"
)

type GenAIClient struct {
	client *genai.Client
	model  string
}

func NewGenAIClient(ctx context.Context, cfg Config) (*GenAIClient, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  strings.TrimSpace(cfg.APIKey),
		Backend: genai.BackendGeminiAPI,
		HTTPOptions: genai.HTTPOptions{
			Timeout: &cfg.Timeout,
		},
	})
	if err != nil {
		return nil, classifyError(ctx, err)
	}

	return &GenAIClient{
		client: client,
		model:  strings.TrimSpace(cfg.Model),
	}, nil
}

func (c *GenAIClient) GenerateContent(ctx context.Context, req GenerateContentRequest) (GenerateContentResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return GenerateContentResponse{}, classifyError(ctx, err)
	}
	if c == nil || c.client == nil {
		return GenerateContentResponse{}, fmt.Errorf("%w: client is not initialized", ErrInvalidConfig)
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = c.model
	}
	if model == "" {
		return GenerateContentResponse{}, fmt.Errorf("%w: model is required", ErrInvalidConfig)
	}
	if len(req.Contents) == 0 {
		return GenerateContentResponse{}, fmt.Errorf("%w: contents are required", ErrInvalidConfig)
	}

	contents, err := toSDKContents(req.Contents)
	if err != nil {
		return GenerateContentResponse{}, err
	}
	config, err := toSDKConfig(req)
	if err != nil {
		return GenerateContentResponse{}, err
	}

	resp, err := c.client.Models.GenerateContent(ctx, model, contents, config)
	if err != nil {
		return GenerateContentResponse{}, classifyError(ctx, err)
	}
	return parseSDKResponse(resp, req.GenerationConfig)
}

func toSDKContents(contents []Content) ([]*genai.Content, error) {
	result := make([]*genai.Content, 0, len(contents))
	for i, content := range contents {
		parts := make([]*genai.Part, 0, len(content.Parts))
		for _, part := range content.Parts {
			if strings.TrimSpace(part.Text) == "" {
				continue
			}
			parts = append(parts, genai.NewPartFromText(part.Text))
		}
		if len(parts) == 0 {
			return nil, fmt.Errorf("%w: content %d has no text parts", ErrInvalidConfig, i)
		}
		role := strings.TrimSpace(string(content.Role))
		if role == "" {
			role = string(RoleUser)
		}
		result = append(result, genai.NewContentFromParts(parts, genai.Role(role)))
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("%w: contents are required", ErrInvalidConfig)
	}
	return result, nil
}

func toSDKConfig(req GenerateContentRequest) (*genai.GenerateContentConfig, error) {
	var cfg genai.GenerateContentConfig
	hasConfig := false

	if strings.TrimSpace(req.SystemInstruction) != "" {
		cfg.SystemInstruction = genai.NewContentFromText(req.SystemInstruction, genai.RoleUser)
		hasConfig = true
	}
	if req.GenerationConfig != nil {
		gc := req.GenerationConfig
		if gc.Temperature != nil {
			temp := float32(*gc.Temperature)
			cfg.Temperature = &temp
		}
		if gc.MaxOutputTokens > 0 {
			cfg.MaxOutputTokens = int32(gc.MaxOutputTokens)
		}
		if strings.TrimSpace(gc.ResponseMIMEType) != "" {
			cfg.ResponseMIMEType = gc.ResponseMIMEType
		}
		if gc.ResponseSchema != nil {
			schema, err := toSDKSchema(gc.ResponseSchema)
			if err != nil {
				return nil, err
			}
			cfg.ResponseSchema = schema
		}
		hasConfig = true
	}
	if !hasConfig {
		return nil, nil
	}
	return &cfg, nil
}

func toSDKSchema(schema *Schema) (*genai.Schema, error) {
	if schema == nil {
		return nil, nil
	}
	out := &genai.Schema{
		Type:        genai.Type(strings.ToUpper(strings.TrimSpace(schema.Type))),
		Description: schema.Description,
		Required:    append([]string(nil), schema.Required...),
		Enum:        append([]string(nil), schema.Enum...),
	}
	if len(schema.Properties) > 0 {
		out.Properties = make(map[string]*genai.Schema, len(schema.Properties))
		for key, value := range schema.Properties {
			child, err := toSDKSchema(value)
			if err != nil {
				return nil, err
			}
			out.Properties[key] = child
		}
	}
	if schema.Items != nil {
		child, err := toSDKSchema(schema.Items)
		if err != nil {
			return nil, err
		}
		out.Items = child
	}
	return out, nil
}

func parseSDKResponse(resp *genai.GenerateContentResponse, genCfg *GenerationConfig) (GenerateContentResponse, error) {
	if resp == nil {
		return GenerateContentResponse{}, fmt.Errorf("%w: missing response", ErrInvalidResponse)
	}
	text := resp.Text()
	if strings.TrimSpace(text) == "" {
		return GenerateContentResponse{}, fmt.Errorf("%w: missing text content", ErrInvalidResponse)
	}

	result := GenerateContentResponse{
		Model:      resp.ModelVersion,
		Text:       text,
		Candidates: len(resp.Candidates),
	}
	if len(resp.Candidates) > 0 {
		result.FinishReason = string(resp.Candidates[0].FinishReason)
	}
	if genCfg != nil && strings.EqualFold(strings.TrimSpace(genCfg.ResponseMIMEType), "application/json") {
		var js json.RawMessage
		if err := json.Unmarshal([]byte(text), &js); err != nil {
			return GenerateContentResponse{}, fmt.Errorf("%w: expected JSON content: %v", ErrInvalidResponse, err)
		}
		result.JSON = text
	}
	return result, nil
}

func classifyError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || (ctx != nil && ctx.Err() == context.Canceled) {
		return fmt.Errorf("%w: %v", ErrCanceled, err)
	}
	if errors.Is(err, context.DeadlineExceeded) || (ctx != nil && ctx.Err() == context.DeadlineExceeded) {
		return fmt.Errorf("%w: %v", ErrTimeout, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		if ctx != nil && ctx.Err() == context.Canceled {
			return fmt.Errorf("%w: %v", ErrCanceled, err)
		}
		return fmt.Errorf("%w: %v", ErrTimeout, err)
	}

	var apiErr *genai.APIError
	if errors.As(err, &apiErr) {
		detail := strings.TrimSpace(apiErr.Message)
		if detail == "" {
			detail = strings.TrimSpace(apiErr.Status)
		}
		if detail == "" {
			detail = "api error"
		}
		switch {
		case apiErr.Code == 401 || apiErr.Code == 403:
			return fmt.Errorf("%w: %s", ErrUnauthorized, detail)
		case apiErr.Code == 429:
			return fmt.Errorf("%w: %s", ErrRateLimited, detail)
		case apiErr.Code >= 500:
			return fmt.Errorf("%w: %s", ErrProvider, detail)
		case apiErr.Code >= 400:
			return fmt.Errorf("%w: %s", ErrInvalidResponse, detail)
		default:
			return fmt.Errorf("%w: %s", ErrProvider, detail)
		}
	}

	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "unauthorized"), strings.Contains(msg, "permission denied"), strings.Contains(msg, "api key"):
		return fmt.Errorf("%w: %v", ErrUnauthorized, err)
	case strings.Contains(msg, "rate limit"), strings.Contains(msg, "quota"), strings.Contains(msg, "resource exhausted"):
		return fmt.Errorf("%w: %v", ErrRateLimited, err)
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline exceeded"):
		return fmt.Errorf("%w: %v", ErrTimeout, err)
	case strings.Contains(msg, "connection"), strings.Contains(msg, "network"), strings.Contains(msg, "dial"), strings.Contains(msg, "lookup"):
		return fmt.Errorf("%w: %v", ErrNetwork, err)
	default:
		return fmt.Errorf("%w: %v", ErrProvider, err)
	}
}

var _ Client = (*GenAIClient)(nil)
