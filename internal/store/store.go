package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const timeLayout = time.RFC3339Nano

type Store struct {
	db   *sql.DB
	path string
}

type RepoRecord struct {
	FullName      string
	Private       bool
	DefaultBranch string
	HTMLURL       string
	APIURL        string
	UpdatedAt     time.Time
	RawJSON       string
}

type IssueRecord struct {
	RepoFullName  string
	Number        int
	ID            int64
	NodeID        string
	Title         string
	Body          string
	State         string
	StateReason   string
	AuthorLogin   string
	AssigneesJSON string
	LabelsJSON    string
	Milestone     string
	CommentsCount int
	URL           string
	HTMLURL       string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	ClosedAt      *time.Time
	IsPullRequest bool
	RawJSON       string
}

type IssueCommentRecord struct {
	RepoFullName string
	IssueNumber  int
	CommentID    int64
	AuthorLogin  string
	Body         string
	URL          string
	HTMLURL      string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	RawJSON      string
}

type SyncState struct {
	ScopeKind          string     `json:"scope_kind"`
	ScopeID            string     `json:"scope_id"`
	LastIssueUpdatedAt *time.Time `json:"last_issue_updated_at,omitempty"`
	LastSyncAt         *time.Time `json:"last_sync_at,omitempty"`
}

type RepoStatus struct {
	Repo               string     `json:"repo"`
	IssueCount         int        `json:"issue_count"`
	CommentCount       int        `json:"comment_count"`
	LastIssueUpdatedAt *time.Time `json:"last_issue_updated_at,omitempty"`
	LastSyncAt         *time.Time `json:"last_sync_at,omitempty"`
}

type IssueFilter struct {
	Repo         string
	State        string
	Author       string
	Assignee     string
	Label        string
	Query        string
	UpdatedSince *time.Time
	Limit        int
}

type IssueRow struct {
	Repo        string    `json:"repo"`
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	State       string    `json:"state"`
	AuthorLogin string    `json:"author_login"`
	Labels      []string  `json:"labels"`
	Assignees   []string  `json:"assignees"`
	Comments    int       `json:"comments"`
	UpdatedAt   time.Time `json:"updated_at"`
	HTMLURL     string    `json:"html_url"`
}

type IssueDetail struct {
	Repo        string            `json:"repo"`
	Number      int               `json:"number"`
	Title       string            `json:"title"`
	State       string            `json:"state"`
	StateReason string            `json:"state_reason,omitempty"`
	AuthorLogin string            `json:"author_login"`
	Labels      []string          `json:"labels"`
	Assignees   []string          `json:"assignees"`
	Milestone   string            `json:"milestone,omitempty"`
	Body        string            `json:"body"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	ClosedAt    *time.Time        `json:"closed_at,omitempty"`
	HTMLURL     string            `json:"html_url"`
	Comments    []IssueCommentRow `json:"comments"`
}

type IssueCommentRow struct {
	ID          int64     `json:"id"`
	AuthorLogin string    `json:"author_login"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	HTMLURL     string    `json:"html_url"`
}

type SearchResult struct {
	Repo      string    `json:"repo"`
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updated_at"`
	HTMLURL   string    `json:"html_url"`
	Score     float64   `json:"score"`
}

type IssueSyncMeta struct {
	UpdatedAt     time.Time
	CommentsCount int
}

type SQLResult struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
	Count   int      `json:"count"`
}

func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("mkdir db dir: %w", err)
	}
	if err := ensureDBFile(path); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(path, 0o600)
	}
	s := &Store{db: db, path: path}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func ensureDBFile(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat db file: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil && !os.IsExist(err) {
		return fmt.Errorf("create db file: %w", err)
	}
	if file != nil {
		if closeErr := file.Close(); closeErr != nil {
			return fmt.Errorf("close db file: %w", closeErr)
		}
	}
	return nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	stmts := []string{
		`create table if not exists repos (
			full_name text primary key,
			private integer not null default 0,
			default_branch text not null default '',
			html_url text not null default '',
			api_url text not null default '',
			updated_at text not null,
			raw_json text not null
		);`,
		`create table if not exists issues (
			repo_full_name text not null,
			number integer not null,
			id integer not null,
			node_id text not null default '',
			title text not null,
			body text not null default '',
			state text not null,
			state_reason text not null default '',
			author_login text not null default '',
			assignees_json text not null default '[]',
			labels_json text not null default '[]',
			milestone text not null default '',
			comments_count integer not null default 0,
			url text not null default '',
			html_url text not null default '',
			created_at text not null,
			updated_at text not null,
			closed_at text,
			is_pull_request integer not null default 0,
			raw_json text not null,
			primary key (repo_full_name, number)
		);`,
		`create table if not exists issue_comments (
			repo_full_name text not null,
			issue_number integer not null,
			comment_id integer not null,
			author_login text not null default '',
			body text not null default '',
			url text not null default '',
			html_url text not null default '',
			created_at text not null,
			updated_at text not null,
			raw_json text not null,
			primary key (repo_full_name, comment_id)
		);`,
		`create table if not exists sync_state (
			scope_kind text not null,
			scope_id text not null,
			last_issue_updated_at text,
			last_sync_at text,
			primary key (scope_kind, scope_id)
		);`,
		`create virtual table if not exists issue_fts using fts5(
			repo_full_name unindexed,
			issue_number unindexed,
			title,
			body,
			comments
		);`,
		`create index if not exists idx_issues_repo_state_updated on issues(repo_full_name, state, updated_at desc);`,
		`create index if not exists idx_comments_repo_issue on issue_comments(repo_full_name, issue_number, updated_at asc);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

func (s *Store) UpsertRepo(ctx context.Context, rec RepoRecord) error {
	_, err := s.db.ExecContext(ctx, `
		insert into repos (full_name, private, default_branch, html_url, api_url, updated_at, raw_json)
		values (?, ?, ?, ?, ?, ?, ?)
		on conflict(full_name) do update set
			private = excluded.private,
			default_branch = excluded.default_branch,
			html_url = excluded.html_url,
			api_url = excluded.api_url,
			updated_at = excluded.updated_at,
			raw_json = excluded.raw_json
	`, rec.FullName, boolInt(rec.Private), rec.DefaultBranch, rec.HTMLURL, rec.APIURL, formatTime(rec.UpdatedAt), rec.RawJSON)
	return err
}

func (s *Store) UpsertIssue(ctx context.Context, rec IssueRecord) error {
	_, err := s.db.ExecContext(ctx, `
		insert into issues (
			repo_full_name, number, id, node_id, title, body, state, state_reason, author_login,
			assignees_json, labels_json, milestone, comments_count, url, html_url, created_at,
			updated_at, closed_at, is_pull_request, raw_json
		) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		on conflict(repo_full_name, number) do update set
			id = excluded.id,
			node_id = excluded.node_id,
			title = excluded.title,
			body = excluded.body,
			state = excluded.state,
			state_reason = excluded.state_reason,
			author_login = excluded.author_login,
			assignees_json = excluded.assignees_json,
			labels_json = excluded.labels_json,
			milestone = excluded.milestone,
			comments_count = excluded.comments_count,
			url = excluded.url,
			html_url = excluded.html_url,
			created_at = excluded.created_at,
			updated_at = excluded.updated_at,
			closed_at = excluded.closed_at,
			is_pull_request = excluded.is_pull_request,
			raw_json = excluded.raw_json
	`, rec.RepoFullName, rec.Number, rec.ID, rec.NodeID, rec.Title, rec.Body, rec.State, rec.StateReason, rec.AuthorLogin,
		rec.AssigneesJSON, rec.LabelsJSON, rec.Milestone, rec.CommentsCount, rec.URL, rec.HTMLURL, formatTime(rec.CreatedAt),
		formatTime(rec.UpdatedAt), nullableTime(rec.ClosedAt), boolInt(rec.IsPullRequest), rec.RawJSON)
	return err
}

func (s *Store) ReplaceIssueComments(ctx context.Context, repo string, issueNumber int, comments []IssueCommentRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `delete from issue_comments where repo_full_name = ? and issue_number = ?`, repo, issueNumber); err != nil {
		return err
	}
	for _, comment := range comments {
		if _, err := tx.ExecContext(ctx, `
			insert into issue_comments (
				repo_full_name, issue_number, comment_id, author_login, body, url, html_url, created_at, updated_at, raw_json
			) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, comment.RepoFullName, comment.IssueNumber, comment.CommentID, comment.AuthorLogin, comment.Body,
			comment.URL, comment.HTMLURL, formatTime(comment.CreatedAt), formatTime(comment.UpdatedAt), comment.RawJSON); err != nil {
			return err
		}
	}
	if err := refreshIssueDocumentTx(ctx, tx, repo, issueNumber); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetSyncState(ctx context.Context, scopeKind, scopeID string) (SyncState, error) {
	row := s.db.QueryRowContext(ctx, `
		select scope_kind, scope_id, last_issue_updated_at, last_sync_at
		from sync_state where scope_kind = ? and scope_id = ?
	`, scopeKind, scopeID)
	var state SyncState
	var lastIssueUpdated sql.NullString
	var lastSync sql.NullString
	err := row.Scan(&state.ScopeKind, &state.ScopeID, &lastIssueUpdated, &lastSync)
	if err == sql.ErrNoRows {
		return SyncState{ScopeKind: scopeKind, ScopeID: scopeID}, nil
	}
	if err != nil {
		return SyncState{}, err
	}
	if lastIssueUpdated.Valid {
		parsed, err := parseTime(lastIssueUpdated.String)
		if err != nil {
			return SyncState{}, err
		}
		state.LastIssueUpdatedAt = &parsed
	}
	if lastSync.Valid {
		parsed, err := parseTime(lastSync.String)
		if err != nil {
			return SyncState{}, err
		}
		state.LastSyncAt = &parsed
	}
	return state, nil
}

func (s *Store) PutSyncState(ctx context.Context, state SyncState) error {
	_, err := s.db.ExecContext(ctx, `
		insert into sync_state (scope_kind, scope_id, last_issue_updated_at, last_sync_at)
		values (?, ?, ?, ?)
		on conflict(scope_kind, scope_id) do update set
			last_issue_updated_at = excluded.last_issue_updated_at,
			last_sync_at = excluded.last_sync_at
	`, state.ScopeKind, state.ScopeID, nullableTime(state.LastIssueUpdatedAt), nullableTime(state.LastSyncAt))
	return err
}

func (s *Store) Status(ctx context.Context) ([]RepoStatus, error) {
	rows, err := s.db.QueryContext(ctx, `
		select
			r.full_name,
			coalesce((select count(*) from issues i where i.repo_full_name = r.full_name and i.is_pull_request = 0), 0) as issue_count,
			coalesce((select count(*) from issue_comments c where c.repo_full_name = r.full_name), 0) as comment_count,
			ss.last_issue_updated_at,
			ss.last_sync_at
		from repos r
		left join sync_state ss on ss.scope_kind = 'repo' and ss.scope_id = r.full_name
		order by r.full_name asc
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RepoStatus
	for rows.Next() {
		var row RepoStatus
		var lastIssueUpdated sql.NullString
		var lastSync sql.NullString
		if err := rows.Scan(&row.Repo, &row.IssueCount, &row.CommentCount, &lastIssueUpdated, &lastSync); err != nil {
			return nil, err
		}
		if lastIssueUpdated.Valid {
			parsed, err := parseTime(lastIssueUpdated.String)
			if err != nil {
				return nil, err
			}
			row.LastIssueUpdatedAt = &parsed
		}
		if lastSync.Valid {
			parsed, err := parseTime(lastSync.String)
			if err != nil {
				return nil, err
			}
			row.LastSyncAt = &parsed
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) ListIssues(ctx context.Context, filter IssueFilter) ([]IssueRow, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	query := `
		select repo_full_name, number, title, state, author_login, labels_json, assignees_json, comments_count, updated_at, html_url
		from issues
		where is_pull_request = 0
	`
	args := []any{}
	if strings.TrimSpace(filter.Repo) != "" {
		query += ` and repo_full_name = ?`
		args = append(args, filter.Repo)
	}
	if trimmed := strings.TrimSpace(strings.ToLower(filter.State)); trimmed != "" && trimmed != "all" {
		query += ` and lower(state) = ?`
		args = append(args, trimmed)
	}
	if trimmed := strings.TrimSpace(filter.Author); trimmed != "" {
		query += ` and lower(author_login) = lower(?)`
		args = append(args, trimmed)
	}
	if trimmed := strings.TrimSpace(filter.Assignee); trimmed != "" {
		query += ` and exists (
			select 1 from json_each(issues.assignees_json)
			where lower(json_each.value) = lower(?)
		)`
		args = append(args, trimmed)
	}
	if trimmed := strings.TrimSpace(filter.Label); trimmed != "" {
		query += ` and exists (
			select 1 from json_each(issues.labels_json)
			where lower(json_each.value) = lower(?)
		)`
		args = append(args, trimmed)
	}
	if trimmed := strings.TrimSpace(filter.Query); trimmed != "" {
		query += ` and (lower(title) like lower(?) or lower(body) like lower(?))`
		like := "%" + trimmed + "%"
		args = append(args, like, like)
	}
	if filter.UpdatedSince != nil {
		query += ` and updated_at >= ?`
		args = append(args, formatTime(filter.UpdatedSince.UTC()))
	}
	query += ` order by updated_at desc limit ?`
	args = append(args, filter.Limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IssueRow
	for rows.Next() {
		var row IssueRow
		var labelsJSON string
		var assigneesJSON string
		var updated string
		if err := rows.Scan(&row.Repo, &row.Number, &row.Title, &row.State, &row.AuthorLogin, &labelsJSON, &assigneesJSON, &row.Comments, &updated, &row.HTMLURL); err != nil {
			return nil, err
		}
		row.Labels = decodeStringSlice(labelsJSON)
		row.Assignees = decodeStringSlice(assigneesJSON)
		row.UpdatedAt, err = parseTime(updated)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) GetIssueSyncMeta(ctx context.Context, repo string, number int) (IssueSyncMeta, bool, error) {
	row := s.db.QueryRowContext(ctx, `
		select updated_at, comments_count
		from issues
		where repo_full_name = ? and number = ? and is_pull_request = 0
	`, repo, number)
	var updatedAt string
	var meta IssueSyncMeta
	if err := row.Scan(&updatedAt, &meta.CommentsCount); err != nil {
		if err == sql.ErrNoRows {
			return IssueSyncMeta{}, false, nil
		}
		return IssueSyncMeta{}, false, err
	}
	parsed, err := parseTime(updatedAt)
	if err != nil {
		return IssueSyncMeta{}, false, err
	}
	meta.UpdatedAt = parsed
	return meta, true, nil
}

func (s *Store) GetIssue(ctx context.Context, repo string, number int) (IssueDetail, error) {
	var detail IssueDetail
	var labelsJSON string
	var assigneesJSON string
	var created string
	var updated string
	var closed sql.NullString
	row := s.db.QueryRowContext(ctx, `
		select repo_full_name, number, title, state, state_reason, author_login, labels_json, assignees_json,
			milestone, body, created_at, updated_at, closed_at, html_url
		from issues
		where repo_full_name = ? and number = ? and is_pull_request = 0
	`, repo, number)
	if err := row.Scan(&detail.Repo, &detail.Number, &detail.Title, &detail.State, &detail.StateReason, &detail.AuthorLogin,
		&labelsJSON, &assigneesJSON, &detail.Milestone, &detail.Body, &created, &updated, &closed, &detail.HTMLURL); err != nil {
		return IssueDetail{}, err
	}
	var err error
	detail.Labels = decodeStringSlice(labelsJSON)
	detail.Assignees = decodeStringSlice(assigneesJSON)
	detail.CreatedAt, err = parseTime(created)
	if err != nil {
		return IssueDetail{}, err
	}
	detail.UpdatedAt, err = parseTime(updated)
	if err != nil {
		return IssueDetail{}, err
	}
	if closed.Valid {
		parsed, err := parseTime(closed.String)
		if err != nil {
			return IssueDetail{}, err
		}
		detail.ClosedAt = &parsed
	}
	commentRows, err := s.db.QueryContext(ctx, `
		select comment_id, author_login, body, created_at, updated_at, html_url
		from issue_comments
		where repo_full_name = ? and issue_number = ?
		order by created_at asc
	`, repo, number)
	if err != nil {
		return IssueDetail{}, err
	}
	defer commentRows.Close()
	for commentRows.Next() {
		var comment IssueCommentRow
		var createdAt string
		var updatedAt string
		if err := commentRows.Scan(&comment.ID, &comment.AuthorLogin, &comment.Body, &createdAt, &updatedAt, &comment.HTMLURL); err != nil {
			return IssueDetail{}, err
		}
		comment.CreatedAt, err = parseTime(createdAt)
		if err != nil {
			return IssueDetail{}, err
		}
		comment.UpdatedAt, err = parseTime(updatedAt)
		if err != nil {
			return IssueDetail{}, err
		}
		detail.Comments = append(detail.Comments, comment)
	}
	return detail, commentRows.Err()
}

func (s *Store) SearchIssues(ctx context.Context, query, repo, state string, limit int) ([]SearchResult, error) {
	if limit <= 0 {
		limit = 20
	}
	sqlQuery := `
		select i.repo_full_name, i.number, i.title, i.state, i.updated_at, i.html_url, bm25(issue_fts) as score
		from issue_fts
		join issues i on i.repo_full_name = issue_fts.repo_full_name and i.number = issue_fts.issue_number
		where issue_fts match ?
	`
	args := []any{query}
	if strings.TrimSpace(repo) != "" {
		sqlQuery += ` and i.repo_full_name = ?`
		args = append(args, repo)
	}
	if trimmed := strings.TrimSpace(strings.ToLower(state)); trimmed != "" && trimmed != "all" {
		sqlQuery += ` and lower(i.state) = ?`
		args = append(args, trimmed)
	}
	sqlQuery += ` order by score asc, i.updated_at desc limit ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SearchResult
	for rows.Next() {
		var row SearchResult
		var updated string
		if err := rows.Scan(&row.Repo, &row.Number, &row.Title, &row.State, &updated, &row.HTMLURL, &row.Score); err != nil {
			return nil, err
		}
		row.UpdatedAt, err = parseTime(updated)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) QueryReadOnly(ctx context.Context, stmt string) (SQLResult, error) {
	stmt = strings.TrimSpace(stmt)
	if err := validateReadOnlySQL(stmt); err != nil {
		return SQLResult{}, err
	}
	rows, err := s.db.QueryContext(ctx, stmt)
	if err != nil {
		return SQLResult{}, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return SQLResult{}, err
	}
	result := SQLResult{Columns: columns}
	for rows.Next() {
		values := make([]any, len(columns))
		scanTargets := make([]any, len(columns))
		for i := range values {
			scanTargets[i] = &values[i]
		}
		if err := rows.Scan(scanTargets...); err != nil {
			return SQLResult{}, err
		}
		result.Rows = append(result.Rows, normalizeSQLRow(values))
	}
	result.Count = len(result.Rows)
	return result, rows.Err()
}

func refreshIssueDocumentTx(ctx context.Context, tx *sql.Tx, repo string, issueNumber int) error {
	var title string
	var body string
	if err := tx.QueryRowContext(ctx, `
		select title, body from issues where repo_full_name = ? and number = ? and is_pull_request = 0
	`, repo, issueNumber).Scan(&title, &body); err != nil {
		return err
	}
	commentRows, err := tx.QueryContext(ctx, `
		select body from issue_comments where repo_full_name = ? and issue_number = ? order by created_at asc
	`, repo, issueNumber)
	if err != nil {
		return err
	}
	defer commentRows.Close()
	commentBodies := make([]string, 0)
	for commentRows.Next() {
		var comment string
		if err := commentRows.Scan(&comment); err != nil {
			return err
		}
		if strings.TrimSpace(comment) != "" {
			commentBodies = append(commentBodies, comment)
		}
	}
	if err := commentRows.Err(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `delete from issue_fts where repo_full_name = ? and issue_number = ?`, repo, issueNumber); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		insert into issue_fts (repo_full_name, issue_number, title, body, comments)
		values (?, ?, ?, ?, ?)
	`, repo, issueNumber, title, body, strings.Join(commentBodies, "\n\n"))
	return err
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

func nullableTime(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.UTC().Format(timeLayout)
}

func parseTime(value string) (time.Time, error) {
	return time.Parse(timeLayout, value)
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func decodeStringSlice(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return nil
	}
	return out
}

func validateReadOnlySQL(stmt string) error {
	if stmt == "" {
		return fmt.Errorf("sql statement is empty")
	}
	lowered := strings.ToLower(strings.TrimSpace(stmt))
	for _, prefix := range []string{"select", "with", "pragma", "explain"} {
		if strings.HasPrefix(lowered, prefix) {
			if strings.Contains(lowered, ";") {
				return fmt.Errorf("multiple sql statements are not allowed")
			}
			return nil
		}
	}
	return fmt.Errorf("only read-only select/with/pragma/explain statements are allowed")
}

func normalizeSQLRow(values []any) []any {
	out := make([]any, len(values))
	for i, value := range values {
		switch typed := value.(type) {
		case []byte:
			out[i] = string(typed)
		default:
			out[i] = typed
		}
	}
	return out
}
