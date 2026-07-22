# Troubleshooting

## The page does not open

Confirm the application log contains:

```text
local application started address=http://127.0.0.1:8080
```

Check health:

```bash
curl http://127.0.0.1:8080/api/health
```

If port 8080 is in use:

```bash
ADDR=127.0.0.1:8081 go run ./cmd/server
```

For Docker, change the left side of the port mapping:

```yaml
ports:
  - "127.0.0.1:8081:8080"
```

## Go reports that version 1.24 is required

Install Go 1.24+ or use Docker Compose:

```bash
docker compose up --build
```

The pinned demo parser v5 line requires a current Go toolchain.

## Module download fails

Check internet access, proxy settings, and Go environment:

```bash
go env GOPROXY GOPRIVATE GONOSUMDB
```

Retry:

```bash
go clean -modcache
go mod download
```

Do not disable checksum verification as a routine fix.

## Upload rejected

Accepted names end with:

```text
.dem
.dem.bz2
```

The multipart request is limited by `MAX_UPLOAD_MB` plus a small allowance for form overhead. Raise it locally only when needed:

```dotenv
MAX_UPLOAD_MB=1200
```

Restart the app after changing environment values.

## Upload completes but analysis fails

Open **Recent analysis jobs** and read the stored error. Common causes:

- File is not actually a CS2 demo
- Download is incomplete
- Compression is corrupt
- Replay is from an unsupported/older format
- CS2 updated and the parser needs an update
- Disk filled during upload or decompression
- Application was shut down mid-analysis

Keep a copy of the original replay outside `data/uploads`; private job files are removed by default after failure.

For parser diagnostics:

```dotenv
LOG_LEVEL=debug
KEEP_DEMOS=true
```

Restart, re-submit, and inspect logs. Disable retention afterward.

## A job says it was interrupted after restart

Queued and running jobs are not resumed. On startup they are marked failed because worker parser state cannot be reconstructed safely. Submit the source replay again.

## Watch folder does not import

Check:

1. `CS2_DEMO_WATCH_DIR` is an absolute path for native use.
2. The directory exists and is readable.
3. Filename ends in `.dem` or `.dem.bz2`.
4. File size and modification time remain stable for two scans.
5. `WATCH_INTERVAL` has elapsed.
6. The source fingerprint was not already imported.
7. The watch directory is separate from `DATA_DIR`; overlapping paths are rejected at startup.

Enable debug logging.

For Docker, confirm the watch overlay is included:

```bash
docker compose -f docker-compose.yml -f docker-compose.watch.yml config
```

Inspect the resulting `/watch` volume and `CS2_DEMO_WATCH_DIR=/watch` environment value.

## A changed file with the same name is not imported

The fingerprint includes path, size, and modification time. A changed size or modification time should create a new fingerprint. Some copy tools preserve both values. Rename the source file or copy it through a tool that updates modification time.

The final match report is deduplicated by SHA-256-derived match ID, so byte-identical replays overwrite the same report rather than creating duplicates.

## State file is corrupt

The application normally writes through a temporary file and rename. Corruption can still occur after disk or filesystem failure.

1. Stop the application.
2. Copy `data/state.json` for investigation.
3. Validate it:

```bash
python -m json.tool data/state.json >/dev/null
```

4. Restore a backup, or remove the file to start with empty state.

There is no automatic repair migration in the first release.

## Reports make the state file large

Each progress update rewrites state, and every report contains diagnostics and bounded evidence. For a large library:

- Delete unneeded reports.
- Reduce evidence retention in code.
- Move the `Store` implementation to SQLite.
- Avoid increasing evidence limits without measuring report size.

## Scores look too high or low

Do not tune based on one player or match. Confirm sample counts, weapon mix, and evidence first. Then copy the rule file:

```bash
cp config/rules.example.json config/rules.local.json
```

Change thresholds conservatively, assign a new version, and compare against a legitimate baseline corpus. Old and new scores are not directly comparable unless the same rules version was used.

Also check detector `status`, reliability, victim-link coverage, feature schema, visibility mode, and model version. A high strength with low reliability is different from repeated stable evidence.

## Information score or visibility seems wrong

Open the report's visibility field first:

- `fallback` means spotted state and demo flags were used.
- `geometry-unavailable` means configuration exists but that map failed to load; inspect parser warnings.
- `geometry` means the named sidecar and short geometry hash were used.

Spotted state is not line of sight. Static geometry can be stale and does not model sound, communication, dynamic props, common angles, or prior information. Treat it as review context only.

## Ranking model prevents startup

The app deliberately fails closed on invalid model artifacts. Run the evaluator again and inspect the exact startup error. Common causes are:

- Fewer calibration examples than the artifact minimum
- A feature schema older than `features-v2`
- Player leakage across splits
- Missing classes
- Non-finite coefficients or invalid scales
- Non-monotonic calibration points

Remove `MODEL_FILE` to run the explainable rule engine without a model. Do not hand-edit validation fields merely to make an artifact load.

## Geometry directory prevents startup

`MAP_GEOMETRY_DIR` itself must exist and be a directory. An absent sidecar inside a valid directory is only a per-match warning. In Compose, use a path visible inside the container, normally `/app/data/geometry`, not the host path.

## Docker data is owned by another user

The runtime container is non-root, but bind-mount behavior varies by platform. Prefer Docker-managed volumes or adjust host directory ownership/permissions deliberately. Do not run the app as root merely to bypass permissions.

## Need a clean reset

Stop the app and remove `data/`. This deletes all reports, jobs, fingerprints, and retained private demos.
