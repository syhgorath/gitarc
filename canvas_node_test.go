package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestCanvasGeometryJS runs the zero-dependency Node tests in tests/js so
// `go test ./...` also covers the SVG layout math. Skipped when node is missing.
func TestCanvasGeometryJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	files, err := filepath.Glob("tests/js/*.test.mjs")
	if err != nil {
		t.Fatalf("glob tests/js/*.test.mjs: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no JS test files found in tests/js/*.test.mjs")
	}
	args := append([]string{"--test"}, files...)
	out, err := exec.Command(node, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("node tests failed: %v\n%s", err, out)
	}
}
