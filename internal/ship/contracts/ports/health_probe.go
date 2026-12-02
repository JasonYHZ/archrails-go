package ports

import "context"

// ComponentHealth 描述单个基础设施组件的健康状态。
type ComponentHealth struct {
	Name   string
	Up     bool
	Detail string
}

// HealthProbe 提供只读的基础设施连通性探测，不代表业务完整性或数据就绪。
type HealthProbe interface {
	// Check 在上下文截止时间内探测依赖组件并返回各组件状态。
	Check(ctx context.Context) []ComponentHealth
}
