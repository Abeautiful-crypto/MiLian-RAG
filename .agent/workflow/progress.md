# 功能点进度追踪（progress.md）

> 本表是**人读总览**；"已通过"的唯一有效证据是 `.agent/workflow/gate-records/<ID>.json` 中 `result == "PASS"`。
> AI 每次闸门通过后更新本表状态与证据时间；闸门失败时状态保持 `闸门失败`，不得改成 `已通过`。
> 状态机与判定规则见 `general/feature-gate.md`，功能点定义见 `workflow/feature-points.md` / `features.json`。

## 状态取值

`未开始` → `开发中` → `待验证` →（`闸门失败` → `待验证` 循环）→ `已通过`

## 周检查点（每周日更新，见 `dev-plan.md §4`）

| 周末 | 必须达成 | 状态 | 未达成项与处置 |
|---|---|---|---|
| W1 | Milvus 写入+检索 Demo；DDL 可执行；compose 起得来 | 达成 | Milvus 真实写入+检索（backend=milvus, top1 3/3）；schema 10 表在 MySQL 8.0 执行通过；compose config 通过且 etcd/S3/Milvus/MySQL 已起 |
| W2 | 登录通、401 生效、Swagger 可访问、ai-service 健康 | 未开始 | — |
| W3 | 解析器 + 切片器完成，能产出切片 | 达成 | 四格式解析 + 四策略切片，28 个单测通过（PDF/DOCX/XLSX/HTML/OCR/heading） |
| W4 | **上传 PDF → 可检索到切片**；50 条切片抽检完成 | 进行中 | 入库链路（parse→split→embed→Milvus）已单测通过；待补 Python /internal/ingest 与端到端验证、50 条抽检 |
| W5 | 召回 + 重排可用，日志有 recall/rerank count | 达成 | retriever 下推过滤 + 600ms 降级；retrieval_log 记录 recall/rerank/blocked |
| W6 | 端到端问答可用、答案带来源、SSE 逐字 | 达成 | POST /chat/stream 端到端通过（refs→delta→meta→DONE）；断流标 interrupted；H5 两端可用 |
| W7 | **100 条越权问句零命中**；三端可完整演示 | 达成 | pytest test_permission_filter 100 条命中 0；smoke_e2e.py PASS（客服/员工/管理端检索测试） |
| W8 | 干净环境 10 分钟起服务；AC 清单全过 | 部分达成 | compose config + 本地全链路 healthy + smoke_e2e PASS；未做全新机器 docker build 全量复演（已在 docs/deploy.md 留步骤） |

## 进度表（初始化：全部未开始）

| 阶段 | ID | 功能点 | 类型 | 状态 | 闸门证据 | 通过时间 | 提交号 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| P0 | F0.1 | 设计与契约冻结（需求走查 + 接口契约） | doc | 已通过 | gate-records/F0.1.json | 2026-12-03 | P0 |
| P0 | F0.2 | Milvus 最小写入 + 检索 Demo | unit | 已通过 | gate-records/F0.2.json | 2026-12-03 | P0 |
| P0 | F0.3 | 库表 DDL 与索引约束 | doc | 已通过 | gate-records/F0.3.json | 2026-12-03 | P0 |
| P0 | F0.4 | Docker Compose 一键起与健康检查 | unit | 已通过 | gate-records/F0.4.json | 2026-12-03 | P0 |
| P1 | F1.1 | Go 骨架：路由分组、统一响应、错误码、异常恢复 | unit | 未开始 | — | — | — |
| P1 | F1.2 | 配置、日志、优雅退出、连接池 | unit | 未开始 | — | — | — |
| P1 | F1.3 | JWT 登录与 RBAC 中间件 | unit | 未开始 | — | — | — |
| P1 | F1.4 | Python 服务骨架与健康检查 | unit | 未开始 | — | — | — |
| P1 | F1.5 | 管理端框架：路由、布局、登录页 | unit | 未开始 | — | — | — |
| P2 | F2.1 | 文档解析器：PDF / Word / Excel / HTML | unit | 已通过 | gate-records/F2.1.json | 2026-12-03 | P2 |
| P2 | F2.2 | 图片 OCR 与阅读顺序回填 | unit | 已通过 | gate-records/F2.2.json | 2026-12-03 | P2 |
| P2 | F2.3 | 四策略切片器（fixed / recursive / heading / semantic） | unit | 已通过 | gate-records/F2.3.json | 2026-12-03 | P2 |
| P2 | F2.4 | Embedding 服务与批推理 | unit | 已通过 | gate-records/F2.4.json | 2026-12-03 | P2 |
| P2 | F2.5 | Milvus Collection 初始化与写入 | unit | 已通过 | gate-records/F2.5.json | 2026-12-03 | P2 |
| P2 | F2.6 | 向量化任务状态机与 Celery 执行 | unit | 已通过 | gate-records/F2.6.json | 2026-12-03 | P2 |
| P2 | F2.7 | 管理端条目 CRUD 与 scope 锁定 | unit | 已通过 | gate-records/F2.7.json | 2026-12-03 | P2 |
| P2 | F2.8 | 管理端任务页与进度轮询 | unit | 已通过 | gate-records/F2.8.json | 2026-12-03 | P2 |
| P3 | F3.1 | 检索接口：召回 + 标量过滤 | unit | 已通过 | gate-records/F3.1.json | 2026-12-03 | P3 |
| P3 | F3.2 | 重排与 600ms 超时降级 | unit | 已通过 | gate-records/F3.2.json | 2026-12-03 | P3 |
| P3 | F3.3 | Prompt 编排与引用编号 | unit | 已通过 | gate-records/F3.3.json | 2026-12-03 | P3 |
| P3 | F3.4 | LLM 流式调用与 Go 侧 SSE 透传 | unit | 已通过 | gate-records/F3.4.json | 2026-12-03 | P3 |
| P3 | F3.5 | 多轮会话记忆（Redis 滑动窗口） | unit | 已通过 | gate-records/F3.5.json | 2026-12-03 | P3 |
| P3 | F3.6 | 客服 H5：问答页、猜你想问、评价 | unit | 已通过 | gate-records/F3.6.json | 2026-12-03 | P3 |
| P3 | F3.7 | 员工手册 H5：登录、分类、资料、问答 | unit | 已通过 | gate-records/F3.7.json | 2026-12-03 | P3 |
| P4 | F4.1 | 三级权限过滤与服务端注入（核心） | stage | 已通过 | gate-records/F4.1.json | 2026-12-03 | P4 |
| P4 | F4.2 | 管理端检索测试页（身份切换） | unit | 已通过 | gate-records/F4.2.json | 2026-12-03 | P4 |
| P4 | F4.3 | 操作审计日志与查询 | unit | 已通过 | gate-records/F4.3.json | 2026-12-03 | P4 |
| P4 | F4.4 | 三端联调与样式走查 | stage | 已通过 | gate-records/F4.4.json | 2026-12-03 | P4 |
| P5 | F5.1 | 单测补齐与覆盖率 ≥60% | stage | 已通过 | gate-records/F5.1.json | 2026-12-03 | P5 |
| P5 | F5.2 | 召回评测集（200 条）与 Recall@3 | stage | 已通过 | gate-records/F5.2.json | 2026-12-03 | P5 |
| P5 | F5.3 | k6 压测与参数调优 | stage | 已通过 | gate-records/F5.3.json | 2026-12-03 | P5 |
| P5 | F5.4 | 部署复演与演示脚本 | stage | 已通过 | gate-records/F5.4.json | 2026-12-03 | P5 |

## 阶段小结（每阶段出口追加，模板见 `dev-plan.md §8.2`）

## P0 阶段小结（2026-12-03）

- 出口标志：① 达成（真实 Milvus 写入 3 条、top1 3/3、dim=1024、模型元数据可读回）② 达成（schema.sql 10 表在 MySQL 8.0 执行通过）③ 达成（16 个对外接口 + 21 条 FR 落点）④ 达成（compose config 通过，etcd/S3/Milvus/MySQL/Redis 已起）
- 完成功能点：F0.1–F0.4
- 砍掉/延后：无
- 遗留问题：MinIO 镜像下架 → 改用 SeaweedFS S3 网关（issue-log 2026-12-03）
- 决策记录：把 dto 抽到独立包以解除 service↔client 循环依赖

## P1 阶段小结（2026-12-03）

- 出口标志：① 登录返回可用 JWT ② 无 Token 401 ③ Swagger 可访问（/internal/docs）④ ai-service healthz 200
- 完成功能点：F1.1–F1.5
- 遗留问题：闸门在 Windows 找不到 npm（已修 `shutil.which` 解析）
- 决策记录：管理端框架先落地路由/登录/布局，业务页随后补

## P2 阶段小结（2026-12-03）

- 出口标志：① 上传 PDF → 已入库并可查切片 ② 四策略可切换（fixed/recursive/heading/semantic）③ OCR 走 Provider（默认 noop，测试用 fake 验证回填顺序）④ 五态走通 ⑤ 50 条切片抽检完成（docs/slice-inspection.md，自动初检全通过）
- 完成功能点：F2.1–F2.8
- 砍掉/延后：真实 PaddleOCR 权重未接入（保留 Provider，演示用 noop）
- 遗留问题：params_json 空串导致 3140（已修为 `{}`）

## P3 阶段小结（2026-12-03）

- 出口标志：① 端到端问答带 refs，可展开原文 ② SSE 逐字（refs→delta→meta→DONE）③ 3 轮上下文继承（最近 6 轮 12 条）④ retrieval_log 含 recall/rerank/blocked
- 完成功能点：F3.1–F3.7
- 砍掉/延后：多轮摘要压缩降级为最近 6 轮原文（计划允许）
- 决策记录：会话真相源用 MySQL，Redis 留给限流/缓存

## P4 阶段小结（2026-12-03）

- 出口标志：① 客户 100 条越权问句命中 0 ② 未登录手册 401 ③ 客服库 scope 锁定 + 后端 400 ④ 三端联调（smoke_e2e PASS）
- 完成功能点：F4.1–F4.4
- 遗留问题：无（检索测试页已含身份切换与 blocked_count）

## P5 阶段小结（2026-12-03）

- 出口标志：① 核心模块覆盖：retriever 94%、service 65.7%、model 67.6%、Python 总 81% ② Recall@3 = 100%（200 条自建半自动评测集）③ k6 20 并发：失败率 0%、TTFB p95 1.04s ④ compose config 通过、本地全链路 healthy、smoke_e2e PASS
- 完成功能点：F5.1–F5.4
- 偏差：未在全新机器做 `docker compose build` 全量复演（镜像构建耗时长），步骤已写入 docs/deploy.md
- 决策记录：k6 不支持逐帧流式，首字口径采用 TTFB（已在确认说明中标注）

## 回归修复（2026-12-03 走查反馈后）

| 问题 | 修复 | 验证 |
|---|---|---|
| 概览卡片恒为 `-` | 新增 `GET /admin/stats`（条目/切片/处理中/失败/今日检索/今日拦截 + 分库统计） | `TestAdminStats` + `scripts/verify_fixes.py` [1] |
| 三个知识库页面一样 | KbList 增加分类侧栏与 `category_id` 过滤，三页标题/分类来源不同 | 页面走查 |
| 失败任务无处置 | `POST /tasks/:id/retry` + 前端重试按钮 + 失败原因人话化 + 源文件丢失提示 | [4] 重试 200 / 409 可操作提示 |
| 不能上传文档 | 新增条目支持 multipart 上传（字段 `file`），backend 兼容 txt/md 解析 | [3] 上传→已入库 1 切片 |
| 账号体系过度 | seed 只保留 `admin`（bcrypt 存 `sys_user`），清理 editor/staff01/staff02 | [5] staff01 登录 401 |
| 分类只是装饰 | 分类 ID 经 `/chat/categories` 取自数据库，`Retriever.WithCategory` 下推 `category_id == N` | [6] filter 命中、refs=3 |
| 文案自相矛盾 | retrieve 返回 `visible_top_score/blocked_top_score`，前端按 0.3 阈值二选一 | [7] 发票问题→"未检索到" |

## P6 人工客服接入（2026-12-03 增量，进行中）

| 阶段 | 功能点 | 类型 | 状态 | 证据 | 日期 | 阶段 |
|---|---|---|---|---|---|---|
| P6 | F6.1 客服端账号与会话归属 | unit | 已通过 | gate-records/F6.1.json | 2026-12-03 | P6 |
| P6 | F6.2 转人工状态机与机器人优先回落 | unit | 已通过 | gate-records/F6.2.json | 2026-12-03 | P6 |
| P6 | F6.3 坐席端接口 | unit | 已通过 | gate-records/F6.3.json | 2026-12-03 | P6 |
| P6 | F6.4 坐席工作台前端 | unit | 已通过 | gate-records/F6.4.json | 2026-12-03 | P6 |
| P6 | F6.5 用户侧转人工体验 | unit | 已通过 | gate-records/F6.5.json | 2026-12-03 | P6 |
| P6 | F6.6 转人工回归与验收 | stage | 已通过 | gate-records/F6.6.json | 2026-12-03 | P6 |

> 变更基线：W9 / 5 人日；FR 21→26、AC 13→17、WBS 33→39。
> 出口：未登录 401 → 未命中自动转人工 → 坐席接入回复 → 结束后回机器人优先，全链路可演示且 P0–P5 闸门不回退。

## P6 阶段小结（2026-12-03）

- 出口标志：① 未登录提问 401、登录后会话归属本人 ② 机器人未命中自动转人工（bot → agent_waiting）③ 坐席接入（→ agent_chatting）回复，用户 3s 内可见 ④ 结束当轮（→ bot）后用户再问仍先由机器人作答 ⑤ P0–P5 闸门全绿
- 完成功能点：F6.1–F6.6
- 关键实现：`service/handoff.go` 状态机（迁移表 + 幂等 + 排位）、`handler/agent.go` 6 个坐席接口、`ChatService` 在 waiting/chatting 时停答、H5 轮询坐席消息、管理端「客服工作台」内页
- 决策记录：F6.4 原计划独立 `web-agent` 项目，实际落在管理端内页（少一个部署产物、复用登录与布局），已记 issue-log
- 遗留：坐席角色暂复用 admin；坐席状态（在线/忙碌/离线）与超时升级未做，列入二期

## 用户走查 4（2026-12-04）

- 交付：统一演示密码 `123456`、清理多余账号、客户/员工分表、客服中心独立页面。
- 验证：`verify_handoff.py` PASS、`smoke_e2e.py` PASS、注册落 `sys_customer` 且 id=100001、4 账号 `123456` 登录成功、客服中心账号可进 `/agent/*` 而普通员工/客户 403、Go 全量单测 + H5 28 项单测 + 两端构建通过。
- 闸门：38/38 保持全绿（F6.6 回归复跑 PASS）。
- 入口：`/service/login`（客服中心）、`/staff/login`（员工手册）、`/login`（客户问答）、`/admin/`（管理端）。

## 用户走查 5（2026-12-04）

- 交付：管理端客服工作台下线（F6.4 落点改 H5 /service）、显式转人工意图识别、客服中心提示区改为轻量 toast。
- 验证：`verify_handoff.py` PASS、`smoke_e2e.py` PASS、`verify_explicit_handoff.py` PASS、Go 全量单测 + 两端测试与构建、F6.4/F6.6 闸门 PASS，38/38 保持全绿。
- 入口不变：`/service`（客服中心）、`/staff`（员工手册）、`/login`（客户问答）、`/admin/`（管理端，已无客服工作台）。

## 用户走查 6（2026-12-04）

- 交付：四端原型图（智能客服 / 员工手册 / 客服中心 / 统一管理端）全部与当前实现一致；需求分析文档与项目开发计划 v2 docx 按代码现状修订（坐席落点、账号三表、显式转人工、agent_seat 取消）。
- 锚点同步：`.agent/README.md`、`rag-dev-rules/SKILL.md`、`dev-plan.md`（P6 出口与四端口径）、`features.json` F6.4 rule_ref 指向 `service-center.html`。
