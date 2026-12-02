package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed template.html
var callGraphHTMLTemplate string

const graphDataPlaceholder = "__GRAPH_DATA_JSON__"

// RenderCallGraphJSON serializes the CallGraph deterministically with portable relative paths.
func RenderCallGraphJSON(g *CallGraph) ([]byte, error) {
	portable := *g
	portable.RootPath = "."
	raw, err := json.MarshalIndent(portable, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal call graph json: %w", err)
	}
	return append(raw, '\n'), nil
}

// RenderCallGraphHTML renders a deterministic, self-contained interactive Call Graph HTML document.
func RenderCallGraphHTML(g *CallGraph) ([]byte, error) {
	portable := *g
	portable.RootPath = "."
	raw, err := json.Marshal(portable)
	if err != nil {
		return nil, fmt.Errorf("marshal call graph json: %w", err)
	}
	safeJSON := strings.ReplaceAll(string(raw), "</", `<\/`)
	out := strings.Replace(callGraphHTMLTemplate, graphDataPlaceholder, safeJSON, 1)
	return []byte(out), nil
}

// WriteCallGraphHTML writes the rendered HTML call graph to outputPath.
func WriteCallGraphHTML(g *CallGraph, outputPath string) error {
	data, err := RenderCallGraphHTML(g)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(outputPath), err)
	}
	if err := os.WriteFile(outputPath, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", outputPath, err)
	}
	return nil
}

// WriteCallGraphJSON writes the deterministic JSON call graph to outputPath.
func WriteCallGraphJSON(g *CallGraph, outputPath string) error {
	data, err := RenderCallGraphJSON(g)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(outputPath), err)
	}
	if err := os.WriteFile(outputPath, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", outputPath, err)
	}
	return nil
}

// CheckCallGraphDrift verifies that an existing HTML artifact matches the current AST call graph.
func CheckCallGraphDrift(g *CallGraph, existingPath string) error {
	expected, err := RenderCallGraphHTML(g)
	if err != nil {
		return err
	}
	actual, err := os.ReadFile(existingPath)
	if err != nil {
		return fmt.Errorf("read %s: %w (run `make callgraph` to generate)", existingPath, err)
	}
	if string(actual) != string(expected) {
		return fmt.Errorf("%s is out of date with current code topology (run `make callgraph` to update)", existingPath)
	}
	return nil
}
