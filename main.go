package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

// NewsletterEmail holds extracted data from a newsletter email
type NewsletterEmail struct {
	From    string `json:"from"`
	Subject string `json:"subject"`
	Date    string `json:"date"`
	Snippet string `json:"snippet"`
	Body    string `json:"body"`
}

// Report is the final output written to disk
type Report struct {
	GeneratedAt string            `json:"generated_at"`
	TotalFound  int               `json:"total_found"`
	Newsletters []NewsletterEmail `json:"newsletters"`
}

func main() {
	sender := flag.String("sender", "", "Email address to fetch newsletters from (required)")
	flag.Parse()

	if *sender == "" {
		log.Fatal("Usage: go run main.go -sender=peter@golangweekly.com")
	}

	ctx := context.Background()

	credsFile, err := os.ReadFile("credentials.json")
	if err != nil {
		log.Fatalf("Unable to read credentials.json: %v\n\nGet it from: https://console.cloud.google.com/apis/credentials", err)
	}

	config, err := parseCredentials(credsFile)
	if err != nil {
		log.Fatalf("Unable to parse credentials.json: %v", err)
	}

	httpClient := oauthClient(ctx, config)

	svc, err := gmail.NewService(ctx, option.WithHTTPClient(httpClient))
	if err != nil {
		log.Fatalf("Unable to create Gmail service: %v", err)
	}

	fmt.Printf("🔍 Fetching all emails from %s...\n", *sender)

	newsletters, err := fetchFromSender(svc, *sender)
	if err != nil {
		log.Fatalf("Error fetching emails: %v", err)
	}

	report := Report{
		GeneratedAt: time.Now().Format(time.RFC1123),
		TotalFound:  len(newsletters),
		Newsletters: newsletters,
	}

	out, _ := json.MarshalIndent(report, "", "  ")
	if err := os.WriteFile("newsletter_report.json", out, 0644); err != nil {
		log.Fatalf("Error writing report: %v", err)
	}

	fmt.Printf("✅ Found %d newsletters. Report saved to newsletter_report.json\n", len(newsletters))
	fmt.Println("📋 Paste the file contents into Claude for a consolidated summary!")
}

// parseCredentials handles both the standard Desktop OAuth JSON format and
// the raw unwrapped format, giving a clear error if neither matches.
func parseCredentials(data []byte) (*oauth2.Config, error) {
	// First try the standard format (has "installed" or "web" wrapper key)
	config, err := google.ConfigFromJSON(data, gmail.GmailReadonlyScope)
	if err == nil {
		return config, nil
	}

	// Diagnose what we actually got so the user knows how to fix it
	var raw map[string]json.RawMessage
	if jsonErr := json.Unmarshal(data, &raw); jsonErr != nil {
		return nil, fmt.Errorf("credentials.json is not valid JSON: %w", jsonErr)
	}

	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}

	// Service account keys won't work here — OAuth desktop creds are required
	if _, isServiceAccount := raw["type"]; isServiceAccount {
		return nil, fmt.Errorf(
			"credentials.json looks like a Service Account key (found \"type\" field).\n\n" +
				"This script needs an OAuth 2.0 Desktop App credential instead.\n\n" +
				"Fix:\n" +
				"  1. Go to https://console.cloud.google.com/apis/credentials\n" +
				"  2. Click '+ Create Credentials' → 'OAuth client ID'\n" +
				"  3. Application type: Desktop app\n" +
				"  4. Download the JSON and replace your credentials.json\n",
		)
	}

	return nil, fmt.Errorf(
		"unrecognised credentials format (top-level keys: %v).\n\n"+
			"Expected a Desktop OAuth JSON with an \"installed\" key.\n\n"+
			"Fix:\n"+
			"  1. Go to https://console.cloud.google.com/apis/credentials\n"+
			"  2. Click '+ Create Credentials' → 'OAuth client ID'\n"+
			"  3. Application type: Desktop app\n"+
			"  4. Download the JSON and replace your credentials.json\n",
		keys,
	)
}

// fetchFromSender fetches ALL emails from a specific sender using pagination
func fetchFromSender(svc *gmail.Service, senderEmail string) ([]NewsletterEmail, error) {
	query := fmt.Sprintf("from:%s", senderEmail)
	fmt.Printf("📬 Gmail query: %s\n", query)

	var results []NewsletterEmail
	var pageToken string

	for {
		req := svc.Users.Messages.List("me").Q(query).MaxResults(500)
		if pageToken != "" {
			req = req.PageToken(pageToken)
		}

		resp, err := req.Do()
		if err != nil {
			return nil, fmt.Errorf("listing messages: %w", err)
		}
		if resp == nil || len(resp.Messages) == 0 {
			break
		}

		fmt.Printf("  → fetching batch of %d messages...\n", len(resp.Messages))
		for _, m := range resp.Messages {
			email, err := extractEmail(svc, m.Id)
			if err != nil {
				fmt.Fprintf(os.Stderr, "  ⚠ skipping message %s: %v\n", m.Id, err)
				continue
			}
			results = append(results, email)
		}

		if resp.NextPageToken == "" {
			break
		}
		pageToken = resp.NextPageToken
	}

	return results, nil
}

func extractEmail(svc *gmail.Service, id string) (NewsletterEmail, error) {
	msg, err := svc.Users.Messages.Get("me", id).Format("full").Do()
	if err != nil {
		return NewsletterEmail{}, err
	}

	email := NewsletterEmail{Snippet: msg.Snippet}

	for _, h := range msg.Payload.Headers {
		switch strings.ToLower(h.Name) {
		case "from":
			email.From = h.Value
		case "subject":
			email.Subject = h.Value
		case "date":
			email.Date = h.Value
		}
	}

	email.Body = extractTextBody(msg.Payload, 1500)
	return email, nil
}

func extractTextBody(part *gmail.MessagePart, maxLen int) string {
	if part == nil {
		return ""
	}
	if part.MimeType == "text/plain" && part.Body != nil && part.Body.Data != "" {
		decoded, err := base64.URLEncoding.DecodeString(part.Body.Data)
		if err == nil {
			text := strings.TrimSpace(string(decoded))
			if len(text) > maxLen {
				return text[:maxLen] + "..."
			}
			return text
		}
	}
	for _, sub := range part.Parts {
		if body := extractTextBody(sub, maxLen); body != "" {
			return body
		}
	}
	return ""
}

// --- OAuth2 plumbing ---

const tokenFile = "token.json"

func oauthClient(ctx context.Context, config *oauth2.Config) *http.Client {
	tok, err := loadToken(tokenFile)
	if err != nil {
		tok = tokenFromBrowser(config)
		saveToken(tokenFile, tok)
	}
	return config.Client(ctx, tok)
}

func loadToken(file string) (*oauth2.Token, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tok := &oauth2.Token{}
	return tok, json.NewDecoder(f).Decode(tok)
}

func tokenFromBrowser(config *oauth2.Config) *oauth2.Token {
	url := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
	fmt.Printf("🔐 Open this URL in your browser:\n\n%s\n\nPaste the auth code: ", url)

	var code string
	if _, err := fmt.Scan(&code); err != nil {
		log.Fatalf("Unable to read auth code: %v", err)
	}
	tok, err := config.Exchange(context.Background(), strings.TrimSpace(code))
	if err != nil {
		log.Fatalf("Token exchange failed: %v", err)
	}
	return tok
}

func saveToken(path string, tok *oauth2.Token) {
	f, err := os.Create(path)
	if err != nil {
		log.Fatalf("Unable to save token: %v", err)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(tok)
	fmt.Printf("💾 Token cached at %s\n", path)
}
