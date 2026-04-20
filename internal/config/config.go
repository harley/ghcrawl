package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	defaultConfigPath = "~/.ghcrawl/config.toml"
	defaultDBPath     = "~/.ghcrawl/ghcrawl.db"
	defaultBaseURL    = "https://api.github.com"
)

type Config struct {
	Version int          `toml:"version"`
	DBPath  string       `toml:"db_path"`
	Repos   []string     `toml:"repos"`
	GitHub  GitHubConfig `toml:"github"`
	Sync    SyncConfig   `toml:"sync"`
}

type GitHubConfig struct {
	TokenSource string `toml:"token_source"`
	TokenEnv    string `toml:"token_env"`
	BaseURL     string `toml:"base_url"`
}

type SyncConfig struct {
	PageSize int `toml:"page_size"`
}

func Default() Config {
	return Config{
		Version: 1,
		DBPath:  defaultDBPath,
		Repos:   nil,
		GitHub: GitHubConfig{
			TokenSource: "auto",
			TokenEnv:    "GITHUB_TOKEN",
			BaseURL:     defaultBaseURL,
		},
		Sync: SyncConfig{
			PageSize: 100,
		},
	}
}

func ResolvePath(path string) string {
	if trimmed := strings.TrimSpace(path); trimmed != "" {
		return trimmed
	}
	if envPath := strings.TrimSpace(os.Getenv("GHCRAWL_CONFIG")); envPath != "" {
		return envPath
	}
	return defaultConfigPath
}

func ExpandPath(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", errors.New("path is empty")
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir: %w", err)
		}
		if trimmed == "~" {
			return home, nil
		}
		return filepath.Join(home, strings.TrimPrefix(trimmed, "~/")), nil
	}
	return trimmed, nil
}

func Load(path string) (Config, error) {
	resolved, err := ExpandPath(ResolvePath(path))
	if err != nil {
		return Config{}, err
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	return normalize(cfg), nil
}

func Save(path string, cfg Config) error {
	resolved, err := ExpandPath(ResolvePath(path))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
		return fmt.Errorf("mkdir config dir: %w", err)
	}
	encoded, err := toml.Marshal(normalize(cfg))
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := os.WriteFile(resolved, encoded, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

func Ensure(path string) (Config, string, bool, error) {
	resolved, err := ExpandPath(ResolvePath(path))
	if err != nil {
		return Config{}, "", false, err
	}
	if _, err := os.Stat(resolved); err == nil {
		cfg, loadErr := Load(resolved)
		return cfg, resolved, false, loadErr
	} else if !os.IsNotExist(err) {
		return Config{}, "", false, fmt.Errorf("stat config: %w", err)
	}
	cfg := Default()
	if err := Save(resolved, cfg); err != nil {
		return Config{}, "", false, err
	}
	return cfg, resolved, true, nil
}

func MergeRepos(cfg Config, repos []string) Config {
	merged := append([]string{}, cfg.Repos...)
	for _, repo := range repos {
		repo = strings.TrimSpace(repo)
		if repo == "" {
			continue
		}
		if !slices.Contains(merged, repo) {
			merged = append(merged, repo)
		}
	}
	cfg.Repos = merged
	return normalize(cfg)
}

func RemoveRepos(cfg Config, repos []string) Config {
	if len(repos) == 0 || len(cfg.Repos) == 0 {
		return normalize(cfg)
	}
	removeSet := map[string]struct{}{}
	for _, repo := range cleanRepos(repos) {
		removeSet[repo] = struct{}{}
	}
	filtered := make([]string, 0, len(cfg.Repos))
	for _, repo := range cfg.Repos {
		if _, ok := removeSet[repo]; ok {
			continue
		}
		filtered = append(filtered, repo)
	}
	cfg.Repos = filtered
	return normalize(cfg)
}

func ResolveRepos(cfg Config, overrides []string) []string {
	if len(overrides) == 0 {
		return append([]string{}, cfg.Repos...)
	}
	return normalize(Config{Repos: overrides}).Repos
}

func normalize(cfg Config) Config {
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	if strings.TrimSpace(cfg.DBPath) == "" {
		cfg.DBPath = defaultDBPath
	}
	if cfg.Sync.PageSize <= 0 || cfg.Sync.PageSize > 100 {
		cfg.Sync.PageSize = 100
	}
	cfg.GitHub.TokenSource = strings.TrimSpace(strings.ToLower(cfg.GitHub.TokenSource))
	switch cfg.GitHub.TokenSource {
	case "", "auto", "env", "gh", "none":
	default:
		cfg.GitHub.TokenSource = "auto"
	}
	if strings.TrimSpace(cfg.GitHub.TokenEnv) == "" {
		cfg.GitHub.TokenEnv = "GITHUB_TOKEN"
	}
	if strings.TrimSpace(cfg.GitHub.BaseURL) == "" {
		cfg.GitHub.BaseURL = defaultBaseURL
	}
	cfg.Repos = cleanRepos(cfg.Repos)
	return cfg
}

func cleanRepos(repos []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(repos))
	for _, repo := range repos {
		repo = strings.TrimSpace(repo)
		if repo == "" {
			continue
		}
		if _, ok := seen[repo]; ok {
			continue
		}
		seen[repo] = struct{}{}
		out = append(out, repo)
	}
	slices.Sort(out)
	return out
}
