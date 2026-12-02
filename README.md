# archrails-go — 面向 AI Agent 协作的 Porto 架构与强 CI 工程模板

> **人工主导业务规则与架构决策，AI Agent 在硬门禁护栏内高效实现与验证。**

在 AI Coding Agent 深度参与开发的时代，写代码的速度不再是瓶颈，**架构腐化、跨层偷连、手写拼接 SQL、上帝类膨胀、文档与真实代码漂移**才是最大风险。

本仓库是一套可直接复用的 **Go 后端工程模板**，将 **Porto 分层理念**、**零外部依赖的 `go/ast` 架构守卫**、**7 项图型拓扑硬检查**、**交互式架构 Call Graph（带 CI 防漂移）**、**`sqlc` + `pgx/v5` 类型安全持久化** 与 **`chi` + `Huma v2` 自动 OpenAPI 3.1** 整合成一套可落地的强约束研发基线。

---

## 核心特性

- **严格 Porto 容器分层**：按 `ui → actions → tasks → domain` 与被动 `contracts` 组织业务容器；`internal/ship` 仅依赖 Go 标准库，业务容器间零直接依赖，核心用例（`actions`/`tasks`/`domain`）**零第三方框架污染**。
- **零依赖 `go/ast` 架构守卫（`tools/archguard`）**：基于 Go 标准库 `go/parser` + `go/ast` 精准扫描（非脆弱正则），强制约束 400 行文件硬上限（零豁免）、目录白名单、禁止 dot import 与 `init()`、单一 `Run(...)` 入口、强制 GoDoc，并自带 **28 组正反例回归测试**。
- **7 项图型拓扑关系硬门禁（`T1`–`T7`）**：超越单文件 import 检查，构建全仓调用/实现有向图并强制检验 DAG 无环、Porto 泳道单调递增、单业务路由单 Action、跨容器图不可达、用例扇出上限、孤立死用例检测与出站端口实现闭环。
- **交互式 Call Graph 与 CI 防漂移（`docs/CALL_GRAPH.html`）**：从真实 Go AST 确定性生成零外部依赖单文件 HTML（含系统全景拓扑、容器内部泳道图、拓扑审计面板、全量路由与工作器索引、`/` 全局搜索）。**人看图验收、CI 检漂移、Agent 识全局**，共享同一份代码真值。
- **类型安全持久化（`sqlc` + `pgx/v5`）**：DDL 集中于有序静态 `migrations/`（启动不自动迁移），查询集中于 `queries/*.sql` 并由 `sqlc` 编译期对照表结构校验；生产 Go 源码中**禁止手写 SQL 与底层 `Query`/`Exec`/`Raw` 逃生入口**。
- **契约驱动 HTTP 与 OpenAPI 3.1（`chi/v5` + `Huma v2`）**：纯被动 DTO 结构体 + struct tag 自动完成参数校验、RFC 9457 语义错误映射及交互式 `/docs` 与 `/openapi.json` 生成，杜绝文档漂移。
- **开箱即用的 Agent 协作规范与 CI**：内置 [AGENTS.md](AGENTS.md)、[CLAUDE.md](CLAUDE.md)、持久化与阶段整理 Skills（`.agents/skills/`）、零基线 `.golangci.yml`（v2）及 GitHub Actions 双门禁工作流。

---

## 架构全景与调用链

```text
HTTP / 调度 / 消息入口（internal/containers/<domain>/ui）
    │  仅调用同容器单个 Action.Run(...)；禁止直调 Task / Domain / 出站 Port / 基础设施
    ▼
业务用例（internal/containers/<domain>/actions）
    │  唯一导出入口 Run(...)；零框架依赖；禁止 Action 调 Action；HTTP 契约在此止步
    ▼
可复用步骤（internal/containers/<domain>/tasks）
    │  唯一导出入口 Run(...)；零框架依赖；禁止 Task 调 Task / 反向依赖 Action
    ├──► 纯领域规则（internal/containers/<domain>/domain）   [零端口、零外部依赖]
    ▼
共享契约端口（internal/ship/contracts/ports）                [纯标准库、强制非空 GoDoc]
    ▼
基础设施适配器（internal/infrastructure/persistence | adapters/outbound）
    │  sqlc 强类型查询 / pgx 事务与条件更新 / 错误码转换
    ▼
外部存储与系统（PostgreSQL / 外部服务）
```

> 完整依赖矩阵、硬门禁与人工审查边界见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)。

---

## 目录结构

```text
.
├── AGENTS.md                        # Agent 工作红线与工程总规则（守卫强检 UTF-8 与字节上限）
├── CLAUDE.md                        # 精简入口文档（指向 AGENTS.md）
├── Makefile                         # 统一验证入口：arch-test / arch-check / callgraph / check / build
├── sqlc.yaml                        # sqlc v2 配置（pgx/v5 + migrations 静态校验）
├── .golangci.yml                    # golangci-lint v2 零基线配置（gofumpt + gci + 17 项 linter）
├── .mise.toml                       # 固定 Go 工具链版本
├── .agents/skills/                  # 面向 Agent 的专用 Skill（sqlc 持久化、阶段性工程整理）
├── .github/workflows/               # GitHub Actions：architecture.yml + ci.yml
├── docs/
│   ├── ARCHITECTURE.md              # 分层边界、Porto 调用链、T1–T7 拓扑规则与审查范围
│   ├── CALL_GRAPH.html              # AST 自动生成的零依赖交互式架构调用图（带 CI 防漂移）
│   └── VERIFY.md                    # 验证命令矩阵、实测证据与未覆盖边界
├── migrations/                      # 有序静态 SQL 迁移基线（如 V0001__create_notes.sql）
├── cmd/app/                         # 进程启动与优雅停机信号边界（零业务逻辑）
├── internal/
│   ├── application/                 # 显式依赖装配、引导配置加载与 HTTP/OpenAPI 集成测试
│   ├── ship/                        # 纯标准库共享内核（contracts/ports、contracts/model、exception）
│   ├── containers/notes/            # 端到端示例容器（ui/http、contracts、actions、tasks、domain）
│   └── infrastructure/
│       ├── adapters/inbound/http/   # 纯技术入站（/api/system/health、错误映射、路由与 OpenAPI 配置）
│       ├── adapters/outbound/       # 时钟、ID 生成器、健康探针、本地隔离内存存储
│       └── persistence/postgres/    # queries/、gen/（sqlc 生成代码禁手改）、adapter/
└── tools/archguard/                 # 纯标准库 go/ast 架构守卫、拓扑检查器、Call Graph 渲染与正反例
```

---

## 快速上手

### 1. 环境准备
- Go `1.26.11`（推荐通过 [mise](https://mise.jdx.dev/) 自动读取 `.mise.toml`）
- 可选本地完整静态检查工具：`golangci-lint v2.15.0`、`sqlc v1.31.1`（CI 中强制执行）

### 2. 运行全套检查、测试与构建
```bash
# 运行架构守卫正反例（28 组）、全仓边界与 T1–T7 拓扑检查、格式检查、竞态测试并构建
make build
```

### 3. 查看交互式架构 Call Graph
```bash
# 从当前 Go AST 重新生成 docs/CALL_GRAPH.html
make callgraph

# macOS 直接在默认浏览器打开（零服务依赖，Linux 可用 xdg-open）
open docs/CALL_GRAPH.html
```

打开后可切换 4 个视图：**系统全景拓扑**、**容器内部 Call Graph（双击隔离聚焦子图）**、**图型拓扑审计（`T1`–`T7` 与节点度量）**、**全量路由与工作器索引**，按 `/` 键可全局搜索任意组件。

### 4. 启动示例服务（零外部依赖模式）
```bash
APP_STORAGE_MODE=memory go run ./cmd/app
```

启动后访问：
- 交互式 OpenAPI 3.1 文档：`http://localhost:8080/docs`
- OpenAPI 3.1 JSON：`http://localhost:8080/openapi.json`
- 健康检查：`http://localhost:8080/api/system/health`
- 示例业务接口：
  - `POST /api/notes`（创建备忘项）
  - `GET /api/notes`（分页列表）
  - `GET /api/notes/{id}`（查询详情）
  - `POST /api/notes/archive`（归档备忘项，POST 参数统一放入 JSON 请求体）

### 5. 接入真实 PostgreSQL
1. 准备好目标数据库后，手动执行静态迁移文件 [migrations/V0001__create_notes.sql](migrations/V0001__create_notes.sql)（应用启动不会自动执行 DDL）。
2. 通过环境变量注入连接串并以默认 `postgres` 模式启动（不要把真实凭证提交到仓库）：
   ```bash
   APP_PG_DSN="postgres://<user>:<password>@<host>:5432/<dbname>?sslmode=disable" \
   APP_STORAGE_MODE=postgres \
   go run ./cmd/app
   ```
   > 连接池采用延迟建连；当数据库不可达时服务仍可启动，`/api/system/health` 返回 `503` 与脱敏组件状态。

---

## 图型拓扑硬检查一览（`T1`–`T7`）

`tools/archguard` 不仅检查单文件 import，还会构造完整调用图并强制校验以下 7 条不变量：

| 编号 | 规则 | 拦截内容 |
| --- | --- | --- |
| **T1** | 全局有向无环图（DAG） | 拦截任意长度的组件级循环调用/依赖，直接打印环路径 |
| **T2** | Porto 泳道单调递增 | 禁止同层互调（Action→Action / Task→Task）与逆向回边 |
| **T3** | 单业务路由单 Action | 每个业务 HTTP 方法有且仅调用 1 个同容器 Action，禁止 Handler 拼装多用例或绕过 Action |
| **T4** | 跨容器图不可达性 | 未经过显式 `ports/inbound` 契约时，禁止从容器 A 图路径抵达容器 B |
| **T5** | 用例扇出上限 | 单个 Action / Task 直接下游出度不得超过 10，防止上帝类膨胀 |
| **T6** | 孤立死用例检测 | 存在入口时，所有 Action / Task 必须可从 HTTP / Scheduler / Inbound 入口抵达 |
| **T7** | 出站端口实现闭环 | 存在装配与适配器时，每个 Outbound Port 必须至少有 1 个基础设施适配器实现 |

### 全自动 AST 驱动的交互式 Call Graph（无需手改 HTML）

`docs/CALL_GRAPH.html` 是纯生成产物，采用**通用渲染模板与 AST 数据彻底分离**的设计：

- **零手改 HTML**：`tools/archguard/template.html` 是纯数据驱动的通用 SVG 渲染引擎，不包含任何硬编码的业务容器、路由或坐标。日常新增容器、HTTP 路由、Action、Task、Domain、Port、Adapter 或定时工作器后，只需执行 `make callgraph`，即可自动完成节点提取、泳道排布、边交叉最小化与拓扑审计更新。
- **人 / CI / Agent 共享同一真值**：人类打开 HTML 即可验收架构与调用链；CI 通过 `-check-graph-drift docs/CALL_GRAPH.html` 自动拦截手改图或漏更新；Agent 也可通过 `go run ./tools/archguard -root . -graph-json <path>` 导出结构化 JSON 作为精准上下文地图。
- **扩展外部存储识别**：`tools/archguard/graph.go` 的 `detectExternals` 内置识别 `PostgreSQL`、`Redis`、`ClickHouse` 与 `In-Memory Store`；未来接入 Kafka、S3 等新外部系统时，只需在该处增加匹配规则，全仓适配器即可自动关联对应外部节点。

---

## 常用命令与环境变量

### Makefile 命令
| 命令 | 作用 |
| --- | --- |
| `make arch-test` | 运行 `tools/archguard` 全部 28 组正反例测试 |
| `make arch-check` | 全仓架构边界 + `T1`–`T7` 拓扑检查 + `CALL_GRAPH.html` 防漂移校验 |
| `make callgraph` | 从 Go AST 重新生成 `docs/CALL_GRAPH.html` |
| `make fmt` / `make fmt-check` | 格式化代码与 import 分组 / 检查格式一致性 |
| `make lint` | 运行 `golangci-lint v2`（本机未安装时回退 `go vet`） |
| `make sqlc-gen` / `make sqlc-check` | 生成 `sqlc` 类型化代码 / 校验 SQL 与生成物无漂移 |
| `make test` | 运行 `go test -race -count=1 ./...` |
| `make check` | 依次执行全部静态检查、拓扑检查与竞态测试 |
| `make build` | 执行 `make check` 并编译 `bin/app` |

### 环境变量
| 变量名 | 默认值（本地示例） | 说明 |
| --- | --- | --- |
| `APP_HTTP_ADDR` | `:8080` | HTTP 服务监听地址 |
| `APP_STORAGE_MODE` | `postgres` | 存储模式：`postgres` 或 `memory`（隔离演示） |
| `APP_PG_DSN` | `postgres://postgres:postgres@127.0.0.1:5432/archrails_go?sslmode=disable` | PostgreSQL 连接串（生产务必通过外部密钥注入） |
| `APP_SHUTDOWN_TIMEOUT` | `10s` | 收到终止信号后的优雅停机超时 |

---

## 基于本模板创建你自己的项目

1. **修改模块名**：将 `go.mod` 中的 `module archrails-go`、所有内部 import 前缀以及 `.golangci.yml` 中 `gci` 的 `prefix(archrails-go)` 替换为你的模块路径。
2. **新增业务容器**：参照 `internal/containers/notes` 建立新的 `internal/containers/<your_domain>`，在 `internal/application/app.go` 显式装配，并执行 `make callgraph && make build`。
3. **移除示例容器（可选）**：熟悉规范后可移除 `notes` 容器、对应端口/迁移及适配器，保留 `tools/archguard` 与底座即可。
4. **开启 GitHub 分支保护**：在仓库 Settings → Branches 中启用 Branch Protection，并将 `architecture`（来自 `.github/workflows/architecture.yml`）与 `verify`（来自 `.github/workflows/ci.yml`）设为 **Required status checks**，形成不可绕过的合并闸门。

---

## 相关文档

- [AGENTS.md](AGENTS.md) — 面向 AI Agent 的 18 条工程硬规则
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — 分层架构、依赖矩阵与人工审查边界
- [docs/VERIFY.md](docs/VERIFY.md) — 验证命令与测试证据记录
- [docs/CALL_GRAPH.html](docs/CALL_GRAPH.html) — 交互式架构调用图与拓扑审计面板
- [CHANGELOG.md](CHANGELOG.md) — 变更日志

---

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
