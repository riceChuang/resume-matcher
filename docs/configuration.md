# Configuration Guide

Resume Matcher uses two configuration sources:

1. **Environment variables** (`.env`) — secrets and infrastructure settings
2. **YAML file** (`config/jobs.yaml`) — job descriptions and Slack channel routing

---

## Environment Variables

Copy `.env.example` to `.env` and fill in the values:

```bash
cp config.env.example config.env
```

### Google Cloud

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `GCP_PROJECT_ID` | Yes | — | Google Cloud project ID for Pub/Sub |
| `PUBSUB_TOPIC` | No | `gmail-notifications` | Pub/Sub topic name for Gmail push notifications |

**How to get:**

1. Go to [Google Cloud Console](https://console.cloud.google.com/)
2. Create or select a project
3. Copy the **Project ID** from the project dashboard
4. Enable the following APIs:
   - Gmail API
   - Cloud Pub/Sub API

**Pub/Sub setup (required for Gmail push notifications):**

```bash
# 1. Create the Pub/Sub topic
gcloud pubsub topics create gmail-notifications --project=<GCP_PROJECT_ID>

# 2. Grant Gmail permission to publish to the topic
gcloud pubsub topics add-iam-policy-binding gmail-notifications \
  --project=<GCP_PROJECT_ID> \
  --member="serviceAccount:gmail-api-push@system.gserviceaccount.com" \
  --role="roles/pubsub.publisher"

# 3. Create a push subscription pointing to your webhook endpoint
gcloud pubsub subscriptions create gmail-push-sub \
  --topic=gmail-notifications \
  --push-endpoint=https://<YOUR_DOMAIN>/webhook/gmail \
  --ack-deadline=30 \
  --project=<GCP_PROJECT_ID>
```

> **IMPORTANT:** The push endpoint must be **HTTPS**. Google will not push to HTTP endpoints.
> You must also verify domain ownership in [Google Search Console](https://search.google.com/search-console)
> before Pub/Sub will deliver messages to your endpoint.

### Gmail Authentication

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `GMAIL_AUTH_MODE` | No | `oauth` | Auth mode: `oauth` or `service-account` |
| `GMAIL_CREDENTIAL_FILE` | No | `credentials/credentials.json` | Path to OAuth2 client credentials or service account JSON key |
| `GMAIL_TOKEN_FILE` | No | `credentials/token.json` | Path to OAuth2 token JSON (only used in `oauth` mode) |
| `GMAIL_USER_EMAIL` | When `service-account` | — | Google Workspace user email to impersonate (only used in `service-account` mode) |

Two authentication modes are supported:

#### Option A: OAuth2 (default)

Set `GMAIL_AUTH_MODE=oauth` (or leave unset).

**How to set up:**

1. Go to [Google Cloud Console > APIs & Services > Credentials](https://console.cloud.google.com/apis/credentials)
2. Click **Create Credentials** > **OAuth client ID**
3. Select **Desktop app** as application type
4. Download the JSON file and save it to `credentials/credentials.json`
5. On first run, the app will open a browser for OAuth2 consent. After authorization, `credentials/token.json` is created automatically

> **IMPORTANT:** The first-time OAuth2 authorization requires a browser.
> Use the standalone token generator instead of starting the full server:
>
> ```bash
> # Default paths (credentials/credentials.json → credentials/token.json)
> make gentoken
>
> # Or with custom paths
> go run cmd/gentoken/main.go -credentials /path/to/credentials.json -token /path/to/token.json
> ```
>
> This cannot be done inside a Docker container or headless server.
> After `credentials/token.json` is generated, copy the entire `credentials/` directory to the
> deployment server. The token auto-refreshes after the initial setup.

#### Option B: Service Account (Google Workspace only)

Set `GMAIL_AUTH_MODE=service-account`. This mode uses domain-wide delegation to impersonate a Workspace user — no browser-based OAuth2 flow needed, ideal for headless servers and CI/CD.

**How to set up:**

1. Go to [Google Cloud Console > IAM & Admin > Service Accounts](https://console.cloud.google.com/iam-admin/serviceaccounts)
2. Create a service account (or use an existing one)
3. Enable **domain-wide delegation** on the service account
4. Download the JSON key file and save it to `credentials/service-account.json`
5. In [Google Workspace Admin Console > Security > API Controls > Domain-wide Delegation](https://admin.google.com/ac/owl/domainwidedelegation), add the service account's **Client ID** with the scope:
   - `https://mail.google.com/`
6. Set the following env vars:
   ```bash
   GMAIL_AUTH_MODE=service-account
   GMAIL_CREDENTIAL_FILE=credentials/service-account.json
   GMAIL_USER_EMAIL=hr@yourcompany.com   # the Workspace user to impersonate
   ```

> **SECURITY:** Never commit the `credentials/` directory to git. It contains OAuth2 secrets and service account keys.
> The `.gitignore` already excludes it.

### AI Provider

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `AI_PROVIDER` | No | `claude` | AI provider to use: `claude` or `gemini` |

The system supports two AI providers. Set `AI_PROVIDER` to choose which one to use:

| Provider | Screening Model (fast/cheap) | Analysis Model (deep) |
|----------|-----------------------------|-----------------------|
| `claude` | `claude-haiku-4-5` | `claude-sonnet-4-5` |
| `gemini` | `gemini-2.5-flash` | `gemini-2.5-pro` |

### Anthropic (Claude AI)

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `ANTHROPIC_API_KEY` | When `AI_PROVIDER=claude` | — | Anthropic API key for Claude |

**How to get:**

1. Go to [Anthropic Console](https://console.anthropic.com/)
2. Navigate to **API Keys**
3. Click **Create Key** and copy the key (starts with `sk-ant-`)

### Google Gemini

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `GEMINI_API_KEY` | When `AI_PROVIDER=gemini` | — | Google Gemini API key |

**How to get:**

1. Go to [Google AI Studio](https://aistudio.google.com/)
2. Click **Get API key**
3. Create a new API key or use an existing one

### Slack

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `SLACK_BOT_TOKEN` | Yes | — | Slack Bot User OAuth Token |
| `SLACK_CHANNEL_ID` | Yes | — | Default Slack channel ID (fallback when no per-job channel is configured) |

**How to set up Slack Bot:**

1. Go to [Slack API Apps](https://api.slack.com/apps) and click **Create New App** > **From scratch**
2. Under **OAuth & Permissions**, add these **Bot Token Scopes**:
   - `chat:write` — send messages
   - `chat:write.public` — send to channels the bot hasn't joined
3. Click **Install to Workspace** and authorize
4. Copy the **Bot User OAuth Token** (starts with `xoxb-`) → `SLACK_BOT_TOKEN`

**How to get Channel ID:**

1. Open Slack, right-click the target channel
2. Click **View channel details**
3. Scroll to the bottom — the **Channel ID** is shown (e.g., `C0XXXXXXX`)
4. Use this as `SLACK_CHANNEL_ID` (global fallback channel)

### Application

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `PORT` | No | `8080` | HTTP server port |
| `MATCH_THRESHOLD` | No | `70` | Minimum match score (0-100) to trigger Slack notification |

### Filter

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `FILTER_KEYWORDS` | No | `履歷,應徵,resume,cv,apply,application` | Comma-separated keywords to identify resume emails |
| `FILTER_SENDERS` | No | _(empty)_ | Comma-separated sender addresses to filter (empty = allow all) |

---

## Jobs YAML (`config/jobs.yaml`)

This file defines two things:

1. **Slack channel routing** — map category names to Slack channel IDs
2. **Job descriptions** — job postings to match resumes against

### Slack Channel Routing

At the top level of `jobs.yaml`, define `slack_channels`:

```yaml
slack_channels:
  backend: "C0123BACKEND"
  frontend: "C0456FRONTEND"
  sre: "C0789SRE"
  security: "C0999SECURITY"
```

- **Key** = category name (you define this, e.g., `backend`, `frontend`, `sre`)
- **Value** = Slack channel ID (get it the same way as `SLACK_CHANNEL_ID` above)

You can add as many categories as needed. If a job's `category` matches a key here, its notifications will be sent to that channel. Otherwise, it falls back to `SLACK_CHANNEL_ID`.

### Job Definitions

Each job under `jobs:` has the following fields:

```yaml
jobs:
  - id: "86yd2"
    category: "backend"            # must match a key in slack_channels
    title: "Senior Backend Engineer (Golang)"
    company: "ACME Corp"
    skills:
      required: ["Go", "PostgreSQL", "Docker"]
    description: |
      Job description text...
```

| Field | Required | Description |
|-------|----------|-------------|
| `id` | Yes | Unique job identifier |
| `category` | No | Slack routing category (must match a key in `slack_channels`). If omitted, notifications fall back to `SLACK_CHANNEL_ID` |
| `title` | Yes | Job title |
| `skills.required` | Yes | List of required skills for matching |
| `description` | Yes | Full job description text |

### Routing Flow

```
MatchResult (job_id: "86yd2")
    → find job config → category: "backend"
    → find slack_channels["backend"] → "C0123BACKEND"
    → send to C0123BACKEND

MatchResult (job_id: "8ocve")
    → find job config → category: (empty)
    → no channel mapping found
    → fallback to SLACK_CHANNEL_ID
```

### Example: Adding a New Category

To add a "design" channel:

1. Create a channel in Slack, copy the Channel ID
2. Add to `slack_channels`:
   ```yaml
   slack_channels:
     backend: "C0123BACKEND"
     frontend: "C0456FRONTEND"
     sre: "C0789SRE"
     security: "C0999SECURITY"
     design: "C0DESIGN"          # new
   ```
3. Set `category: design` on relevant jobs:
   ```yaml
   - id: "86ycr"
     category: "design"
     title: "Product Designer"
   ```

---

## Data Persistence

The application stores the Gmail history ID in `data/history_id` to track which emails have been processed. This file **must be persisted across container restarts** — otherwise the service may miss emails or reprocess old ones.

- **Docker Compose:** The `matcher-data` named volume handles this automatically.
- **Manual Docker run:** Mount a volume to `/app/data`:
  ```bash
  -v matcher-data:/app/data
  ```

---

## Quick Start Checklist

- [ ] Copy `.env.example` to `config.env`
- [ ] Set up GCP project, enable Gmail API and Pub/Sub API
- [ ] Create Pub/Sub topic and grant Gmail publish permission
- [ ] Create OAuth2 credentials and save to `credentials/credentials.json`
- [ ] Generate OAuth2 token locally (requires browser) — produces `credentials/token.json`
- [ ] Get Anthropic API key (or Gemini API key)
- [ ] Create Slack app with `chat:write` and `chat:write.public` scopes
- [ ] Get Slack Bot Token and default Channel ID
- [ ] Create per-category Slack channels and add their IDs to `config/jobs.yaml` under `slack_channels`
- [ ] Set `category` on each job in `config/jobs.yaml`
- [ ] Set up domain with HTTPS and verify ownership in Google Search Console
- [ ] Create Pub/Sub push subscription pointing to `https://<YOUR_DOMAIN>/webhook/gmail`
- [ ] Ensure `data/` volume is persisted for history ID tracking
- [ ] Run `docker compose up -d` or `go run cmd/server/main.go`

> For full deployment instructions, see [docs/deployment-sop.md](deployment-sop.md).
