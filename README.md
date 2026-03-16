# Gmail Newsletter Scanner

Scans your Gmail inbox for newsletters and exports them to a JSON file you can paste into Claude for a consolidated summary.

## Setup

### 1. Create a Google Cloud Project & Enable Gmail API

1. Go to https://console.cloud.google.com/
2. Create a new project (or select existing)
3. Enable the **Gmail API**: APIs & Services → Enable APIs → search "Gmail API" → Enable
4. Go to **APIs & Services → Credentials → Create Credentials → OAuth client ID**
5. Application type: **Desktop app**
6. Download the JSON file and save it as `credentials.json` in this directory

### 2. Configure OAuth Consent Screen

1. Go to **APIs & Services → OAuth consent screen**
2. Choose **External**, fill in app name + your email
3. Add scope: `https://www.googleapis.com/auth/gmail.readonly`
4. Add your Gmail address as a **test user**

### 3. Install dependencies & run

```bash
go mod tidy
go run main.go -sender=peter@golangweekly.com
```

The `-sender` flag is required and specifies the email address to fetch newsletters from.

On first run, it will open a browser URL for you to authorize. Paste the code back into the terminal. The token is cached in `token.json` for future runs.

### 4. Upload the report to Claude

After the script finishes, open `newsletter_report.json` and paste its contents into Claude with a prompt like:

> "Here are my recent newsletters as JSON. Please give me a consolidated summary — key topics, highlights per sender, and anything I shouldn't miss."

## Customization

- **Sender email**: Pass any sender address via the `-sender` flag at runtime
- **Body length**: Change the `1500` in `extractTextBody()` calls

## Files

| File | Purpose |
|------|---------|
| `main.go` | The scanner |
| `credentials.json` | Your OAuth credentials (**do not commit**) |
| `token.json` | Cached OAuth token (auto-created, **do not commit**) |
| `newsletter_report.json` | Output report |

## .gitignore

`credentials.json`, `token.json`, and `newsletter_report.json` are listed in `.gitignore` and should never be committed.