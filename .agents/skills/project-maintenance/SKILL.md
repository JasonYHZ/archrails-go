---
name: project-maintenance
description: 对本 Go 工程进行阶段性代码、架构、测试、目录和文档整理；适用于用户明确要求工程整理或维护审查，不用于普通单功能开发。
---

# 阶段性工程整理

先阅读根目录 `AGENTS.md`、`docs/ARCHITECTURE.md` 和 `docs/VERIFY.md`，检查 Git 状态并保留已有未提交工作。明确本轮整理范围，涉及真实数据库或外部数据时先确认目标与授权。

1. 按 `ui → Action → Task → 出站端口 → 适配器` 核对调用链、显式装配和业务边界；核对 Action 与 Task 的唯一 `Run(...)` 入口、单文件职责与零同层互调，区分无副作用的 `domain` 与持有端口的协作代码。
2. 对照多处实现查找重复业务判断、错误映射与常量；仅在职责和语义完全一致时抽取复用（纯规则入 `domain` 或 `ship/rules`，含端口步骤入 `tasks`）。修改前用定向测试锁定既有行为与失败语义。
3. 按行为覆盖而非文件数量整理测试；保留并发保护、错误分类、OpenAPI 契约校验与架构守卫正反例的独立价值。
4. 核对 `containers/<domain>/contracts` 的被动边界与 Action 止步；核对 `migrations/`、`queries/` 与 `gen/` 无漂移；核对 `README.md`、`docs/ARCHITECTURE.md`、`docs/VERIFY.md`、`CHANGELOG.md` 与代码实际状态一致。
5. 盘点构建产物、缓存与临时脚本的用途与 `.gitignore` 覆盖状态，不删除用户数据、迁移记录或恢复证据。
6. 运行 `make check` 与 `make build`；如改动装配或入站路由，补充隔离启动及 `/openapi.json`、`/api/system/health` 核验。汇报实际修改、已验证层次、未验证层次及需人工确认的问题。
