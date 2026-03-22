package reviewer

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	ghclient "github.com/youruser/ai-codereviewer-go/internal/github"
	"github.com/youruser/ai-codereviewer-go/internal/groq"
)

// Config holds all reviewer configuration.
type Config struct {
	GroqAPIKey      string
	GroqModel       string
	GitHubToken     string
	Owner           string
	Repo            string
	PRNumber        int
	ExcludePatterns []string
}

// AIReviewComment is what we ask the model to return per file.
type AIReviewComment struct {
	LineNumber    int    `json:"lineNumber"`
	ReviewComment string `json:"reviewComment"`
}

// Run is the main entry point for a review run.
func Run(ctx context.Context, cfg Config) error {
	groqClient := groq.NewClient(cfg.GroqAPIKey, cfg.GroqModel)
	ghClient := ghclient.NewClient(ctx, cfg.GitHubToken, cfg.Owner, cfg.Repo, cfg.PRNumber)

	log.Printf("Using Groq model: %s", cfg.GroqModel)
	log.Printf("Fetching changed files for PR #%d in %s/%s...", cfg.PRNumber, cfg.Owner, cfg.Repo)

	files, err := ghClient.GetChangedFiles(ctx, cfg.ExcludePatterns)
	if err != nil {
		return fmt.Errorf("get changed files: %w", err)
	}
	log.Printf("Found %d file(s) to review.", len(files))

	commitID, err := ghClient.GetCommitID(ctx)
	if err != nil {
		return fmt.Errorf("get commit ID: %w", err)
	}

	var allComments []ghclient.ReviewComment

	for _, f := range files {
		log.Printf("Reviewing %s...", f.Filename)
		comments, err := reviewFile(ctx, groqClient, f)
		if err != nil {
			log.Printf("Warning: skipping %s: %v", f.Filename, err)
			continue
		}
		log.Printf("  -> %d comment(s) for %s", len(comments), f.Filename)
		allComments = append(allComments, comments...)
	}

	if len(allComments) == 0 {
		log.Println("No review comments to post — looks clean!")
		return nil
	}

	log.Printf("Posting %d comment(s) to PR...", len(allComments))
	if err := ghClient.PostReviewComments(ctx, commitID, allComments); err != nil {
		return fmt.Errorf("post review comments: %w", err)
	}

	log.Println("Review posted successfully!")
	return nil
}

// reviewFile sends a single file's diff to Groq and parses the response.
func reviewFile(ctx context.Context, client *groq.Client, f ghclient.File) ([]ghclient.ReviewComment, error) {
	systemPrompt := `You are an expert code reviewer. Your task is to review the provided git diff patch and give constructive, specific feedback.

Instructions:
- Review ONLY the added lines (lines starting with "+").
- Provide comments only where you find real issues: bugs, security problems, performance issues, or bad practices.
- Do NOT comment on style unless it causes a real problem.
- Respond ONLY with a valid JSON array. No prose, no markdown, no extra text.
- Each object in the array must have exactly two fields:
  "lineNumber": the line number in the diff (1-indexed, counting all lines including context lines),
  "reviewComment": your comment as a string.
- If there are no issues, return an empty array: []`

	userPrompt := fmt.Sprintf("Review this diff for file '%s':\n\n```diff\n%s\n```", f.Filename, f.Patch)

	messages := []groq.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}

	raw, err := client.Chat(ctx, messages)
	if err != nil {
		return nil, fmt.Errorf("groq chat: %w", err)
	}

	aiComments, err := parseAIResponse(raw)
	if err != nil {
		log.Printf("Warning: could not parse AI response for %s: %v\nRaw: %s", f.Filename, err, raw)
		return nil, nil
	}

	var comments []ghclient.ReviewComment
	for _, c := range aiComments {
		if strings.TrimSpace(c.ReviewComment) == "" {
			continue
		}
		comments = append(comments, ghclient.ReviewComment{
			Path:     f.Filename,
			Body:     c.ReviewComment,
			Position: c.LineNumber,
		})
	}

	return comments, nil
}

// parseAIResponse extracts the JSON array from the model response,
// tolerating markdown code fences the model might wrap it in.
func parseAIResponse(raw string) ([]AIReviewComment, error) {
	cleaned := raw

	if idx := strings.Index(cleaned, "```json"); idx != -1 {
		cleaned = cleaned[idx+7:]
	} else if idx := strings.Index(cleaned, "```"); idx != -1 {
		cleaned = cleaned[idx+3:]
	}
	if idx := strings.LastIndex(cleaned, "```"); idx != -1 {
		cleaned = cleaned[:idx]
	}

	start := strings.Index(cleaned, "[")
	end := strings.LastIndex(cleaned, "]")
	if start == -1 || end == -1 || end < start {
		return nil, fmt.Errorf("no JSON array found in response")
	}
	cleaned = cleaned[start : end+1]

	var comments []AIReviewComment
	if err := json.Unmarshal([]byte(cleaned), &comments); err != nil {
		return nil, fmt.Errorf("unmarshal: %w", err)
	}
	return comments, nil
}
