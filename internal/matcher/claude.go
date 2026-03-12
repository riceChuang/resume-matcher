package matcher

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// ClaudeClient implements AIClient using the Anthropic Claude API.
type ClaudeClient struct {
	client anthropic.Client
}

// NewClaudeClient creates a new ClaudeClient with the given API key.
func NewClaudeClient(apiKey string) *ClaudeClient {
	return &ClaudeClient{
		client: anthropic.NewClient(option.WithAPIKey(apiKey)),
	}
}

func (c *ClaudeClient) ScreeningModel() string {
	return string(anthropic.ModelClaudeHaiku4_5)
}

func (c *ClaudeClient) AnalysisModel() string {
	return string(anthropic.ModelClaudeSonnet4_5)
}

func (c *ClaudeClient) SendMessage(ctx context.Context, model string, req MessageRequest) (string, error) {
	blocks := []anthropic.ContentBlockParamUnion{
		anthropic.NewTextBlock(req.UserText),
	}

	// Include PDF as a document block if provided
	if req.PDFData != nil {
		b64Data := base64.StdEncoding.EncodeToString(req.PDFData)
		blocks = append(blocks, anthropic.NewDocumentBlock(anthropic.Base64PDFSourceParam{
			Data: b64Data,
		}))
	}

	msg, err := c.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: int64(req.MaxTokens),
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(blocks...),
		},
		System: []anthropic.TextBlockParam{
			{Text: req.SystemPrompt},
		},
	})
	if err != nil {
		return "", fmt.Errorf("claude API call: %w", err)
	}

	return extractTextResponse(msg), nil
}

func extractTextResponse(msg *anthropic.Message) string {
	var sb strings.Builder
	for _, block := range msg.Content {
		if block.Type == "text" {
			sb.WriteString(block.Text)
		}
	}
	return sb.String()
}
