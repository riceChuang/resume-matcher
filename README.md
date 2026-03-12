# Resume Matcher

An automated resume screening system built with Go. It monitors a Gmail inbox via Google Cloud Pub/Sub push notifications, filters incoming emails for potential resumes, uses Anthropic Claude AI for two-stage analysis (resume detection + job description matching), and sends results to a Slack channel.

## Architecture

```
Google Cloud Pub/Sub
        |
        v
POST /webhook/gmail
        |
   Parse Email (Subject, Body, Attachments)
        |
   Rule-based Filter (Keywords / Sender Whitelist / Attachment Detection)
        |
   Claude Haiku 4.5 — Quick resume detection (yes/no)
        |
   Claude Sonnet 4.5 — Deep JD matching (score 0-100, per job)
        |
   Slack Notification (only if score >= threshold)
```

## Project Structure

```
resume-matcher/
├── cmd/server/main.go          # Entry point, HTTP server, pipeline wiring
├── config/jobs.yaml            # Job description definitions
├── internal/
│   ├── config/config.go        # Configuration loading (env vars + YAML)
│   ├── filter/filter.go        # Rule-based email filtering
│   ├── gmail/
│   │   ├── client.go           # Gmail API OAuth2 client
│   │   ├── parser.go           # Email content parser (headers, body, attachments)
│   │   ├── watch.go            # Gmail push notification watch management
│   │   └── webhook.go          # Pub/Sub webhook HTTP handler
│   ├── matcher/matcher.go      # Claude AI matching engine (two-stage)
│   └── notifier/slack.go       # Slack notification sender
├── Dockerfile
├── docker-compose.yaml
└── .env.example
```

## Prerequisites

- Go 1.23+
- A Google Cloud project with:
  - Gmail API enabled
  - Cloud Pub/Sub API enabled
  - A Pub/Sub topic and push subscription pointing to your server's `/webhook/gmail` endpoint
- An Anthropic API key
- A Slack Bot token with `chat:write` permission

## Configuration

### 1. Google Cloud Setup

1. Create a GCP project and enable the **Gmail API** and **Cloud Pub/Sub API**.
2. Create OAuth2 credentials (Desktop app type) and download as `credentials/credentials.json`.
3. Create a Pub/Sub topic (e.g., `gmail-notifications`).
4. Grant `gmail-api-push@system.gserviceaccount.com` publish permission on the topic.
5. Create a **push subscription** pointing to `https://<your-domain>/webhook/gmail`.

### 2. Gmail OAuth2 Token

On first run (locally, not in Docker), the app will prompt you to visit a URL and paste an authorization code:

```bash
go run cmd/server/main.go
# Follow the OAuth2 flow in your browser
# Paste the authorization code into the terminal
```

This generates `credentials/token.json`. The token file must be prepared **before** running in Docker, as the container does not support interactive OAuth2 flows.

### 3. Environment Variables

Copy the example file and fill in your values:

```bash
cp config.env.example config.env
```

| Variable | Required | Default | Description |
|---|---|---|---|
| `GCP_PROJECT_ID` | Yes | — | Google Cloud project ID |
| `PUBSUB_TOPIC` | No | `gmail-notifications` | Pub/Sub topic name for Gmail notifications |
| `GMAIL_CREDENTIAL_FILE` | No | `credentials/credentials.json` | Path to OAuth2 credential JSON |
| `GMAIL_TOKEN_FILE` | No | `credentials/token.json` | Path to OAuth2 token JSON |
| `ANTHROPIC_API_KEY` | Yes | — | Anthropic Claude API key |
| `SLACK_BOT_TOKEN` | Yes | — | Slack Bot token (`xoxb-...`) |
| `SLACK_CHANNEL_ID` | Yes | — | Target Slack channel ID |
| `PORT` | No | `8080` | HTTP server listen port |
| `MATCH_THRESHOLD` | No | `70` | Minimum score to trigger Slack notification (0-100) |
| `FILTER_KEYWORDS` | No | `履歷,應徵,resume,cv,apply,application` | Email subject filter keywords (comma-separated) |
| `FILTER_SENDERS` | No | *(empty)* | Sender whitelist (comma-separated, empty = allow all) |

### 4. Job Descriptions

Edit `config/jobs.yaml` to define the positions you're hiring for:

```yaml
jobs:
  - id: "senior-backend"          # Unique identifier (also matched in email subjects)
    title: "Senior Backend Engineer"
    department: "Engineering"
    skills:
      required: ["Go", "PostgreSQL", "REST API", "Docker"]
      preferred: ["Kubernetes", "gRPC", "Redis"]
    experience_years: 5
    description: |
      We are looking for a senior backend engineer to design and build
      scalable microservices. ...
```

Each job entry is used by the Claude AI matcher to evaluate candidates. If an email subject contains a job ID (e.g., "Application for senior-backend"), only that specific job will be matched; otherwise, the resume is evaluated against all jobs.

## Running

### Local Development

```bash
# Install dependencies
go mod download

# Run the server
go run cmd/server/main.go
```

### Docker

```bash
# Build and run
docker compose up -d

# View logs
docker compose logs -f

# Health check
curl http://localhost:8080/health
```

The Docker setup:
- Mounts `config/` (read-only) for job descriptions
- Mounts `credentials/` (read-only) for OAuth2 files
- Uses a named volume `matcher-data` to persist the Gmail history ID across restarts

## API Endpoints

| Method | Path | Description |
|---|---|---|
| `POST` | `/webhook/gmail` | Receives Google Cloud Pub/Sub push notifications |
| `GET` | `/health` | Health check endpoint |

## Scoring

The AI matcher returns a score from 0-100 with the following recommendation levels:

| Score | Recommendation | Description |
|---|---|---|
| 80-100 | `STRONG_MATCH` | Highly qualified candidate |
| 60-79 | `GOOD_MATCH` | Solid candidate worth reviewing |
| 40-59 | `PARTIAL_MATCH` | Some relevant skills, gaps exist |
| 0-39 | `WEAK_MATCH` | Poor fit for the role |

Only results meeting the `MATCH_THRESHOLD` (default: 70) are sent to Slack.

## License

Private - All rights reserved.