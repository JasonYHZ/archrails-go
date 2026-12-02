# 验证与证据

本文件记录工程验证命令、各层测试覆盖范围以及尚未验证的外部环境边界。

## 验证命令矩阵

| 命令 | 证据范围 |
| --- | --- |
| `make arch-test` | `tools/archguard` 全部文件级边界与 `T1`–`T7` 图型拓扑正反例 fixture 断言 |
| `make arch-check` | 当前仓库生产源码边界、7 项图型拓扑硬检查与 `docs/CALL_GRAPH.html` 防漂移校验 |
| `make callgraph` | 基于 Go AST 重新生成零外部依赖交互式 `docs/CALL_GRAPH.html` |
| `make callgraph-check` | 校验 `docs/CALL_GRAPH.html` 与当前代码拓扑严格一致（无漂移） |
| `make fmt-check` | `gofmt` / `golangci-lint fmt --diff` 代码与 import 格式一致性 |
| `make lint` | `golangci-lint v2` 静态分析（0 baseline、严控 `nolint`） |
| `make sqlc-check` | `sqlc compile` 校验查询与 `migrations/` DDL 匹配，且 `gen/` 无漂移 |
| `make test` | `go test -race ./...` 全部单元测试与 HTTP/OpenAPI 集成测试 |
| `make check` | 依次执行 `arch-test`、`arch-check`、`fmt-check`、`lint`、`sqlc-check`、`test` |
| `make build` | 执行 `check` 并编译 `bin/app` |

## 已验证与未验证边界

- **本次已实际验证（Go 1.26.11，执行 `mise exec -- make callgraph` 与 `mise exec -- make build`）**：
  - `tools/archguard` 全部 28 组正反例 fixture 断言通过（19 组文件/依赖边界 + 9 组 `T1`–`T7` 图型拓扑与防漂移检查）。
  - 生成 [CALL_GRAPH.html](CALL_GRAPH.html)（当前 20 节点、26 条调用/实现/外部边、`topology passed=true`），且 `arch-check` 与 `-check-graph-drift docs/CALL_GRAPH.html` 全仓扫描通过。
  - `gofmt -l` 格式检查与 `go vet ./...` 通过。
  - `go test -race -count=1 ./...` 全部通过，覆盖 `notes` 容器的领域规则、Task、Action、HTTP 路由、状态码（`201`/`200`/`404`/`409`/`503`）、RFC 9457 错误映射、中文 OpenAPI 3.1 规范以及 PostgreSQL 不可达时的延迟启动与 `503` 健康检查。
  - `go build -o bin/app ./cmd/app` 生产二进制编译通过。
- **尚未验证边界**：
  - 本机未安装 `golangci-lint v2.15.0` 与 `sqlc v1.31.1`，本次本地验证使用了 `gofmt` + `go vet` 降级检查，完整 `golangci-lint`（`gofumpt`/`gci`/全量 linter）与 `sqlc compile`/`sqlc diff` 须在安装两工具后或 GitHub Actions 中实跑确认。
  - 未在真实 PostgreSQL 实例上执行 `migrations/V0001__create_notes.sql`、真实连接池并发写入、约束冲突或故障恢复验收；接入真实数据库时须在隔离库执行迁移并补充带回滚事务的真实库集成测试。
