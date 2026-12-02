package ports

import (
	"context"
	"time"

	"go-framework/internal/ship/contracts/model"
)

// NoteStore 定义备忘项的出站持久化端口，由基础设施适配器通过类型化查询实现。
type NoteStore interface {
	// Create 持久化新的备忘项；当 slug 已存在时返回 Conflict 错误，存储不可用时返回 Unavailable 错误。
	Create(ctx context.Context, note model.Note) (model.Note, error)
	// FindByID 按主键查询备忘项；记录不存在时返回 NotFound 错误。
	FindByID(ctx context.Context, id string) (model.Note, error)
	// List 按创建时间倒序分页返回备忘项列表，limit 需为正整数，offset 需为非负整数。
	List(ctx context.Context, limit, offset int32) ([]model.Note, error)
	// Archive 以原子条件更新将处于 ACTIVE 状态的备忘项置为 ARCHIVED；不存在返回 NotFound，非活跃或并发冲突返回 Conflict。
	Archive(ctx context.Context, id string, updatedAt time.Time) (model.Note, error)
}
