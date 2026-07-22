package visibility

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestTraceDetectsBlockingAndPenetrableTriangles(t *testing.T) {
	geometry := &MapGeometry{
		Map: "test",
		triangles: []compiledTriangle{
			compileTriangle(Triangle{
				A: Vec3{5, -2, -2}, B: Vec3{5, 2, -2}, C: Vec3{5, 0, 2},
				Material: "wood", Penetrable: true,
			}),
		},
	}
	result := geometry.Trace(Vec3{0, 0, 0}, Vec3{10, 0, 0})
	if result.Visible || result.Obstructions != 1 || result.PenetrableObstructions != 1 {
		t.Fatalf("unexpected trace result: %+v", result)
	}
	clear := geometry.Trace(Vec3{0, 5, 0}, Vec3{10, 5, 0})
	if !clear.Visible || clear.Obstructions != 0 {
		t.Fatalf("expected clear segment: %+v", clear)
	}
}

func TestBVHTraceMatchesManySurfaces(t *testing.T) {
	triangles := make([]compiledTriangle, 0, 20)
	for index := 1; index <= 20; index++ {
		x := float64(index)
		triangles = append(triangles, compileTriangle(Triangle{
			A: Vec3{x, -1, -1}, B: Vec3{x, 1, -1}, C: Vec3{x, 0, 1},
			Material: fmt.Sprintf("surface-%02d", index),
		}))
	}
	geometry := &MapGeometry{triangles: triangles, root: buildBVH(triangles)}
	if geometry.root == nil || geometry.root.left == nil || geometry.root.right == nil {
		t.Fatal("expected a non-leaf acceleration tree")
	}
	result := geometry.Trace(Vec3{0, 0, 0}, Vec3{21, 0, 0})
	if result.Obstructions != 20 {
		t.Fatalf("expected all 20 surfaces, got %+v", result)
	}
	clear := geometry.Trace(Vec3{0, 5, 0}, Vec3{21, 5, 0})
	if !clear.Visible {
		t.Fatalf("expected the BVH to preserve a clear segment: %+v", clear)
	}
}

func TestLoadFileValidatesAndBuildsGeometry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "de_test.geometry.json")
	data, err := json.Marshal(GeometryFile{
		Version: GeometrySchemaVersion,
		Map:     "de_test",
		Source:  "unit-test",
		Triangles: []Triangle{{
			A: Vec3{5, -2, -2}, B: Vec3{5, 2, -2}, C: Vec3{5, 0, 2},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	geometry, err := loadFile(path, "de_test")
	if err != nil {
		t.Fatalf("load geometry: %v", err)
	}
	if geometry.Source != "unit-test" || geometry.Version == "" || geometry.root == nil {
		t.Fatalf("incomplete loaded geometry: %+v", geometry)
	}
}

func TestSanitizeMapNameRejectsTraversal(t *testing.T) {
	if sanitizeMapName("../../secret") != "secret" {
		t.Fatal("base-name sanitization should isolate the final map name")
	}
	if sanitizeMapName("de_bad/map") != "map" {
		t.Fatal("base-name sanitization should isolate nested paths")
	}
	if sanitizeMapName("de_bad name") != "" {
		t.Fatal("spaces are not valid in sidecar map names")
	}
}
