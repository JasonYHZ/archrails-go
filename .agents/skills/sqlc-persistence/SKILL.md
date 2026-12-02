---
name: sqlc-persistence
description: 使用和审查本项目的 sqlc + pgx/v5 持久化、静态迁移与类型化查询；适用于数据库适配器、SQL 查询或表结构变更。
---

# sqlc + pgx/v5 持久化开发规范

先阅读根目录 `AGENTS.md`、`docs/ARCHITECTURE.md` 和 `docs/VERIFY.md`。业务规则、数据库连接与存储范围以用户确认和项目配置为准，不假设已有数据库可用。

1. 持久化查询、生成代码和仓储适配器仅位于 `internal/infrastructure/persistence/<db>`；跨层使用 `internal/ship/contracts/ports` 端口和 `internal/ship/contracts/model` 值类型，不向容器暴露 `pgtype`、`pgx` 或 `gen` 生成结构体。
2. 所有表结构 DDL 仅写入 `migrations/` 下的有序静态 SQL 文件（如 `V0001__xxx.sql`），应用启动不自动执行迁移；涉及已有环境的变更必须评估向后兼容与回退方案。
3. 所有查询语句写入 `internal/infrastructure/persistence/postgres/queries/*.sql`，通过 `sqlc generate` 对照 `migrations/` 进行编译期语法、列名和类型检查。禁止手改 `gen/` 下的生成代码，修改 `.sql` 后必须重新生成并通过 `sqlc-check`。
4. 生产 Go 源码（`gen/` 之外）禁止手写、拼接或插值 SQL，禁止直接调用底层 `Query`、`QueryRow`、`Exec`、`Raw`。遇到动态筛选等需求：
   - 优先使用 `sqlc.narg('param')` 搭配明确的参数化谓词或拆分为语义清晰的独立查询；
   - 动态排序字段必须通过白名单 `switch` 映射到明确的静态排序枚举，禁止拼接用户输入；
   - 确实无法用 `sqlc` 清晰表达时，先说明限制，交由人工决定方案，不私自绕过约束。
5. 并发保护由数据库唯一索引、外键、条件更新（如 `WHERE id = $1 AND status = 'ACTIVE'`）和显式 `pgx.Tx` 事务承担；适配器须将数据库唯一冲突等明确错误码（如 `23505`）转换为 `internal/ship/exception` 中的语义错误，不向外暴露底层数据库错误文本。
6. 禁止以清除旧数据或覆盖恢复材料来制造测试或迁移成功状态；真实数据库操作前必须确认目标库和授权范围。
7. 变更持久化时先写定向测试，明确区分编译/生成校验、模拟测试与真实 PostgreSQL 集成测试证据，最后执行 `make check` 和 `make build`。
