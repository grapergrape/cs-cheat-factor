# Validation and calibrated models

The repository provides the machinery for repeatable validation; it does not ship a production calibrated model. A trustworthy model requires a substantially larger, independently reviewed corpus than the included external regression fixtures.

## Validation layers

### Unit tests

Synthetic tests cover angular wraparound, per-victim acquisition and snaps, event-link behavior, smoke intersections, geometry traces, detector status and reliability, false-negative rage shapes, false-positive guardrails, family fusion, artifact validation, corpus splitting, model training, API aggregation, persistence, uploads, and importer behavior.

Run:

```bash
go test ./...
go test -race ./...
```

### Real-demo regression

`cmd/regression` analyzes raw replays and asserts player-specific priorities, victim-link coverage, view mismatches, and detector floors, plus match-wide legitimate ceilings. The checked manifest currently defines:

- A Valve Inferno rage/anti-aim fixture with three named positive player expectations
- A public tournament Inferno fragment with a conservative maximum priority

The raw demos are external because they are large and may have redistribution constraints. Their expected SHA-256 hashes are stored in `testdata/regression/manifest.json`.

```bash
go run ./cmd/regression \
  -manifest ./testdata/regression/manifest.json \
  -demo-dir /path/to/demos
```

A regression fixture is a software gate, not a representative accuracy estimate.

### Labeled-corpus evaluation

`cmd/evaluate` loads reviewed player labels from analyzer report JSON, assigns or validates player-and-match-disjoint splits, trains a regularized logistic ranker, fits isotonic calibration on an independent split, selects a threshold on a selection split, and evaluates an untouched test split.

## Corpus manifest

Schema version: `detector-corpus-v1`.

```json
{
  "version": "detector-corpus-v1",
  "examples": [
    {
      "reportPath": "reports/match-a.json",
      "matchId": "match_optional_integrity_check",
      "fileSha256": "optional_full_demo_hash",
      "steamId": "76561190000000001",
      "class": "positive",
      "behaviors": ["rage", "anti-aim"],
      "tier": "verified-controlled",
      "source": "controlled-test",
      "reviewer": "reviewer-id",
      "matchTime": "2026-06-12T18:30:00Z"
    },
    {
      "reportPath": "reports/match-b.json",
      "steamId": "76561190000000002",
      "class": "negative",
      "tier": "expert-legitimate",
      "source": "consented-player",
      "reviewer": "reviewer-id",
      "matchTime": "2026-06-13T19:00:00Z"
    }
  ]
}
```

Required fields are `reportPath`, `steamId`, `class`, and `tier`. `class` must be `positive` or `negative`. `matchId` and `fileSha256` add provenance checks. `matchTime` should be the actual match time; without it, report analysis time is available for assignment but the output is explicitly not considered a strict future holdout.

Reports may be bare `MatchReport` JSON from `cmd/analyze` or API envelopes shaped as `{ "match": ... }`.

### Explicit splits

An entry may set `split` to `train`, `selection`, `calibration`, or `test`. If any entry uses an explicit split, every entry must use one. Neither a Steam ID nor a match can appear in more than one split.

Without explicit splits, the evaluator builds connected components across player IDs and matches. All examples for one Steam ID and all labeled players from one match stay together, including transitive links across repeat players. The newest components are reserved for test according to `-future-fraction`; remaining components are deterministically hashed into 70% training, 15% selection, and 15% calibration buckets.

For a strict future holdout, every test example's `matchTime` must be at or after every non-test example's `matchTime`. The evaluator records and warns when this condition is not met.

## Label policy

Labels must be independent of detector output. Acceptable positive sources include controlled test environments, reliable public cases with documented provenance, and multi-reviewer expert decisions with timestamp annotations. A score above a threshold is not a valid positive label.

The corpus should include:

- Legitimate players across skill, role, sensitivity, weapon, map, network, and demo-source cohorts
- Elite aimers and unusual-but-legitimate play, not only average negatives
- Separately tagged rage, spin/anti-aim, snap assistance, trigger assistance, information assistance, movement automation, and mixed behavior
- Weak and adversarial behaviors such as smoothing, randomized delays, intermittent activation, and deliberate dilution
- Multiple game builds and a clearly identified future-time test set

Human reviews should retain decision, uncertainty, behavior tags, timestamps, available audio/team context, reviewer ID, and disagreement resolution. Measure inter-reviewer agreement before treating labels as ground truth.

## Training command

```bash
go run ./cmd/evaluate \
  -manifest ./corpus/manifest.json \
  -report ./data/evaluation-report.json \
  -model ./data/ranking-model.json \
  -model-version ranking-2026-07 \
  -future-fraction 0.20 \
  -target-fpr 0.01 \
  -minimum-calibration 100
```

The evaluator refuses:

- Missing or unknown splits
- Empty splits
- Player leakage across splits
- A split without both classes
- Incomplete reports or reports not generated with the current feature schema
- Fewer calibration examples than configured
- Invalid optimization settings
- An artifact that fails runtime validation

The model and evaluation report are written atomically.

## Reported metrics

For train, selection, calibration, and test splits, the report includes:

- Examples and class counts
- True/false positives and negatives
- Accuracy, precision, recall, specificity, false-positive rate, and F1
- ROC-AUC and PR-AUC
- Brier score and expected calibration error

It also includes a selection-set threshold sweep, test recall by behavior and tier, and positive/negative training means for every model feature. The selected threshold is the highest-recall threshold meeting the configured selection-set false-positive target.

Never select a deployment threshold from the final test set.

## Minimum release gates

### Evidence correctness

- At least 95% of current known-good demos parse to complete reports
- Player, round, shot, damage, and kill counts match manual spot checks
- Repeated analysis of one file with one binary and configuration is deterministic
- Each retained evidence kind has manually verified representative timestamps
- Demo-source-specific view-angle fidelity is documented

### Review queue

- False-positive rate has a confidence interval on a representative legitimate test cohort
- Recall is reported separately for every behavior and severity tier
- Results are stratified by skill, weapon class, map, demo source, match size, and game build
- Threshold workload is reported as reviews per 1,000 players/matches
- All known regression positives pass and legitimate ceilings remain stable

### Calibrated model

- Player- and match-disjoint train, selection, calibration, and test sets
- At least 100 calibration examples; substantially more for deployment
- Strict future-time holdout using actual match times
- Both classes and important behavior cohorts in every evaluative split
- Calibration error and reliability diagrams on untouched data
- Drift checks after CS2 or parser updates
- Model card recording provenance, exclusions, label policy, population, build range, metrics, threshold, and known failure modes

### Public or enforcement-adjacent use

- Independent external review
- Published false-positive behavior and uncertainty
- Appeal/correction mechanism
- Privacy, legal, and platform-terms review
- No automatic bans or public accusations from detector output

## Drift and retraining

The feature schema, parser version, rules version, geometry hash, model version, and demo build are stored so changes can be traced. Re-run the untouched and future test sets after:

- CS2 networking, demo, animation, weapon, smoke, or map updates
- Parser-library upgrades
- Feature or event-link changes
- Threshold or geometry changes
- Material shifts in player population or demo source

A model artifact whose feature schema differs from the analyzer is rejected rather than silently reused.
