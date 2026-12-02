package model

import "time"

// NoteStatus 表示备忘项的生命周期状态。
type NoteStatus string

const (
	// NoteStatusActive 表示备忘项处于活跃可操作状态。
	NoteStatusActive NoteStatus = "ACTIVE"
	// NoteStatusArchived 表示备忘项已归档，不可再次归档。
	NoteStatusArchived NoteStatus = "ARCHIVED"
)

// Note 是跨层共享的备忘项只读/值模型，不携带任何数据库或 HTTP 框架依赖。
type Note struct {
	ID        string
	Slug      string
	Title     string
	Body      string
	Status    NoteStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}
