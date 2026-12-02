package ports

import "time"

// Clock 提供统一的时间来源，避免业务容器直接耦合系统时钟。
type Clock interface {
	// Now 返回当前 UTC 时间，用于创建与更新时间戳及确定性测试。
	Now() time.Time
}
