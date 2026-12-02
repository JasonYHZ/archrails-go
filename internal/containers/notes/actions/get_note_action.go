package actions

import (
	"context"

	"go-framework/internal/containers/notes/contracts"
	"go-framework/internal/containers/notes/domain"
	"go-framework/internal/ship/contracts/ports"
)

// GetNoteAction 查询单个备忘项详情。由于本用例为单一只读步骤，直接调用 NoteStore，不构造多余的透传 Task。
type GetNoteAction struct {
	store ports.NoteStore
}

// NewGetNoteAction 构造 GetNoteAction。
func NewGetNoteAction(store ports.NoteStore) *GetNoteAction {
	return &GetNoteAction{store: store}
}

// Run 校验 ID 非空后查询备忘项；记录不存在时返回 NotFound 错误。
func (a *GetNoteAction) Run(ctx context.Context, rawID string) (contracts.NoteView, error) {
	id, err := domain.ValidateNoteID(rawID)
	if err != nil {
		return contracts.NoteView{}, err
	}
	note, err := a.store.FindByID(ctx, id)
	if err != nil {
		return contracts.NoteView{}, err
	}
	return contracts.NoteViewFromModel(note), nil
}
