# Contributing

## Principles

Contributions should preserve these project rules:

- Scores are review signals, not cheating verdicts.
- Every detector documents its limitations.
- Weak contextual detectors are capped.
- Raw evidence and sample size remain inspectable.
- Local privacy and loopback defaults come before convenience.
- No automatic ban or public blacklist integration.
- Changes to thresholds receive a new rules version.

## Development setup

Use Go 1.24+ and Node 22+ for the JavaScript syntax check.

```bash
go mod download
make check
```

Run locally:

```bash
make run
```

## Pull requests

A focused pull request should include:

1. Problem statement
2. Design and tradeoffs
3. Tests
4. Documentation updates
5. Sample-size and false-positive considerations for detector changes
6. Before/after benchmark for parser hot paths

## Detector changes

Do not add a detector using only intuition. Include:

- Exact feature definition
- Unit and scale
- Sampling behavior
- Minimum sample count
- Threshold rationale
- Known legitimate explanations
- Evidence rendering
- Cap or weight rationale
- Validation dataset plan

Avoid names such as `wallhackDetected` or `aimbotProbability` unless the underlying claim is scientifically supported and calibrated. Prefer descriptive terms such as `occludedTrackingSignal` or `snapLikeRate`.

## Go style

- Run `gofmt`.
- Handle errors with context.
- Keep parser callbacks small.
- Keep scoring pure and testable.
- Avoid global mutable state.
- Use bounded slices for retained evidence.
- Do not log secrets or private file contents.

## Web style

- No external CDN dependencies in the local build.
- Escape all replay-derived strings.
- Preserve keyboard accessibility and semantic controls.
- Keep the Content Security Policy restrictive.
- Do not hide detector limitations behind tooltips only.

## Commit hygiene

Do not commit:

- `.dem` files
- Player datasets without consent and provenance
- Steam authentication codes
- Steam API keys
- Account cookies or session files
- `data/state.json`
- Private review notes that identify players unnecessarily
