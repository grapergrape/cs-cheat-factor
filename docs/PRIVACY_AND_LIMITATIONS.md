# Privacy, safety, and limitations

## Data processed

A replay can contain or expose:

- Player display names
- SteamID64 identifiers
- Team/side assignments
- Positions, view angles, shots, damage, kills, and movement events
- Match metadata and server strings
- Chat or other event data that the underlying parser may encounter

This application intentionally stores only the report fields defined in `internal/model`. It does not retain chat or voice content. Raw replays are deleted by default after processing.

## Local files

Default paths:

```text
data/state.json
data/uploads/<job-id>/<demo>
```

`state.json` includes reports, jobs, and watched-file fingerprints. It should be treated as personal data if reports identify real players.

The JSON state file is created with owner-only file permissions where the operating system honors them. Directory and backup permissions remain the operator's responsibility.

## Network behavior

At runtime, the application itself does not need to contact a cloud service. The embedded UI performs same-origin requests only. The first source build downloads Go dependencies; Docker does the same during image build.

The default native listener is loopback-only. Docker publishes the container port only to host loopback.

## Raw replay retention

Default:

```dotenv
KEEP_DEMOS=false
```

The application's private job copy is removed after success or failure. A watched source file is never deleted. Multipart parser temporary files are removed after the request.

When retention is enabled, deleting a report through the UI does not delete the retained job directory. Manage retained files separately.

## Public accusations

Do not publish review priority as a claim that a player is cheating. Reasons include:

- Rule priority is not a probability; an optional calibrated rank is population- and time-specific.
- Replay data cannot reveal client-side software directly.
- Legitimate skill and context can resemble automation.
- Voice and teammate information are incomplete.
- Timing is affected by demo sampling and network conditions.
- Current thresholds are not population-validated.

A responsible interface should show evidence, sample size, model/rules version, limitations, and an appeal or correction path if reports ever leave the local machine.

## Automatic enforcement

Never connect this prototype directly to bans, kicks, matchmaking restrictions, reputation penalties, or public blacklists.

Before even considering automated enforcement, a system would need independently audited accuracy, calibrated probabilities, representative labels, resistance to evasion, operational monitoring, due process, and a very low measured false-positive rate. Replay-only heuristics are not sufficient.

## Awareness and wall information

The current awareness signal is deliberately weak and capped. The demo's spotted-state field is not a line-of-sight test. A target may be anticipated legitimately because of:

- Footsteps or weapon sounds
- Grenades and utility
- Team communication
- Map timing
- Common angles
- Earlier information
- Enemy patterns
- Luck

Optional static map geometry and approximate active-smoke volumes improve obstruction context, but they still do not reconstruct sound or information flow. Geometry can be stale and cannot model dynamic doors, breakables, or teammate knowledge. Describe this detector only as an information/awareness proxy.

## Small-sample risk

The app provides `insufficient`, `low`, `medium`, or `high` sample confidence. Even “high” only means many relevant events occurred. It does not guarantee that the rules are correct for the player's weapon mix, role, sensitivity, skill, or match context.

Multi-match percentiles and recurrence are generally less noisy than one match, but they still inherit systematic detector errors.

## Security limitations

This first release has no authentication. Do not bind it to a public interface.

Replay parsing is a complex binary-input workload. Run as an unprivileged user and keep the parser dependency updated after reviewing changelogs. Docker uses a non-root distroless runtime.

The service does not currently include:

- Per-IP rate limiting
- Malware scanning
- Authentication or authorization
- TLS termination
- Multi-user isolation
- Quotas
- Sandboxed worker processes
- Resource cgroups outside Docker configuration

These are required design topics before hosting.

## Deletion

To delete one report, use its match page in the UI or:

```bash
curl -X DELETE http://127.0.0.1:8080/api/v1/matches/MATCH_ID
```

To erase all local data, stop the app and remove `data/`.

## Legal review

A hosted service that processes identifiable players, builds profiles for nonusers, or publishes accusations may trigger privacy, consumer-protection, defamation, platform-terms, and data-retention obligations depending on jurisdiction. Obtain appropriate legal review before public launch.
