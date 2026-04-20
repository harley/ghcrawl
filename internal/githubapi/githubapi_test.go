package githubapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseRepo(t *testing.T) {
	cases := map[string]string{
		"steipete/discrawl":                    "steipete/discrawl",
		"https://github.com/steipete/discrawl": "steipete/discrawl",
		"github.com/steipete/discrawl.git":     "steipete/discrawl",
	}
	for input, expected := range cases {
		ref, err := ParseRepo(input)
		if err != nil {
			t.Fatalf("ParseRepo(%q) returned error: %v", input, err)
		}
		if ref.FullName != expected {
			t.Fatalf("ParseRepo(%q) full name = %q, want %q", input, ref.FullName, expected)
		}
	}
}

func TestCreateEditIssueAndComment(t *testing.T) {
	var seenAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/steipete/discrawl/issues":
			_, _ = w.Write([]byte(`{"id":1,"node_id":"N1","number":21,"title":"new issue","body":"body","state":"open","user":{"login":"harley"},"assignees":[],"labels":[],"comments":0,"url":"u","html_url":"h","created_at":"2026-03-16T00:00:00Z","updated_at":"2026-03-16T00:00:00Z","closed_at":null}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/steipete/discrawl/issues/21":
			_, _ = w.Write([]byte(`{"id":1,"node_id":"N1","number":21,"title":"edited issue","body":"edited","state":"closed","user":{"login":"harley"},"assignees":[],"labels":[],"comments":0,"url":"u","html_url":"h","created_at":"2026-03-16T00:00:00Z","updated_at":"2026-03-16T01:00:00Z","closed_at":"2026-03-16T01:00:00Z"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/steipete/discrawl/issues/21/comments":
			_, _ = w.Write([]byte(`{"id":11,"body":"hello","user":{"login":"harley"},"url":"u","html_url":"h","created_at":"2026-03-16T02:00:00Z","updated_at":"2026-03-16T02:00:00Z"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(server.URL, "token-123")
	ref := RepoRef{Owner: "steipete", Name: "discrawl", FullName: "steipete/discrawl"}

	created, err := client.CreateIssue(context.Background(), ref, IssueCreateInput{Title: "new issue", Body: "body"})
	if err != nil {
		t.Fatalf("CreateIssue returned error: %v", err)
	}
	if created.Number != 21 || created.Title != "new issue" {
		t.Fatalf("unexpected created issue: %#v", created)
	}

	edited, err := client.EditIssue(context.Background(), ref, 21, IssueEditInput{Title: "edited issue", State: "closed"})
	if err != nil {
		t.Fatalf("EditIssue returned error: %v", err)
	}
	if edited.State != "closed" || edited.Title != "edited issue" {
		t.Fatalf("unexpected edited issue: %#v", edited)
	}

	comment, err := client.CreateIssueComment(context.Background(), ref, 21, "hello")
	if err != nil {
		t.Fatalf("CreateIssueComment returned error: %v", err)
	}
	if comment.ID != 11 || comment.Body != "hello" {
		t.Fatalf("unexpected comment: %#v", comment)
	}
	if seenAuth != "Bearer token-123" {
		t.Fatalf("expected auth header to be sent, got %q", seenAuth)
	}
}
