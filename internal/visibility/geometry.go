package visibility

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

const GeometrySchemaVersion = "cs2-geometry-v1"

type Vec3 [3]float64

type Triangle struct {
	A          Vec3   `json:"a"`
	B          Vec3   `json:"b"`
	C          Vec3   `json:"c"`
	Material   string `json:"material,omitempty"`
	Penetrable bool   `json:"penetrable,omitempty"`
}

type GeometryFile struct {
	Version   string     `json:"version"`
	Map       string     `json:"map"`
	Source    string     `json:"source,omitempty"`
	Triangles []Triangle `json:"triangles"`
}

type Hit struct {
	Distance   float64 `json:"distance"`
	Material   string  `json:"material,omitempty"`
	Penetrable bool    `json:"penetrable"`
}

type TraceResult struct {
	Available              bool  `json:"available"`
	Visible                bool  `json:"visible"`
	Obstructions           int   `json:"obstructions"`
	PenetrableObstructions int   `json:"penetrableObstructions"`
	Hits                   []Hit `json:"hits,omitempty"`
}

type MapGeometry struct {
	Map       string
	Source    string
	Version   string
	triangles []compiledTriangle
	root      *bvhNode
}

type compiledTriangle struct {
	triangle Triangle
	minimum  Vec3
	maximum  Vec3
}

type bvhNode struct {
	minimum   Vec3
	maximum   Vec3
	left      *bvhNode
	right     *bvhNode
	triangles []compiledTriangle
}

type Store struct {
	directory string
	mu        sync.Mutex
	cache     map[string]cacheEntry
}

type cacheEntry struct {
	geometry *MapGeometry
	err      error
}

func NewStore(directory string) *Store {
	return &Store{directory: strings.TrimSpace(directory), cache: make(map[string]cacheEntry)}
}

func (s *Store) Enabled() bool {
	return s != nil && s.directory != ""
}

func (s *Store) Load(mapName string) (*MapGeometry, error) {
	if !s.Enabled() {
		return nil, errors.New("map geometry directory is not configured")
	}
	mapName = sanitizeMapName(mapName)
	if mapName == "" {
		return nil, errors.New("map name is invalid")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cached, exists := s.cache[mapName]; exists {
		return cached.geometry, cached.err
	}
	geometry, err := loadFile(filepath.Join(s.directory, mapName+".geometry.json"), mapName)
	s.cache[mapName] = cacheEntry{geometry: geometry, err: err}
	return geometry, err
}

func loadFile(path, expectedMap string) (*MapGeometry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("geometry sidecar not found for %s", expectedMap)
		}
		return nil, fmt.Errorf("read map geometry: %w", err)
	}
	var file GeometryFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode map geometry: %w", err)
	}
	if file.Version != GeometrySchemaVersion {
		return nil, fmt.Errorf("unsupported geometry schema %q", file.Version)
	}
	if sanitizeMapName(file.Map) != expectedMap {
		return nil, fmt.Errorf("geometry map %q does not match %q", file.Map, expectedMap)
	}
	if len(file.Triangles) == 0 {
		return nil, errors.New("geometry sidecar contains no triangles")
	}
	compiled := make([]compiledTriangle, 0, len(file.Triangles))
	for index, triangle := range file.Triangles {
		if degenerate(triangle) {
			return nil, fmt.Errorf("geometry triangle %d is degenerate", index)
		}
		compiled = append(compiled, compileTriangle(triangle))
	}
	hash := sha256.Sum256(data)
	return &MapGeometry{
		Map:       expectedMap,
		Source:    file.Source,
		Version:   hex.EncodeToString(hash[:8]),
		triangles: compiled,
		root:      buildBVH(compiled),
	}, nil
}

func (g *MapGeometry) Trace(from, to Vec3) TraceResult {
	if g == nil {
		return TraceResult{}
	}
	direction := subtract(to, from)
	length := magnitude(direction)
	if length <= 1e-9 {
		return TraceResult{Available: true, Visible: true}
	}
	segmentMin := Vec3{math.Min(from[0], to[0]), math.Min(from[1], to[1]), math.Min(from[2], to[2])}
	segmentMax := Vec3{math.Max(from[0], to[0]), math.Max(from[1], to[1]), math.Max(from[2], to[2])}
	hits := make([]Hit, 0, 4)
	traceTriangles := func(triangles []compiledTriangle) {
		for _, triangle := range triangles {
			if !boxesOverlap(segmentMin, segmentMax, triangle.minimum, triangle.maximum) {
				continue
			}
			fraction, ok := segmentTriangleIntersection(from, direction, triangle.triangle)
			if !ok || fraction <= 1e-5 || fraction >= 1-1e-5 {
				continue
			}
			hits = append(hits, Hit{
				Distance:   fraction * length,
				Material:   triangle.triangle.Material,
				Penetrable: triangle.triangle.Penetrable,
			})
		}
	}
	if g.root != nil {
		g.root.trace(from, to, traceTriangles)
	} else {
		traceTriangles(g.triangles)
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Distance < hits[j].Distance })
	hits = deduplicateHits(hits)
	penetrable := 0
	for _, hit := range hits {
		if hit.Penetrable {
			penetrable++
		}
	}
	return TraceResult{
		Available:              true,
		Visible:                len(hits) == 0,
		Obstructions:           len(hits),
		PenetrableObstructions: penetrable,
		Hits:                   hits,
	}
}

func buildBVH(triangles []compiledTriangle) *bvhNode {
	if len(triangles) == 0 {
		return nil
	}
	minimum, maximum := triangleBounds(triangles)
	node := &bvhNode{minimum: minimum, maximum: maximum}
	if len(triangles) <= 12 {
		node.triangles = triangles
		return node
	}
	axis := longestAxis(minimum, maximum)
	sort.SliceStable(triangles, func(i, j int) bool {
		first := triangleCentroid(triangles[i])[axis]
		second := triangleCentroid(triangles[j])[axis]
		if first == second {
			return triangles[i].triangle.Material < triangles[j].triangle.Material
		}
		return first < second
	})
	middle := len(triangles) / 2
	node.left = buildBVH(triangles[:middle])
	node.right = buildBVH(triangles[middle:])
	return node
}

func (n *bvhNode) trace(from, to Vec3, visit func([]compiledTriangle)) {
	if n == nil || !segmentIntersectsBox(from, to, n.minimum, n.maximum) {
		return
	}
	if len(n.triangles) > 0 {
		visit(n.triangles)
		return
	}
	n.left.trace(from, to, visit)
	n.right.trace(from, to, visit)
}

func triangleBounds(triangles []compiledTriangle) (Vec3, Vec3) {
	minimum := triangles[0].minimum
	maximum := triangles[0].maximum
	for _, triangle := range triangles[1:] {
		for axis := 0; axis < 3; axis++ {
			minimum[axis] = math.Min(minimum[axis], triangle.minimum[axis])
			maximum[axis] = math.Max(maximum[axis], triangle.maximum[axis])
		}
	}
	return minimum, maximum
}

func longestAxis(minimum, maximum Vec3) int {
	axis := 0
	for current := 1; current < 3; current++ {
		if maximum[current]-minimum[current] > maximum[axis]-minimum[axis] {
			axis = current
		}
	}
	return axis
}

func triangleCentroid(triangle compiledTriangle) Vec3 {
	return Vec3{
		(triangle.triangle.A[0] + triangle.triangle.B[0] + triangle.triangle.C[0]) / 3,
		(triangle.triangle.A[1] + triangle.triangle.B[1] + triangle.triangle.C[1]) / 3,
		(triangle.triangle.A[2] + triangle.triangle.B[2] + triangle.triangle.C[2]) / 3,
	}
}

func segmentIntersectsBox(from, to, minimum, maximum Vec3) bool {
	direction := subtract(to, from)
	near, far := 0.0, 1.0
	for axis := 0; axis < 3; axis++ {
		if math.Abs(direction[axis]) < 1e-12 {
			if from[axis] < minimum[axis] || from[axis] > maximum[axis] {
				return false
			}
			continue
		}
		first := (minimum[axis] - from[axis]) / direction[axis]
		second := (maximum[axis] - from[axis]) / direction[axis]
		if first > second {
			first, second = second, first
		}
		near = math.Max(near, first)
		far = math.Min(far, second)
		if near > far {
			return false
		}
	}
	return true
}

func compileTriangle(triangle Triangle) compiledTriangle {
	minimum := Vec3{
		math.Min(triangle.A[0], math.Min(triangle.B[0], triangle.C[0])),
		math.Min(triangle.A[1], math.Min(triangle.B[1], triangle.C[1])),
		math.Min(triangle.A[2], math.Min(triangle.B[2], triangle.C[2])),
	}
	maximum := Vec3{
		math.Max(triangle.A[0], math.Max(triangle.B[0], triangle.C[0])),
		math.Max(triangle.A[1], math.Max(triangle.B[1], triangle.C[1])),
		math.Max(triangle.A[2], math.Max(triangle.B[2], triangle.C[2])),
	}
	return compiledTriangle{triangle: triangle, minimum: minimum, maximum: maximum}
}

func segmentTriangleIntersection(origin, direction Vec3, triangle Triangle) (float64, bool) {
	const epsilon = 1e-9
	edge1 := subtract(triangle.B, triangle.A)
	edge2 := subtract(triangle.C, triangle.A)
	h := cross(direction, edge2)
	determinant := dot(edge1, h)
	if determinant > -epsilon && determinant < epsilon {
		return 0, false
	}
	inverse := 1 / determinant
	s := subtract(origin, triangle.A)
	u := inverse * dot(s, h)
	if u < 0 || u > 1 {
		return 0, false
	}
	q := cross(s, edge1)
	v := inverse * dot(direction, q)
	if v < 0 || u+v > 1 {
		return 0, false
	}
	fraction := inverse * dot(edge2, q)
	return fraction, fraction >= 0 && fraction <= 1
}

func degenerate(triangle Triangle) bool {
	return magnitude(cross(subtract(triangle.B, triangle.A), subtract(triangle.C, triangle.A))) < 1e-9
}

func deduplicateHits(hits []Hit) []Hit {
	if len(hits) < 2 {
		return hits
	}
	result := hits[:1]
	for _, hit := range hits[1:] {
		previous := result[len(result)-1]
		if math.Abs(hit.Distance-previous.Distance) < 0.5 && hit.Material == previous.Material {
			continue
		}
		result = append(result, hit)
	}
	return result
}

func sanitizeMapName(value string) string {
	value = filepath.Base(strings.TrimSpace(value))
	value = strings.TrimSuffix(value, filepath.Ext(value))
	if value == "." || value == "" {
		return ""
	}
	for _, character := range value {
		if !(character == '_' || character == '-' || character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9') {
			return ""
		}
	}
	return value
}

func boxesOverlap(firstMin, firstMax, secondMin, secondMax Vec3) bool {
	for axis := 0; axis < 3; axis++ {
		if firstMax[axis] < secondMin[axis] || secondMax[axis] < firstMin[axis] {
			return false
		}
	}
	return true
}

func subtract(a, b Vec3) Vec3 {
	return Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dot(a, b Vec3) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func cross(a, b Vec3) Vec3 {
	return Vec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func magnitude(value Vec3) float64 {
	return math.Sqrt(dot(value, value))
}
