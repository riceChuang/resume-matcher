package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	Port                int
	GmailAuthMode       string // "oauth" (default) or "service-account"
	GmailCredentialFile string
	GmailTokenFile      string
	GmailUserEmail      string // required for service-account mode (the Workspace user to impersonate)
	GCPProjectID        string
	PubSubTopic         string
	AIProvider          string // "claude" (default) or "gemini"
	AnthropicAPIKey     string
	GeminiAPIKey        string
	SlackBotToken       string
	SlackChannelID      string
	MatchThreshold      int
	FilterKeywords      []string
	FilterSenders       []string
	SlackChannels       map[string]string // category (e.g. "backend") -> Slack channel ID
	Jobs                []JobConfig
	JobsPath            string // path to jobs.yaml file
	Company104ID        string // 104.com.tw company encoded ID for job sync
	Prompts             PromptsConfig
}

// PromptsConfig holds AI prompt templates loaded from prompts.yaml.
type PromptsConfig struct {
	Screening PromptEntry `yaml:"screening"`
	Analysis  AnalysisPromptEntry `yaml:"analysis"`
}

// PromptEntry holds a single prompt configuration.
type PromptEntry struct {
	SystemPrompt string `yaml:"system_prompt"`
	MaxTokens    int    `yaml:"max_tokens"`
}

// AnalysisPromptEntry holds the analysis prompt with a user prompt template.
type AnalysisPromptEntry struct {
	SystemPrompt       string `yaml:"system_prompt"`
	MaxTokens          int    `yaml:"max_tokens"`
	UserPromptTemplate string `yaml:"user_prompt_template"`
}

// JobConfig represents a single job description for matching.
type JobConfig struct {
	ID           string   `yaml:"id"`
	Title        string   `yaml:"title"`
	Company      string   `yaml:"company"`
	URL          string   `yaml:"url"`
	Location     string   `yaml:"location"`
	Experience   string   `yaml:"experience"`
	Education    string   `yaml:"education"`
	Categories   []string `yaml:"categories"`
	Skills       Skills   `yaml:"skills"`
	Description  string   `yaml:"description"`
	Languages    []string `yaml:"languages,omitempty"`
	Certificates []string `yaml:"certificates,omitempty"`
}

// Skills holds required and tool-based skills for a job.
type Skills struct {
	Required []string `yaml:"required"`
	Tools    []string `yaml:"tools"`
}

type jobsFile struct {
	SlackChannels map[string]string `yaml:"slack_channels"`
	Jobs          []JobConfig       `yaml:"jobs"`
}

// Load reads configuration from environment variables and the jobs YAML file.
func Load(jobsPath string) (*Config, error) {
	port := 8080
	if v := os.Getenv("PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("invalid PORT: %w", err)
		}
		port = p
	}

	threshold := 70
	if v := os.Getenv("MATCH_THRESHOLD"); v != "" {
		t, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("invalid MATCH_THRESHOLD: %w", err)
		}
		threshold = t
	}

	keywords := []string{"履歷", "應徵", "resume", "cv", "apply", "application"}
	if v := os.Getenv("FILTER_KEYWORDS"); v != "" {
		keywords = strings.Split(v, ",")
		for i := range keywords {
			keywords[i] = strings.TrimSpace(keywords[i])
		}
	}

	var senders []string
	if v := os.Getenv("FILTER_SENDERS"); v != "" {
		senders = strings.Split(v, ",")
		for i := range senders {
			senders[i] = strings.TrimSpace(senders[i])
		}
	}

	jf, err := loadJobs(jobsPath)
	if err != nil {
		return nil, fmt.Errorf("loading jobs config: %w", err)
	}

	promptsPath := strings.TrimSuffix(jobsPath, "jobs.yaml") + "prompts.yaml"
	prompts, err := loadPrompts(promptsPath)
	if err != nil {
		return nil, fmt.Errorf("loading prompts config: %w", err)
	}

	aiProvider := strings.ToLower(envOrDefault("AI_PROVIDER", "claude"))

	gmailAuthMode := strings.ToLower(envOrDefault("GMAIL_AUTH_MODE", "oauth"))

	cfg := &Config{
		Port:                port,
		GmailAuthMode:       gmailAuthMode,
		GmailCredentialFile: envOrDefault("GMAIL_CREDENTIAL_FILE", "credentials/credentials.json"),
		GmailTokenFile:      envOrDefault("GMAIL_TOKEN_FILE", "credentials/token.json"),
		GmailUserEmail:      os.Getenv("GMAIL_USER_EMAIL"),
		GCPProjectID:        requireEnv("GCP_PROJECT_ID"),
		PubSubTopic:         envOrDefault("PUBSUB_TOPIC", "gmail-notifications"),
		AIProvider:          aiProvider,
		AnthropicAPIKey:     os.Getenv("ANTHROPIC_API_KEY"),
		GeminiAPIKey:        os.Getenv("GEMINI_API_KEY"),
		SlackBotToken:       requireEnv("SLACK_BOT_TOKEN"),
		SlackChannelID:      requireEnv("SLACK_CHANNEL_ID"),
		MatchThreshold:      threshold,
		FilterKeywords:      keywords,
		FilterSenders:       senders,
		SlackChannels:       jf.SlackChannels,
		Jobs:                jf.Jobs,
		JobsPath:            jobsPath,
		Company104ID:        os.Getenv("COMPANY_104_ID"),
		Prompts:             *prompts,
	}

	if cfg.GCPProjectID == "" {
		return nil, fmt.Errorf("GCP_PROJECT_ID is required")
	}
	if cfg.GmailAuthMode == "service-account" && cfg.GmailUserEmail == "" {
		return nil, fmt.Errorf("GMAIL_USER_EMAIL is required when GMAIL_AUTH_MODE=service-account")
	}
	switch cfg.AIProvider {
	case "claude":
		if cfg.AnthropicAPIKey == "" {
			return nil, fmt.Errorf("ANTHROPIC_API_KEY is required when AI_PROVIDER=claude")
		}
	case "gemini":
		if cfg.GeminiAPIKey == "" {
			return nil, fmt.Errorf("GEMINI_API_KEY is required when AI_PROVIDER=gemini")
		}
	default:
		return nil, fmt.Errorf("unsupported AI_PROVIDER: %q (supported: claude, gemini)", cfg.AIProvider)
	}
	if cfg.SlackBotToken == "" {
		return nil, fmt.Errorf("SLACK_BOT_TOKEN is required")
	}
	if cfg.SlackChannelID == "" {
		return nil, fmt.Errorf("SLACK_CHANNEL_ID is required")
	}

	return cfg, nil
}

// ReloadJobs re-reads the jobs YAML file and updates the config in place.
func (c *Config) ReloadJobs() error {
	jf, err := loadJobs(c.JobsPath)
	if err != nil {
		return fmt.Errorf("reloading jobs: %w", err)
	}
	c.Jobs = jf.Jobs
	if jf.SlackChannels != nil {
		c.SlackChannels = jf.SlackChannels
	}
	return nil
}

func loadJobs(path string) (*jobsFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f jobsFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func loadPrompts(path string) (*PromptsConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p PromptsConfig
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func requireEnv(key string) string {
	return os.Getenv(key)
}
