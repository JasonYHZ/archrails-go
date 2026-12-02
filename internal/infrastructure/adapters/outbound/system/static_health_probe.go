package system

import (
	"context"

	"go-framework/internal/ship/contracts/ports"
)

// StaticHealthProbe 用于内存演示模式返回静态组件状态。
type StaticHealthProbe struct {
	components []ports.ComponentHealth
}

// NewStaticHealthProbe 构造静态健康探针。
func NewStaticHealthProbe(components []ports.ComponentHealth) *StaticHealthProbe {
	return &StaticHealthProbe{components: components}
}

// Check 返回预设组件状态副本。
func (p *StaticHealthProbe) Check(_ context.Context) []ports.ComponentHealth {
	out := make([]ports.ComponentHealth, len(p.components))
	copy(out, p.components)
	return out
}
