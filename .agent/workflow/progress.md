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
| W8 | 干净环境 10 分钟起服务；AC 清单全过 | 未开始 | — |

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
| P5 | F5.1 | 单测补齐与覆盖率 ≥60% | stage | 未开始 | — | — | — |
| P5 | F5.2 | 召回评测集（200 条）与 Recall@3 | stage | 未开始 | — | — | — |
| P5 | F5.3 | k6 压测与参数调优 | stage | 未开始 | — | — | — |
| P5 | F5.4 | 部署复演与演示脚本 | stage | 未开始 | — | — | — |

## 阶段小结（每阶段出口追加，模板见 `dev-plan.md §8.2`）

<!-- 例：
## P0 阶段小结（2026-12-07）

- 计划：5 人日 / 实际：5.5 人日（偏差 +0.5）
- 出口标志：① 达成（milvus_smoke.py 输出 top1 命中）② 达成（schema.sql 10 表）③ 达成 ④ 达成
- 完成功能点：F0.1–F0.4
- 砍掉/延后：无
- 遗留问题：issue-log #1（pymilvus 版本不匹配）
- 决策记录：无
-->
