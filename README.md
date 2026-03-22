# ai-codereviewer-go

An automatic AI code reviewer that runs as a **webhook server** on your own machine.
Every time a PR is opened or updated across **any of your GitHub repos**, it automatically
reviews the diff using Groq (free) and posts inline comments — blocking the merge if issues are found.

---

## How it works

```
GitHub PR opened/updated
        ↓
GitHub sends webhook to your server
        ↓
Server calls Groq API with the diff
        ↓
Groq returns review comments as JSON
        ↓
Server posts inline comments on the PR
        ↓
PR is blocked until issues are resolved
```

---

## Setup — Step by Step

### Step 1 — Build the server binary

On your server:

```bash
git clone https://github.com/PotatoNoodIes/ai-code-reviewer
cd ai-code-reviewer
go mod tidy
go build -o ai-reviewer-server ./cmd/server
```

### Step 2 — Create your .env file

```bash
cp .env.example .env
nano .env
```

Fill in:
- `GROQ_API_KEY` — free at https://console.groq.com/keys
- `GITHUB_TOKEN` — GitHub token with pull-requests write + contents read
- `WEBHOOK_SECRET` — any random string you make up (e.g. run `openssl rand -hex 32`)

### Step 3 — Run the server

**Quick test (foreground):**
```bash
./ai-reviewer-server
# Should print: Webhook server listening on :8080
```

**As a permanent background service (systemd):**
```bash
# Edit the service file first — replace YOUR_LINUX_USER with your username
nano ai-codereviewer.service

sudo cp ai-codereviewer.service /etc/systemd/system/
sudo mkdir -p /opt/ai-codereviewer
sudo cp ai-reviewer-server .env /opt/ai-codereviewer/
sudo systemctl daemon-reload
sudo systemctl enable ai-codereviewer
sudo systemctl start ai-codereviewer

# Check it's running
sudo systemctl status ai-codereviewer
```

### Step 4 — Make sure port 8080 is open

```bash
# If using ufw firewall:
sudo ufw allow 8080
```

Verify from outside: `curl http://YOUR_SERVER_IP:8080/health` should return `ok`.

### Step 5 — Add the webhook on GitHub (once, covers ALL repos)

1. Go to **https://github.com/settings/hooks** (personal account)
   — or your org: `https://github.com/organizations/YOUR_ORG/settings/hooks`
2. Click **"Add webhook"**
3. Fill in:
   - **Payload URL:** `http://YOUR_SERVER_IP:8080/webhook`
   - **Content type:** `application/json`
   - **Secret:** the same value as `WEBHOOK_SECRET` in your `.env`
   - **Which events:** choose "Let me select individual events" → check **Pull requests**
4. Click **Add webhook**

That's it. Every PR you open from now on — in any repo — will be automatically reviewed.

---

## Configuration (.env)

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `GROQ_API_KEY` | ✅ | — | Groq API key |
| `GITHUB_TOKEN` | ✅ | — | GitHub token |
| `WEBHOOK_SECRET` | ✅ | — | Shared secret with GitHub |
| `GROQ_MODEL` | ❌ | `llama-3.3-70b-versatile` | Groq model |
| `EXCLUDE_PATTERNS` | ❌ | — | Comma-separated globs to skip |
| `PORT` | ❌ | `8080` | Port to listen on |

---

## Logs

```bash
# If running as systemd service:
sudo journalctl -u ai-codereviewer -f
```

## License

MIT
