# Local HTTP API

Base URL: `http://127.0.0.1:8080`

The API has no authentication because the default server is loopback-only. Do not expose it to an untrusted network.

Successful bodies are UTF-8 JSON. Errors use:

```json
{
  "error": {
    "status": 400,
    "message": "description"
  }
}
```

## Health

### `GET /api/health`

```json
{
  "status": "ok",
  "application": "CS2 Demo Reviewer",
  "queueDepth": 0,
  "activeWorkers": 0,
  "time": "2026-07-21T12:00:00Z"
}
```

## Runtime metadata

### `GET /api/v1/about`

```json
{
  "application": "CS2 Demo Reviewer",
  "analyzerVersion": "0.2.0-features",
  "featureSchemaVersion": "features-v2",
  "rulesVersion": "rules-v2-reliability",
  "modelVersion": "not configured",
  "maxUploadBytes": 786432000,
  "keepDemos": false,
  "watchFolderEnabled": false,
  "geometryConfigured": false,
  "scoreTerminology": "behavioral review priority",
  "notice": "..."
}
```

`geometryConfigured` means a sidecar directory is enabled, not that every map has valid geometry. Per-match `visibility.status` is authoritative.

## Upload a demo

### `POST /api/v1/demos`

Content type: `multipart/form-data`; field name: `demo`.

```bash
curl -F "demo=@match.dem" http://127.0.0.1:8080/api/v1/demos
```

Accepted names end in `.dem` or `.dem.bz2`. Success returns `202 Accepted`:

```json
{
  "job": {
    "id": "job_...",
    "status": "queued",
    "progress": 0,
    "originalName": "match.dem",
    "source": "upload",
    "createdAt": "2026-07-21T12:00:00Z"
  }
}
```

The private source path is never returned.

## Jobs

### `GET /api/v1/jobs?limit=50`

Returns newest first. Maximum limit: 200.

```json
{
  "jobs": [
    {
      "id": "job_...",
      "status": "running",
      "progress": 0.42,
      "originalName": "match.dem",
      "source": "upload",
      "createdAt": "2026-07-21T12:00:00Z",
      "startedAt": "2026-07-21T12:00:01Z"
    }
  ]
}
```

Statuses are `queued`, `running`, `completed`, and `failed`. A completed job has `matchId`; a failed job has `error`.

### `GET /api/v1/jobs/{id}`

Returns `{ "job": ... }` for one public job record.

## Matches

### `GET /api/v1/matches?limit=50`

Returns newest report summaries. Maximum limit: 200.

```json
{
  "matches": [
    {
      "id": "match_abcd...",
      "fileName": "match.dem",
      "mapName": "de_mirage",
      "rounds": 24,
      "durationSeconds": 2422.7,
      "analyzedAt": "2026-07-21T12:02:00Z",
      "playerCount": 10,
      "highestScore": 83,
      "highestLabel": "strong anomaly"
    }
  ]
}
```

`highestScore` is the highest non-bot review priority in the match. The name remains stable for API compatibility.

### `GET /api/v1/matches/{id}`

Returns `{ "match": MatchReport }`. Top-level report fields include:

```json
{
  "match": {
    "id": "match_abcd...",
    "fileName": "match.dem",
    "fileSha256": "...",
    "mapName": "de_mirage",
    "serverName": "...",
    "demoBuild": 12345,
    "tickRate": 64,
    "durationSeconds": 2422.7,
    "rounds": 24,
    "analyzedAt": "2026-07-21T12:02:00Z",
    "analyzerVersion": "0.2.0-features",
    "featureVersion": "features-v2",
    "rulesVersion": "rules-v2-reliability",
    "visibility": {
      "status": "fallback",
      "source": "demo-spotted-and-kill-flags",
      "limitations": "..."
    },
    "players": [],
    "parserWarnings": [],
    "importantNotice": "...",
    "analysisComplete": true
  }
}
```

Visibility status is `geometry`, `geometry-unavailable`, or `fallback`.

### Player report

Each item in `players` contains:

- `steamId`, `name`, `lastSide`, and `isBot`
- `stats`: match-level event and derived counts
- `scores`: legacy-compatible aim, trigger, movement, awareness, and statistical family values
- `overallScore` and `reviewPriority`: the current match review priority
- `coverage`, `confidence`, and `label`
- `familyScores`: rage, aim, trigger, information, movement, statistical, and optional model families
- `detectors`: strength, reliability, status, opportunities, positives, explanation, limitations, and evidence-kind references
- `features`: the versioned aim, view, visibility, weapon, round, and extraction-coverage document
- `model`: optional calibrated-model status and score
- `diagnostics`: compatibility summaries derived from detectors
- `evidence`: bounded timestamp records

Detector example:

```json
{
  "id": "rage.view-mismatch",
  "name": "Victim/view-direction mismatch",
  "family": "rage",
  "score": 100,
  "reliability": 60,
  "status": "available",
  "opportunities": 12,
  "positives": 11,
  "explanation": "...",
  "limitations": "...",
  "evidenceKinds": ["victim-view-mismatch"]
}
```

Evidence example:

```json
{
  "kind": "victim-view-mismatch",
  "severity": "strong",
  "round": 7,
  "tick": 123456,
  "timeSeconds": 642.52,
  "description": "...",
  "metrics": {
    "victimErrorDegrees": 177.8
  }
}
```

### `DELETE /api/v1/matches/{id}`

Deletes the report and returns `204 No Content`. It does not manage retained replay copies; raw-file retention belongs to the job lifecycle and `KEEP_DEMOS`.

## Players

Profiles are derived dynamically from all locally stored reports. Bots and players without Steam IDs are omitted.

### `GET /api/v1/players?limit=100&q=search`

- Default limit: 100
- Maximum limit: 500
- Optional `q`: case-insensitive name or Steam ID substring

```json
{
  "players": [
    {
      "steamId": "7656119...",
      "name": "Player",
      "matches": 4,
      "medianScore": 28,
      "highestScore": 68,
      "latestScore": 22,
      "latestAt": "2026-07-21T12:02:00Z",
      "aggregatePriority": 76,
      "reviewMatches": 2,
      "medianCoverage": 54,
      "familyScores": {
        "rage": 68,
        "aim": 42
      }
    }
  ]
}
```

Profiles sort by aggregate priority, then recency. `aggregatePriority` is the 90th-percentile match score plus an eight-point bonus for each review-level recurrence after the first, capped at 20 and then at 100.

### `GET /api/v1/players/{steamId}`

Returns `{ "player": ... }` with the same profile plus newest-first `matchHistory`. Each entry contains match ID, map, analysis time, score, confidence, label, stats, component and family scores, coverage, and optional model assessment.

## Static routes

Only `/`, `/index.html`, `/app.js`, and `/styles.css` are served. Unknown `/api/` paths return JSON 404 responses; other unknown paths return normal HTTP 404 responses.
