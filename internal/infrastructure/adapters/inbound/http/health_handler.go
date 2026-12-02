package http

import (
	"context"
	stdhttp "net/http"

	"github.com/danielgtaylor/huma/v2"

	"archrails-go/internal/ship/contracts/ports"
)

// HealthHandler 提供纯技术性的组件健康检查接口，直接调用只读 HealthProbe 端口。
type HealthHandler struct {
	probe ports.HealthProbe
}

// NewHealthHandler 构造 HealthHandler。
func NewHealthHandler(probe ports.HealthProbe) *HealthHandler {
	return &HealthHandler{probe: probe}
}

type componentStatus struct {
	Name   string `json:"name" doc:"组件名称"`
	Status string `json:"status" enum:"UP,DOWN" doc:"组件当前探测状态"`
	Detail string `json:"detail" doc:"脱敏后的探测结果说明"`
}

type healthBody struct {
	Status     string            `json:"status" enum:"UP,DOWN" doc:"服务整体连通状态（不代表业务完整性）"`
	Components []componentStatus `json:"components" doc:"各基础设施组件探测明细"`
}

type healthOutput struct {
	Status int
	Body   healthBody
}

// RegisterRoutes 注册纯技术健康检查端点 /api/system/health。
func (h *HealthHandler) RegisterRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "system-health",
		Method:      stdhttp.MethodGet,
		Path:        "/api/system/health",
		Summary:     "查询系统健康状态",
		Description: "探测各基础设施组件连通性；任一组件不可达时返回 503，健康仅反映连通性不代表业务数据完整。",
		Tags:        []string{"系统运维"},
	}, h.check)
}

func (h *HealthHandler) check(ctx context.Context, _ *struct{}) (*healthOutput, error) {
	results := h.probe.Check(ctx)
	allUp := true
	items := make([]componentStatus, 0, len(results))
	for _, item := range results {
		st := "UP"
		if !item.Up {
			st = "DOWN"
			allUp = false
		}
		items = append(items, componentStatus{
			Name:   item.Name,
			Status: st,
			Detail: item.Detail,
		})
	}

	overall := "UP"
	code := stdhttp.StatusOK
	if !allUp {
		overall = "DOWN"
		code = stdhttp.StatusServiceUnavailable
	}
	return &healthOutput{
		Status: code,
		Body: healthBody{
			Status:     overall,
			Components: items,
		},
	}, nil
}
