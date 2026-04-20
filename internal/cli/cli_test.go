package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/harley/ghcrawl/internal/config"
)

func TestResolveIssueRepoSingleConfigured(t *testing.T) {
	r := &runtime{
		ctx: context.Background(),
		cfg: config.Config{Repos: []string{"steipete/discrawl"}},
	}
	repo, err := r.resolveIssueRepo("")
	if err != nil {
		t.Fatalf("resolveIssueRepo returned error: %v", err)
	}
	if repo != "steipete/discrawl" {
		t.Fatalf("unexpected repo %q", repo)
	}
}

func TestResolveIssueRepoExplicitWins(t *testing.T) {
	r := &runtime{
		ctx: context.Background(),
		cfg: config.Config{Repos: []string{"steipete/discrawl", "vincentkoc/slacrawl"}},
	}
	repo, err := r.resolveIssueRepo("vincentkoc/slacrawl")
	if err != nil {
		t.Fatalf("resolveIssueRepo returned error: %v", err)
	}
	if repo != "vincentkoc/slacrawl" {
		t.Fatalf("unexpected repo %q", repo)
	}
}

func TestResolveBodyInputFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "body.md")
	if err := os.WriteFile(path, []byte("hello from file"), 0o600); err != nil {
		t.Fatalf("WriteFile returned error: %v", err)
	}
	body, err := resolveBodyInput("", path, true)
	if err != nil {
		t.Fatalf("resolveBodyInput returned error: %v", err)
	}
	if body != "hello from file" {
		t.Fatalf("unexpected body %q", body)
	}
}

func TestResolveBodyInputRejectsDoubleInput(t *testing.T) {
	if _, err := resolveBodyInput("inline", "body.md", false); err == nil {
		t.Fatalf("expected resolveBodyInput to reject --body and --body-file together")
	}
}
