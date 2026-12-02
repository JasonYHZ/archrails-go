# 架构与代码约束

本项目采用人工主导设计、Agent 受控执行的开发模式。所有硬门禁由 `tools/archguard`、`golangci-lint` 和 CI 强制执行，不接受白名单或局部豁免；静态扫描无法证明的业务语义与并发一致性由定向测试与人工审查承担。

## 顶层目录与模块登记

生产 Go 源码仅允许存在于以下已登记目录：

- `cmd/app`：进程启动、信号处理与退出边界，仅依赖标准库与 `internal/application`，不承载业务逻辑。
- `internal/application`：显式依赖装配层，负责构建端口实现、容器 Action/Task、HTTP 路由、后台调度器与优雅停机生命周期。装配阶段不执行业务数据库写入。
- `internal/ship`：跨层共享契约与纯规则内核，**仅允许依赖 Go 标准库与 `internal/ship` 自身**。
- `internal/containers/<domain>`：相互隔离的业务容器，每个容器只能依赖自身与 `internal/ship`。
- `internal/infrastructure`：数据库持久化、外部客户端及纯技术入站适配器，禁止反向依赖 `internal/containers` 或 `internal/application`。

未登记的顶层源码目录（如随手新建 `pkg/`、`common/`、`utils/`）会被 `tools/archguard` 直接拒绝；确需新分层或新模块时，须先经人工确认并同步更新架构文档与守卫。

## 依赖方向与 Porto 调用链

容器内依赖严格沿 `ui → actions → tasks → domain` 流动：

```text
HTTP / 调度 / 消息入口（containers/<domain>/ui）
    → 同容器 Action.Run()（containers/<domain>/actions）
    → 按需编排 Task.Run()（containers/<domain>/tasks）
    → 出站端口（ship/contracts/ports）
    → 基础设施适配器 / sqlc 类型化仓储（infrastructure）
```

### 各层硬性约定

- **`internal/ship`**：
  - `contracts/ports`：出站端口（及确需跨容器/技术入站进入业务时的 `ports/inbound`）。每个接口方法必须有准确、非空的 GoDoc，说明职责、关键参数、返回值与失败/不确定语义；禁止空注释或仅复述方法名。
  - `contracts/model`：不依赖持久化或 HTTP 传输技术的共享值类型。
  - `exception`：语义明确的业务或端口错误类型（如 `ValidationError`、`NotFoundError`、`ConflictError`、`UnavailableError`）。
  - `rules`：跨容器共享的无副作用纯规则。
- **`internal/containers/<domain>/ui`**：
  - HTTP Handler 位于 `ui/http`，后台触发器位于 `ui/scheduler`。
  - 一个业务入口方法只调用一个对应的同容器 `Action.Run(...)`；负责传输参数解析、HTTP 状态码、OpenAPI 元数据与错误透传。
  - 禁止直接依赖或调用本容器 `tasks`、`domain`、出站 `ship/contracts/ports` 或 `infrastructure`。
  - POST 使用 JSON 请求体时，操作所需业务参数统一放入请求体，不要求同时提供路径业务参数。
- **`internal/containers/<domain>/contracts`**：
  - 存放本容器 HTTP 纯数据 Request/Response 结构体。
  - 仅允许依赖 Go 标准库、`ship/contracts/model` 与本容器 `contracts`；使用被动 struct tag 声明 JSON 字段、校验规则与中文 OpenAPI `doc` 说明。
  - 禁止引入 `net/http`、Web 路由/响应包装、序列化引擎或持久化类型。
  - 一对一用例允许由 `ui` 直接将 Request 传入 `Action`，只读 `Action` 可返回 Response DTO；**契约在 Action 止步**，禁止进入 `tasks`、`domain`、`ship` 或出站端口。
- **`internal/containers/<domain>/actions`**：
  - 命名为 `XxxAction`（文件名 `xxx_action.go`，单文件单核心 Action），必须带准确的类级 GoDoc。
  - 零第三方框架依赖，通过构造函数 `NewXxxAction(...)` 注入端口与 Task。
  - 除构造函数外，唯一导出方法为 `Run(...)`。
  - 默认按业务步骤编排 Task；简单单步用例可直接调用出站端口，不强制制造只做透传的空 Task。
  - **禁止 Action 调用或依赖另一个 Action**；复用逻辑应下沉为 Task 或 `domain` 纯规则。
- **`internal/containers/<domain>/tasks`**：
  - 命名为 `XxxTask`（文件名 `xxx_task.go`，单文件单核心 Task），必须带准确的类级 GoDoc。
  - 零第三方框架依赖，唯一导出方法为 `Run(...)`。
  - 可调用出站端口与本容器 `domain`，无副作用纯计算留在 `domain`，涉及端口/状态的协作辅助可放 `tasks/support`。
  - **禁止 Task 调用或依赖另一个 Task**，禁止反向依赖 `actions`，禁止依赖 `contracts` 或 `ui`。
- **`internal/containers/<domain>/domain`**：
  - 纯值对象与确定性业务规则，仅允许标准库、`ship/contracts/model`、`ship/exception`、`ship/rules` 与本容器 `domain`。
  - 禁止依赖任何端口（`ship/contracts/ports`）、外部框架、时钟或可变基础设施状态。
- **`internal/infrastructure`**：
  - `persistence/postgres/queries/*.sql`：经人工审查的静态 SQL 查询。
  - `persistence/postgres/gen/`：由 `sqlc generate` 生成的强类型代码，禁止手改；CI 通过漂移校验确保其与 `migrations/` 和 `queries/` 完全一致。
  - `persistence/postgres/adapter/`：实现出站端口，管理事务（`pgx.Tx`）、数据库错误码转换（如唯一索引冲突 `23505` 映射为 `exception.ConflictError`）以及 DB 结构到 `ship/contracts/model` 的映射。
  - `adapters/inbound/http/`：纯技术入口（`/api/system/health`、全局错误映射、OpenAPI/路由基础配置），禁止直接 import `infrastructure/persistence`。
  - `adapters/outbound/`：外部客户端、系统时钟、ID 生成器等出站实现。

## 数据库访问与并发保护约束

1. **DDL 仅放 `migrations/`**：有序静态 SQL 文件（如 `V0001__create_notes.sql`），应用启动不自动执行迁移，回退方案单独设计。
2. **Go 生产源码零手写 SQL**：在 `persistence/*/gen/` 之外，守卫通过 AST 拦截字符串/反引号中的 SQL 语句字面量，并禁止直接调用 `Query`、`QueryRow`、`Exec`、`Raw` 等底层执行入口。
3. **禁止“先查后写”代替原子约束**：业务规则校验在容器完成，但并发安全必须由数据库唯一索引、外键、条件更新（如 `WHERE id = $1 AND status = 'ACTIVE'`）或事务隔离保护。
4. **错误映射边界**：HTTP 异常处理器仅映射 `ship/exception` 中语义明确的错误类型；未识别错误统一返回 `500` 通用消息，不向外泄漏原始数据库错误、SQL 或堆栈。

## 硬门禁与人工审查边界

### 架构守卫（`tools/archguard`）自动拦截范围
- `AGENTS.md` / `CLAUDE.md` 存在性、非空白、UTF-8 合法性、无 `U+FFFD` 与字节上限。
- 非生成生产 `.go` 文件 ≤ 400 物理行。
- 顶层目录与容器子段合法性、禁止 dot import、禁止 `ship`/`containers` 中的 `init()`。
- 基于 Go AST 的跨层/跨容器/外库依赖矩阵。
- HTTP 路由注册位置约束（仅限容器 `ui/http`、`infrastructure/adapters/inbound/http`、`application`）。
- `*Action` / `*Task` 单文件命名、唯一导出入口 `Run(...)`、禁止同层互调、强制非空类型级 GoDoc。
- `ship/contracts/ports` 接口方法强制非空 GoDoc。
- 非生成源码中的 SQL 字面量与底层 SQL 执行逃生口。
- **图型拓扑关系 7 项硬门禁（`T1`–`T7`）与 Call Graph 防漂移**：
  - `T1` 全局有向无环图（DAG）：DFS 拦截任意组件级循环依赖并输出环路径。
  - `T2` Porto 泳道单调递增：只允许沿 `UI → Action → Task → Domain/Port → Adapter → External` 前进，拒绝同层互调与逆向回边。
  - `T3` 单业务路由单 Action：每个业务 HTTP 方法有且仅调用一个同容器 Action，禁止 Handler 串调多用例或绕过 Action。
  - `T4` 跨容器图不可达性：未经过显式 `ports/inbound` 契约时，容器 A 的任意节点在图路径上不可抵达容器 B。
  - `T5` 用例扇出上限：单个 Action/Task 直接下游出度上限为 10，防上帝用例膨胀。
  - `T6` 孤立死用例检测：存在入口时，所有 Action/Task 必须可从 HTTP/Scheduler/Inbound 入口可达。
  - `T7` 出站端口实现闭环：存在装配与适配器时，每个 Outbound Port 必须至少有一个基础设施适配器实现。
  - `docs/CALL_GRAPH.html` 由 `make callgraph` 基于真实 Go AST 确定性生成，`make arch-check` 与 CI 自动校验其与源码拓扑无漂移。

### 仍需人工审查与定向测试的边界
- GoDoc 注释及中文 OpenAPI 描述的业务语义是否准确完整（守卫仅检查非空及非复述）。
- 事务边界、条件更新的并发竞态、超时后不确定状态的幂等与恢复语义。
- `migrations/*.sql` 与 `queries/*.sql` 的索引选择、执行计划、精度与向后兼容性。
- 真实 PostgreSQL 环境下的集成验证与性能验收。

## 当前示例调用链（`notes` 容器）

- `POST /api/notes` → `NoteHandler.create` → `CreateNoteAction.Run` → `PrepareNoteTask.Run`（调用 `domain.ValidateAndNormalize` + `Clock` + `IDGenerator`）→ `NoteStore.Create` → `PostgresNoteStore`（`sqlc` 生成方法 + `23505` 唯一冲突映射）。
- `GET /api/notes/{id}` → `NoteHandler.get` → `GetNoteAction.Run` → `NoteStore.FindByID`（简单只读用例直调端口，无多余转发 Task）。
- `GET /api/notes` → `NoteHandler.list` → `ListNotesAction.Run` → `NoteStore.List`。
- `POST /api/notes/archive` → `NoteHandler.archive` → `ArchiveNoteAction.Run`（业务参数放入 JSON 请求体）→ `domain.CanArchive` + `NoteStore.Archive`（条件更新 `WHERE id = $1 AND status = 'ACTIVE'`）。
- `GET /api/system/health` → `HealthHandler`（纯技术入口）→ `HealthProbe.Check`。
