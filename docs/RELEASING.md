# Releasing ghcrawl

This project is still early, so keep the release flow simple and explicit.

## Before tagging

- run `make check`
- review [CHANGELOG.md](../CHANGELOG.md) and move relevant entries under a new version heading
- confirm README examples still match the current CLI
- confirm write commands are still documented as secondary to the read/archive workflow
- confirm `.goreleaser.yml` still matches the intended release assets

## Tagging

Create an annotated tag:

```bash
git tag -a v0.1.0 -m "Release v0.1.0"
git push origin v0.1.0
```

Pushing a `v*` tag triggers the GitHub Actions release workflow, which runs Goreleaser and publishes the release artifacts defined in `.goreleaser.yml`.

## GitHub release

- verify the workflow completed successfully
- summarize the main read-side capabilities first
- call out any write-side commands as secondary or experimental if that is still true for the release

## After release

- verify the tagged source builds with `go build ./cmd/ghcrawl`
- update installation instructions if a new release/distribution path was added
