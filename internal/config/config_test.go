package config

import "testing"

func TestMergeReposDedupesAndSorts(t *testing.T) {
	cfg := Default()
	cfg.Repos = []string{"steipete/discrawl"}
	cfg = MergeRepos(cfg, []string{"vincentkoc/slacrawl", "steipete/discrawl", "  "})
	if len(cfg.Repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(cfg.Repos))
	}
	if cfg.Repos[0] != "steipete/discrawl" || cfg.Repos[1] != "vincentkoc/slacrawl" {
		t.Fatalf("unexpected repos: %#v", cfg.Repos)
	}
}

func TestResolveReposUsesOverrides(t *testing.T) {
	cfg := Default()
	cfg.Repos = []string{"steipete/discrawl"}
	repos := ResolveRepos(cfg, []string{"octo/repo"})
	if len(repos) != 1 || repos[0] != "octo/repo" {
		t.Fatalf("unexpected repos: %#v", repos)
	}
}

func TestRemoveReposRemovesMatches(t *testing.T) {
	cfg := Default()
	cfg.Repos = []string{"steipete/discrawl", "vincentkoc/slacrawl"}
	cfg = RemoveRepos(cfg, []string{"steipete/discrawl"})
	if len(cfg.Repos) != 1 || cfg.Repos[0] != "vincentkoc/slacrawl" {
		t.Fatalf("unexpected repos after remove: %#v", cfg.Repos)
	}
}
