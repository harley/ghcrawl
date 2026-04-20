package syncer

import (
	"context"
	"encoding/json"
	"time"

	"github.com/harley/ghcrawl/internal/githubapi"
	"github.com/harley/ghcrawl/internal/store"
)

type Syncer struct {
	client   *githubapi.Client
	store    *store.Store
	pageSize int
}

type Options struct {
	Repos []string
	Full  bool
}

type Stats struct {
	ReposSynced    int       `json:"repos_synced"`
	IssuesSeen     int       `json:"issues_seen"`
	IssuesSynced   int       `json:"issues_synced"`
	IssuesSkipped  int       `json:"issues_skipped"`
	CommentsSynced int       `json:"comments_synced"`
	CommentFetches int       `json:"comment_fetches"`
	LastRepo       string    `json:"last_repo,omitempty"`
	LastIssue      *int      `json:"last_issue,omitempty"`
	StartedAt      time.Time `json:"started_at"`
	FinishedAt     time.Time `json:"finished_at"`
}

func New(client *githubapi.Client, s *store.Store, pageSize int) *Syncer {
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 100
	}
	return &Syncer{
		client:   client,
		store:    s,
		pageSize: pageSize,
	}
}

func (s *Syncer) Sync(ctx context.Context, opts Options) (Stats, error) {
	stats := Stats{StartedAt: time.Now().UTC()}
	for _, repoName := range opts.Repos {
		ref, err := githubapi.ParseRepo(repoName)
		if err != nil {
			return stats, err
		}
		repo, err := s.client.GetRepo(ctx, ref)
		if err != nil {
			return stats, err
		}
		if err := s.store.UpsertRepo(ctx, store.RepoRecord{
			FullName:      repo.FullName,
			Private:       repo.Private,
			DefaultBranch: repo.DefaultBranch,
			HTMLURL:       repo.HTMLURL,
			APIURL:        repo.APIURL,
			UpdatedAt:     repo.UpdatedAt,
			RawJSON:       repo.RawJSON,
		}); err != nil {
			return stats, err
		}
		state, err := s.store.GetSyncState(ctx, "repo", ref.FullName)
		if err != nil {
			return stats, err
		}
		var since *time.Time
		if !opts.Full && state.LastIssueUpdatedAt != nil {
			copy := state.LastIssueUpdatedAt.Add(-1 * time.Second)
			since = &copy
		}
		issues, err := s.client.ListIssues(ctx, ref, since, s.pageSize)
		if err != nil {
			return stats, err
		}
		var latest *time.Time
		for _, issue := range issues {
			if issue.IsPullRequest {
				continue
			}
			stats.IssuesSeen++
			stats.LastRepo = ref.FullName
			lastIssue := issue.Number
			stats.LastIssue = &lastIssue
			meta, found, err := s.store.GetIssueSyncMeta(ctx, ref.FullName, issue.Number)
			if err != nil {
				return stats, err
			}
			unchanged := found && meta.CommentsCount == issue.CommentsCount && meta.UpdatedAt.Equal(issue.UpdatedAt)
			if unchanged {
				stats.IssuesSkipped++
				if latest == nil || issue.UpdatedAt.After(*latest) {
					copy := issue.UpdatedAt
					latest = &copy
				}
				continue
			}
			assigneesJSON, err := json.Marshal(issue.Assignees)
			if err != nil {
				return stats, err
			}
			labelsJSON, err := json.Marshal(issue.Labels)
			if err != nil {
				return stats, err
			}
			if err := s.store.UpsertIssue(ctx, store.IssueRecord{
				RepoFullName:  ref.FullName,
				Number:        issue.Number,
				ID:            issue.ID,
				NodeID:        issue.NodeID,
				Title:         issue.Title,
				Body:          issue.Body,
				State:         issue.State,
				StateReason:   issue.StateReason,
				AuthorLogin:   issue.AuthorLogin,
				AssigneesJSON: string(assigneesJSON),
				LabelsJSON:    string(labelsJSON),
				Milestone:     issue.Milestone,
				CommentsCount: issue.CommentsCount,
				URL:           issue.URL,
				HTMLURL:       issue.HTMLURL,
				CreatedAt:     issue.CreatedAt,
				UpdatedAt:     issue.UpdatedAt,
				ClosedAt:      issue.ClosedAt,
				IsPullRequest: false,
				RawJSON:       issue.RawJSON,
			}); err != nil {
				return stats, err
			}
			stats.IssuesSynced++
			if issue.CommentsCount == 0 && found && meta.CommentsCount == 0 {
				if latest == nil || issue.UpdatedAt.After(*latest) {
					copy := issue.UpdatedAt
					latest = &copy
				}
				continue
			}
			comments, err := s.client.ListIssueComments(ctx, ref, issue.Number, s.pageSize)
			if err != nil {
				return stats, err
			}
			stats.CommentFetches++
			commentRecords := make([]store.IssueCommentRecord, 0, len(comments))
			for _, comment := range comments {
				commentRecords = append(commentRecords, store.IssueCommentRecord{
					RepoFullName: ref.FullName,
					IssueNumber:  issue.Number,
					CommentID:    comment.ID,
					AuthorLogin:  comment.AuthorLogin,
					Body:         comment.Body,
					URL:          comment.URL,
					HTMLURL:      comment.HTMLURL,
					CreatedAt:    comment.CreatedAt,
					UpdatedAt:    comment.UpdatedAt,
					RawJSON:      comment.RawJSON,
				})
			}
			if err := s.store.ReplaceIssueComments(ctx, ref.FullName, issue.Number, commentRecords); err != nil {
				return stats, err
			}
			stats.CommentsSynced += len(commentRecords)
			if latest == nil || issue.UpdatedAt.After(*latest) {
				copy := issue.UpdatedAt
				latest = &copy
			}
		}
		now := time.Now().UTC()
		if latest != nil {
			state.LastIssueUpdatedAt = latest
		}
		state.LastSyncAt = &now
		if err := s.store.PutSyncState(ctx, state); err != nil {
			return stats, err
		}
		stats.ReposSynced++
	}
	stats.FinishedAt = time.Now().UTC()
	return stats, nil
}
