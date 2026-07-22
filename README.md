# CS2 Demo Reviewer

A local-first Counter-Strike 2 replay review tool. It parses `.dem` and `.dem.bz2` files, extracts versioned behavioral features for every player, assigns an explainable 0–100 review priority, and points a human reviewer to the relevant rounds and timestamps.

> Review priority is a triage index. It is not proof of cheating, a ban recommendation, or—unless a separately validated model is configured—a probability. Even a calibrated model is valid only for the labeled population and time period recorded in its artifact.

## What is implemented

- Victim-linked shots instead of nearest-enemy-only aim attribution
- Per-victim acquisition, snap, view-direction mismatch, and target-switch measurements
- Spin, extreme-pitch, high-yaw-speed, jump-timing, outcome, no-scope, smoke, and penetration context
- Per-weapon and per-round feature summaries under `features-v2`
- Explicit detector states (`available`, `insufficient`, `unavailable`, `invalid`) and continuous reliability
- Independent rage, aim, trigger, information, movement, statistical, and optional model families
- A conservative extreme-outcome guardrail for obvious rage configurations
- Active-smoke segment tests and optional static map-geometry ray tracing
- Player-and-match-disjoint corpus splitting, logistic ranking, independent isotonic calibration, threshold selection, and holdout metrics
- Multi-match profiles using a 90th-percentile signal plus a bounded recurrence bonus
- A local browser dashboard, upload queue, watched-folder ingestion, and atomic JSON persistence
- Standalone analysis, evaluation, and real-demo regression commands

The app cannot inspect a client computer, identify loaded cheat software, reconstruct voice or sound information, or play CS2 demos in a browser. Evidence timestamps can be checked with the CS2 client.

## Screenshots

### Overview

![CS2 Demo Reviewer overview with demo upload, analysis queue, and recent reports](docs/images/overview.png)

### Match report

![Match report showing analysis metadata and ranked player review priorities](docs/images/match-report.png)

### Evidence timestamps

![Evidence timeline showing suspicious events with rounds, replay times, ticks, and detector metrics](docs/images/evidence-timestamps.png)

## Run with Docker

Requirements: Docker Engine or Docker Desktop with Compose.

```bash
docker compose up --build
```

Open `http://127.0.0.1:8080`. Reports persist in `./data`; raw uploaded demos are removed after processing unless `KEEP_DEMOS=true`.

## Run natively

Requirements: Go 1.24 or newer and internet access for the first module download.

```bash
./scripts/run-local.sh
```

On Windows PowerShell:

```powershell
.\scripts\run-local.ps1
```

## Analyze a replay

In the dashboard, drop a `.dem` or `.dem.bz2` file into the upload area, wait for the background job to complete, and open the report. Expand a player to inspect detector strength, measurement reliability, family scores, coverage, weapon and round context, and bounded evidence timestamps.

The standalone command emits the same report schema:

```bash
go run ./cmd/analyze \
  -demo ./match.dem \
  -output ./reports/match.json
```

Optional inputs:

```bash
go run ./cmd/analyze \
  -demo ./match.dem \
  -rules ./config/rules.local.json \
  -model ./data/ranking-model.json \
  -geometry-dir ./data/geometry \
  -output ./reports/match.json
```

## Automatic local folder import

Set an absolute directory in `.env`:

```dotenv
CS2_DEMO_WATCH_DIR=/absolute/path/to/demos
```

For Docker, use the watch overlay:

```bash
CS2_DEMO_WATCH_DIR=/absolute/path/to/demos \
  docker compose -f docker-compose.yml -f docker-compose.watch.yml up --build
```

A file must have stable size and modification time across two scans before it is copied into the normal job queue. The source file is never modified. The watch directory and `DATA_DIR` cannot contain one another.

## Review-priority semantics

Each detector emits anomaly strength and reliability separately. Missing evidence is unavailable—not a zero-valued normal observation. Detector scores are reliability-adjusted with noisy-OR inside independent behavior families. Review priority starts at the strongest family, gains a small bounded bonus when multiple families corroborate one another, and can be raised by the explicit rage guardrail.

Default labels are:

| Priority | Label |
|---:|---|
| 0–29 | low signal |
| 30–54 | mild anomaly |
| 55–74 | review recommended |
| 75–100 | strong anomaly |

Coverage is an average of measurable detector reliability. Confidence describes feature coverage only; it is not confidence that a player cheated. See [detector design](docs/DETECTORS.md) for formulas and limitations.

## Train and evaluate a calibrated ranking model

Create independently reviewed labels that point to analyzer reports, then run:

```bash
go run ./cmd/evaluate \
  -manifest ./corpus/manifest.json \
  -report ./data/evaluation-report.json \
  -model ./data/ranking-model.json \
  -model-version ranking-2026-07 \
  -target-fpr 0.01
```

The command refuses empty splits, player or match leakage, missing classes, or fewer than 100 independent calibration examples by default. It reports confusion counts, precision, recall, specificity, false-positive rate, F1, ROC-AUC, PR-AUC, Brier score, expected calibration error, threshold sweeps, and recall by behavior and tier. It warns when the test set is small or not a strict future-time holdout.

Do not weaken `-minimum-calibration` for a production model. The option exists for unit tests and controlled experiments. See [validation and calibration](docs/VALIDATION.md).

## Optional map geometry

Set `MAP_GEOMETRY_DIR` to a directory of `<map>.geometry.json` sidecars. With Compose, put them under the mounted data directory and use `/app/data/geometry`:

```bash
mkdir -p data/geometry
MAP_GEOMETRY_DIR=/app/data/geometry docker compose up --build
```

Without a valid sidecar for the replay's map, analysis falls back explicitly to demo spotted state and kill flags. See [map geometry](docs/MAP_GEOMETRY.md) for the schema and limitations.

## Configuration

| Variable | Default | Purpose |
|---|---:|---|
| `APP_UID` / `APP_GID` | `1000` | Compose process identity for bind-mounted data |
| `ADDR` | `127.0.0.1:8080` | HTTP listen address |
| `DATA_DIR` | `./data` | State and private job directory |
| `MAX_UPLOAD_MB` | `750` | Replay upload limit |
| `WORKERS` | `1` | Concurrent analyzers, 1–8 |
| `KEEP_DEMOS` | `false` | Retain private replay copies |
| `RULES_FILE` | empty | Optional scoring-rule JSON |
| `MODEL_FILE` | empty | Optional validated ranking-model JSON |
| `MAP_GEOMETRY_DIR` | empty | Optional map-geometry sidecar directory |
| `CS2_DEMO_WATCH_DIR` | empty | Optional recursively watched directory |
| `WATCH_INTERVAL` | `10s` | Watched-folder scan interval |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |

Copy `config/rules.example.json` before changing rules and give every threshold set a distinct `version`. The legacy `weights` object is retained for configuration compatibility; v2 priority uses independent-family fusion rather than a weighted average.

## Development

```bash
make check
make build
```

The checks cover Go formatting, unit tests, vet, and browser JavaScript syntax. The real-demo regression runner uses external fixtures because the replays are too large to commit:

```bash
go run ./cmd/regression \
  -manifest ./testdata/regression/manifest.json \
  -demo-dir /path/to/regression-demos
```

## Repository layout

```text
cmd/server/          local web application
cmd/analyze/         standalone replay-to-report CLI
cmd/evaluate/        corpus training and evaluation CLI
cmd/regression/      labeled real-demo regression runner
internal/demoparser/ replay parsing and feature extraction
internal/scoring/    explainable detectors and family fusion
internal/ranking/    versioned calibrated model runtime
internal/evaluation/ corpus loading, splitting, training, and metrics
internal/visibility/ optional static geometry ray tracing
internal/httpapi/    REST API and multi-match aggregation
web/static/          embedded no-build browser UI
```

## Privacy and limits

The server binds to loopback by default and has no authentication. It sends no telemetry and loads no external browser assets. Reports contain player names, Steam IDs, event statistics, and timestamps. Do not expose the service to an untrusted network or publish accusations based on its output.

Major sources of uncertainty include demo interpolation and event ordering, observer-angle fidelity, recoil and spread, legitimate flicks and pre-aim, sensitivity, sound and teammate information, static-geometry mismatch, smoke approximation, skill cohort, and game updates. One match is not enough for a player-level conclusion.

## Documentation

- [Architecture](docs/ARCHITECTURE.md)
- [Detector and score design](docs/DETECTORS.md)
- [Validation and calibrated models](docs/VALIDATION.md)
- [Map geometry sidecars](docs/MAP_GEOMETRY.md)
- [Local HTTP API](docs/API.md)
- [Local setup](docs/LOCAL_SETUP.md)
- [Privacy and limitations](docs/PRIVACY_AND_LIMITATIONS.md)
- [Steam import roadmap](docs/STEAM_IMPORT_ROADMAP.md)
- [Troubleshooting](docs/TROUBLESHOOTING.md)
