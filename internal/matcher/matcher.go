package matcher

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/riceChuang/resume-matcher/internal/config"
	"github.com/riceChuang/resume-matcher/internal/gmail"
)

// MessageRequest is the common request struct for AI providers.
type MessageRequest struct {
	SystemPrompt string
	UserText     string
	MaxTokens    int
	PDFData      []byte // optional PDF attachment
}

// AIClient is the interface for AI providers (Claude, Gemini, etc.)
type AIClient interface {
	ScreeningModel() string
	AnalysisModel() string
	SendMessage(ctx context.Context, model string, req MessageRequest) (string, error)
}

// MatchResult holds the AI analysis output for a single job match.
type MatchResult struct {
	JobID           string      `json:"job_id"`
	JobTitle        string      `json:"job_title"`
	CandidateName   string      `json:"candidate_name"`
	OverallScore    int         `json:"overall_score"`
	SkillsMatch     SkillsMatch `json:"skills_match"`
	ExperienceMatch string      `json:"experience_match"`
	Summary         string      `json:"summary"`
	Recommendation  string      `json:"recommendation"`
}

// SkillsMatch details which skills matched and which are missing.
type SkillsMatch struct {
	Matched []string `json:"matched"`
	Missing []string `json:"missing"`
	Bonus   []string `json:"bonus"`
}

// Matcher uses an AI client to analyze resumes against job descriptions.
type Matcher struct {
	ai      AIClient
	prompts config.PromptsConfig
}

// New creates a new Matcher with the given AI client and prompt configuration.
func New(ai AIClient, prompts config.PromptsConfig) *Matcher {
	return &Matcher{ai: ai, prompts: prompts}
}

// IsResume uses AI to quickly confirm whether the email content is a resume.
func (m *Matcher) IsResume(ctx context.Context, email *gmail.ParsedEmail) (bool, error) {
	content := buildEmailContent(email)

	response, err := m.ai.SendMessage(ctx, m.ai.ScreeningModel(), MessageRequest{
		SystemPrompt: m.prompts.Screening.SystemPrompt,
		UserText:     content,
		MaxTokens:    m.prompts.Screening.MaxTokens,
	})
	if err != nil {
		return false, fmt.Errorf("AI screening call: %w", err)
	}

	return strings.Contains(strings.ToLower(response), "yes"), nil
}

// Analyze runs full JD matching analysis for the given email against relevant jobs.
func (m *Matcher) Analyze(ctx context.Context, email *gmail.ParsedEmail, jobs []config.JobConfig, targetJobID string) ([]MatchResult, error) {
	// If a specific job was identified, only match against that one
	var jobsToMatch []config.JobConfig
	if targetJobID != "" {
		for _, j := range jobs {
			if j.ID == targetJobID {
				jobsToMatch = append(jobsToMatch, j)
				break
			}
		}
	}
	// If no specific job found, match against all jobs
	if len(jobsToMatch) == 0 {
		jobsToMatch = jobs
	}

	var results []MatchResult
	for _, job := range jobsToMatch {
		result, err := m.matchSingleJob(ctx, email, job)
		if err != nil {
			log.Printf("ERROR: matching job %s: %v", job.ID, err)
			continue
		}
		results = append(results, *result)
	}

	return results, nil
}

func (m *Matcher) matchSingleJob(ctx context.Context, email *gmail.ParsedEmail, job config.JobConfig) (*MatchResult, error) {
	resumeContent := buildEmailContent(email)
	jdContent := buildJDContent(job)

	userPrompt := fmt.Sprintf(m.prompts.Analysis.UserPromptTemplate, resumeContent, jdContent)
	systemPrompt := m.prompts.Analysis.SystemPrompt

	// Extract PDF data from attachments if available
	var pdfData []byte
	for _, att := range email.Attachments {
		if att.Data != nil && strings.ToLower(att.MimeType) == "application/pdf" {
			pdfData = att.Data
			break
		}
	}

	response, err := m.ai.SendMessage(ctx, m.ai.AnalysisModel(), MessageRequest{
		SystemPrompt: systemPrompt,
		UserText:     userPrompt,
		MaxTokens:    m.prompts.Analysis.MaxTokens,
		PDFData:      pdfData,
	})
	if err != nil {
		return nil, fmt.Errorf("AI analysis call: %w", err)
	}

	// Clean potential markdown code fences
	response = strings.TrimPrefix(response, "```json")
	response = strings.TrimPrefix(response, "```")
	response = strings.TrimSuffix(response, "```")
	response = strings.TrimSpace(response)

	var result MatchResult
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		return nil, fmt.Errorf("parsing AI response: %w (response: %s)", err, response)
	}

	return &result, nil
}

func buildEmailContent(email *gmail.ParsedEmail) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Subject: %s\n", email.Subject))
	sb.WriteString(fmt.Sprintf("From: %s\n", email.From))
	sb.WriteString(fmt.Sprintf("Date: %s\n\n", email.Date))

	if email.Body != "" {
		sb.WriteString(email.Body)
	} else if email.HTMLBody != "" {
		sb.WriteString("[HTML content]\n")
		sb.WriteString(email.HTMLBody)
	}

	if len(email.Attachments) > 0 {
		sb.WriteString("\n\nAttachments:\n")
		for _, att := range email.Attachments {
			sb.WriteString(fmt.Sprintf("- %s (%s, %d bytes)\n", att.Filename, att.MimeType, att.Size))
		}
	}

	return sb.String()
}

func buildJDContent(job config.JobConfig) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Job ID: %s\n", job.ID))
	sb.WriteString(fmt.Sprintf("Title: %s\n", job.Title))
	if job.Experience != "" {
		sb.WriteString(fmt.Sprintf("Required Experience: %s\n", job.Experience))
	}
	if job.Education != "" {
		sb.WriteString(fmt.Sprintf("Education: %s\n", job.Education))
	}
	if len(job.Categories) > 0 {
		sb.WriteString(fmt.Sprintf("Categories: %s\n", strings.Join(job.Categories, ", ")))
	}
	sb.WriteString("\n")
	if len(job.Skills.Required) > 0 {
		sb.WriteString(fmt.Sprintf("Required Skills: %s\n", strings.Join(job.Skills.Required, ", ")))
	}
	if len(job.Skills.Tools) > 0 {
		sb.WriteString(fmt.Sprintf("Tool Skills: %s\n", strings.Join(job.Skills.Tools, ", ")))
	}
	sb.WriteString("\n")
	sb.WriteString(job.Description)
	return sb.String()
}

