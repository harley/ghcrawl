package githubapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

type RepoRef struct {
	Owner    string
	Name     string
	FullName string
}

type Repo struct {
	FullName      string    `json:"full_name"`
	Private       bool      `json:"private"`
	DefaultBranch string    `json:"default_branch"`
	HTMLURL       string    `json:"html_url"`
	APIURL        string    `json:"api_url"`
	UpdatedAt     time.Time `json:"updated_at"`
	RawJSON       string    `json:"raw_json"`
}

type Issue struct {
	Number        int        `json:"number"`
	ID            int64      `json:"id"`
	NodeID        string     `json:"node_id"`
	Title         string     `json:"title"`
	Body          string     `json:"body"`
	State         string     `json:"state"`
	StateReason   string     `json:"state_reason"`
	AuthorLogin   string     `json:"author_login"`
	Assignees     []string   `json:"assignees"`
	Labels        []string   `json:"labels"`
	Milestone     string     `json:"milestone"`
	CommentsCount int        `json:"comments_count"`
	URL           string     `json:"url"`
	HTMLURL       string     `json:"html_url"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
	IsPullRequest bool       `json:"is_pull_request"`
	RawJSON       string     `json:"raw_json"`
}

type IssueComment struct {
	ID          int64     `json:"id"`
	IssueNumber int       `json:"issue_number"`
	AuthorLogin string    `json:"author_login"`
	Body        string    `json:"body"`
	URL         string    `json:"url"`
	HTMLURL     string    `json:"html_url"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	RawJSON     string    `json:"raw_json"`
}

type RateLimit struct {
	Limit     int       `json:"limit"`
	Remaining int       `json:"remaining"`
	Used      int       `json:"used"`
	ResetAt   time.Time `json:"reset_at"`
}

type IssueCreateInput struct {
	Title     string   `json:"title"`
	Body      string   `json:"body,omitempty"`
	Labels    []string `json:"labels,omitempty"`
	Assignees []string `json:"assignees,omitempty"`
}

type IssueEditInput struct {
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
	State string `json:"state,omitempty"`
}

func New(baseURL, token string) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.github.com"
	}
	return &Client{
		baseURL: baseURL,
		token:   strings.TrimSpace(token),
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

func ParseRepo(input string) (RepoRef, error) {
	trimmed := strings.TrimSpace(strings.TrimSuffix(input, ".git"))
	trimmed = strings.TrimPrefix(trimmed, "https://github.com/")
	trimmed = strings.TrimPrefix(trimmed, "github.com/")
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return RepoRef{}, fmt.Errorf("invalid repo %q, expected owner/repo", input)
	}
	return RepoRef{
		Owner:    parts[0],
		Name:     parts[1],
		FullName: parts[0] + "/" + parts[1],
	}, nil
}

func (c *Client) GetRateLimit(ctx context.Context) (RateLimit, error) {
	var payload struct {
		Resources struct {
			Core struct {
				Limit     int   `json:"limit"`
				Remaining int   `json:"remaining"`
				Used      int   `json:"used"`
				Reset     int64 `json:"reset"`
			} `json:"core"`
		} `json:"resources"`
	}
	if err := c.getJSON(ctx, "/rate_limit", nil, &payload); err != nil {
		return RateLimit{}, err
	}
	return RateLimit{
		Limit:     payload.Resources.Core.Limit,
		Remaining: payload.Resources.Core.Remaining,
		Used:      payload.Resources.Core.Used,
		ResetAt:   time.Unix(payload.Resources.Core.Reset, 0).UTC(),
	}, nil
}

func (c *Client) GetRepo(ctx context.Context, ref RepoRef) (Repo, error) {
	var payload repoREST
	if err := c.getJSON(ctx, "/repos/"+ref.Owner+"/"+ref.Name, nil, &payload); err != nil {
		return Repo{}, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return Repo{}, err
	}
	return Repo{
		FullName:      payload.FullName,
		Private:       payload.Private,
		DefaultBranch: payload.DefaultBranch,
		HTMLURL:       payload.HTMLURL,
		APIURL:        payload.URL,
		UpdatedAt:     payload.UpdatedAt.UTC(),
		RawJSON:       string(raw),
	}, nil
}

func (c *Client) GetIssue(ctx context.Context, ref RepoRef, number int) (Issue, error) {
	var payload issueREST
	path := fmt.Sprintf("/repos/%s/%s/issues/%d", ref.Owner, ref.Name, number)
	if err := c.getJSON(ctx, path, nil, &payload); err != nil {
		return Issue{}, err
	}
	return issueFromREST(payload)
}

func (c *Client) ListIssues(ctx context.Context, ref RepoRef, since *time.Time, pageSize int) ([]Issue, error) {
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 100
	}
	var out []Issue
	for page := 1; ; page++ {
		query := url.Values{}
		query.Set("state", "all")
		query.Set("sort", "updated")
		query.Set("direction", "asc")
		query.Set("per_page", strconv.Itoa(pageSize))
		query.Set("page", strconv.Itoa(page))
		if since != nil {
			query.Set("since", since.UTC().Format(time.RFC3339))
		}
		var payload []issueREST
		if err := c.getJSON(ctx, "/repos/"+ref.Owner+"/"+ref.Name+"/issues", query, &payload); err != nil {
			return nil, err
		}
		if len(payload) == 0 {
			break
		}
		for _, item := range payload {
			issue, err := issueFromREST(item)
			if err != nil {
				return nil, err
			}
			out = append(out, issue)
		}
		if len(payload) < pageSize {
			break
		}
	}
	return out, nil
}

func (c *Client) ListIssueComments(ctx context.Context, ref RepoRef, number int, pageSize int) ([]IssueComment, error) {
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 100
	}
	var out []IssueComment
	for page := 1; ; page++ {
		query := url.Values{}
		query.Set("sort", "updated")
		query.Set("direction", "asc")
		query.Set("per_page", strconv.Itoa(pageSize))
		query.Set("page", strconv.Itoa(page))
		var payload []issueCommentREST
		path := fmt.Sprintf("/repos/%s/%s/issues/%d/comments", ref.Owner, ref.Name, number)
		if err := c.getJSON(ctx, path, query, &payload); err != nil {
			return nil, err
		}
		if len(payload) == 0 {
			break
		}
		for _, item := range payload {
			raw, err := json.Marshal(item)
			if err != nil {
				return nil, err
			}
			out = append(out, IssueComment{
				ID:          item.ID,
				IssueNumber: number,
				AuthorLogin: item.User.Login,
				Body:        item.Body,
				URL:         item.URL,
				HTMLURL:     item.HTMLURL,
				CreatedAt:   item.CreatedAt.UTC(),
				UpdatedAt:   item.UpdatedAt.UTC(),
				RawJSON:     string(raw),
			})
		}
		if len(payload) < pageSize {
			break
		}
	}
	return out, nil
}

func (c *Client) CreateIssue(ctx context.Context, ref RepoRef, input IssueCreateInput) (Issue, error) {
	var payload issueREST
	path := fmt.Sprintf("/repos/%s/%s/issues", ref.Owner, ref.Name)
	if err := c.sendJSON(ctx, http.MethodPost, path, nil, input, &payload); err != nil {
		return Issue{}, err
	}
	return issueFromREST(payload)
}

func (c *Client) EditIssue(ctx context.Context, ref RepoRef, number int, input IssueEditInput) (Issue, error) {
	var payload issueREST
	path := fmt.Sprintf("/repos/%s/%s/issues/%d", ref.Owner, ref.Name, number)
	if err := c.sendJSON(ctx, http.MethodPatch, path, nil, input, &payload); err != nil {
		return Issue{}, err
	}
	return issueFromREST(payload)
}

func (c *Client) CreateIssueComment(ctx context.Context, ref RepoRef, number int, body string) (IssueComment, error) {
	var payload issueCommentREST
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/comments", ref.Owner, ref.Name, number)
	if err := c.sendJSON(ctx, http.MethodPost, path, nil, map[string]string{"body": body}, &payload); err != nil {
		return IssueComment{}, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return IssueComment{}, err
	}
	return IssueComment{
		ID:          payload.ID,
		IssueNumber: number,
		AuthorLogin: payload.User.Login,
		Body:        payload.Body,
		URL:         payload.URL,
		HTMLURL:     payload.HTMLURL,
		CreatedAt:   payload.CreatedAt.UTC(),
		UpdatedAt:   payload.UpdatedAt.UTC(),
		RawJSON:     string(raw),
	}, nil
}

func (c *Client) getJSON(ctx context.Context, path string, query url.Values, dst any) error {
	return c.sendJSON(ctx, http.MethodGet, path, query, nil, dst)
}

func (c *Client) sendJSON(ctx context.Context, method, path string, query url.Values, body any, dst any) error {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ghcrawl")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("github api %s: %s", resp.Status, strings.TrimSpace(string(respBody)))
	}
	if err := json.Unmarshal(respBody, dst); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func issueFromREST(item issueREST) (Issue, error) {
	raw, err := json.Marshal(item)
	if err != nil {
		return Issue{}, err
	}
	return Issue{
		Number:        item.Number,
		ID:            item.ID,
		NodeID:        item.NodeID,
		Title:         item.Title,
		Body:          item.Body,
		State:         item.State,
		StateReason:   item.StateReason,
		AuthorLogin:   item.User.Login,
		Assignees:     issueAssignees(item),
		Labels:        issueLabels(item),
		Milestone:     itemMilestone(item),
		CommentsCount: item.Comments,
		URL:           item.URL,
		HTMLURL:       item.HTMLURL,
		CreatedAt:     item.CreatedAt.UTC(),
		UpdatedAt:     item.UpdatedAt.UTC(),
		ClosedAt:      normalizeTime(item.ClosedAt),
		IsPullRequest: item.PullRequest.URL != "",
		RawJSON:       string(raw),
	}, nil
}

func normalizeTime(ts *time.Time) *time.Time {
	if ts == nil || ts.IsZero() {
		return nil
	}
	copy := ts.UTC()
	return &copy
}

func issueAssignees(item issueREST) []string {
	out := make([]string, 0, len(item.Assignees))
	for _, assignee := range item.Assignees {
		if assignee.Login == "" {
			continue
		}
		out = append(out, assignee.Login)
	}
	return out
}

func issueLabels(item issueREST) []string {
	out := make([]string, 0, len(item.Labels))
	for _, label := range item.Labels {
		if label.Name == "" {
			continue
		}
		out = append(out, label.Name)
	}
	return out
}

func itemMilestone(item issueREST) string {
	if item.Milestone == nil {
		return ""
	}
	return item.Milestone.Title
}

type repoREST struct {
	FullName      string    `json:"full_name"`
	Private       bool      `json:"private"`
	DefaultBranch string    `json:"default_branch"`
	HTMLURL       string    `json:"html_url"`
	URL           string    `json:"url"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type issueREST struct {
	ID          int64          `json:"id"`
	NodeID      string         `json:"node_id"`
	Number      int            `json:"number"`
	Title       string         `json:"title"`
	Body        string         `json:"body"`
	State       string         `json:"state"`
	StateReason string         `json:"state_reason"`
	User        userREST       `json:"user"`
	Assignees   []userREST     `json:"assignees"`
	Labels      []labelREST    `json:"labels"`
	Milestone   *milestoneREST `json:"milestone"`
	Comments    int            `json:"comments"`
	URL         string         `json:"url"`
	HTMLURL     string         `json:"html_url"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	ClosedAt    *time.Time     `json:"closed_at"`
	PullRequest struct {
		URL string `json:"url"`
	} `json:"pull_request"`
}

type userREST struct {
	Login string `json:"login"`
}

type labelREST struct {
	Name string `json:"name"`
}

type milestoneREST struct {
	Title string `json:"title"`
}

type issueCommentREST struct {
	ID        int64     `json:"id"`
	User      userREST  `json:"user"`
	Body      string    `json:"body"`
	URL       string    `json:"url"`
	HTMLURL   string    `json:"html_url"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
