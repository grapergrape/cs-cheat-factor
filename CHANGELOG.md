# Changelog

## 0.2.0-local — 2026-07-21

Detector and review-pipeline overhaul:

- Victim-linked shot, aim, acquisition, view-mismatch, and target-switch features
- Per-weapon and per-round feature documents under the versioned `features-v2` schema
- Explicit detector availability, continuous reliability, independent behavior families, and rage guardrails
- Spin/extreme-view telemetry and verified sniper no-scope context
- Active-smoke ray intersections and optional BVH-accelerated map-geometry ray tracing
- Labeled-corpus CLI with player-and-match-disjoint splits, logistic ranking, isotonic calibration, and holdout metrics
- Optional runtime calibrated model with strict artifact validation
- Multi-match review priority and family aggregation
- Detector, coverage, model, visibility, and weapon detail in the browser UI
- Positive rage-demo and legitimate-demo regression harness

## 0.1.0-local — 2026-07-21

Initial local-first prototype:

- Embedded dashboard and local API
- `.dem` and `.dem.bz2` ingestion
- Background worker queue and progress
- Rule-based multi-component review scores
- Evidence timestamps and detector diagnostics
- Atomic JSON persistence
- Match history and local player profiles
- Recursive watched-folder import
- Docker, native launch scripts, CI, tests, and documentation

Automatic Steam match discovery and download are intentionally deferred.
