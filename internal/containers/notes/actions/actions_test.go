package actions_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"archrails-go/internal/containers/notes/actions"
	"archrails-go/internal/containers/notes/contracts"
	"archrails-go/internal/containers/notes/tasks"
	"archrails-go/internal/ship/contracts/model"
	"archrails-go/internal/ship/exception"
)

type stubClock struct{ now time.Time }

func (c stubClock) Now() time.Time { return c.now }

type stubIDGen struct{ id string }

func (g stubIDGen) NewID() (string, error) { return g.id, nil }

type fakeNoteStore struct {
	notes map[string]model.Note
	slugs map[string]string
}

func newFakeNoteStore() *fakeNoteStore {
	return &fakeNoteStore{
		notes: make(map[string]model.Note),
		slugs: make(map[string]string),
	}
}

func (s *fakeNoteStore) Create(_ context.Context, note model.Note) (model.Note, error) {
	if _, exists := s.slugs[note.Slug]; exists {
		return model.Note{}, exception.Conflict("NOTE_SLUG_EXISTS", "slug 已存在")
	}
	s.notes[note.ID] = note
	s.slugs[note.Slug] = note.ID
	return note, nil
}

func (s *fakeNoteStore) FindByID(_ context.Context, id string) (model.Note, error) {
	note, ok := s.notes[id]
	if !ok {
		return model.Note{}, exception.NotFound("NOTE_NOT_FOUND", "备忘项不存在")
	}
	return note, nil
}

func (s *fakeNoteStore) List(_ context.Context, _, _ int32) ([]model.Note, error) {
	out := make([]model.Note, 0, len(s.notes))
	for _, n := range s.notes {
		out = append(out, n)
	}
	return out, nil
}

func (s *fakeNoteStore) Archive(_ context.Context, id string, updatedAt time.Time) (model.Note, error) {
	note, ok := s.notes[id]
	if !ok {
		return model.Note{}, exception.NotFound("NOTE_NOT_FOUND", "备忘项不存在")
	}
	if note.Status != model.NoteStatusActive {
		return model.Note{}, exception.Conflict("NOTE_ALREADY_ARCHIVED", "仅活跃状态的备忘项允许归档")
	}
	note.Status = model.NoteStatusArchived
	note.UpdatedAt = updatedAt
	s.notes[id] = note
	return note, nil
}

func TestNoteActionsLifecycle(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store := newFakeNoteStore()
	prepare := tasks.NewPrepareNoteTask(stubClock{now: now}, stubIDGen{id: "n-1"})

	createAction := actions.NewCreateNoteAction(prepare, store)
	getAction := actions.NewGetNoteAction(store)
	listAction := actions.NewListNotesAction(store)
	archiveAction := actions.NewArchiveNoteAction(store, stubClock{now: now.Add(time.Minute)})

	created, err := createAction.Run(ctx, contracts.CreateNoteRequest{
		Slug:  "first-note",
		Title: "第一条备忘",
		Body:  "检查 Porto 边界",
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if created.ID != "n-1" || created.Status != model.NoteStatusActive {
		t.Fatalf("unexpected created view: %+v", created)
	}

	// Duplicate slug should fail with Conflict.
	_, err = createAction.Run(ctx, contracts.CreateNoteRequest{Slug: "first-note", Title: "重复"})
	var appErr *exception.Error
	if !errors.As(err, &appErr) || appErr.Kind != exception.KindConflict {
		t.Fatalf("expected conflict error on duplicate slug, got %v", err)
	}

	got, err := getAction.Run(ctx, "n-1")
	if err != nil || got.Slug != "first-note" {
		t.Fatalf("get failed: %+v, err=%v", got, err)
	}

	listed, err := listAction.Run(ctx, contracts.ListNotesRequest{})
	if err != nil || len(listed.Items) != 1 {
		t.Fatalf("list failed: %+v, err=%v", listed, err)
	}

	archived, err := archiveAction.Run(ctx, contracts.ArchiveNoteRequest{NoteID: "n-1"})
	if err != nil || archived.Status != model.NoteStatusArchived {
		t.Fatalf("archive failed: %+v, err=%v", archived, err)
	}

	// Archiving twice must fail with Conflict.
	_, err = archiveAction.Run(ctx, contracts.ArchiveNoteRequest{NoteID: "n-1"})
	if !errors.As(err, &appErr) || appErr.Kind != exception.KindConflict {
		t.Fatalf("expected conflict on second archive, got %v", err)
	}
}
