package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/youruser/ai-codereviewer-go/internal/groq"
	"github.com/youruser/ai-codereviewer-go/internal/reviewer"
)

func main() {
	if err := rootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func badCode() {
	password := "supersecret123"
	_ = password
}

func rootCmd() *cobra.Command {
	var (
		groqAPIKey  string
		model       string
		token       string
		owner       string
		repo        string
		prNumber    int
		excludeList string
	)

	cmd := &cobra.Command{
		Use:   "ai-reviewer",
		Short: "AI-powered GitHub PR code reviewer using Groq",
		Long: `ai-reviewer fetches a GitHub pull request diff, sends each changed file
to Groq (llama-3.3-70b-versatile by default) for review, and posts inline
review comments back to the PR.

Environment variable equivalents (override flags):
  GITHUB_TOKEN, GROQ_API_KEY, GROQ_MODEL,
  GITHUB_REPOSITORY (owner/repo), PR_NUMBER, EXCLUDE_PATTERNS`,
		RunE: func(cmd *cobra.Command, args []string) error {
			token = envOr("GITHUB_TOKEN", token)
			groqAPIKey = envOr("GROQ_API_KEY", groqAPIKey)
			model = envOr("GROQ_MODEL", model)
			excludeList = envOr("EXCLUDE_PATTERNS", excludeList)

			if ghRepo := os.Getenv("GITHUB_REPOSITORY"); ghRepo != "" && owner == "" {
				parts := strings.SplitN(ghRepo, "/", 2)
				if len(parts) == 2 {
					owner, repo = parts[0], parts[1]
				}
			}

			if prStr := os.Getenv("PR_NUMBER"); prStr != "" && prNumber == 0 {
				n, err := strconv.Atoi(prStr)
				if err != nil {
					return fmt.Errorf("invalid PR_NUMBER: %s", prStr)
				}
				prNumber = n
			}

			if token == "" {
				return fmt.Errorf("GitHub token is required (--token or GITHUB_TOKEN)")
			}
			if groqAPIKey == "" {
				return fmt.Errorf("Groq API key is required (--groq-api-key or GROQ_API_KEY)\nGet a free key at https://console.groq.com/keys")
			}
			if owner == "" || repo == "" {
				return fmt.Errorf("owner and repo are required (--owner/--repo or GITHUB_REPOSITORY)")
			}
			if prNumber == 0 {
				return fmt.Errorf("PR number is required (--pr or PR_NUMBER)")
			}

			if model == "" {
				model = groq.DefaultModel
			}

			var excludePatterns []string
			if excludeList != "" {
				for _, p := range strings.Split(excludeList, ",") {
					excludePatterns = append(excludePatterns, strings.TrimSpace(p))
				}
			}

			cfg := reviewer.Config{
				GroqAPIKey:      groqAPIKey,
				GroqModel:       model,
				GitHubToken:     token,
				Owner:           owner,
				Repo:            repo,
				PRNumber:        prNumber,
				ExcludePatterns: excludePatterns,
			}

			log.Printf("Starting AI code review with Groq / %s", model)
			return reviewer.Run(context.Background(), cfg)
		},
	}

	cmd.Flags().StringVar(&groqAPIKey, "groq-api-key", "", "Groq API key (get one free at https://console.groq.com/keys)")
	cmd.Flags().StringVar(&model, "model", groq.DefaultModel, "Groq model to use")
	cmd.Flags().StringVar(&token, "token", "", "GitHub personal access token")
	cmd.Flags().StringVar(&owner, "owner", "", "GitHub repository owner")
	cmd.Flags().StringVar(&repo, "repo", "", "GitHub repository name")
	cmd.Flags().IntVar(&prNumber, "pr", 0, "Pull request number")
	cmd.Flags().StringVar(&excludeList, "exclude", "", "Comma-separated glob patterns to exclude (e.g. **/*.json,**/*.md)")

	return cmd
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
