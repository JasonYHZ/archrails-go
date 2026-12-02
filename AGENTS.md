# ArchRails Go Agent 入口

人工负责需求、业务规则与设计决策；Agent 协助分析、实现和验证。先读 `README.md`、`docs/ARCHITECTURE.md`、`docs/VERIFY.md`，再查看目标文件与 Git 状态。不要假设数据库、外部服务或本机端口可用。

1. 按业务用例、端口、适配器或装配的职责修改；未确认的业务规则先标明，不凭空定案。
2. 行为变更先写能失败的定向测试；修改 `tools/archguard` 必须同时增加应通过和应拒绝的 fixture 实例。
3. 生产 `.go` 文件（不含 `sqlc` 生成目录）最多 400 物理行，不添加白名单、跳过开关或局部豁免。
4. 不手改 `internal/infrastructure/persistence/*/gen` 中的生成代码，不向业务容器暴露持久化模型或数据库驱动类型。关系型数据库使用 `sqlc` + `pgx/v5` 静态校验生成的强类型访问；DDL 仅置于 `migrations/` 下的有序静态迁移文件，应用启动不自动执行迁移。
5. 生产 Go 源码中禁止手写、拼接或插值 SQL，禁止在 `gen/` 之外直接调用底层 `Query`、`QueryRow`、`Exec`、`Raw` 等逃生入口。遇到 `sqlc` 难以表达的动态查询，先说明限制交由人工决定方案，不私自绕过约束。
6. 增加依赖前核对来源、许可证、版本和安全公告，在 `go.mod` / `.mise.toml` 中固定版本；不运行未审查的远程安装脚本。
7. 运行 `make check` 和 `make build`；变更架构、路由、Action/Task 或端口后运行 `make callgraph` 同步 `docs/CALL_GRAPH.html`（`arch-check` 会拦截文档漂移与拓扑违规）；格式问题用 `make fmt` 修复后重跑，`golangci-lint` 不建立 baseline，禁止无充分理由使用 `//nolint`。改装配或入站适配器时补充 HTTP/OpenAPI 集成测试并区分实际验证与未验证层次。
8. 既有数据、文件、配置、迁移记录及恢复材料是独立资产；未经用户明确授权不得删除或覆盖。
9. 所有业务 HTTP 接口必须提供清晰、准确的中文 OpenAPI 3.1 文档（通过 Huma Operation 与 `contracts/` 结构体的 `doc` tag 生成），覆盖接口用途、请求参数/请求体、响应结构和错误语义；变更接口时同步验证生成的 `/openapi.json` 与实际行为一致。
10. 禁止 dot import（`import . "..."`）；`internal/ship` 与 `internal/containers` 中禁止声明 `func init()`。
11. `internal/containers` 的 `actions`、`tasks` 保持零第三方框架依赖，通过显式构造函数注入端口与协作者。容器 `ui` 仅可使用白名单内的入口与文档 API。`domain` 为纯模型和纯规则，禁止依赖端口和任何外部框架。`internal/ship` 仅允许使用 Go 标准库。
12. 业务 HTTP Handler 和后台调度器放在所属容器的 `ui/`，直接调用本容器的 `Action.Run()`。禁止直接调用出站端口、Task、领域实现或基础设施。Action 和 Task 除构造函数外，各自有且仅有一个公开业务入口 `Run(...)`，禁止 Action 调 Action、Task 调 Task、Task 反向依赖 Action。纯技术性的健康检查、指标及传输配置放在 `internal/infrastructure/adapters/inbound`，不强制引入空 Action。
13. `internal/ship/contracts/ports` 中的每个接口方法必须有清晰准确的 GoDoc 注释，说明职责及重要的参数、返回值、失败或不确定状态语义；禁止空注释或仅复述方法名。行为变更时同步更新。
14. POST 接口使用 JSON 请求体时，将该操作所需业务参数统一放入请求体，不再要求同时填写路径业务参数；无请求体的接口按用途设计。
15. `internal/containers` 中每个 `*Action`、`*Task` 结构体必须有清晰准确的类型级 GoDoc 注释，说明业务职责及重要前置条件、结果或易误解的边界；禁止空注释或仅复述类型名。同一文件仅承载一个核心 Action 或 Task，文件名与类型名保持一致（`snake_case`）。
16. 单容器 HTTP 纯数据契约放在 `internal/containers/<domain>/contracts`。只允许标准库、本容器 `contracts` 与 `ship/contracts/model` 共享值类型，通过被动 struct tag 声明 JSON/校验/OpenAPI 元数据。HTTP 传输壳（`http.Request`、`http.ResponseWriter`、流对象、路由器）留在入站层。契约在 Action 止步，禁止进入 Task、domain 或 ship。跨容器或技术入站进入业务时才定义 `internal/ship/contracts/ports/inbound`。
17. `AGENTS.md` 和 `CLAUDE.md` 必须有非空白内容，使用严格 UTF-8 且不含 `U+FFFD`，字节上限分别为 12,288 和 1,024。
18. 用户可见功能、修复及影响部署的迁移和兼容变更同步写入根目录 `CHANGELOG.md` 的「未发布」，测试证据范围写入 `docs/VERIFY.md`。

架构硬门禁与人工审查边界见 `docs/ARCHITECTURE.md`。

使用或审查数据库查询与迁移时先读 [项目 sqlc 持久化 skill](.agents/skills/sqlc-persistence/SKILL.md)。

进行阶段性工程、代码、测试和文档整理时使用 [项目整理 skill](.agents/skills/project-maintenance/SKILL.md)。
