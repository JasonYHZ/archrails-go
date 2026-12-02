package system

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"archrails-go/internal/ship/contracts/ports"
)

// PostgresHealthProbe 通过限时 Ping 探测 PostgreSQL 连接池可达性。
type PostgresHealthProbe struct {
	pool    *pgxpool.Pool
	timeout time.Duration
}

// NewPostgresHealthProbe 构造 PostgreSQL 健康探针。
func NewPostgresHealthProbe(pool *pgxpool.Pool, timeout time.Duration) *PostgresHealthProbe {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &PostgresHealthProbe{pool: pool, timeout: timeout}
}

// Check 执行限时 Ping 并返回脱敏后的组件连通性结果。
func (p *PostgresHealthProbe) Check(ctx context.Context) []ports.ComponentHealth {
	probeCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	if err := p.pool.Ping(probeCtx); err != nil {
		return []ports.ComponentHealth{{
			Name:   "postgres",
			Up:     false,
			Detail: "connection check failed",
		}}
	}
	return []ports.ComponentHealth{{
		Name:   "postgres",
		Up:     true,
		Detail: "reachable",
	}}
}
