package actions

import (
	"context"

	"go-framework/internal/containers/notes/contracts"
	"go-framework/internal/containers/notes/domain"
	"go-framework/internal/ship/contracts/ports"
)

// ArchiveNoteAction 将处于 ACTIVE 状态的备忘项归档为 ARCHIVED。
// 业务前置状态由领域规则校验，同时持久化层保留条件更新以防止并发重复归档。
type ArchiveNoteAction struct {
	store ports.NoteStore
	clock ports.Clock
}

// NewArchiveNoteAction 构造 ArchiveNoteAction。
func NewArchiveNoteAction(store ports.NoteStore, clock ports.Clock) *ArchiveNoteAction {
	return &ArchiveNoteAction{store: store, clock: clock}
}

// Run 校验备忘项存在且处于可归档状态后提交原子归档更新，返回更新后的视图。
func (a *ArchiveNoteAction) Run(ctx context.Context, req contracts.ArchiveNoteRequest) (contracts.NoteView, error) {
	id, err := domain.ValidateNoteID(req.NoteID)
	if err != nil {
		return contracts.NoteView{}, err
	}
	existing, err := a.store.FindByID(ctx, id)
	if err != nil {
		return contracts.NoteView{}, err
	}
	if err := domain.CanArchive(existing.Status); err != nil {
		return contracts.NoteView{}, err
	}
	updated, err := a.store.Archive(ctx, id, a.clock.Now().UTC())
	if err != nil {
		return contracts.NoteView{}, err
	}
	return contracts.NoteViewFromModel(updated), nil
}
