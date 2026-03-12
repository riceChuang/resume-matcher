# Resume Matcher - Project Guide

## Overview

Automated resume screening system in Go. Monitors Gmail via Google Cloud Pub/Sub, filters emails, uses Claude AI for two-stage analysis, and notifies via Slack.

**Pipeline:** Gmail Pub/Sub Webhook → Rule-based Filter → Claude Haiku (resume detection) → Claude Sonnet (JD matching) → Slack Notification

## Tech Stack

- **Language:** Go (module: `github.com/riceChuang/resume-matcher`)
- **AI:** Anthropic Claude API (`claude-haiku-4-5` for screening, `claude-sonnet-4-5` for analysis)
- **Email:** Gmail API with OAuth2 + Google Cloud Pub/Sub push notifications
- **Notifications:** Slack Bot API with Block Kit messages
- **Config:** Environment variables + YAML (`config/jobs.yaml`)
- **Deployment:** Docker with multi-stage build

## Project Structure

```
cmd/server/main.go              # Entry point — HTTP server, pipeline wiring, graceful shutdown
config/jobs.yaml                # Job description definitions (YAML)
internal/
  config/config.go              # Loads env vars + jobs.yaml into Config struct
  filter/filter.go              # Rule-based email filter (keywords, senders, attachments)
  gmail/
    client.go                   # Gmail API client (OAuth2, GetMessage, GetAttachment, ListHistory)
    parser.go                   # Email parser (headers, body, MIME multipart, PDF attachments)
    watch.go                    # Gmail Watch subscription manager (auto-renews every 24h)
    webhook.go                  # Pub/Sub push webhook handler (POST /webhook/gmail)
  matcher/matcher.go            # Two-stage Claude AI engine (IsResume + Analyze per job)
  notifier/slack.go             # Slack notifier (Block Kit, threshold-gated)
```

## Key Architectural Decisions

- **Two-stage AI analysis:** Haiku for cheap/fast resume detection, Sonnet for expensive deep matching. This minimizes API costs.
- **Async webhook processing:** `webhook.go` returns HTTP 200 immediately, processes emails in background goroutines to avoid Pub/Sub retries.
- **History ID persistence:** Stored in `data/history_id` file to avoid missing emails across restarts.
- **Watch auto-renewal:** Background goroutine renews Gmail Watch every 24h (Gmail watches expire after 7 days).
- **PDF native support:** PDF attachments are sent as base64 Document Blocks to Claude API for native PDF understanding.

## Configuration

- **Required env vars:** `GCP_PROJECT_ID`, `ANTHROPIC_API_KEY`, `SLACK_BOT_TOKEN`, `SLACK_CHANNEL_ID`
- **Optional env vars:** `PORT` (8080), `MATCH_THRESHOLD` (70), `FILTER_KEYWORDS`, `FILTER_SENDERS`, `PUBSUB_TOPIC`, `GMAIL_CREDENTIAL_FILE`, `GMAIL_TOKEN_FILE`
- **Jobs config:** `config/jobs.yaml` — each job has id, title, department, required/preferred skills, experience_years, description

## Build & Run

```bash
# Local
go run cmd/server/main.go

# Docker
docker compose up -d
```

## Code Conventions

- Standard Go project layout (`cmd/`, `internal/`)
- All config loaded via `internal/config/config.go` — env vars with sensible defaults
- Error handling: return errors up the call chain, log at the top level (`main.go`)
- HTTP handlers use stdlib `net/http` (no framework)
- Comments in English
- Structured logging with `log` stdlib package