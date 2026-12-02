package tasks_test

import (
	"testing"
	"time"

	"go-framework/internal/containers/notes/tasks"
	"go-framework/internal/ship/contracts/model"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fixedIDGen struct{ id string }

func (g fixedIDGen) NewID() (string, error) { return g.id, nil }

func TestPrepareNoteTask(t *testing.T) {
	now := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	task := tasks.NewPrepareNoteTask(fixedClock{now: now}, fixedIDGen{id: "note-1"})

	note, err := task.Run("  My-Note ", " 标题 ", " 正文 ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if note.ID != "note-1" || note.Slug != "my-note" || note.Status != model.NoteStatusActive {
		t.Fatalf("unexpected note: %+v", note)
	}
	if !note.CreatedAt.Equal(now) || !note.UpdatedAt.Equal(now) {
		t.Fatalf("unexpected timestamps: %+v", note)
	}
}
