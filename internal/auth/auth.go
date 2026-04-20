package auth

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/harley/ghcrawl/internal/config"
)

type Result struct {
	Token  string `json:"token,omitempty"`
	Source string `json:"source"`
}

func Resolve(ctx context.Context, cfg config.Config) (Result, error) {
	source := cfg.GitHub.TokenSource
	if source == "" {
		source = "auto"
	}
	if source == "none" {
		return Result{Source: "unauthenticated"}, nil
	}
	if token, env := envToken(cfg.GitHub.TokenEnv); token != "" {
		return Result{Token: token, Source: env}, nil
	}
	if source == "env" {
		return Result{}, fmt.Errorf("missing token in %s or GH_TOKEN", cfg.GitHub.TokenEnv)
	}
	if source == "gh" || source == "auto" {
		token, err := ghAuthToken(ctx)
		if err == nil && token != "" {
			return Result{Token: token, Source: "gh"}, nil
		}
		if source == "gh" {
			if err != nil {
				return Result{}, err
			}
			return Result{}, fmt.Errorf("gh auth token returned empty output")
		}
	}
	return Result{Source: "unauthenticated"}, nil
}

func envToken(primary string) (string, string) {
	keys := []string{strings.TrimSpace(primary), "GH_TOKEN", "GITHUB_TOKEN"}
	seen := map[string]struct{}{}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if token := strings.TrimSpace(os.Getenv(key)); token != "" {
			return token, key
		}
	}
	return "", ""
}

func ghAuthToken(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "gh", "auth", "token")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("gh auth token: %s", msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}
