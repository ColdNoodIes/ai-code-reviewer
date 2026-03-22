package github

import (
	"context"
	"fmt"
	"strings"

	gh "github.com/google/go-github/v60/github"
	"golang.org/x/oauth2"
)

type Client struct {
	client *gh.Client
	owner  string
	repo   string
	prNum  int
}

func NewClient(ctx context.Context, token, owner, repo string, prNum int) *Client {
	ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
	tc := oauth2.NewClient(ctx, ts)
	return &Client{
		client: gh.NewClient(tc),
		owner:  owner,
		repo:   repo,
		prNum:  prNum,
	}
}

type File struct {
	Filename string
	Patch    string
	SHA      string
}

func (c *Client) GetChangedFiles(ctx context.Context, excludePatterns []string) ([]File, error) {
	opts := &gh.ListOptions{PerPage: 100}
	var files []File

	for {
		ghFiles, resp, err := c.client.PullRequests.ListFiles(ctx, c.owner, c.repo, c.prNum, opts)
		if err != nil {
			return nil, fmt.Errorf("list PR files: %w", err)
		}

		for _, f := range ghFiles {
			if f.Patch == nil || *f.Patch == "" {
				continue
			}
			if isExcluded(f.GetFilename(), excludePatterns) {
				continue
			}
			files = append(files, File{
				Filename: f.GetFilename(),
				Patch:    f.GetPatch(),
				SHA:      f.GetSHA(),
			})
		}

		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	return files, nil
}

type ReviewComment struct {
	Path     string
	Body     string
	Position int
}

func (c *Client) GetCommitID(ctx context.Context) (string, error) {
	pr, _, err := c.client.PullRequests.Get(ctx, c.owner, c.repo, c.prNum)
	if err != nil {
		return "", fmt.Errorf("get PR: %w", err)
	}
	return pr.GetHead().GetSHA(), nil
}

func (c *Client) PostReviewComments(ctx context.Context, commitID string, comments []ReviewComment) error {
	if len(comments) == 0 {
		return nil
	}

	var ghComments []*gh.DraftReviewComment
	for _, c := range comments {
		pos := c.Position
		ghComments = append(ghComments, &gh.DraftReviewComment{
			Path:     gh.String(c.Path),
			Body:     gh.String(c.Body),
			Position: &pos,
		})
	}

	review := &gh.PullRequestReviewRequest{
		CommitID: gh.String(commitID),
		Event:    gh.String("REQUEST_CHANGES"),
		Comments: ghComments,
	}

	_, _, err := c.client.PullRequests.CreateReview(ctx, c.owner, c.repo, c.prNum, review)
	if err != nil {
		return fmt.Errorf("create review: %w", err)
	}
	return nil
}

func isExcluded(filename string, patterns []string) bool {
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		if matchGlob(pattern, filename) {
			return true
		}
	}
	return false
}

func matchGlob(pattern, name string) bool {
	pattern = strings.TrimPrefix(pattern, "**/")
	if strings.HasPrefix(pattern, "*.") {
		ext := strings.TrimPrefix(pattern, "*")
		return strings.HasSuffix(name, ext)
	}
	return pattern == name || strings.HasSuffix(name, "/"+pattern)
}
