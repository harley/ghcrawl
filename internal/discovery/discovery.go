package discovery

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

type Result struct {
	Repo   string `json:"repo"`
	Source string `json:"source"`
}

func CurrentRepo(ctx context.Context) (Result, error) {
	if repo, err := fromGitRemote(ctx); err == nil && repo != "" {
		return Result{Repo: repo, Source: "git_remote"}, nil
	}
	if repo, err := fromGHRepoView(ctx); err == nil && repo != "" {
		return Result{Repo: repo, Source: "gh_repo_view"}, nil
	}
	return Result{}, fmt.Errorf("no GitHub repo discovered from current directory")
}

func ParseGitHubRepo(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	trimmed = strings.TrimSuffix(trimmed, ".git")
	switch {
	case strings.HasPrefix(trimmed, "git@github.com:"):
		trimmed = strings.TrimPrefix(trimmed, "git@github.com:")
	case strings.HasPrefix(trimmed, "ssh://git@github.com/"):
		trimmed = strings.TrimPrefix(trimmed, "ssh://git@github.com/")
	case strings.HasPrefix(trimmed, "https://github.com/"):
		trimmed = strings.TrimPrefix(trimmed, "https://github.com/")
	case strings.HasPrefix(trimmed, "http://github.com/"):
		trimmed = strings.TrimPrefix(trimmed, "http://github.com/")
	case strings.HasPrefix(trimmed, "github.com/"):
		trimmed = strings.TrimPrefix(trimmed, "github.com/")
	}
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("not a GitHub repo URL: %q", input)
	}
	return parts[0] + "/" + parts[1], nil
}

func fromGitRemote(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "remote", "get-url", "origin")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git remote get-url origin: %s", commandErr(err, stderr.String()))
	}
	return ParseGitHubRepo(stdout.String())
}

func fromGHRepoView(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "gh", "repo", "view", "--json", "nameWithOwner", "-q", ".nameWithOwner")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("gh repo view: %s", commandErr(err, stderr.String()))
	}
	repo := strings.TrimSpace(stdout.String())
	if repo == "" {
		return "", fmt.Errorf("gh repo view returned empty output")
	}
	return repo, nil
}

func commandErr(err error, stderr string) string {
	if trimmed := strings.TrimSpace(stderr); trimmed != "" {
		return trimmed
	}
	return err.Error()
}
