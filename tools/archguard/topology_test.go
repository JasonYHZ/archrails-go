package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestTopologyChecksAndCallGraphGeneration(t *testing.T) {
	t.Run("passes full Porto graph, renders deterministic HTML, and detects drift", func(t *testing.T) {
		root := newFullGraphFixture(t)
		g, err := BuildCallGraph(root)
		if err != nil {
			t.Fatalf("BuildCallGraph failed: %v", err)
		}
		if !g.Topology.Passed {
			t.Fatalf("expected clean topology, got violations: %v", g.Topology.Violations)
		}
		for _, r := range g.Topology.Rules {
			if r.Status != "PASS" {
				t.Fatalf("expected rule %s PASS, got %s (%v)", r.ID, r.Status, r.Details)
			}
		}
		if len(g.Routes) != 1 || g.Routes[0].Path != "/api/notes" || len(g.Routes[0].Actions) != 1 {
			t.Fatalf("unexpected extracted routes: %+v", g.Routes)
		}

		htmlPath := filepath.Join(root, "docs", "CALL_GRAPH.html")
		if err := WriteCallGraphHTML(g, htmlPath); err != nil {
			t.Fatalf("WriteCallGraphHTML failed: %v", err)
		}
		rawJSON, err := RenderCallGraphJSON(g)
		if err != nil {
			t.Fatalf("RenderCallGraphJSON failed: %v", err)
		}
		for _, bad := range []string{`"workers": null`, `"routes": null`, `"violations": null`, `"actions": null`} {
			if strings.Contains(string(rawJSON), bad) {
				t.Fatalf("call graph JSON must serialize empty slices as [] instead of %s", bad)
			}
		}
		if err := CheckCallGraphDrift(g, htmlPath); err != nil {
			t.Fatalf("expected zero drift right after generation, got: %v", err)
		}

		// Simulate manual staleness in HTML and ensure drift check fails.
		writeFile(t, root, "docs/CALL_GRAPH.html", "<html>stale</html>")
		if err := CheckCallGraphDrift(g, htmlPath); err == nil {
			t.Fatalf("expected drift error for stale CALL_GRAPH.html")
		}
	})

	t.Run("T1 does not create false cycle for two unrelated structs in the same file", func(t *testing.T) {
		root := newFullGraphFixture(t)
		writeFile(t, root, "internal/infrastructure/adapters/outbound/system/probes.go", `package system
type FirstProbe struct{}
func (p *FirstProbe) Ping() {}
type SecondProbe struct{}
func (p *SecondProbe) Ping() {}
`)
		g, err := BuildCallGraph(root)
		if err != nil {
			t.Fatalf("BuildCallGraph failed: %v", err)
		}
		if !g.Topology.Passed {
			t.Fatalf("expected no false cycle for sibling structs in same file, got: %v", g.Topology.Violations)
		}
	})

	t.Run("T1 rejects directed cycle in call graph", func(t *testing.T) {
		g := &CallGraph{
			Nodes: []GraphNode{
				{ID: "a", Name: "AlphaAdapter", Layer: "ADAPTER", Domain: "infra"},
				{ID: "b", Name: "BetaAdapter", Layer: "ADAPTER", Domain: "infra"},
			},
			Edges: []GraphEdge{
				{From: "a", To: "b", Kind: "calls"},
				{From: "b", To: "a", Kind: "calls"},
			},
		}
		rep := CheckTopology(g, false, false)
		expectContains(t, rep.Violations, "topology cycle detected: AlphaAdapter -> BetaAdapter -> AlphaAdapter")
	})

	t.Run("T2 rejects non-monotonic layer edges", func(t *testing.T) {
		g := &CallGraph{
			Nodes: []GraphNode{
				{ID: "t1", Name: "PrepareTask", Layer: "TASK", Domain: "notes"},
				{ID: "a1", Name: "CreateAction", Layer: "ACTION", Domain: "notes"},
			},
			Edges: []GraphEdge{
				{From: "t1", To: "a1", Kind: "calls"},
			},
		}
		rep := CheckTopology(g, false, false)
		expectContains(t, rep.Violations, "topology layer violation: PrepareTask (TASK) -> CreateAction (ACTION)")
	})

	t.Run("T3 rejects business HTTP route invoking zero or multiple Actions", func(t *testing.T) {
		root := newFullGraphFixture(t)
		writeFile(t, root, "internal/containers/notes/actions/delete_note_action.go", `package actions
// DeleteNoteAction deletes an existing note.
type DeleteNoteAction struct{}
func (a *DeleteNoteAction) Run() {}
`)
		writeFile(t, root, "internal/containers/notes/ui/http/note_handler.go", `package http
import (
	"context"
	stdhttp "net/http"
	"github.com/danielgtaylor/huma/v2"
	"example.com/app/internal/containers/notes/actions"
)
type NoteHandler struct {
	create *actions.CreateNoteAction
	del    *actions.DeleteNoteAction
}
func (h *NoteHandler) RegisterRoutes(api huma.API) {
	huma.Register(api, huma.Operation{Method: stdhttp.MethodPost, Path: "/api/notes/multi", Summary: "多用例"}, h.multi)
	huma.Register(api, huma.Operation{Method: stdhttp.MethodGet, Path: "/api/notes/empty", Summary: "空用例"}, h.empty)
}
func (h *NoteHandler) multi(_ context.Context, _ *struct{}) (*struct{}, error) {
	h.create.Run()
	h.del.Run()
	return &struct{}{}, nil
}
func (h *NoteHandler) empty(_ context.Context, _ *struct{}) (*struct{}, error) {
	return &struct{}{}, nil
}
`)
		g, err := BuildCallGraph(root)
		if err != nil {
			t.Fatalf("BuildCallGraph failed: %v", err)
		}
		expectContains(t, g.Topology.Violations, "invokes multiple Actions (CreateNoteAction, DeleteNoteAction)")
		expectContains(t, g.Topology.Violations, "invokes no Action")
	})

	t.Run("T4 rejects cross-container path without inbound port", func(t *testing.T) {
		g := &CallGraph{
			Nodes: []GraphNode{
				{ID: "n1", Name: "NotesAction", Layer: "ACTION", Domain: "notes"},
				{ID: "b1", Name: "BillingTask", Layer: "TASK", Domain: "billing"},
			},
			Edges: []GraphEdge{
				{From: "n1", To: "b1", Kind: "calls"},
			},
		}
		rep := CheckTopology(g, false, false)
		expectContains(t, rep.Violations, "topology cross-container path: notes/NotesAction reaches billing/BillingTask")
	})

	t.Run("T5 rejects God Action exceeding fan-out limit", func(t *testing.T) {
		nodes := []GraphNode{{ID: "a1", Name: "GodAction", Layer: "ACTION", Domain: "notes"}}
		var edges []GraphEdge
		for i := 1; i <= maxActionTaskFanOut+1; i++ {
			pid := fmt.Sprintf("p%d", i)
			nodes = append(nodes, GraphNode{ID: pid, Name: fmt.Sprintf("Port%d", i), Layer: "PORT", Domain: "ship", Subtitle: "Outbound Port"})
			edges = append(edges, GraphEdge{From: "a1", To: pid, Kind: "calls"})
		}
		rep := CheckTopology(&CallGraph{Nodes: nodes, Edges: edges}, false, false)
		expectContains(t, rep.Violations, "topology fan-out limit exceeded: GodAction (ACTION)")
	})

	t.Run("T6 rejects orphan unreachable Action and Task when entrypoints exist", func(t *testing.T) {
		root := newFullGraphFixture(t)
		writeFile(t, root, "internal/containers/notes/actions/orphan_note_action.go", `package actions
// OrphanNoteAction is declared but never wired to any handler or scheduler.
type OrphanNoteAction struct{}
func (a *OrphanNoteAction) Run() {}
`)
		expectViolation(t, root, "topology orphan component: ACTION OrphanNoteAction")
	})

	t.Run("T7 rejects outbound port without adapter implementation", func(t *testing.T) {
		root := newFullGraphFixture(t)
		writeFile(t, root, "internal/ship/contracts/ports/audit_log.go", `package ports
type AuditLog interface {
	// RecordAudit persists an audit event.
	RecordAudit(event string) error
}
`)
		expectViolation(t, root, "topology unbound outbound port: AuditLog")
	})
}

func newFullGraphFixture(t *testing.T) string {
	t.Helper()
	root := newFixture(t)
	writeFile(t, root, "cmd/app/main.go", `package main
import "example.com/app/internal/application"
func main() { _ = application.App{} }
`)
	writeFile(t, root, "internal/ship/contracts/ports/note_store.go", `package ports
type NoteStore interface {
	// Save persists a note.
	Save(title string) error
}
`)
	writeFile(t, root, "internal/containers/notes/domain/policy.go", `package domain
func Clean(s string) string { return s }
`)
	writeFile(t, root, "internal/containers/notes/tasks/prepare_note_task.go", `package tasks
import "example.com/app/internal/containers/notes/domain"
// PrepareNoteTask cleans note input before persistence.
type PrepareNoteTask struct{}
func (t *PrepareNoteTask) Run(s string) string { return domain.Clean(s) }
`)
	writeFile(t, root, "internal/containers/notes/actions/create_note_action.go", `package actions
import (
	"example.com/app/internal/containers/notes/tasks"
	"example.com/app/internal/ship/contracts/ports"
)
// CreateNoteAction coordinates PrepareNoteTask and NoteStore.
type CreateNoteAction struct {
	task  *tasks.PrepareNoteTask
	store ports.NoteStore
}
func (a *CreateNoteAction) Run() {
	_ = a.store.Save(a.task.Run("ok"))
}
`)
	writeFile(t, root, "internal/containers/notes/ui/http/note_handler.go", `package http
import (
	"context"
	stdhttp "net/http"
	"github.com/danielgtaylor/huma/v2"
	"example.com/app/internal/containers/notes/actions"
)
type NoteHandler struct {
	create *actions.CreateNoteAction
}
func (h *NoteHandler) RegisterRoutes(api huma.API) {
	huma.Register(api, huma.Operation{Method: stdhttp.MethodPost, Path: "/api/notes", Summary: "创建备忘项"}, h.createNote)
}
func (h *NoteHandler) createNote(_ context.Context, _ *struct{}) (*struct{}, error) {
	h.create.Run()
	return &struct{}{}, nil
}
`)
	writeFile(t, root, "internal/infrastructure/persistence/postgres/adapter/note_store.go", `package adapter
import _ "github.com/jackc/pgx/v5/pgxpool"
type PostgresNoteStore struct{}
func (s *PostgresNoteStore) Save(_ string) error { return nil }
`)
	return root
}

func expectContains(t *testing.T, items []string, substr string) {
	t.Helper()
	for _, s := range items {
		if strings.Contains(s, substr) {
			return
		}
	}
	t.Fatalf("expected item containing %q, got %v", substr, items)
}
