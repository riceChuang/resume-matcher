# Deployment SOP — Resume Matcher

SRE deployment guide. Choose your cloud provider (AWS or GCP) and follow the steps in order.

---

## Prerequisites

- GitHub account with access to the repo
- Google Cloud project (required for Gmail API + Pub/Sub, regardless of hosting provider)
- Slack workspace with admin permissions
- A machine with Go 1.25+, Docker, and `gcloud` CLI installed (for initial OAuth2 setup)

---

## Step 1: Fork the Repo

```bash
# Fork on GitHub, then clone your fork
git clone https://github.com/<YOUR_ORG>/resume-matcher.git
cd resume-matcher
```

---

## Step 2: Configure CI/CD — Docker Image Push

Edit `.github/workflows/autobuild.yml` — uncomment **one** of the two options:

### Option A: AWS ECR

1. Create an ECR repository:
   ```bash
   aws ecr create-repository --repository-name resume-matcher --region <REGION>
   ```
2. Add GitHub Secrets (repo Settings > Secrets and variables > Actions):
   | Secret | Value |
   |--------|-------|
   | `AWS_ACCESS_KEY_ID` | IAM user access key (with `AmazonEC2ContainerRegistryPowerUser` policy) |
   | `AWS_SECRET_ACCESS_KEY` | IAM user secret key |
   | `AWS_REGION` | e.g. `ap-northeast-1` |

3. Uncomment "Option A: AWS ECR" section in `autobuild.yml`

### Option B: GCP Artifact Registry

1. Create an Artifact Registry repository:
   ```bash
   gcloud artifacts repositories create resume-matcher \
     --repository-format=docker \
     --location=<REGION> \
     --project=<PROJECT_ID>
   ```
2. Create a service account and download JSON key:
   ```bash
   gcloud iam service-accounts create github-actions --display-name="GitHub Actions"
   gcloud artifacts repositories add-iam-policy-binding resume-matcher \
     --location=<REGION> \
     --member="serviceAccount:github-actions@<PROJECT_ID>.iam.gserviceaccount.com" \
     --role="roles/artifactregistry.writer"
   gcloud iam service-accounts keys create gcp-sa-key.json \
     --iam-account=github-actions@<PROJECT_ID>.iam.gserviceaccount.com
   ```
3. Add GitHub Secrets:
   | Secret | Value |
   |--------|-------|
   | `GCP_SA_KEY` | Content of `gcp-sa-key.json` |
   | `GCP_PROJECT_ID` | Your GCP project ID |
   | `GCP_REGION` | e.g. `asia-east1` |

4. Uncomment "Option B: GCP Artifact Registry" section in `autobuild.yml`

---

## Step 3: Configure Slack

### 3.1 Create Slack Bot

1. Go to https://api.slack.com/apps > **Create New App** > **From scratch**
2. Under **OAuth & Permissions**, add Bot Token Scopes:
   - `chat:write`
   - `chat:write.public`
3. **Install to Workspace**, copy the **Bot User OAuth Token** (`xoxb-...`)

### 3.2 Get Channel IDs

For each team (backend, frontend, sre, security, qa, etc.):
1. Right-click the Slack channel > **View channel details**
2. Scroll to bottom, copy the **Channel ID** (`C0XXXXXXX`)

### 3.3 Update `config/jobs.yaml`

Edit the `slack_channels` section with your actual channel IDs:

```yaml
slack_channels:
  backend: "C0XXXXXXX"     # Replace with your backend channel ID
  frontend: "C0XXXXXXX"    # Replace with your frontend channel ID
  sre: "C0XXXXXXX"         # Replace with your sre channel ID
  security: "C0XXXXXXX"    # Replace with your security channel ID
  qa: "C0XXXXXXX"          # Replace with your qa channel ID
```

---

## Step 4: Prepare Environment Variables

Copy the example and fill in values:

```bash
cp .env.example config.env
```

Edit `config.env`:

```bash
# --- Required ---
GCP_PROJECT_ID=<your-gcp-project-id>
ANTHROPIC_API_KEY=sk-ant-<your-key>        # or use GEMINI_API_KEY
SLACK_BOT_TOKEN=xoxb-<your-token>
SLACK_CHANNEL_ID=C0XXXXXXX                 # default fallback channel

# --- Optional ---
AI_PROVIDER=claude                          # or "gemini"
PORT=8080
MATCH_THRESHOLD=70
PUBSUB_TOPIC=gmail-notifications
FILTER_KEYWORDS=履歷,應徵,resume,cv,apply,application
```

See [docs/configuration.md](configuration.md) for full reference.

---

## Step 5: Google Cloud Setup (Gmail API + Pub/Sub)

> This step is required regardless of hosting provider (AWS or GCP).
> Gmail push notifications depend on Google Cloud Pub/Sub.

### 5.1 Enable APIs

```bash
gcloud services enable gmail.googleapis.com pubsub.googleapis.com \
  --project=<GCP_PROJECT_ID>
```

### 5.2 Gmail Authentication

Choose **one** of the two authentication modes:

#### Option A: OAuth2 (default)

Set `GMAIL_AUTH_MODE=oauth` (or leave unset) in `config.env`.

1. Go to [GCP Console > APIs & Services > Credentials](https://console.cloud.google.com/apis/credentials)
2. **Create Credentials** > **OAuth client ID** > **Desktop app**
3. Download JSON, save as `credentials/credentials.json`

### 5.3 Generate OAuth2 Token (one-time, requires browser)

> **IMPORTANT:** This step must be done on a machine with a browser.
> It cannot be done inside a Docker container or headless server.

```bash
# Use the standalone token generator (recommended)
make gentoken

# Or with custom paths
go run cmd/gentoken/main.go -credentials /path/to/credentials.json -token /path/to/token.json

# It will print a URL → open in browser → authorize → paste the code back
# This generates credentials/token.json
```

Copy both files to the deployment server:
```
credentials/
├── credentials.json   # OAuth2 client credentials
└── token.json         # OAuth2 refresh token (auto-generated)
```

#### Option B: Service Account (Google Workspace only)

Set `GMAIL_AUTH_MODE=service-account` in `config.env`. This mode requires no browser — ideal for headless servers and CI/CD.

1. Go to [GCP Console > IAM & Admin > Service Accounts](https://console.cloud.google.com/iam-admin/serviceaccounts)
2. Create a service account and enable **domain-wide delegation**
3. Download the JSON key, save as `credentials/service-account.json`
4. In [Google Workspace Admin Console > Security > API Controls > Domain-wide Delegation](https://admin.google.com/ac/owl/domainwidedelegation), add the service account's **Client ID** with scope: `https://mail.google.com/`
5. Set in `config.env`:
   ```bash
   GMAIL_AUTH_MODE=service-account
   GMAIL_CREDENTIAL_FILE=credentials/service-account.json
   GMAIL_USER_EMAIL=hr@yourcompany.com
   ```

Copy the key file to the deployment server:
```
credentials/
└── service-account.json   # Service account key with domain-wide delegation
```

### 5.4 Create Pub/Sub Topic & Subscription

```bash
# Create topic
gcloud pubsub topics create gmail-notifications --project=<GCP_PROJECT_ID>

# Grant Gmail publish permission
gcloud pubsub topics add-iam-policy-binding gmail-notifications \
  --project=<GCP_PROJECT_ID> \
  --member="serviceAccount:gmail-api-push@system.gserviceaccount.com" \
  --role="roles/pubsub.publisher"

# Create push subscription (do this AFTER you have the domain ready — see Step 6)
gcloud pubsub subscriptions create gmail-push-sub \
  --topic=gmail-notifications \
  --push-endpoint=https://<YOUR_DOMAIN>/webhook/gmail \
  --ack-deadline=30 \
  --project=<GCP_PROJECT_ID>
```

---

## Step 6: Prepare Domain & HTTPS

The Gmail Pub/Sub push subscription requires a **public HTTPS endpoint**.

### Webhook endpoint

```
https://<YOUR_DOMAIN>/webhook/gmail    (POST)
https://<YOUR_DOMAIN>/health           (GET, for health checks)
```

### AWS Example

- **ECS/EC2 + ALB:** Create an Application Load Balancer with ACM certificate
- **Route 53:** Point your domain to the ALB
- Security group: Allow inbound 443 (HTTPS) from `0.0.0.0/0`

### GCP Example

- **Cloud Run:** Deploy the image, it provides HTTPS automatically
- **GCE + Load Balancer:** Use Google-managed SSL certificate
- Or use Nginx reverse proxy + Let's Encrypt on a VM

### Verify domain ownership (Google)

For Pub/Sub push to work, Google requires domain verification:
1. Go to [Google Search Console](https://search.google.com/search-console)
2. Add and verify your domain
3. Add the verified domain owner to the GCP project's Pub/Sub settings

---

## Step 7: Deploy

### Option A: Docker Compose (VM-based)

```bash
# On the server
git clone https://github.com/<YOUR_ORG>/resume-matcher.git
cd resume-matcher

# Place config files
cp /path/to/config.env ./config.env
mkdir -p credentials
cp /path/to/credentials.json ./credentials/
cp /path/to/token.json ./credentials/

# Start
docker compose up -d

# Verify
curl https://<YOUR_DOMAIN>/health
# Expected: {"status":"ok"}
```

### Option B: Pull from Registry

```bash
# AWS ECR
docker pull <AWS_ACCOUNT_ID>.dkr.ecr.<REGION>.amazonaws.com/resume-matcher:latest

# GCP Artifact Registry
docker pull <REGION>-docker.pkg.dev/<PROJECT_ID>/resume-matcher/resume-matcher:latest
```

Then run with the necessary volume mounts and env file:
```bash
docker run -d \
  --name resume-matcher \
  -p 8080:8080 \
  --env-file config.env \
  -v $(pwd)/config:/app/config:ro \
  -v $(pwd)/credentials:/app/credentials:ro \
  -v matcher-data:/app/data \
  --restart unless-stopped \
  <IMAGE>:latest
```

---

## Step 8: Verify End-to-End

1. **Health check:**
   ```bash
   curl https://<YOUR_DOMAIN>/health
   ```

2. **Pub/Sub subscription:** Confirm the push subscription is active:
   ```bash
   gcloud pubsub subscriptions describe gmail-push-sub --project=<GCP_PROJECT_ID>
   ```

3. **Send a test email:** Send a resume email to the monitored Gmail account and check:
   - Server logs for webhook receipt
   - Slack channel for the match notification

---

## Checklist

- [ ] Fork repo
- [ ] Uncomment the correct CI/CD option in `autobuild.yml` (AWS ECR or GCP Artifact Registry)
- [ ] Add GitHub Secrets for CI/CD
- [ ] Create Slack bot and get bot token
- [ ] Update `config/jobs.yaml` with correct Slack channel IDs
- [ ] Prepare `config.env` with all required env vars
- [ ] Enable Gmail API and Pub/Sub API in GCP
- [ ] Create OAuth2 credentials and generate token (local machine with browser)
- [ ] Copy `credentials/` to deployment server
- [ ] Create Pub/Sub topic and grant Gmail publish permission
- [ ] Set up domain with HTTPS (SSL certificate)
- [ ] Verify domain ownership in Google Search Console
- [ ] Create Pub/Sub push subscription pointing to `https://<DOMAIN>/webhook/gmail`
- [ ] Deploy with Docker Compose or container service
- [ ] Verify health endpoint
- [ ] Send test email and confirm Slack notification

---

## Troubleshooting

| Symptom | Possible Cause | Fix |
|---------|---------------|-----|
| Webhook never receives messages | Pub/Sub subscription not created or wrong URL | Check `gcloud pubsub subscriptions describe` |
| Pub/Sub push returns 401/403 | Domain not verified in Google Search Console | Verify domain ownership |
| OAuth2 token expired | Token refresh failed | Re-run `go run cmd/server/main.go` locally to re-authorize, copy new `token.json` |
| Slack notification not sent | Wrong channel ID or bot not in channel | Verify channel ID, ensure bot has `chat:write.public` scope |
| Container crash loop | Missing env vars or credentials | Check `docker logs resume-matcher` |
| Missed emails after restart | `data/history_id` not persisted | Ensure `matcher-data` volume is mounted |
