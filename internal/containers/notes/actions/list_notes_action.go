package actions

import (
	"context"

	"archrails-go/internal/containers/notes/contracts"
	"archrails-go/internal/containers/notes/domain"
	"archrails-go/internal/ship/contracts/ports"
)

// ListNotesAction 按创建时间倒序分页列出备忘项。分页边界由领域规则约束，最大单页 100 条。
type ListNotesAction struct {
	store ports.NoteStore
}

// NewListNotesAction 构造 ListNotesAction。
func NewListNotesAction(store ports.NoteStore) *ListNotesAction {
	return &ListNotesAction{store: store}
}

// Run 校验并归一化分页参数后读取备忘项列表，空结果返回空数组而非 nil。
func (a *ListNotesAction) Run(ctx context.Context, req contracts.ListNotesRequest) (contracts.ListNotesResponse, error) {
	limit, offset, err := domain.NormalizePagination(req.Limit, req.Offset)
	if err != nil {
		return contracts.ListNotesResponse{}, err
	}
	notes, err := a.store.List(ctx, limit, offset)
	if err != nil {
		return contracts.ListNotesResponse{}, err
	}
	items := make([]contracts.NoteView, 0, len(notes))
	for _, n := range notes {
		items = append(items, contracts.NoteViewFromModel(n))
	}
	return contracts.ListNotesResponse{Items: items}, nil
}
