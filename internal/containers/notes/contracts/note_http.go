package contracts

import (
	"time"

	"archrails-go/internal/ship/contracts/model"
)

// NoteView 是对外返回的备忘项纯数据视图，仅使用被动 tag 描述 JSON 与 OpenAPI 文档。
type NoteView struct {
	ID        string           `json:"id" doc:"备忘项唯一标识"`
	Slug      string           `json:"slug" doc:"备忘项唯一短码（小写字母、数字和连字符）"`
	Title     string           `json:"title" doc:"备忘项标题"`
	Body      string           `json:"body" doc:"备忘项正文内容"`
	Status    model.NoteStatus `json:"status" enum:"ACTIVE,ARCHIVED" doc:"备忘项当前状态"`
	CreatedAt time.Time        `json:"createdAt" doc:"创建时间戳（UTC）"`
	UpdatedAt time.Time        `json:"updatedAt" doc:"最后更新时间戳（UTC）"`
}

// CreateNoteRequest 定义创建备忘项的 JSON 请求体。
type CreateNoteRequest struct {
	Slug  string `json:"slug" minLength:"1" maxLength:"64" doc:"业务唯一短码，例如 release-checklist"`
	Title string `json:"title" minLength:"1" maxLength:"120" doc:"备忘项标题"`
	Body  string `json:"body,omitempty" maxLength:"4000" doc:"备忘项正文（可选）"`
}

// ArchiveNoteRequest 定义归档备忘项的 JSON 请求体（POST 业务参数统一放入请求体）。
type ArchiveNoteRequest struct {
	NoteID string `json:"noteId" minLength:"1" doc:"待归档的备忘项 ID"`
}

// ListNotesRequest 定义分页查询备忘项的输入参数。
type ListNotesRequest struct {
	Limit  int32
	Offset int32
}

// ListNotesResponse 定义分页查询备忘项的响应体。
type ListNotesResponse struct {
	Items []NoteView `json:"items" doc:"当前页的备忘项列表"`
}

// NoteViewFromModel 将共享值模型转换为 HTTP 契约视图。
func NoteViewFromModel(note model.Note) NoteView {
	return NoteView{
		ID:        note.ID,
		Slug:      note.Slug,
		Title:     note.Title,
		Body:      note.Body,
		Status:    note.Status,
		CreatedAt: note.CreatedAt,
		UpdatedAt: note.UpdatedAt,
	}
}
