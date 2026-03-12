package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/riceChuang/resume-matcher/internal/config"
	"github.com/riceChuang/resume-matcher/internal/filter"
	"github.com/riceChuang/resume-matcher/internal/gmail"
	"github.com/riceChuang/resume-matcher/internal/matcher"
	"github.com/riceChuang/resume-matcher/internal/notifier"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("Starting Resume Matcher...")

	// 1. Load configuration
	cfg, err := config.Load("config/jobs.yaml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	log.Printf("Loaded %d job descriptions", len(cfg.Jobs))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 2. Initialize Gmail client + Watch
	var gmailClient *gmail.Client
	switch cfg.GmailAuthMode {
	case "service-account":
		gmailClient, err = gmail.NewClientWithServiceAccount(ctx, cfg.GmailCredentialFile, cfg.GmailUserEmail)
	default:
		gmailClient, err = gmail.NewClient(ctx, cfg.GmailCredentialFile, cfg.GmailTokenFile)
	}
	if err != nil {
		log.Fatalf("Failed to create Gmail client: %v", err)
	}
	log.Printf("Gmail client initialized (auth: %s)", cfg.GmailAuthMode)

	watcher := gmail.NewWatcher(gmailClient, cfg.GCPProjectID, cfg.PubSubTopic, "data/history_id")
	if err := watcher.Start(ctx); err != nil {
		log.Fatalf("Failed to start Gmail watcher: %v", err)
	}
	watcher.StartRenewer(ctx)
	log.Println("Gmail watcher started with auto-renewal")

	// 3. Initialize AI matcher
	var aiClient matcher.AIClient
	switch cfg.AIProvider {
	case "gemini":
		aiClient, err = matcher.NewGeminiClient(ctx, cfg.GeminiAPIKey)
		if err != nil {
			log.Fatalf("Failed to create Gemini client: %v", err)
		}
	default:
		aiClient = matcher.NewClaudeClient(cfg.AnthropicAPIKey)
	}
	m := matcher.New(aiClient, cfg.Prompts)
	log.Printf("AI matcher initialized (provider: %s)", cfg.AIProvider)

	// 4. Initialize Slack notifier
	slack := notifier.NewSlackNotifier(cfg.SlackBotToken, cfg.SlackChannelID, cfg.MatchThreshold)
	log.Println("Slack notifier initialized")

	// 5. Initialize filter
	jobEntries := make([]filter.JobEntry, len(cfg.Jobs))
	for i, j := range cfg.Jobs {
		jobEntries[i] = filter.JobEntry{ID: j.ID, Title: j.Title}
	}
	f := filter.New(cfg.FilterKeywords, cfg.FilterSenders, jobEntries)

	// 6. Define email processing pipeline
	emailHandler := func(ctx context.Context, email *gmail.ParsedEmail) {
		log.Printf("Processing email: %s (from: %s)", email.Subject, email.From)

		// Stage 1: Rule-based filter
		filterResult := f.Check(email)
		if !filterResult.Passed {
			log.Printf("Email filtered out: %s", email.Subject)
			return
		}
		log.Printf("Email passed filter: %v", filterResult.Reasons)

		// Stage 2: Claude confirmation (quick check)
		isResume, err := m.IsResume(ctx, email)
		if err != nil {
			log.Printf("ERROR: resume confirmation failed: %v", err)
			return
		}
		if !isResume {
			log.Printf("Claude confirmed NOT a resume: %s", email.Subject)
			return
		}
		log.Printf("Claude confirmed resume: %s", email.Subject)

		// Stage 3: JD matching analysis
		results, err := m.Analyze(ctx, email, cfg.Jobs, filterResult.MatchedJobID)
		if err != nil {
			log.Printf("ERROR: analysis failed: %v", err)
			return
		}
		log.Printf("Analysis complete: %d job(s) matched", len(results))
		// Stage 4: Notify via Slack (routed by job category)
		slack.Notify(email, results, cfg.Jobs, cfg.SlackChannels)
	}

	// 7. Register HTTP routes
	webhookHandler := gmail.NewWebhookHandler(gmailClient, watcher, emailHandler)

	mux := http.NewServeMux()
	mux.Handle("POST /webhook/gmail", webhookHandler)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `{"status":"ok"}`)
	})

	// 8. Start HTTP server
	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("HTTP server listening on :%d", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// 9. Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down...")

	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	}

	log.Println("Server stopped")
}
