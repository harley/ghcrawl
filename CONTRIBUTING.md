# Contributing

Thanks for contributing to `ghcrawl`.

## Scope

`ghcrawl` is primarily a read-first GitHub issue mirror for local SQLite workflows. Changes that improve sync quality, local search, offline querying, repo ergonomics, and agent-friendly read surfaces are the best fit.

Write support exists, but it is intentionally secondary. Large expansions of write-side surface area should be discussed before implementation.

## Development

```bash
go test ./...
go build ./...
```

## Guidelines

- Keep the CLI small and composable.
- Prefer local-first behavior. Query commands should avoid network access unless explicitly designed otherwise.
- Preserve safe defaults for authenticated workflows.
- Add tests for new config, sync, store, and CLI behavior when practical.
- Avoid destructive or surprising mutations to remote GitHub state.

## Pull requests

- Keep PRs focused.
- Include a brief description of the user-facing behavior change.
- Note any changes to config, auth behavior, or sync semantics.
- If a change affects write operations, call that out explicitly.
