package auth

import (
	"context"
	"os"
	"testing"

	"github.com/harley/ghcrawl/internal/config"
)

func TestResolveUsesEnvToken(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("TEST_GHCRAWL_TOKEN", "token-123")
	cfg := config.Default()
	cfg.GitHub.TokenSource = "env"
	cfg.GitHub.TokenEnv = "TEST_GHCRAWL_TOKEN"
	result, err := Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if result.Source != "TEST_GHCRAWL_TOKEN" {
		t.Fatalf("expected TEST_GHCRAWL_TOKEN source, got %q", result.Source)
	}
	if result.Token != "token-123" {
		t.Fatalf("unexpected token %q", result.Token)
	}
}

func TestResolveUnauthenticatedWhenAutoHasNoToken(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", "")
	t.Cleanup(func() { _ = os.Setenv("PATH", oldPath) })
	cfg := config.Default()
	cfg.GitHub.TokenSource = "auto"
	result, err := Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}
	if result.Source != "unauthenticated" {
		t.Fatalf("expected unauthenticated source, got %q", result.Source)
	}
	if result.Token != "" {
		t.Fatalf("expected empty token, got %q", result.Token)
	}
}
