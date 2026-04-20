# Security Policy

## Supported versions

`ghcrawl` is early-stage software. Security fixes will generally target the latest commit on the default branch and the most recent tagged release, if releases exist.

## Reporting a vulnerability

If you believe you have found a security issue in `ghcrawl`, please do not open a public GitHub issue with exploit details.

Instead:

1. Send the report privately to the maintainer through GitHub security advisories if the repository has advisories enabled.
2. If advisories are not enabled yet, contact the maintainer directly and include:
   - affected version or commit
   - reproduction steps
   - impact assessment
   - any suggested remediation

Please include whether the issue involves:

- GitHub token handling
- local SQLite storage
- shell/CLI input handling
- unsafe remote write behavior

## Scope notes

`ghcrawl` handles authenticated GitHub access tokens and mirrors issue data into a local SQLite archive. Reports involving token exposure, unsafe local file permissions, injection risks, unintended remote mutations, or trust-boundary mistakes are in scope and should be treated as security-sensitive.
