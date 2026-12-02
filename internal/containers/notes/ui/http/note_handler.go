package http

import (
	"context"
	stdhttp "net/http"

	"github.com/danielgtaylor/huma/v2"

	"go-framework/internal/containers/notes/actions"
	"go-framework/internal/containers/notes/contracts"
)

// ErrorMapper 将语义明确的业务/端口异常转换为 HTTP 错误响应，避免入站层自行重复映射。
type ErrorMapper func(error) error

// NoteHandler 是 notes 容器的 HTTP 入站入口，仅负责协议解析、OpenAPI 文档和调用同容器 Action。
type NoteHandler struct {
	create   *actions.CreateNoteAction
	get      *actions.GetNoteAction
	list     *actions.ListNotesAction
	archive  *actions.ArchiveNoteAction
	mapError ErrorMapper
}

// NewNoteHandler 构造 NoteHandler。
func NewNoteHandler(
	create *actions.CreateNoteAction,
	get *actions.GetNoteAction,
	list *actions.ListNotesAction,
	archive *actions.ArchiveNoteAction,
	mapError ErrorMapper,
) *NoteHandler {
	return &NoteHandler{
		create:   create,
		get:      get,
		list:     list,
		archive:  archive,
		mapError: mapError,
	}
}

type createNoteInput struct {
	Body contracts.CreateNoteRequest
}

type noteOutput struct {
	Body contracts.NoteView
}

type getNoteInput struct {
	ID string `path:"id" minLength:"1" doc:"备忘项唯一标识"`
}

type listNotesInput struct {
	Limit  int32 `query:"limit" default:"20" minimum:"1" maximum:"100" doc:"单页返回条数（1-100）"`
	Offset int32 `query:"offset" default:"0" minimum:"0" doc:"分页偏移量"`
}

type listNotesOutput struct {
	Body contracts.ListNotesResponse
}

type archiveNoteInput struct {
	Body contracts.ArchiveNoteRequest
}

// RegisterRoutes 向 Huma API 注册 notes 容器的所有业务 HTTP 路由与中文 OpenAPI 3.1 元数据。
func (h *NoteHandler) RegisterRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "create-note",
		Method:        stdhttp.MethodPost,
		Path:          "/api/notes",
		Summary:       "创建备忘项",
		Description:   "校验并持久化新的活跃备忘项；当 slug 已存在时返回 409 Conflict。",
		Tags:          []string{"备忘项管理"},
		DefaultStatus: stdhttp.StatusCreated,
	}, h.createNote)

	huma.Register(api, huma.Operation{
		OperationID: "get-note",
		Method:      stdhttp.MethodGet,
		Path:        "/api/notes/{id}",
		Summary:     "查询备忘项详情",
		Description: "按唯一标识查询单个备忘项；记录不存在时返回 404 Not Found。",
		Tags:        []string{"备忘项管理"},
	}, h.getNote)

	huma.Register(api, huma.Operation{
		OperationID: "list-notes",
		Method:      stdhttp.MethodGet,
		Path:        "/api/notes",
		Summary:     "分页查询备忘项列表",
		Description: "按创建时间倒序分页返回备忘项列表，空结果返回空数组。",
		Tags:        []string{"备忘项管理"},
	}, h.listNotes)

	huma.Register(api, huma.Operation{
		OperationID: "archive-note",
		Method:      stdhttp.MethodPost,
		Path:        "/api/notes/archive",
		Summary:     "归档备忘项",
		Description: "将处于 ACTIVE 状态的备忘项原子归档为 ARCHIVED；重复归档返回 409 Conflict，不存在返回 404 Not Found。",
		Tags:        []string{"备忘项管理"},
	}, h.archiveNote)
}

func (h *NoteHandler) createNote(ctx context.Context, in *createNoteInput) (*noteOutput, error) {
	view, err := h.create.Run(ctx, in.Body)
	if err != nil {
		return nil, h.mapError(err)
	}
	return &noteOutput{Body: view}, nil
}

func (h *NoteHandler) getNote(ctx context.Context, in *getNoteInput) (*noteOutput, error) {
	view, err := h.get.Run(ctx, in.ID)
	if err != nil {
		return nil, h.mapError(err)
	}
	return &noteOutput{Body: view}, nil
}

func (h *NoteHandler) listNotes(ctx context.Context, in *listNotesInput) (*listNotesOutput, error) {
	res, err := h.list.Run(ctx, contracts.ListNotesRequest{
		Limit:  in.Limit,
		Offset: in.Offset,
	})
	if err != nil {
		return nil, h.mapError(err)
	}
	return &listNotesOutput{Body: res}, nil
}

func (h *NoteHandler) archiveNote(ctx context.Context, in *archiveNoteInput) (*noteOutput, error) {
	view, err := h.archive.Run(ctx, in.Body)
	if err != nil {
		return nil, h.mapError(err)
	}
	return &noteOutput{Body: view}, nil
}
