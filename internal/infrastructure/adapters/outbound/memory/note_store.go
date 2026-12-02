package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"archrails-go/internal/ship/contracts/model"
	"archrails-go/internal/ship/exception"
)

// NoteStore 是用于本地无库演示或隔离验证的内存实现，不具备持久化能力。
type NoteStore struct {
	mu    sync.RWMutex
	notes map[string]model.Note
	slugs map[string]string
}

// NewNoteStore 构造线程安全的内存 NoteStore。
func NewNoteStore() *NoteStore {
	return &NoteStore{
		notes: make(map[string]model.Note),
		slugs: make(map[string]string),
	}
}

// Create 在互斥锁保护下插入新备忘项并校验 slug 唯一性。
func (s *NoteStore) Create(_ context.Context, note model.Note) (model.Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.slugs[note.Slug]; exists {
		return model.Note{}, exception.Conflict("NOTE_SLUG_EXISTS", "相同 slug 的备忘项已存在")
	}
	s.notes[note.ID] = note
	s.slugs[note.Slug] = note.ID
	return note, nil
}

// FindByID 按主键查询内存备忘项。
func (s *NoteStore) FindByID(_ context.Context, id string) (model.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	note, ok := s.notes[id]
	if !ok {
		return model.Note{}, exception.NotFound("NOTE_NOT_FOUND", "备忘项不存在")
	}
	return note, nil
}

// List 按创建时间倒序、ID 倒序返回分页切片。
func (s *NoteStore) List(_ context.Context, limit, offset int32) ([]model.Note, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	all := make([]model.Note, 0, len(s.notes))
	for _, n := range s.notes {
		all = append(all, n)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].CreatedAt.Equal(all[j].CreatedAt) {
			return all[i].ID > all[j].ID
		}
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})

	start := int(offset)
	if start >= len(all) {
		return []model.Note{}, nil
	}
	end := min(start+int(limit), len(all))
	return all[start:end], nil
}

// Archive 原子校验并更新 ACTIVE 备忘项为 ARCHIVED。
func (s *NoteStore) Archive(_ context.Context, id string, updatedAt time.Time) (model.Note, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	note, ok := s.notes[id]
	if !ok {
		return model.Note{}, exception.NotFound("NOTE_NOT_FOUND", "备忘项不存在")
	}
	if note.Status != model.NoteStatusActive {
		return model.Note{}, exception.Conflict("NOTE_ALREADY_ARCHIVED", "备忘项已归档或已被并发更新")
	}
	note.Status = model.NoteStatusArchived
	note.UpdatedAt = updatedAt.UTC()
	s.notes[id] = note
	return note, nil
}
