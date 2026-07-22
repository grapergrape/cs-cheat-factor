# Local setup guide

This guide covers Docker and native operation. Docker is the least sensitive to Go versions and operating-system differences.

## Option A: Docker Compose

### 1. Start

From the repository root:

```bash
docker compose up --build
```

The first build downloads Go modules and compiles the application. Open:

```text
http://127.0.0.1:8080
```

### 2. Stop and restart

Stop interactively with `Ctrl+C`, or from another terminal:

```bash
docker compose down
```

Restart:

```bash
docker compose up
```

Reports persist in `./data/state.json`.

Compose runs the container as `APP_UID:APP_GID` (both default to 1000) so the non-root process can write the bind-mounted `./data` directory. On Linux, set those values in `.env` to the owner of the repository if it is not UID/GID 1000.

### 3. Rebuild after code changes

```bash
docker compose up --build
```

### 4. Watch a directory

The base Compose file intentionally mounts only the application data directory. Add the watch overlay:

```bash
CS2_DEMO_WATCH_DIR=/absolute/path/to/demos \
  docker compose -f docker-compose.yml -f docker-compose.watch.yml up --build
```

On PowerShell:

```powershell
$env:CS2_DEMO_WATCH_DIR = "C:\absolute\path\to\demos"
docker compose -f docker-compose.yml -f docker-compose.watch.yml up --build
```

The host directory is mounted read-only at `/watch`. The application copies each stable file into its own private job directory before analysis.

## Option B: native Go

### Requirements

- Go 1.24+
- A supported desktop operating system
- Enough free disk space to temporarily hold the uploaded replay and, for `.bz2`, a decompressed copy

Verify Go:

```bash
go version
```

### macOS or Linux

```bash
./scripts/run-local.sh
```

### Windows PowerShell

```powershell
.\scripts\run-local.ps1
```

### Manual command

```bash
go mod download
go run ./cmd/server
```

## Environment file

Copy the example:

```bash
cp .env.example .env
```

The native launch scripts read `.env`. Docker Compose reads shell variables and Compose's standard `.env` substitution behavior, but only variables referenced by the Compose files are passed into the container.

Example:

```dotenv
ADDR=127.0.0.1:8080
APP_UID=1000
APP_GID=1000
DATA_DIR=./data
MAX_UPLOAD_MB=750
WORKERS=1
KEEP_DEMOS=false
RULES_FILE=./config/rules.local.json
MODEL_FILE=
MAP_GEOMETRY_DIR=
CS2_DEMO_WATCH_DIR=/absolute/path/to/demos
WATCH_INTERVAL=10s
LOG_LEVEL=info
```

## Choosing worker count

Start with one worker. A replay parser can use substantial CPU and memory. Multiple workers help only when several demos are queued and the machine has spare cores and RAM.

```dotenv
WORKERS=2
```

The application enforces a maximum of eight workers. This is a safety bound, not a recommendation.

## Keeping raw demos

By default, the application deletes its private copy after analysis. To retain it:

```dotenv
KEEP_DEMOS=true
```

Retained files remain under:

```text
data/uploads/<job-id>/
```

The source file in a watched directory is never deleted by the application.

The watch directory must be separate from `DATA_DIR`; neither path may contain the other. The application rejects overlapping paths to prevent recursive self-import.

## Custom scoring rules

```bash
cp config/rules.example.json config/rules.local.json
```

Edit the copy and set:

```dotenv
RULES_FILE=./config/rules.local.json
```

Always change the rule-file `version`. Reports save the version they used, which prevents silent comparison between incompatible scoring configurations.

For Compose, copy the rule file under `./data` and pass its container path:

```bash
cp config/rules.example.json data/rules.local.json
RULES_FILE=/app/data/rules.local.json docker compose up --build
```

The `weights` object is retained for compatibility with v1 rule files. The v2 scorer uses independent behavior-family fusion, so changing legacy weights does not change review priority.

## Optional calibrated model

Produce a model with `cmd/evaluate`, then set:

```dotenv
MODEL_FILE=./data/ranking-model.json
```

Startup fails if the artifact is under-calibrated, non-finite, not player-and-match-disjoint, non-monotonic, or built for a different feature schema. With Compose, keep the model under `./data` and use the container path:

```bash
MODEL_FILE=/app/data/ranking-model.json docker compose up --build
```

## Optional map geometry

Create `data/geometry`, add map sidecars, and set:

```dotenv
MAP_GEOMETRY_DIR=./data/geometry
```

With Compose:

```bash
MAP_GEOMETRY_DIR=/app/data/geometry docker compose up --build
```

See [map geometry sidecars](MAP_GEOMETRY.md). A missing map file produces an explicit per-match fallback; it does not prevent analysis.

## Binding to a network interface

The native default is loopback-only:

```text
127.0.0.1:8080
```

Do not change it casually. Binding to `0.0.0.0:8080` exposes an unauthenticated upload and report service to the local network. Before doing that, add authentication, TLS through a trusted reverse proxy, request throttling, stricter upload controls, and a privacy policy.

Docker listens on all interfaces inside the container but publishes only to host loopback:

```yaml
ports:
  - "127.0.0.1:8080:8080"
```

## Backups

Stop the application or ensure no analysis is writing, then copy:

```text
data/state.json
```

If `KEEP_DEMOS=true`, also back up `data/uploads`.

## Reset local state

Stop the app, then remove the data directory:

```bash
rm -rf data
```

PowerShell:

```powershell
Remove-Item -Recurse -Force .\data
```

This permanently removes local reports and retained job files.
