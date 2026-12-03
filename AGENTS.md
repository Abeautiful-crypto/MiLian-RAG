# 米连 RAG 企业知识库 · AI 开发工作流入口（AGENTS.md）

> 本文件是 AI 进入本项目后的**最高优先级行为约定**，与 `.agent/` 下的约束文件**叠加生效、不覆盖**。
> 依据：`.agent/README.md`、`.agent/general/dev-plan.md`（开发计划约束）、`.agent/general/feature-gate.md`、`.agent/general/unit-test.md`、项目现状（Go 1.22 + Python 3.11 双语言，MySQL / Milvus / Redis / MinIO）。

## 一、启动顺序（每次任务开始前）

| 顺序 | 必读 | 目的 |
|---|---|---|
| 1 | 本文件 | 确认开发节奏、阶段与闸门 |
| 2 | `.agent/README.md` | 总索引，确认改动属于后端 / 模型服务 / 前端 / 通用 |
| 3 | `.agent/general/principles.md` | 需求是唯一裁判、权限在入口、可溯源底线 |
| 4 | **`.agent/general/dev-plan.md`** | **开发计划约束：阶段门禁、四向追溯、范围冻结、超期处置** |
| 5 | `.agent/general/feature-gate.md` | 逐功能点闸门（S1–S8），PASS 才推进 |
| 6 | 专项：`backend/constraints.md` / `backend/python-service.md` / `backend/tech-stack.md` / `frontend/*.md` | 本次改动所在层的具体铁律 |
| 7 | `.agent/workflow/feature-points.md` | 取下一个功能点，确认断言与前置 |

遇到 bug / 竞态 / 歧义：**先写 `.agent/general/issue-log.md` 再动手修**。

## 二、硬性工作流：一个功能点一闸门

```
取功能点 → 写实现 → 写/补该模块测试 → 跑闸门
   → PASS：写证据 + 更新 progress.md + 提交 → 才允许取下一个
   → FAIL：先写 issue-log → 定位 → 修复 → 原功能点重跑（禁止带病前进）
```

| 规则 | 内容 |
|---|---|
| **G1 一次一点** | 一次只做一个功能点（如"四策略切片器"），不铺开整条链路 |
| **G2 完成即测** | 写完立刻跑该点闸门，不"先写完全部再一起测" |
| **G3 通过才推进** | 闸门 `PASS` 是进入下一功能点的唯一通行证 |
| **G4 模块必有测试** | 改动涉及的每个模块必须有对应测试文件，缺一即 FAIL |
| **G5 证据留痕** | 结果写 `workflow/gate-records/<ID>.json`，是"已测过"的唯一证据 |
| **G6 不伪造通过** | 不许改断言、注释测试、改阈值、跳过依赖换绿灯 |
| **G7 失败先沉淀** | 失败 → 先写 issue-log → 再修 → 回填"是否上升为约束" |
| **G8 阶段不跳** | P0→P5 串行；本阶段出口未达成，不许开下一阶段任何功能点 |
| **G9 范围守护** | 多租户、知识图谱、Agent 工具调用、文档级 ACL 等一律不做（见 `dev-plan.md §5.2`） |

## 三、阶段与出口（摘要，详见 `dev-plan.md §2`）

| 阶段 | 周 | 出口标志 |
|---|---|---|
| P0 设计与准备 | W1 | Milvus 写入+检索 Demo、DDL 可执行、16 接口契约、compose 起得来 |
| P1 基础设施 | W2 | 登录通、401 生效、Swagger 可访问、ai-service 健康 |
| P2 知识入库 | W3–W4 | 上传 PDF 可检索到切片、四策略可切换、**50 条切片抽检完成** |
| P3 检索问答 | W5–W6 | 端到端问答带引用可点开、SSE 逐字、3 轮上下文继承 |
| P4 权限与联调 | W7 | **100 条越权问句零命中**、三端可完整演示 |
| P5 测试与交付 | W8 | 覆盖 ≥60%、Recall@3 ≥85%、P95 首字 ≤3.5s、**干净环境 10 分钟复演** |
| P6 人工客服接入（增量） | W9 | 未登录 401 → 未命中自动转人工 → 坐席接入回复 → **结束后回机器人优先**；P0–P5 不回退 |

## 四、命令速查

| 动作 | 命令 |
|---|---|
| 看全部功能点与状态 | `python .agent/scripts/feature_gate.py --list` |
| 预演某点将执行什么 | `python .agent/scripts/feature_gate.py --feature F2.3 --dry-run` |
| **跑功能点闸门（必做）** | `python .agent/scripts/feature_gate.py --feature F2.3` |
| 跑整阶段（stage 型需 `--confirm-s6s7 "..."`） | `python .agent/scripts/feature_gate.py --stage 4 --confirm-s6s7 "覆盖60%已核对；AC-11 100条零命中"` |
| Go 全量测试 | `cd api-go && go test -race -count=1 ./...` |
| Python 全量测试 | `cd ai-service && ruff check . && pytest -q` |
| 前端测试与构建 | `cd web-admin && npm run test -- --run && npm run build` |
| 起全栈 | `docker compose -f deploy/docker-compose.yml up -d` |

闸门退出码：`0 = PASS`、`1 = FAIL`、`2 = 用法/环境错误`。**只有 0 才能推进。**

## 五、铁律速查（沿用 `.agent`，不重复定义）

1. **权限在入口**：检索只能 `retriever.FromCtx(ctx)`，构造函数不导出；前端传的 `kb_type`/`scope` 一律忽略。
2. **可溯源**：回答必带 `refs`（doc_id/chunk_id/version/section_path）；`refs` 空走"未检索到"，不调 LLM 编。
3. **模型边界**：Go 不加载模型、不直连 Milvus，全走 ai-service `/internal/*`。
4. **流式**：SSE 每段 Flush，Nginx 关 `proxy_buffering`，断开 cancel 上游。
5. **降级显式**：重排 600ms 超时按召回序取 3 并标 `degraded`；断流标 `interrupted`。
6. **状态与幂等**：条目五态经 `Transition` 守卫；`doc_id+version` 唯一活跃任务；`(session_id,seq)` 唯一。
7. **删必清向量**：删条目/换版本必须删旧向量并置 `已失效`。
8. **审计**：管理端写操作记 `audit_log`；每次检索记 `retrieval_log`（含 `blocked_ids`）。
9. **提交**：`[类型] [版本号] [#FR-XX] 描述`，中文，一类型一提交、一功能点一提交。

## 六、计划变更（唯一路径）

```
发现必须变更 → 写 issue-log（#计划变更）→ 向用户提变更+影响+2~3 备选
  → 用户确认 → 同步改 dev-plan.md / features.json / progress.md → [docs] 提交
```

**禁止**静默延期、静默降级（如把三级权限做成两级）、把未完成标成"已通过"、以"顺手优化"加功能点。

## 七、本文件与 `.agent` 的关系

`.agent/` 是约束主体，本文件只是入口摘要；两者冲突时以 `.agent/` 内对应文件为准（需求 > 计划 > 原型细节）。
