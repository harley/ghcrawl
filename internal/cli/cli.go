package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/harley/ghcrawl/internal/auth"
	"github.com/harley/ghcrawl/internal/config"
	"github.com/harley/ghcrawl/internal/discovery"
	"github.com/harley/ghcrawl/internal/githubapi"
	"github.com/harley/ghcrawl/internal/store"
	"github.com/harley/ghcrawl/internal/syncer"
)

var version = "dev"

type cliError struct {
	code int
	err  error
}

func (e *cliError) Error() string {
	return e.err.Error()
}

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var ce *cliError
	if errors.As(err, &ce) {
		return ce.code
	}
	return 1
}

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	global := flag.NewFlagSet("ghcrawl", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	configPath := global.String("config", "", "")
	versionFlag := global.Bool("version", false, "")
	if err := global.Parse(args); err != nil {
		return usageErr(err)
	}
	if *versionFlag {
		_, _ = io.WriteString(stdout, version+"\n")
		return nil
	}
	rest := global.Args()
	if len(rest) == 0 || rest[0] == "help" {
		printUsage(stdout)
		return nil
	}
	r := &runtime{
		ctx:        ctx,
		configPath: config.ResolvePath(*configPath),
		stdout:     stdout,
		stderr:     stderr,
	}
	return r.dispatch(rest)
}

type runtime struct {
	ctx        context.Context
	configPath string
	cfg        config.Config
	stdout     io.Writer
	stderr     io.Writer
	store      *store.Store
	client     *githubapi.Client
	auth       auth.Result
}

func (r *runtime) dispatch(rest []string) error {
	switch rest[0] {
	case "init":
		return r.runInit(rest[1:])
	case "doctor":
		return r.runDoctor(rest[1:])
	case "sync":
		return r.withServices(true, func() error { return r.runSync(rest[1:]) })
	case "status":
		return r.withServices(false, func() error { return r.runStatus(rest[1:]) })
	case "repos":
		return r.withServices(false, func() error { return r.runRepos(rest[1:]) })
	case "issues":
		return r.withServices(false, func() error { return r.runIssues(rest[1:]) })
	case "issue":
		return r.runIssue(rest[1:])
	case "search":
		return r.withServices(false, func() error { return r.runSearch(rest[1:]) })
	case "sql":
		return r.withServices(false, func() error { return r.runSQL(rest[1:]) })
	default:
		return usageErr(fmt.Errorf("unknown command %q", rest[0]))
	}
}

func (r *runtime) withServices(withNetwork bool, fn func() error) error {
	cfg, err := config.Load(r.configPath)
	if err != nil {
		return configErr(err)
	}
	r.cfg = cfg
	dbPath, err := config.ExpandPath(cfg.DBPath)
	if err != nil {
		return configErr(err)
	}
	r.store, err = store.Open(r.ctx, dbPath)
	if err != nil {
		return dbErr(err)
	}
	defer func() { _ = r.store.Close() }()
	if withNetwork {
		authResult, err := auth.Resolve(r.ctx, cfg)
		if err != nil {
			return authErr(err)
		}
		r.auth = authResult
		r.client = githubapi.New(cfg.GitHub.BaseURL, authResult.Token)
	}
	return fn()
}

func (r *runtime) runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	force := fs.Bool("force", false, "")
	var repos stringListFlag
	fs.Var(&repos, "repo", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	cfg, path, created, err := config.Ensure(r.configPath)
	if err != nil {
		return configErr(err)
	}
	var discovered *discovery.Result
	if *force {
		cfg = config.Default()
	}
	if len(repos) == 0 && len(cfg.Repos) == 0 {
		if result, err := discovery.CurrentRepo(r.ctx); err == nil {
			discovered = &result
			repos = append(repos, result.Repo)
		}
	}
	cfg = config.MergeRepos(cfg, repos)
	if created || *force || len(repos) > 0 {
		if err := config.Save(path, cfg); err != nil {
			return configErr(err)
		}
	}
	payload := map[string]any{
		"config_path": path,
		"created":     created,
		"db_path":     cfg.DBPath,
		"repos":       cfg.Repos,
	}
	if discovered != nil {
		payload["discovered_repo"] = discovered.Repo
		payload["discovery_source"] = discovered.Source
	}
	return r.write(payload)
}

func (r *runtime) runDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var repos stringListFlag
	fs.Var(&repos, "repo", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	cfg, path, _, err := config.Ensure(r.configPath)
	if err != nil {
		return configErr(err)
	}
	dbPath, err := config.ExpandPath(cfg.DBPath)
	if err != nil {
		return configErr(err)
	}
	s, err := store.Open(r.ctx, dbPath)
	if err != nil {
		return dbErr(err)
	}
	defer s.Close()
	resolvedRepos := config.ResolveRepos(cfg, repos)
	authResult, authErrValue := auth.Resolve(r.ctx, cfg)
	result := map[string]any{
		"config_path": path,
		"db_path":     dbPath,
		"repos":       resolvedRepos,
	}
	if len(resolvedRepos) == 0 {
		if suggestion, err := discovery.CurrentRepo(r.ctx); err == nil {
			result["repo_suggestion"] = suggestion
		}
	}
	if authErrValue != nil {
		result["auth_ok"] = false
		result["auth_error"] = authErrValue.Error()
		return r.write(result)
	}
	result["auth_ok"] = true
	result["auth_source"] = authResult.Source
	client := githubapi.New(cfg.GitHub.BaseURL, authResult.Token)
	if rate, err := client.GetRateLimit(r.ctx); err != nil {
		result["rate_limit_ok"] = false
		result["rate_limit_error"] = err.Error()
	} else {
		result["rate_limit_ok"] = true
		result["rate_limit"] = rate
	}
	type repoCheck struct {
		Repo       string `json:"repo"`
		Accessible bool   `json:"accessible"`
		Error      string `json:"error,omitempty"`
	}
	checks := make([]repoCheck, 0, len(resolvedRepos))
	for _, repo := range resolvedRepos {
		ref, err := githubapi.ParseRepo(repo)
		if err != nil {
			checks = append(checks, repoCheck{Repo: repo, Accessible: false, Error: err.Error()})
			continue
		}
		if _, err := client.GetRepo(r.ctx, ref); err != nil {
			checks = append(checks, repoCheck{Repo: repo, Accessible: false, Error: err.Error()})
			continue
		}
		checks = append(checks, repoCheck{Repo: repo, Accessible: true})
	}
	result["repo_checks"] = checks
	return r.write(result)
}

func (r *runtime) runSync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	full := fs.Bool("full", false, "")
	var repos stringListFlag
	fs.Var(&repos, "repo", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	resolvedRepos := config.ResolveRepos(r.cfg, repos)
	if len(resolvedRepos) == 0 {
		return usageErr(fmt.Errorf("no repos configured; pass --repo owner/repo or run init --repo owner/repo"))
	}
	s := syncer.New(r.client, r.store, r.cfg.Sync.PageSize)
	stats, err := s.Sync(r.ctx, syncer.Options{
		Repos: resolvedRepos,
		Full:  *full,
	})
	if err != nil {
		return err
	}
	return r.write(stats)
}

func (r *runtime) runStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	rows, err := r.store.Status(r.ctx)
	if err != nil {
		return err
	}
	return r.write(rows)
}

func (r *runtime) runRepos(args []string) error {
	if len(args) == 0 {
		return usageErr(fmt.Errorf("repos requires a subcommand: list, add, remove"))
	}
	switch args[0] {
	case "list":
		return r.runReposList(args[1:])
	case "add":
		return r.runReposAdd(args[1:])
	case "remove":
		return r.runReposRemove(args[1:])
	default:
		return usageErr(fmt.Errorf("unknown repos subcommand %q", args[0]))
	}
}

func (r *runtime) runReposList(args []string) error {
	fs := flag.NewFlagSet("repos list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	statusRows, err := r.store.Status(r.ctx)
	if err != nil {
		return err
	}
	statusMap := map[string]store.RepoStatus{}
	for _, row := range statusRows {
		statusMap[row.Repo] = row
	}
	type repoRow struct {
		Repo               string     `json:"repo"`
		Configured         bool       `json:"configured"`
		IssueCount         int        `json:"issue_count"`
		CommentCount       int        `json:"comment_count"`
		LastIssueUpdatedAt *time.Time `json:"last_issue_updated_at,omitempty"`
		LastSyncAt         *time.Time `json:"last_sync_at,omitempty"`
	}
	rows := make([]repoRow, 0, len(r.cfg.Repos))
	for _, repo := range r.cfg.Repos {
		row := repoRow{Repo: repo, Configured: true}
		if status, ok := statusMap[repo]; ok {
			row.IssueCount = status.IssueCount
			row.CommentCount = status.CommentCount
			row.LastIssueUpdatedAt = status.LastIssueUpdatedAt
			row.LastSyncAt = status.LastSyncAt
		}
		rows = append(rows, row)
	}
	return r.write(rows)
}

func (r *runtime) runReposAdd(args []string) error {
	fs := flag.NewFlagSet("repos add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() == 0 {
		return usageErr(fmt.Errorf("repos add requires at least one owner/repo"))
	}
	cfg, path, _, err := config.Ensure(r.configPath)
	if err != nil {
		return configErr(err)
	}
	cfg = config.MergeRepos(cfg, fs.Args())
	if err := config.Save(path, cfg); err != nil {
		return configErr(err)
	}
	return r.write(map[string]any{
		"config_path": path,
		"repos":       cfg.Repos,
	})
}

func (r *runtime) runReposRemove(args []string) error {
	fs := flag.NewFlagSet("repos remove", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() == 0 {
		return usageErr(fmt.Errorf("repos remove requires at least one owner/repo"))
	}
	cfg, path, _, err := config.Ensure(r.configPath)
	if err != nil {
		return configErr(err)
	}
	cfg = config.RemoveRepos(cfg, fs.Args())
	if err := config.Save(path, cfg); err != nil {
		return configErr(err)
	}
	return r.write(map[string]any{
		"config_path": path,
		"repos":       cfg.Repos,
	})
}

func (r *runtime) runIssues(args []string) error {
	fs := flag.NewFlagSet("issues", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", "", "")
	state := fs.String("state", "all", "")
	author := fs.String("author", "", "")
	assignee := fs.String("assignee", "", "")
	label := fs.String("label", "", "")
	query := fs.String("query", "", "")
	updatedSince := fs.String("updated-since", "", "")
	limit := fs.Int("limit", 50, "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	since, err := parseOptionalTime(*updatedSince)
	if err != nil {
		return usageErr(err)
	}
	rows, err := r.store.ListIssues(r.ctx, store.IssueFilter{
		Repo:         strings.TrimSpace(*repo),
		State:        strings.TrimSpace(*state),
		Author:       strings.TrimSpace(*author),
		Assignee:     strings.TrimSpace(*assignee),
		Label:        strings.TrimSpace(*label),
		Query:        strings.TrimSpace(*query),
		UpdatedSince: since,
		Limit:        *limit,
	})
	if err != nil {
		return err
	}
	return r.write(rows)
}

func (r *runtime) runIssue(args []string) error {
	if len(args) == 0 {
		return usageErr(fmt.Errorf("issue requires a number or subcommand"))
	}
	switch args[0] {
	case "show":
		return r.withServices(false, func() error { return r.runIssueShow(args[1:]) })
	case "create":
		return r.withServices(true, func() error { return r.runIssueCreate(args[1:]) })
	case "comment":
		return r.withServices(true, func() error { return r.runIssueComment(args[1:]) })
	case "edit":
		return r.withServices(true, func() error { return r.runIssueEdit(args[1:]) })
	default:
		return r.withServices(false, func() error { return r.runIssueShow(args) })
	}
}

func (r *runtime) runIssueShow(args []string) error {
	fs := flag.NewFlagSet("issue", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", "", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() != 1 {
		return usageErr(fmt.Errorf("issue requires exactly one issue number"))
	}
	resolvedRepo, err := r.resolveIssueRepo(strings.TrimSpace(*repo))
	if err != nil {
		return usageErr(err)
	}
	number, err := strconv.Atoi(fs.Arg(0))
	if err != nil {
		return usageErr(fmt.Errorf("invalid issue number %q", fs.Arg(0)))
	}
	detail, err := r.store.GetIssue(r.ctx, resolvedRepo, number)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &cliError{code: 4, err: fmt.Errorf("issue %s#%d not found in local store", resolvedRepo, number)}
		}
		return err
	}
	return r.write(detail)
}

func (r *runtime) runIssueCreate(args []string) error {
	fs := flag.NewFlagSet("issue create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", "", "")
	title := fs.String("title", "", "")
	body := fs.String("body", "", "")
	bodyFile := fs.String("body-file", "", "")
	var labels stringListFlag
	var assignees stringListFlag
	fs.Var(&labels, "label", "")
	fs.Var(&assignees, "assignee", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if strings.TrimSpace(*title) == "" {
		return usageErr(fmt.Errorf("issue create requires --title"))
	}
	resolvedRepo, err := r.resolveIssueRepo(strings.TrimSpace(*repo))
	if err != nil {
		return usageErr(err)
	}
	bodyValue, err := resolveBodyInput(*body, *bodyFile, false)
	if err != nil {
		return usageErr(err)
	}
	ref, err := githubapi.ParseRepo(resolvedRepo)
	if err != nil {
		return usageErr(err)
	}
	if err := r.ensureWriteAuth(); err != nil {
		return err
	}
	issue, err := r.client.CreateIssue(r.ctx, ref, githubapi.IssueCreateInput{
		Title:     strings.TrimSpace(*title),
		Body:      bodyValue,
		Labels:    labels.values(),
		Assignees: assignees.values(),
	})
	if err != nil {
		return err
	}
	if err := r.refreshIssueFromRemote(ref, issue.Number); err != nil {
		return err
	}
	detail, err := r.store.GetIssue(r.ctx, ref.FullName, issue.Number)
	if err != nil {
		return err
	}
	return r.write(detail)
}

func (r *runtime) runIssueComment(args []string) error {
	fs := flag.NewFlagSet("issue comment", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", "", "")
	body := fs.String("body", "", "")
	bodyFile := fs.String("body-file", "", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() != 1 {
		return usageErr(fmt.Errorf("issue comment requires exactly one issue number"))
	}
	resolvedRepo, err := r.resolveIssueRepo(strings.TrimSpace(*repo))
	if err != nil {
		return usageErr(err)
	}
	number, err := strconv.Atoi(fs.Arg(0))
	if err != nil {
		return usageErr(fmt.Errorf("invalid issue number %q", fs.Arg(0)))
	}
	bodyValue, err := resolveBodyInput(*body, *bodyFile, true)
	if err != nil {
		return usageErr(err)
	}
	ref, err := githubapi.ParseRepo(resolvedRepo)
	if err != nil {
		return usageErr(err)
	}
	if err := r.ensureWriteAuth(); err != nil {
		return err
	}
	if _, err := r.client.CreateIssueComment(r.ctx, ref, number, bodyValue); err != nil {
		return err
	}
	if err := r.refreshIssueFromRemote(ref, number); err != nil {
		return err
	}
	detail, err := r.store.GetIssue(r.ctx, ref.FullName, number)
	if err != nil {
		return err
	}
	return r.write(detail)
}

func (r *runtime) runIssueEdit(args []string) error {
	fs := flag.NewFlagSet("issue edit", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", "", "")
	title := fs.String("title", "", "")
	body := fs.String("body", "", "")
	bodyFile := fs.String("body-file", "", "")
	state := fs.String("state", "", "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() != 1 {
		return usageErr(fmt.Errorf("issue edit requires exactly one issue number"))
	}
	resolvedRepo, err := r.resolveIssueRepo(strings.TrimSpace(*repo))
	if err != nil {
		return usageErr(err)
	}
	number, err := strconv.Atoi(fs.Arg(0))
	if err != nil {
		return usageErr(fmt.Errorf("invalid issue number %q", fs.Arg(0)))
	}
	bodyValue, err := resolveBodyInput(*body, *bodyFile, false)
	if err != nil {
		return usageErr(err)
	}
	stateValue := strings.TrimSpace(strings.ToLower(*state))
	if stateValue != "" && stateValue != "open" && stateValue != "closed" {
		return usageErr(fmt.Errorf("issue edit --state must be open or closed"))
	}
	if strings.TrimSpace(*title) == "" && *body == "" && *bodyFile == "" && stateValue == "" {
		return usageErr(fmt.Errorf("issue edit requires at least one of --title, --body, --body-file, or --state"))
	}
	ref, err := githubapi.ParseRepo(resolvedRepo)
	if err != nil {
		return usageErr(err)
	}
	if err := r.ensureWriteAuth(); err != nil {
		return err
	}
	input := githubapi.IssueEditInput{
		Title: strings.TrimSpace(*title),
		State: stateValue,
	}
	if *body != "" || *bodyFile != "" {
		input.Body = bodyValue
	}
	if _, err := r.client.EditIssue(r.ctx, ref, number, input); err != nil {
		return err
	}
	if err := r.refreshIssueFromRemote(ref, number); err != nil {
		return err
	}
	detail, err := r.store.GetIssue(r.ctx, ref.FullName, number)
	if err != nil {
		return err
	}
	return r.write(detail)
}

func (r *runtime) runSearch(args []string) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", "", "")
	state := fs.String("state", "all", "")
	limit := fs.Int("limit", 20, "")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() != 1 {
		return usageErr(fmt.Errorf("search requires exactly one query string"))
	}
	results, err := r.store.SearchIssues(r.ctx, fs.Arg(0), strings.TrimSpace(*repo), strings.TrimSpace(*state), *limit)
	if err != nil {
		return err
	}
	return r.write(results)
}

func (r *runtime) runSQL(args []string) error {
	fs := flag.NewFlagSet("sql", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	if fs.NArg() != 1 {
		return usageErr(fmt.Errorf("sql requires exactly one quoted statement"))
	}
	result, err := r.store.QueryReadOnly(r.ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	return r.write(result)
}

func (r *runtime) write(v any) error {
	encoder := json.NewEncoder(r.stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(v)
}

func usageErr(err error) error {
	return &cliError{code: 2, err: err}
}

func configErr(err error) error {
	return &cliError{code: 3, err: err}
}

func dbErr(err error) error {
	return &cliError{code: 4, err: err}
}

func authErr(err error) error {
	return &cliError{code: 5, err: err}
}

func printUsage(w io.Writer) {
	_, _ = io.WriteString(w, `ghcrawl mirrors GitHub issues into local SQLite.

Usage:
  ghcrawl init [--repo owner/repo]
  ghcrawl doctor [--repo owner/repo]
  ghcrawl sync [--repo owner/repo] [--full]
  ghcrawl status
  ghcrawl repos list
  ghcrawl repos add owner/repo [owner/repo...]
  ghcrawl repos remove owner/repo [owner/repo...]
  ghcrawl issues [--repo owner/repo] [--state open|closed|all] [--author login] [--assignee login] [--label name] [--query text] [--updated-since RFC3339] [--limit N]
  ghcrawl issue [--repo owner/repo] <number>
  ghcrawl issue create [--repo owner/repo] --title "..." [--body "..." | --body-file FILE] [--label name] [--assignee login]
  ghcrawl issue comment [--repo owner/repo] <number> [--body "..." | --body-file FILE]
  ghcrawl issue edit [--repo owner/repo] <number> [--title "..." ] [--body "..." | --body-file FILE] [--state open|closed]
  ghcrawl search [--repo owner/repo] [--state open|closed|all] [--limit N] "query"
  ghcrawl sql "select count(*) from issues"
`)
}

type stringListFlag []string

func (s *stringListFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringListFlag) values() []string {
	out := make([]string, 0, len(*s))
	for _, value := range *s {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		out = append(out, value)
	}
	return out
}

func (s *stringListFlag) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	*s = append(*s, value)
	return nil
}

func parseOptionalTime(value string) (*time.Time, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid RFC3339 timestamp %q", value)
	}
	return &parsed, nil
}

func (r *runtime) resolveIssueRepo(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if len(r.cfg.Repos) == 1 {
		return r.cfg.Repos[0], nil
	}
	if current, err := discovery.CurrentRepo(r.ctx); err == nil {
		for _, repo := range r.cfg.Repos {
			if repo == current.Repo {
				return repo, nil
			}
		}
	}
	if len(r.cfg.Repos) == 0 {
		return "", fmt.Errorf("issue requires --repo owner/repo or a configured repo")
	}
	return "", fmt.Errorf("issue requires --repo owner/repo because multiple repos are configured")
}

func (r *runtime) ensureWriteAuth() error {
	if strings.TrimSpace(r.auth.Token) == "" {
		return authErr(fmt.Errorf("authenticated GitHub token required for write operations"))
	}
	return nil
}

func (r *runtime) refreshIssueFromRemote(ref githubapi.RepoRef, number int) error {
	repo, err := r.client.GetRepo(r.ctx, ref)
	if err != nil {
		return err
	}
	if err := r.store.UpsertRepo(r.ctx, store.RepoRecord{
		FullName:      repo.FullName,
		Private:       repo.Private,
		DefaultBranch: repo.DefaultBranch,
		HTMLURL:       repo.HTMLURL,
		APIURL:        repo.APIURL,
		UpdatedAt:     repo.UpdatedAt,
		RawJSON:       repo.RawJSON,
	}); err != nil {
		return err
	}
	issue, err := r.client.GetIssue(r.ctx, ref, number)
	if err != nil {
		return err
	}
	assigneesJSON, err := json.Marshal(issue.Assignees)
	if err != nil {
		return err
	}
	labelsJSON, err := json.Marshal(issue.Labels)
	if err != nil {
		return err
	}
	if err := r.store.UpsertIssue(r.ctx, store.IssueRecord{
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
		IsPullRequest: issue.IsPullRequest,
		RawJSON:       issue.RawJSON,
	}); err != nil {
		return err
	}
	comments, err := r.client.ListIssueComments(r.ctx, ref, number, r.cfg.Sync.PageSize)
	if err != nil {
		return err
	}
	commentRecords := make([]store.IssueCommentRecord, 0, len(comments))
	for _, comment := range comments {
		commentRecords = append(commentRecords, store.IssueCommentRecord{
			RepoFullName: ref.FullName,
			IssueNumber:  number,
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
	return r.store.ReplaceIssueComments(r.ctx, ref.FullName, number, commentRecords)
}

func resolveBodyInput(body, bodyFile string, required bool) (string, error) {
	trimmedBody := body
	trimmedFile := strings.TrimSpace(bodyFile)
	if trimmedBody != "" && trimmedFile != "" {
		return "", fmt.Errorf("use either --body or --body-file, not both")
	}
	if trimmedFile != "" {
		if trimmedFile == "-" {
			raw, err := io.ReadAll(os.Stdin)
			if err != nil {
				return "", err
			}
			body = string(raw)
		} else {
			raw, err := os.ReadFile(trimmedFile)
			if err != nil {
				return "", err
			}
			body = string(raw)
		}
	}
	if required && strings.TrimSpace(body) == "" {
		return "", fmt.Errorf("body is required; pass --body or --body-file")
	}
	return body, nil
}
