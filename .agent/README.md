# 米连科技 RAG 企业知识库 · AI 开发约束（总索引）

> 本目录是本项目 AI 辅助开发的"宪法"合集，按 `general` / `backend` / `frontend` / `workflow` 分文件夹存放，按需加载。
> 配套加载入口：项目 Skill `rag-dev-rules`（触发词见 `rag-dev-rules/SKILL.md`），它先读本索引再跳转对应文件。

## 三条基线（一切约束的来源，不得自行改动）

| 基线 | 文件 | 状态 |
|---|---|---|
| 需求基线 | `docs/米连科技RAG企业知识库_需求分析文档.docx`（FR-01 ~ FR-21） | 已冻结 |
| 交互基线 | `docs/prototype/`（智能客服 H5 / 员工手册 H5 / 客服中心 H5 独立页 / 统一管理端，390px 设计稿；管理端不做坐席工作台） | 2026-12-04 对齐实现修订 |
| 计划基线 | `docs/米连科技RAG企业知识库_项目开发计划_v2.docx`（8 周 / 40 人日 / 6 阶段 / 33 任务） | 已冻结 |

> 三者冲突时，优先级：**需求 > 计划 > 原型细节**。发现冲突先写 `general/issue-log.md`，不自行取舍。

## 目录与何时读

| 文件 | 负责什么 | 什么时候读 |
|---|---|---|
| `general/principles.md` | 总纲：需求是唯一裁判、权限在入口、可溯源底线、计划是契约、问题沉淀机制、AI 行为准则 | 每次开发任务开始前都要过一遍 |
| `general/dev-plan.md` | **开发计划约束**：8 周 6 阶段的进入/出口条件、任务-功能点-需求-验收四向追溯、每周检查点、范围冻结、超期先砍范围、计划变更流程 | 每次任务开始前 + 每阶段切换时 + 每周检查点 |
| `general/feature-gate.md` | 逐功能点测试闸门：状态机、S1–S8 检查项、证据落盘、失败处理、禁止行为 | 每完成一个功能点、每次提交前 |
| `general/unit-test.md` | 模块单测强制要求：哪些模块必须有测试、必测不变量矩阵、覆盖率门槛（核心 ≥60%）、检查命令 | 新建模块、加源文件、改行为时 |
| `general/acceptance.md` | 通用门槛 + AC-01~AC-13 验收清单 + 6 项质量门禁 + 四层测试 | 完成功能自测、阶段出口、提交前 |
| `general/git-convention.md` | `[类型] [版本号] [编号] 描述`（feat/fix/hotfix/opt/docs/test） | 每次提交前 |
| `general/issue-log.md` | 问题沉淀与自主学习库；顶部预置 P1–P9 本项目专属坑 | 遇到任何 bug / 竞态 / 歧义，**先写再修** |
| `backend/constraints.md` | Go 业务层铁律：权限入口、模型边界、SSE、引用、状态机、任务幂等、删除清向量、审计、事务、错误码 | 写 Go 代码、加接口、改检索编排时 |
| `backend/tech-stack.md` | 技术栈锁定：版本表、三个 Collection 设计、Embedding 不可变约束、换模型重建流程、禁止项 | 选型、加依赖、改 Milvus、换模型时 |
| `backend/python-service.md` | Python 模型服务约束：解析器/切片器/Embedding/重排/LLM 接口约定、超时降级、Celery 幂等、pytest 要求 | 写 ai-service、改切片策略、调 Prompt 时 |
| `frontend/code-style.md` | 前端目录/命名/状态单一来源/SSE 消费/安全渲染/禁止项 | 写页面、写组件、改交互时 |
| `frontend/ui-style.md` | 米连蓝视觉体系、390px 移动端、管理端布局、流式与引用交互、三态文案 | 调样式、加页面、做视觉时 |
| `frontend/permission.md` | 三级可见范围（public/staff/confidential）、三端身份映射、越权演示、禁止项 | 涉及角色/权限/登录/知识库切换时 |
| `workflow/feature-points.md` | 阶段与功能点人读清单（F0.1 ~ F5.4），逐字段解释 | 取下一个待开发功能点时 |
| `workflow/features.json` | 机器可读清单（闸门脚本读取） | 跑闸门、改功能点定义时 |
| `workflow/progress.md` | 进度追踪（人读总览，证据以 `gate-records/*.json` 为准） | 每次闸门通过后更新 |

## 一页速查（开发前默念）

1. 这次改动对应**哪个阶段、哪个功能点、哪条 FR**？`features.json` 里找不到就不做（`general/dev-plan.md`）。
2. 权限过滤写在**检索入口**了吗？业务层拿得到"无过滤 Retriever"吗？前端传的 `kb_type`/`scope` 被忽略了吗？（`frontend/permission.md` + `backend/constraints.md`）
3. 切片带 `doc_id` / `seq` / `section_path` 吗？删文档清向量、置已失效了吗？（`backend/constraints.md`）
4. 这个 Collection 的 `embedding_model` 和元数据一致吗？换模型走全量重建了吗？（`backend/tech-stack.md`）
5. 重排超时（600ms）降级了吗？SSE 每段 Flush 了吗？Nginx 关 `proxy_buffering` 了吗？
6. 管理端写操作记 `audit_log` 了吗？检索记 `retrieval_log`（含 `blocked_ids`）了吗？
7. 本阶段**出口标志**达到了吗？没达到不许进下一阶段；超期先砍范围，不许静默延期（`general/dev-plan.md`）。

## 前提假设

- **双语言架构**：Go 1.22 + Gin 承担业务与流量；Python 3.11 + FastAPI 承担模型与数据加工；边界是一组 `/internal/*` HTTP 接口。
- **存储**：MySQL 8.0（元数据真相源）+ Milvus 2.4（向量）+ Redis 7.2（会话/队列）+ MinIO（原件）。
- **模型**：BGE-M3（1024 维 Embedding）、bge-reranker-v2-m3（重排）、DeepSeek-V3 / Qwen2.5（生成）、PaddleOCR（图片）。
- **前端**：Vue 3 + TS + Element Plus（管理端）、Vue 3 + Vant（两个 H5）。
- **节奏**：8 周 / 40 人日，单人或"本人为主 + 同伴协助样式"。
- **质量门槛**：核心模块行覆盖 ≥60%，Recall@3 ≥85%，越权命中 = 0，P95 首字 ≤3.5s（20 并发）。

> 本项目是**面试/交付型项目**，不是长期运营系统。因此约束的重心是：**权限不越界、回答可溯源、链路能演示、进度不失控**，而不是过度设计高可用。
