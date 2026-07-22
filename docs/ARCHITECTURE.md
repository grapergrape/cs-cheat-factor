# Architecture

## Runtime shape

The local application is one Go process plus an embedded browser UI. It needs no account, external database, message broker, analytics service, or frontend build pipeline.

```text
browser
  │ upload / jobs / reports / profiles
  ▼
local HTTP API ─────────────── embedded HTML/CSS/JS
  │
  ├── manual upload ─┐
  └── watch scanner ─┴── private job queue
                              │
                              ▼
                  bzip2 preparation (optional)
                              │
                              ▼
                      demoinfocs parser
                              │
          frames + fire + damage + kills + smoke + movement
                              │
                              ▼
        victim association + feature extraction + visibility context
                              │
                              ▼
             rule families + optional calibrated ranker
                              │
                              ▼
                  versioned MatchReport JSON
                              │
                              ▼
                     atomic local store
```

## Package responsibilities

### `cmd/server`

Composition root. It loads configuration, rules, optional ranking artifact, optional geometry store, persistent state, job workers, watched-folder importer, and HTTP server. Startup fails on invalid configuration or model artifacts.

### `cmd/analyze`

Standalone replay-to-JSON entry point. It supports the same rules, model, and geometry inputs as the server without mutating application state.

### `cmd/evaluate`

Loads labeled report examples, validates provenance and splits, trains the logistic ranker, fits independent isotonic calibration, selects a review threshold, calculates holdout metrics, and atomically writes the model and evaluation report.

### `cmd/regression`

Runs raw external demo fixtures and enforces player-level detector floors and match-level legitimate ceilings.

### `internal/demoparser`

Owns replay preparation and deterministic feature extraction:

- SHA-256 and stable match identity
- `.bz2` decompression to a private temporary file
- Sequential parser dispatch
- Safe player state and per-enemy frame histories
- Deferred shot/damage/kill association across event ordering
- Per-victim aim, acquisition, mismatch, and switch context
- View kinematics, smoke state, penetration, scope state, weapons, rounds, and evidence
- Feature finalization under `features-v2`

It emits transport-neutral `model.MatchReport` values and does not know about HTTP or storage.

### `internal/scoring`

Pure explainable scoring. Detectors produce strength, reliability, status, opportunities, explanations, limitations, and evidence-kind links. Detectors fuse inside independent behavior families; the strongest family and bounded corroboration determine review priority. An injected ranking model contributes a separate family.

### `internal/ranking`

Defines the exact ordered model feature vector, artifact schema, strict runtime validation, standardization, logistic prediction, isotonic calibration lookup, and decision threshold. It has no training dependency.

### `internal/evaluation`

Owns labeled-corpus loading, player-and-match-disjoint connected-component splitting, time-aware holdouts, balanced logistic training, isotonic calibration, threshold selection, metrics, and feature summaries.

### `internal/visibility`

Loads and caches optional map-specific triangle sidecars, validates schema and map identity, hashes geometry, and traces shooter-to-target segments through solid and penetrable triangles. Active smoke state and sphere intersections live in `demoparser` because they derive from replay events.

### `internal/jobs`

Owns private upload copies, queue state, worker concurrency, progress, deduplication behavior, and raw replay cleanup. HTTP uploads and watched files use the same path.

### `internal/importer`

Recursively scans an optional directory. Files must retain size and modification time across two scans before being enqueued. Persistent fingerprints prevent repeat imports.

### `internal/store`

Maintains mutex-protected state and atomically replaces `state.json`. Interrupted queued/running jobs are marked failed on restart because the in-memory worker cannot resume safely.

### `internal/httpapi`

Exposes health, runtime metadata, uploads, jobs, reports, deletion, and local player profiles. It hides source paths and derives multi-match aggregates dynamically.

### `web`

Embeds static HTML, CSS, and JavaScript into the binary. The UI performs no external network requests and has no framework or build step.

## Analysis data flow

```text
WeaponFire
  ├── increment ballistic shot/weapon/round counters
  ├── snapshot latest view, all enemies, scope state, active smokes
  ├── create pending shot
  └── resolve damage events that arrived first

PlayerHurt / BulletDamage / Kill
  ├── find newest compatible pending shot
  ├── associate the actual victim once per bullet/victim
  ├── calculate victim-specific angular features
  ├── trace optional geometry and smoke volumes
  ├── record penetration/no-scope/kill context
  └── retain bounded evidence

Finalize player
  ├── summarize acquisition/error distributions
  ├── sort weapon and round features
  ├── run detectors and optional model
  └── emit coverage, families, priority, label, and evidence
```

Shot association has explicit coverage counters. Event-order recovery does not erase ambiguity; unresolved damage remains visible as diagnostic evidence.

## Scoring separation

```text
raw replay observations
        │
        ▼
versioned features ───────────────┐
        │                         │
        ▼                         ▼
explainable rule detectors   optional validated model
        │                         │
        └──── independent families┘
                      │
                      ▼
              review priority
```

Training never occurs in the server. A model must be produced offline by `cmd/evaluate`, pass strict artifact validation, and match the analyzer feature schema. Rule explanations remain available when a model is configured.

## Visibility modes

Each match records one of:

- `geometry`: a map sidecar was loaded; static segment tracing is available.
- `geometry-unavailable`: geometry was configured but the map sidecar failed; spotted state and demo flags were used.
- `fallback`: no geometry directory was configured; spotted state and demo flags were used.

The active-smoke model operates in every mode. Geometry is static and does not reconstruct doors, breakables, player occlusion, sound, voice, radar, or teammate knowledge.

## Persistence

`data/state.json` contains jobs, matches, and watched-file fingerprints:

```json
{
  "version": 1,
  "jobs": {},
  "matches": {},
  "importedFiles": {}
}
```

Writes use a temporary sibling, file sync, owner-only permissions where supported, and atomic rename. JSON is intentionally transparent for a local installation. SQLite becomes preferable at tens of thousands of reports, frequent concurrent queries, tick-level retention, or nontrivial migrations.

Raw replay copies live under `data/uploads/<job-id>/` only for the job lifecycle unless `KEEP_DEMOS=true`.

## Concurrency and determinism

- HTTP requests are concurrent.
- Analysis workers are configurable from one to eight.
- Each parser uses sequential event dispatch (`MsgQueueBufferSize = 0`).
- One collector is confined to one parser worker.
- Store mutations are serialized.
- Progress persistence is throttled.
- Model training and split assignment are deterministic for fixed input, options, and seed, except for generated timestamps in artifacts/reports.

## Trust boundaries

Replay files are untrusted binary input. Controls include extension allow-listing, request limits, normalized names, private job directories, no shell execution with uploaded names, parser panic handling, HTTP panic recovery, and automatic cleanup. A parser vulnerability remains possible; run the app unprivileged.

The browser escapes replay-derived text and uses a restrictive Content Security Policy. The server has no authentication, so loopback binding is a security boundary. LAN or hosted use requires authentication, authorization, per-user storage, rate limits, durable queues, and isolation of replay parsing.

## Extension seams

- A Steam importer should enqueue a downloaded replay through `jobs.Manager`; it should not call storage or parser internals directly.
- A geometry extractor should emit the documented sidecar schema and provenance; it should not be embedded in scoring.
- New model families should consume a new explicit feature-schema version.
- Hosted deployments can replace JSON with SQL and the in-process queue with a durable worker queue while retaining the report and API concepts.
