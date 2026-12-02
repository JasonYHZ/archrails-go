# 变更日志

本文件记录用户可见功能、修复、架构约束变更及影响部署的迁移事项。

## 未发布

### 新增
- 建立 Go Porto 工程骨架（`cmd/app`、`internal/application`、`internal/ship`、`internal/containers`、`internal/infrastructure`、`migrations`）。
- 新增基于 Go 标准库 `go/ast` 的架构守卫 `tools/archguard` 及其正反例 fixture 测试套件。
- 新增基于 Go AST 的交互式调用关系图生成（`docs/CALL_GRAPH.html`）、7 项图型拓扑关系硬门禁检查（`T1`–`T7`）与 CI 防漂移校验。
- 接入 `sqlc` + `pgx/v5` 类型化 PostgreSQL 持久化模板与 `migrations/V0001__create_notes.sql` 静态迁移基线。
- 接入 `net/http` + `chi/v5` + `Huma v2` 入站路由、RFC 9457 错误映射与中文 OpenAPI 3.1 文档生成。
- 提供端到端示例业务容器 `internal/containers/notes`（创建、查询、列表、归档）与技术健康接口 `/api/system/health`。
- 配置 `.golangci.yml`（v2）、`Makefile`、`.mise.toml`、GitHub Actions 架构与 CI 门禁，以及 `AGENTS.md` / `CLAUDE.md` / `.agents/skills`。
