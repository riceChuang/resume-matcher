package matcher

import (
	"context"
	"fmt"

	"google.golang.org/genai"
)

// GeminiClient implements AIClient using the Google Gemini API.
type GeminiClient struct {
	client *genai.Client
}

// NewGeminiClient creates a new GeminiClient with the given API key.
func NewGeminiClient(ctx context.Context, apiKey string) (*GeminiClient, error) {
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, fmt.Errorf("creating Gemini client: %w", err)
	}
	return &GeminiClient{client: client}, nil
}

func (g *GeminiClient) ScreeningModel() string {
	return "gemini-2.5-flash"
}

func (g *GeminiClient) AnalysisModel() string {
	return "gemini-2.5-pro"
}

func (g *GeminiClient) SendMessage(ctx context.Context, model string, req MessageRequest) (string, error) {
	parts := []*genai.Part{
		{Text: req.UserText},
	}

	// Include PDF as inline data if provided
	if req.PDFData != nil {
		parts = append(parts, &genai.Part{
			InlineData: &genai.Blob{
				Data:     req.PDFData,
				MIMEType: "application/pdf",
			},
		})
	}

	contents := []*genai.Content{{
		Role:  genai.RoleUser,
		Parts: parts,
	}}

	config := &genai.GenerateContentConfig{
		MaxOutputTokens: int32(req.MaxTokens),
		SystemInstruction: &genai.Content{
			Parts: []*genai.Part{{Text: req.SystemPrompt}},
		},
	}

	result, err := g.client.Models.GenerateContent(ctx, model, contents, config)
	if err != nil {
		return "", fmt.Errorf("gemini API call: %w", err)
	}

	return result.Text(), nil
}
