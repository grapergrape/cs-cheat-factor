# Automatic Steam import roadmap

## Current boundary

The local release does **not** sign users into Steam, poll Counter-Strike match history, connect to the Steam Game Coordinator, or download Valve replays. It supports two proven ingestion paths:

1. Browser upload
2. Automatic local watched-folder import

This boundary is intentional. Replay detector quality, parser compatibility, performance, and false-positive behavior should be validated before adding account credentials and a fragile external protocol.

## Desired experience

A future local or hosted experience could be:

```text
Connect Steam identity
  → enter Match History Authentication Code
  → enter one recent match share code
  → importer discovers later match share codes
  → Game Coordinator resolves match metadata and demo URL
  → replay is downloaded
  → existing local job pipeline analyzes it
  → profile and match history update
```

The analyzer and UI should not care whether the replay came from upload, a watched folder, or Steam. Every importer must hand a local stream/file to the same job manager.

## Authentication model

### Steam identity

Steam OpenID can establish which Steam account is connecting without collecting the user's Steam password. A hosted app would redirect through Steam and receive a verified SteamID64.

A purely local desktop-style app has additional redirect and origin questions. Reasonable options include:

- A localhost callback registered in the browser flow
- A small hosted identity callback that returns a one-time token to the local app
- Manual SteamID64 entry for an early private prototype, clearly marked as unverified

### Match-history access

Valve match-history workflows use a Match History Authentication Code and a starting match share code. These are separate from the user's Steam password.

Treat the authentication code as a secret:

- Never include it in URLs, logs, crash reports, analytics, or screenshots
- Encrypt it at rest for hosted use
- Use operating-system secret storage for a polished local app
- Provide disconnect and deletion controls
- Document how the user revokes or rotates it

### Steam API key

A Steam Web API publisher key or user key, where required, must remain server-side. Never put it into browser JavaScript or a public repository.

## Game Coordinator boundary

Obtaining complete Counter-Strike match details and replay locations may require a Steam client/Game Coordinator session rather than only a stable REST endpoint. This is the highest-maintenance part of the design.

Create a dedicated package/service boundary such as:

```go
type MatchSource interface {
    Discover(ctx context.Context, account AccountCursor) ([]RemoteMatch, error)
    Download(ctx context.Context, match RemoteMatch) (io.ReadCloser, error)
}
```

The rest of the application should see only `RemoteMatch` metadata and a replay stream.

## Local-first implementation phases

### Phase A: import manifest

Before live Steam integration, support a local JSON manifest:

```json
{
  "matches": [
    {
      "remoteId": "...",
      "demoUrl": "https://...",
      "playedAt": "..."
    }
  ]
}
```

This validates deduplication, download resume, queue pressure, and source metadata without account secrets.

### Phase B: share-code discovery CLI

Build an isolated command that accepts secrets through environment variables or a secure prompt and prints discovered share codes. Do not integrate storage yet.

Success criteria:

- Reliable reconnect behavior
- Rate-limit and backoff handling
- Cursor persistence
- No secrets in logs
- Fixtures for protocol responses

### Phase C: local secure account connector

Add:

- Steam identity verification
- Secret storage using OS facilities
- Account status page
- Manual “sync now”
- Adaptive polling
- Explicit error recovery for expired/revoked codes

### Phase D: replay download

Implement:

- Content-length safety limits
- HTTPS validation
- Temporary `.partial` files
- Resume or clean retry
- SHA-256 deduplication
- Compression handling
- Automatic handoff to `jobs.Manager`
- Immediate remote-response and local-file cleanup

### Phase E: hosted import workers

Only after local validation:

- User-scoped encrypted secrets
- Durable account cursors
- One dedicated Game Coordinator identity/session strategy
- Queue isolation and retry policies
- Per-user authorization for reports
- Data deletion and retention controls
- Operational monitoring without secret leakage

## Adaptive polling

Do not poll every account every few minutes indefinitely. A hosted design should back off based on activity:

```text
Recently active account: 15–30 minutes
Played this week: 2–4 hours
Inactive: daily
Profile opened / sync requested: immediate eligible check
```

Exact limits must be measured against current Valve/Steam behavior and terms before launch.

## Deduplication

Use several identifiers:

1. Remote match identifier or share code
2. Replay URL/download token where available
3. Replay SHA-256 after download
4. Existing `MatchReport.ID`, derived from SHA-256

Two registered players in the same match should never trigger two analyses.

## Failure states to design explicitly

- Revoked authentication code
- Missing or stale starting share code
- Game Coordinator unavailable
- Steam Guard/session refresh required for a service account
- Demo URL expired
- Replay not yet available
- Download interrupted
- Compressed replay corrupt
- Parser no longer compatible after a CS2 update
- Match already analyzed
- User disconnects while work is queued

Each failure needs an actionable status rather than a generic “sync failed.”

## Privacy posture

A future importer sees all ten players in each replay, including people who never registered. Recommended defaults:

- Registered users can inspect players inside their own imported matches.
- Persistent public profiles are opt-in.
- Nonregistered opponents are not search-indexed.
- Profile aggregation is private by default.
- Users can delete imported matches and disconnect credentials.
- Raw demos have short retention.
- Voice data is not extracted or stored.
- Public wording stays at “behavioral review signal,” never “confirmed cheater.”

## Go/no-go criteria before implementation

Proceed beyond watched-folder import only after the local prototype demonstrates:

- Successful parsing across a broad current CS2 demo sample
- Known resource cost per match
- Stable detector outputs across parser/game updates
- A reviewer interface that makes evidence auditable
- Measured false-positive behavior on legitimate players
- A secret-storage plan
- Review of current Steam terms and technical documentation
- A deletion and privacy design
