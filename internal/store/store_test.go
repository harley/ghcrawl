package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSearchIssuesIndexesComments(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "ghcrawl.db")
	s, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open returned error: %v", err)
	}
	defer s.Close()

	now := time.Date(2026, 3, 15, 16, 0, 0, 0, time.UTC)
	if err := s.UpsertRepo(ctx, RepoRecord{
		FullName:      "steipete/discrawl",
		DefaultBranch: "main",
		HTMLURL:       "https://github.com/steipete/discrawl",
		APIURL:        "https://api.github.com/repos/steipete/discrawl",
		UpdatedAt:     now,
		RawJSON:       `{}`,
	}); err != nil {
		t.Fatalf("UpsertRepo returned error: %v", err)
	}
	if err := s.UpsertIssue(ctx, IssueRecord{
		RepoFullName:  "steipete/discrawl",
		Number:        15,
		ID:            15,
		Title:         "Using discrawl as memory augmentation",
		Body:          "SQLite archive for agent memory",
		State:         "open",
		AuthorLogin:   "codexGW",
		AssigneesJSON: "[]",
		LabelsJSON:    "[]",
		URL:           "https://api.github.com/repos/steipete/discrawl/issues/15",
		HTMLURL:       "https://github.com/steipete/discrawl/issues/15",
		CreatedAt:     now,
		UpdatedAt:     now,
		RawJSON:       `{}`,
	}); err != nil {
		t.Fatalf("UpsertIssue returned error: %v", err)
	}
	if err := s.ReplaceIssueComments(ctx, "steipete/discrawl", 15, []IssueCommentRecord{
		{
			RepoFullName: "steipete/discrawl",
			IssueNumber:  15,
			CommentID:    1,
			AuthorLogin:  "codexGW",
			Body:         "The distilled memory layer references source messages by ID.",
			URL:          "https://api.github.com/repos/steipete/discrawl/issues/comments/1",
			HTMLURL:      "https://github.com/steipete/discrawl/issues/15#issuecomment-1",
			CreatedAt:    now,
			UpdatedAt:    now,
			RawJSON:      `{}`,
		},
	}); err != nil {
		t.Fatalf("ReplaceIssueComments returned error: %v", err)
	}

	results, err := s.SearchIssues(ctx, "distilled memory", "steipete/discrawl", "all", 10)
	if err != nil {
		t.Fatalf("SearchIssues returned error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Number != 15 {
		t.Fatalf("expected issue 15, got %d", results[0].Number)
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected db file to exist: %v", err)
	}
}

func TestListIssuesFiltersAndReadOnlySQL(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, filepath.Join(dir, "ghcrawl.db"))
	if err != nil {
		t.Fatalf("Open returned error: %v", err)
	}
	defer s.Close()

	now := time.Date(2026, 3, 15, 16, 0, 0, 0, time.UTC)
	if err := s.UpsertIssue(ctx, IssueRecord{
		RepoFullName:  "steipete/discrawl",
		Number:        20,
		ID:            20,
		Title:         "Cloud database backends",
		Body:          "Support Turso and D1",
		State:         "open",
		AuthorLogin:   "ScuttleBot",
		AssigneesJSON: `["harley"]`,
		LabelsJSON:    `["feature"]`,
		CommentsCount: 0,
		HTMLURL:       "https://github.com/steipete/discrawl/issues/20",
		CreatedAt:     now,
		UpdatedAt:     now,
		RawJSON:       `{}`,
	}); err != nil {
		t.Fatalf("UpsertIssue returned error: %v", err)
	}

	rows, err := s.ListIssues(ctx, IssueFilter{
		Repo:     "steipete/discrawl",
		Assignee: "harley",
		Label:    "feature",
		Query:    "turso",
		Limit:    10,
	})
	if err != nil {
		t.Fatalf("ListIssues returned error: %v", err)
	}
	if len(rows) != 1 || rows[0].Number != 20 {
		t.Fatalf("unexpected filtered rows: %#v", rows)
	}

	sqlResult, err := s.QueryReadOnly(ctx, "select number, title from issues order by number")
	if err != nil {
		t.Fatalf("QueryReadOnly returned error: %v", err)
	}
	if sqlResult.Count != 1 {
		t.Fatalf("expected 1 sql row, got %d", sqlResult.Count)
	}
	if _, err := s.QueryReadOnly(ctx, "delete from issues"); err == nil {
		t.Fatalf("expected write query to fail")
	}
}
