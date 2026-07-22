# Map geometry sidecars

Map geometry is optional. It improves the meaning of shooter-to-victim obstruction context but does not turn replay analysis into a wallhack detector.

## Configuration

Set `MAP_GEOMETRY_DIR` to an existing directory. For replay map `de_inferno`, the loader looks for:

```text
<MAP_GEOMETRY_DIR>/de_inferno.geometry.json
```

Native example:

```bash
MAP_GEOMETRY_DIR=./data/geometry go run ./cmd/server
```

Compose mounts `./data` at `/app/data`, so use:

```bash
mkdir -p data/geometry
MAP_GEOMETRY_DIR=/app/data/geometry docker compose up --build
```

If the directory is configured but a map sidecar is absent or invalid, the match records `geometry-unavailable`, adds a parser warning, and falls back to demo spotted state and kill flags. If the directory is not configured, the match records `fallback`.

## Schema

Schema version: `cs2-geometry-v1`.

```json
{
  "version": "cs2-geometry-v1",
  "map": "de_test",
  "source": "exporter-name, map build, and provenance",
  "triangles": [
    {
      "a": [128.0, -64.0, 0.0],
      "b": [128.0, 64.0, 0.0],
      "c": [128.0, 64.0, 128.0],
      "material": "concrete",
      "penetrable": false
    },
    {
      "a": [128.0, -64.0, 0.0],
      "b": [128.0, 64.0, 128.0],
      "c": [128.0, -64.0, 128.0],
      "material": "concrete",
      "penetrable": false
    }
  ]
}
```

See `testdata/geometry/de_test.geometry.json` for a complete minimal fixture.

Fields:

| Field | Meaning |
|---|---|
| `version` | Must equal `cs2-geometry-v1` |
| `map` | Must match the sanitized replay map name |
| `source` | Free-form provenance stored in the match report |
| `triangles` | Non-empty array of non-degenerate static surface triangles |
| `a`, `b`, `c` | CS2 world-space XYZ coordinates |
| `material` | Optional material label for evidence/debugging |
| `penetrable` | Whether an exporter classifies the surface as potentially bullet-penetrable |

The loader rejects unknown versions, map mismatches, empty data, malformed JSON, and degenerate triangles. The report stores a short SHA-256-derived geometry version so later results can be tied to exact sidecar bytes.

## Trace behavior

For each victim-linked shot with valid shooter and target positions, the analyzer traverses a bounding-volume hierarchy and traces the finite segment from shooter eye position to victim eye position using Möller–Trumbore segment/triangle intersection.

It records:

- Geometry trace attempts and completed traces
- Clear versus occluded segments
- Total solid and penetrable obstructions
- First-obstruction distance in retained evidence
- Hidden-victim and recently-visible kill context
- Demo penetration events separately

Any triangle intersection makes the static line segment occluded. `penetrable` does not make the victim visible; it identifies a different obstruction class. The analyzer does not simulate damage loss, weapon penetration power, surface thickness, paired wall faces, or ricochets.

## Producing sidecars

The repository intentionally does not redistribute Valve map assets or claim a universal extractor. An exporter must:

1. Use the same map revision as the demo when possible.
2. Transform vertices into demo world coordinates without scale or axis changes.
3. Include collision-relevant static surfaces and omit decorative/nonblocking geometry.
4. Triangulate surfaces consistently.
5. Document game build, map hash/revision, extraction tool, material mapping, and simplification in `source` or adjacent metadata.
6. Validate known clear and blocked sightlines before using the sidecar for detector context.

Do not label every surface penetrable merely because some weapon can penetrate it. Material, thickness, incidence angle, and weapon all matter; the current boolean is only coarse context.

## Important limitations

Static triangle geometry does not reconstruct:

- Doors, shutters, breakables, moving props, or map scripts
- Player models or teammate occlusion
- Smoke rendering; smoke is modeled separately as approximate spheres
- Fire, flash state, scope obstruction, recoil, spread, or lag compensation
- Sound cues, radar, teammate spotted state, voice, or prior callouts
- The exact map revision when provenance is missing

A geometry-occluded shot can be legitimate because of sound, a callout, prefire, penetration, or stale/mismatched geometry. Treat it as timestamped review context only.

## Performance and data safety

Large unsimplified map exports increase startup memory, BVH construction time, and trace cost even with spatial pruning. Prefer collision surfaces or a validated simplified mesh over render geometry. Geometry files are local trusted configuration, but their contents are still validated and map names are sanitized before path resolution.
