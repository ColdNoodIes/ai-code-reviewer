package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"github.com/youruser/ai-codereviewer-go/internal/groq"
	"github.com/youruser/ai-codereviewer-go/internal/reviewer"
)

func main() {
	godotenv.Load()

	port := envOr("PORT", "8080")
	webhookSecret := os.Getenv("WEBHOOK_SECRET")
	groqAPIKey := os.Getenv("GROQ_API_KEY")
	githubToken := os.Getenv("GITHUB_TOKEN")
	model := envOr("GROQ_MODEL", groq.DefaultModel)
	excludePatterns := parseExclude(os.Getenv("EXCLUDE_PATTERNS"))

	if groqAPIKey == "" {
		log.Fatal("GROQ_API_KEY is required")
	}
	if githubToken == "" {
		log.Fatal("GITHUB_TOKEN is required")
	}
	if webhookSecret == "" {
		log.Fatal("WEBHOOK_SECRET is required")
	}

	http.HandleFunc("/webhook", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}
		defer r.Body.Close()

		// Verify the request is genuinely from GitHub
		if !verifySignature(webhookSecret, r.Header.Get("X-Hub-Signature-256"), body) {
			log.Println("Warning: invalid webhook signature — ignoring request")
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}

		eventType := r.Header.Get("X-GitHub-Event")
		if eventType != "pull_request" {
			// Not a PR event, just acknowledge and move on
			w.WriteHeader(http.StatusOK)
			return
		}

		var event pullRequestEvent
		if err := json.Unmarshal(body, &event); err != nil {
			http.Error(w, "failed to parse event", http.StatusBadRequest)
			return
		}

		// Only review when a PR is opened or new commits are pushed
		if event.Action != "opened" && event.Action != "synchronize" {
			w.WriteHeader(http.StatusOK)
			return
		}

		log.Printf("PR #%d %s in %s — starting review...",
			event.PullRequest.Number, event.Action, event.Repository.FullName)

		// Run the review in the background so we can respond to GitHub immediately
		go func() {
			parts := strings.SplitN(event.Repository.FullName, "/", 2)
			if len(parts) != 2 {
				log.Printf("Error: unexpected repo format: %s", event.Repository.FullName)
				return
			}

			cfg := reviewer.Config{
				GroqAPIKey:      groqAPIKey,
				GroqModel:       model,
				GitHubToken:     githubToken,
				Owner:           parts[0],
				Repo:            parts[1],
				PRNumber:        event.PullRequest.Number,
				ExcludePatterns: excludePatterns,
			}

			if err := reviewer.Run(context.Background(), cfg); err != nil {
				log.Printf("Error reviewing PR #%d in %s: %v",
					event.PullRequest.Number, event.Repository.FullName, err)
			}
		}()

		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "review started")
	})

	// Health check endpoint — useful to verify the server is up
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})

	log.Printf("Webhook server listening on :%s", port)
	log.Printf("Groq model: %s", model)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

// pullRequestEvent is the GitHub webhook payload for pull_request events.
type pullRequestEvent struct {
	Action string `json:"action"`
	PullRequest struct {
		Number int `json:"number"`
	} `json:"pull_request"`
	Repository struct {
		FullName string `json:"full_name"` // "owner/repo"
	} `json:"repository"`
}

// verifySignature checks the HMAC-SHA256 signature GitHub sends with every webhook.
func verifySignature(secret, signature string, body []byte) bool {
	if secret == "" {
		return true // no secret configured, skip verification
	}
	if !strings.HasPrefix(signature, "sha256=") {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

func parseExclude(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// keep compiler happy if strconv is needed elsewhere
var _ = strconv.Itoa
