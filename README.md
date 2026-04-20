# ghcrawl

`ghcrawl` is a local-first GitHub issue crawler inspired by `discrawl`, `slacrawl`, and `larkcrawl`.

It mirrors GitHub issues and comments into local SQLite so you can search, inspect, and query repository issue history without depending on `gh issue list` or the GitHub web UI for every read.

`ghcrawl` is primarily a read/archive tool. The main job is to mirror GitHub state locally and make issue history easier to search, inspect, and automate against. Write commands exist as a convenience edge, not as the center of the product.

## Current scope

- GitHub issues first
- local SQLite storage with WAL
- FTS5 search over issue titles, bodies, and comments
- `gh auth` token fallback when no explicit token env is set
- auto-discovery of the current `owner/repo` from git remote when `init` runs inside a GitHub clone
- incremental sync by `updated_at`
- offline read commands after sync
- read-only local SQL for ad hoc inspection

Projects are intentionally deferred until the issues workflow is solid.

## Product direction

- Primary: local mirror, search, offline reads, multi-repo issue workflows, agent-friendly querying
- Secondary: a small set of safe write conveniences for issue creation and follow-up
- Not the goal: replacing the full `gh` write surface or turning `ghcrawl` into a general GitHub admin CLI

## Commands

- `ghcrawl init --repo owner/repo`
- `ghcrawl doctor`
- `ghcrawl sync`
- `ghcrawl status`
- `ghcrawl repos list`
- `ghcrawl repos add owner/repo`
- `ghcrawl repos remove owner/repo`
- `ghcrawl issues --repo owner/repo --state open --author codexGW`
- `ghcrawl issue 15`
- `ghcrawl issue create --title "I found a bug" --body-file issue.md`
- `ghcrawl issue comment 15 --body-file comment.md`
- `ghcrawl issue edit 15 --title "Updated title" --body-file issue.md`
- `ghcrawl search --repo owner/repo "memory augmentation"`
- `ghcrawl sql "select repo_full_name, count(*) from issues group by repo_full_name"`

## Auth

Token resolution order:

1. configured token env, default `GITHUB_TOKEN`
2. `GH_TOKEN`
3. `gh auth token`
4. unauthenticated mode for public repos

`doctor` reports the token source without printing the token.

## Quick start

```bash
go run ./cmd/ghcrawl init --repo steipete/discrawl
go run ./cmd/ghcrawl doctor
go run ./cmd/ghcrawl sync
go run ./cmd/ghcrawl repos list
go run ./cmd/ghcrawl issues --repo steipete/discrawl --limit 10
go run ./cmd/ghcrawl issue 15
go run ./cmd/ghcrawl search --repo steipete/discrawl "memory augmentation"
go run ./cmd/ghcrawl sql "select state, count(*) from issues group by state"
```

If you run `init` inside a GitHub checkout that has `origin` pointing at GitHub, `ghcrawl` will try to add that repo automatically even when `--repo` is omitted.

Useful filters:

- `issues --author <login>`
- `issues --assignee <login>`
- `issues --label <name>`
- `issues --query <substring>`
- `issues --updated-since 2026-03-01T00:00:00Z`
- `search --state open`

If exactly one repo is configured, `ghcrawl issue <number>` uses it automatically. If multiple repos are configured and the current checkout matches one of them, that repo is used automatically; otherwise `--repo` is still required.

Write operations:

- `issue create`, `issue comment`, and `issue edit` use the same GitHub token resolution as read/sync commands.
- Prefer `--body-file FILE` for larger markdown bodies.
- `--body-file -` reads from stdin, which makes generated issue bodies easy to pipe in without fragile shell quoting.
- These commands are intentionally secondary to the read/archive workflow.

Default paths:

- config: `~/.ghcrawl/config.toml`
- database: `~/.ghcrawl/ghcrawl.db`

## Development

```bash
go test ./...
go build ./...
```

Useful local targets:

```bash
make check
make build
```

Version output defaults to `dev` for local builds and is stamped from the git tag in release builds.

## Open source

- License: MIT
- Contributions: see [CONTRIBUTING.md](./CONTRIBUTING.md)
- Security: see [SECURITY.md](./SECURITY.md)
- Changelog: see [CHANGELOG.md](./CHANGELOG.md)

## Roadmap

- Harden the read-first issue mirror and local query surface
- Improve multi-repo workflows and offline analysis
- Add better sync diagnostics and higher-level smoke tests
- Keep write commands small and explicitly secondary
- Add GitHub Projects read support later, after issue workflows feel complete

## Release process

See [docs/RELEASING.md](./docs/RELEASING.md). Tagged `v*` pushes are intended to publish release artifacts through GitHub Actions and Goreleaser.
