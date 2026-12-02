package tasks

import (
	"fmt"

	"archrails-go/internal/containers/notes/domain"
	"archrails-go/internal/ship/contracts/model"
	"archrails-go/internal/ship/contracts/ports"
)

// PrepareNoteTask 负责校验并归一化新建备忘项输入，结合统一时钟与 ID 生成器构造待持久化的 Note 值对象。
// 本任务不直接执行持久化，也不校验 slug 在数据库中的唯一性；唯一性由存储层原子索引保护。
type PrepareNoteTask struct {
	clock ports.Clock
	ids   ports.IDGenerator
}

// NewPrepareNoteTask 构造 PrepareNoteTask。
func NewPrepareNoteTask(clock ports.Clock, ids ports.IDGenerator) *PrepareNoteTask {
	return &PrepareNoteTask{clock: clock, ids: ids}
}

// Run 校验原始输入并生成初始状态为 ACTIVE 的 Note；输入不合法返回 Validation 错误，ID 生成失败返回错误。
func (t *PrepareNoteTask) Run(slug, title, body string) (model.Note, error) {
	draft, err := domain.ValidateAndNormalize(slug, title, body)
	if err != nil {
		return model.Note{}, err
	}
	id, err := t.ids.NewID()
	if err != nil {
		return model.Note{}, fmt.Errorf("generate note id: %w", err)
	}
	now := t.clock.Now().UTC()
	return model.Note{
		ID:        id,
		Slug:      draft.Slug,
		Title:     draft.Title,
		Body:      draft.Body,
		Status:    model.NoteStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}
