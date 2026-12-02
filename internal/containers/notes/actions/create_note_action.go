package actions

import (
	"context"

	"go-framework/internal/containers/notes/contracts"
	"go-framework/internal/containers/notes/tasks"
	"go-framework/internal/ship/contracts/ports"
)

// CreateNoteAction 编排新建备忘项用例：先通过 PrepareNoteTask 构造并校验实体，再经 NoteStore 原子持久化。
// 当 slug 已存在时透传存储层的 Conflict 错误，不通过先查后写替代唯一索引约束。
type CreateNoteAction struct {
	prepare *tasks.PrepareNoteTask
	store   ports.NoteStore
}

// NewCreateNoteAction 构造 CreateNoteAction。
func NewCreateNoteAction(prepare *tasks.PrepareNoteTask, store ports.NoteStore) *CreateNoteAction {
	return &CreateNoteAction{prepare: prepare, store: store}
}

// Run 执行创建备忘项用例并返回持久化后的只读契约视图。
func (a *CreateNoteAction) Run(ctx context.Context, req contracts.CreateNoteRequest) (contracts.NoteView, error) {
	note, err := a.prepare.Run(req.Slug, req.Title, req.Body)
	if err != nil {
		return contracts.NoteView{}, err
	}
	created, err := a.store.Create(ctx, note)
	if err != nil {
		return contracts.NoteView{}, err
	}
	return contracts.NoteViewFromModel(created), nil
}
