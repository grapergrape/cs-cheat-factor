package config

import (
	"path/filepath"
	"testing"
)

func TestPathsOverlap(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "data")
	watch := filepath.Join(root, "watched")

	if pathsOverlap(data, watch) {
		t.Fatal("sibling paths should not overlap")
	}
	if !pathsOverlap(data, filepath.Join(data, "uploads")) {
		t.Fatal("child path should overlap its parent")
	}
	if !pathsOverlap(filepath.Join(data, "uploads"), data) {
		t.Fatal("overlap should be symmetric")
	}
}
