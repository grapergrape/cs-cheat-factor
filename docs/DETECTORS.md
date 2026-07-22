# Detector and scoring design

## Output doctrine

The primary 0–100 value is **review priority**: a queue-ordering index for human replay inspection. It is not a cheating probability, proof that software was present, or an automatic-enforcement signal.

Three values must be read together:

- **Strength**: how anomalous a detector's measured pattern is under the configured engineering thresholds.
- **Reliability**: how much relevant evidence was observed.
- **Status**: `available`, `insufficient`, `unavailable`, or `invalid`.

An unavailable detector is excluded from fusion. It is never converted into an observed-normal zero. Confidence and coverage refer only to measurement volume.

## Versioned features

New reports use analyzer `0.2.0-features` and feature schema `features-v2`. The schema contains:

- Coverage counts for live frames, valid view/target frames, weapon fire, victim-linked shots, ambiguous or unlinked damage, and geometry traces
- Per-victim aim, acquisition, snap, view mismatch, and target-switch features
- View speed, acceleration, pitch, sustained rotation, and shots during extreme view state
- Visibility, active-smoke, penetration, and optional geometry context
- Per-weapon shot, hit, kill, scope, no-scope, wallbang, and smoke summaries
- Per-round outcome and maximum-yaw summaries

Saved reports retain the analyzer, feature, rules, geometry, and optional model versions needed to interpret them later.

## Replay event association

### Shot-to-victim links

`WeaponFire`, `PlayerHurt`, `BulletDamage`, and `Kill` events can arrive in different orders. The collector keeps a bounded queue of recent ballistic shots and a deferred-damage queue. It links damage to the newest compatible shot inside 350 ms and marks links inside the 100 ms ambiguity window.

A bullet that damages more than one victim counts as one linked shot and one multi-hit shot. Additional victims contribute victim context but do not fabricate same-bullet target switches. Grenades, knives, equipment, world damage, and self-damage are excluded.

The UI exposes linked, unlinked, ambiguous, and multi-hit counts so reviewers can assess event fidelity.

### Per-victim frame history

At each valid live frame, the collector stores view yaw/pitch, approximate eye position, and target geometry for every alive enemy—not only the closest enemy. When a shot is linked, aim measurements are recomputed against the player actually damaged.

For shooter eye position `P` and victim eye position `T`, target yaw and pitch derive from `T - P`. Angular error is:

```text
sqrt(shortestYawDelta² + shortestPitchDelta²)
```

Yaw wraparound uses the shortest signed delta.

## Detector reliability

For `n` opportunities and a configured half-reliability count `h`:

```text
reliability = 100 × n / (n + h)
```

This avoids hard score cliffs such as “29 shots means no detector, 30 shots means full detector.” A detector may be `insufficient` below its stable sample count while still contributing a small reliability-adjusted signal.

Rates use a small detector-specific prior:

```text
adjusted rate = (positives + prior mean × prior samples)
                / (opportunities + prior samples)
```

The prior reduces extreme rates from tiny samples; it is not learned from a representative population yet.

## Aim family

### Victim-linked snap motion (`aim.snap`)

A snap candidate requires a shot-linked victim whose current angular error is at most 0.75°, with a prior error of at least 6° between 20 and 250 ms earlier and view motion of at least 500°/s. Scoring prefers victim-linked first shots of a burst; all linked shots remain available for mismatch and target-switch context.

The score ramps the adjusted snap rate from the configured review to strong thresholds. Demo sampling, sensitivity, target switching, interpolation, and observer-angle fidelity can all create snap-like motion.

### First-shot precision (`aim.precision`)

The detector combines victim-linked first shots where available:

```text
70% very-accurate victim-linked shot rate (error ≤ 0.35°)
30% hit-event rate
```

Both terms use rate shrinkage. Crosshair error is not a hitbox simulation and does not model spread, recoil, lag compensation, or subtick internals.

### Rapid victim switching (`aim.target-switch`)

A target switch occurs when consecutive distinct bullets damage different victims. A switch completed within 300 ms is fast. Multi-hit damage from one bullet is explicitly excluded.

## Trigger family

### Target acquisition timing (`trigger.acquisition`)

For the victim actually damaged, the collector searches backward up to 750 ms for a frame where angular error exceeded 3°. If the shot ends within 1°, the elapsed time is an acquisition sample; 80 ms or less is fast. The denominator is the number of completed acquisition measurements, not all shots, and scoring prefers first shots of a burst.

The detector combines adjusted fast-acquisition rate, inverse-ramped median acquisition time, and on-target shot rate. This is replay-observed acquisition—not direct input latency or proof of a trigger bot.

## Rage family

### Sustained abnormal view rotation (`rage.spin`)

View telemetry records intervals with yaw speed at or above 720°/s, pitch magnitude at or above 88°, maximum angular acceleration, and shots fired during extreme view states.

A sustained-spin window needs at least four same-direction high-speed intervals accumulating 270° within one second. Multiple windows, high-speed rate, extreme-pitch rate, and corroborated extreme-view shots raise the detector. Extreme sensitivity, observer artifacts, malformed angles, and unusual spectator demos must be ruled out manually.

### Victim/view-direction mismatch (`rage.view-mismatch`)

A mismatch is a victim-linked damaging shot at least 45° away from the recorded view direction by default. The detector becomes stable after at least five victim links and ramps strongly as the adjusted mismatch rate approaches 50%.

This catches obvious silent-aim/anti-aim-shaped telemetry but is deliberately source-sensitive. A demo with unreliable observer angles can produce the same signature, so the linked timestamps and parser source must be inspected.

### Extreme outcome conjunction (`rage.outcome-conjunction`)

This explicit guardrail prevents several obvious rage patterns from being diluted by unrelated low families. It requires at least 12 kills and evaluates:

- Weapon-verified sniper no-scope kill rate ≥ 60%
- Wallbang kill rate ≥ 40%
- Through-smoke kill rate ≥ 15%
- Hit-event rate ≥ 75%
- Kill/death ratio ≥ 5
- Sustained abnormal view behavior
- Victim/view mismatch rate ≥ 50% with at least five links

At least one signal must be contextual (no-scope, wall/smoke, view, or mismatch). Two total signals set a 55 review floor; three set a 75 floor, with ten additional points for each further signal up to 100.

The guardrail is intentionally an explainable review floor, not a learned verdict.

## Information family

### Obscured engagement context (`information.context`)

The detector combines adjusted rates for close first shots before the demo spotted flag, through-smoke kills, and wallbang kills. It is capped at 45.

When configured map geometry is available, the report additionally records segment intersections, solid and penetrable obstructions, known hidden shots, and hidden-victim kills. Active smoke grenades are approximated as 144-unit spheres and tested against shooter-to-victim segments.

Neither spotted state nor static geometry reconstructs what the player knew. Sound, teammate vision, voice, radar, prior visibility, dynamic doors, breakables, and map-version mismatch remain important confounders. This family must not be presented as wallhack detection.

### Static-geometry obstruction context (`information.geometry`)

This detector is unavailable unless a valid map sidecar was loaded. It measures how often victim-linked damaging-shot segments intersect configured static geometry, ramps from a 12% adjusted rate toward 50%, and is capped at 45. Its main purpose is to expose repeated geometry-backed obstruction context without pretending to reconstruct player knowledge.

### Active-smoke damage context (`information.smoke-ray`)

For victim-linked damaging shots, this detector measures shooter-to-victim segments crossing an active approximate smoke sphere. It ramps from an 8% adjusted rate toward 35% and is capped at 40. Edge visibility, random spam, sound, timing, and callouts remain legitimate explanations.

## Movement family

### Landing-to-jump timing (`movement.landing-jump`)

An airborne-to-ground transition followed by a jump within 1.5 seconds is an opportunity. A jump is “perfect” inside:

```text
max(50 ms, 2.5 / tick rate seconds)
```

The adjusted perfect-jump rate is capped at 70. Bound inputs, skilled timing, replay quantization, and the selected window can resemble automation.

## Statistical family

### Weapon outcome context (`statistical.outcomes`)

Adjusted hit-event and headshot-per-kill rates contribute equally, with the family capped at 55. Hit events are deduplicated per attacker and server tick and displayed hit rate is bounded at 100%.

Outcome statistics are corroborating context only. Skill, role, weapon mix, opponent quality, and short matches can produce extreme values.

## Optional calibrated-model family

When `MODEL_FILE` points to a valid artifact whose feature schema matches the report, `ranking.calibrated` contributes a separate model family. Runtime input is a fixed 29-feature vector covering outcomes, linkage, victim aim, view behavior, movement, hidden-victim context, penetration, smoke/geometry intersections, and explicit sample-coverage values. The coverage features keep missing telemetry distinguishable from an observed zero rate.

The model is regularized logistic ranking followed by isotonic calibration on a separate calibration split. Runtime loading requires:

- Exact artifact and feature-schema versions
- Exact ordered feature names and finite parameters
- Positive scales and monotonic calibration points
- Both positive and negative labels
- Player- and match-disjoint splits
- At least the artifact's calibration minimum, 100 by default

The calibrated value is meaningful only for a corpus matching the documented label policy, population, demo source, and time period. Rule detectors remain visible and operational with or without a model.

## Family fusion and priority

Within each family, available and insufficient detectors are reliability-adjusted and combined using noisy-OR:

```text
effective detector = strength × reliability
family = 1 − product(1 − effective detector)
```

All values are normalized to 0–1 for the calculation and reported as 0–100 integers.

Review priority starts with the strongest independent family. Each additional family at or above 40 adds eight corroboration points, bounded at 100. The rage conjunction can impose a higher explicit floor. This avoids the earlier failure mode where a strong rage signature was averaged down by unrelated movement or information families.

The legacy `weights` configuration remains parseable for old rule files but is not used by v2 family fusion.

## Coverage, confidence, and labels

Coverage is the mean reliability across expected rule detectors, excluding the explicit rage conjunction and calibrated model. Unavailable or invalid detectors contribute zero coverage, but they still never contribute an observed-normal value to behavior-family scores.

| Coverage | Confidence label |
|---:|---|
| `< 15` | insufficient |
| `15–34` | low |
| `35–64` | medium |
| `65–100` | high |

If nothing is measurable, or coverage is below 15/no detector is stable while priority remains below 55, the player label is `insufficient sample`. A strong guardrail or calibrated-model signal can still enter the review queue with low coverage, which is shown explicitly. Otherwise:

| Priority | Label |
|---:|---|
| `< 30` | low signal |
| `30–54` | mild anomaly |
| `55–74` | review recommended |
| `75–100` | strong anomaly |

## Multi-match aggregation

Profiles aggregate only reports stored in the local library. The base is the player's 90th-percentile match priority. Each additional match at or above 55 contributes an eight-point recurrence bonus, capped at 20. Family summaries are also 90th percentiles.

This favors repeated behavior without letting one low match erase a high-priority match. It is not identity resolution beyond the Steam ID present in the demos and is not a global player verdict.

## Evidence retention

Each player retains at most 40 evidence records and 12 of any one kind. Strong/review evidence can displace lower-severity context when the total is full, and final output is sorted by replay time. Evidence includes round, server tick, replay time, description, severity, and detector-specific metrics. Bounded retention keeps reports manageable; absence from the retained list does not imply an event count of zero.
