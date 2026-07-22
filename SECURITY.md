# Security policy

## Supported version

This repository is an early local prototype. Security fixes target the latest `main` branch.

## Reporting a vulnerability

Do not open a public issue for a vulnerability that could expose local files, enable arbitrary code execution, bypass future authentication, or leak credentials. Use your repository's private security-advisory feature after publishing this starter under your GitHub account.

Include:

- Affected commit/version
- Operating system and launch mode
- Reproduction steps
- Impact
- Suggested mitigation, when known

Do not include real Steam authentication codes, API keys, session cookies, or private demo files.

## Current security posture

- Loopback-only native listener by default
- Loopback-only Docker port publication
- No authentication
- Extension and request-size controls
- Normalized filenames and private job directories
- Non-root runtime container
- Restrictive browser Content Security Policy
- No external UI assets
- Atomic local state writes
- Raw demo deletion by default

## Known gaps before network exposure

- Authentication and authorization
- TLS
- Per-user isolation
- Rate limiting and quotas
- Worker process sandboxing
- Content inspection beyond extension and parser acceptance
- CSRF design for authenticated operation
- Audit logging
- Secret storage
- Dependency scanning and signed releases

Do not expose the current service directly to the public internet.
