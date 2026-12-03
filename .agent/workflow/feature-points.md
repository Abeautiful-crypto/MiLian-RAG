# AI 开发工作流 · 阶段与功能点清单

> 机器可读版本：`workflow/features.json`（`scripts/feature_gate.py` 读取它）。
> 本文件负责**逐字段解释**：每个功能点为什么这么拆、对应哪个 WBS 任务与哪条 FR、必须有哪些测试、闸门怎么算通过。
> 每次开发只取**一个**功能点；`PASS` 之前不得取下一个（见 `general/feature-gate.md`）。

## 一、阶段划分（按依赖顺序，不可跳）

| 阶段 | 主题 | 周期 | 功能点 | 进入条件 | 出口标志（详见 `dev-plan.md §2`） |
|---|---|---|---|---|---|
| P0 | 设计与准备 | W1 / 5 人日 | F0.1 → F0.4 | — | Milvus 写入+检索 Demo 跑通、DDL 可执行、契约齐全、compose 起得来 |
| P1 | 基础设施 | W2 / 5 人日 | F1.1 → F1.5 | P0 出口达成 | 登录通、401 生效、Swagger 可访问、ai-service 健康 |
| P2 | 知识入库 | W3–W4 / 10 人日 | F2.1 → F2.8 | P1 出口达成 | 上传 PDF 可检索到切片、四策略可切换、50 条切片抽检完成 |
| P3 | 检索问答 | W5–W6 / 10 人日 | F3.1 → F3.7 | P2 出口达成 | 端到端问答带引用、SSE 逐字、3 轮上下文继承 |
| P4 | 权限与联调 | W7 / 5 人日 | F4.1 → F4.4 | P3 出口达成 | **100 条越权问句零命中**、三端可演示 |
| P5 | 测试与交付 | W8 / 5 人日 | F5.1 → F5.4 | P4 出口达成 | 覆盖 ≥60%、Recall@3 ≥85%、干净环境 10 分钟复演 |

> 33 个 WBS 任务对应 32 个功能点：T01 与 T04 合并为 F0.1（同属"设计冻结"，出口同为契约文件）。

## 二、逐功能点说明

字段含义：`ID`｜`WBS` 对应任务｜`需求` 对应 FR｜`模块` 本次允许改动的范围｜`必写测试` 闸门 S3 检查的文件｜`断言` 判定"没问题"的依据｜`前置` 必须先 PASS 的点。

### 阶段 P0 · 设计与准备

| ID | 功能点 | WBS | 需求 | 必写测试 | 断言 | 前置 |
|---|---|---|---|---|---|---|
| F0.1 | 设计与契约冻结 | T01、T04 | FR-01~21 | —（交付 `docs/api-contract.md`） | 21 条 FR 均有落点；16 个接口方法/路径/权限齐全；三端身份写明 | — |
| F0.2 | Milvus 最小写入+检索 Demo | T02 | FR-03/04/06 | —（`ai-service/scripts/milvus_smoke.py`） | 写入 3 条可召回自身；维度 1024 且归一化；元数据记 `embedding_model` | F0.1 |
| F0.3 | 库表 DDL 与索引约束 | T03 | FR-04/12/16 | —（交付 `deploy/sql/schema.sql`） | 10 张表齐全；`kb_task` 唯一约束；`chat_message(session_id,seq)` 唯一；scope/status 有约束 | F0.1 |
| F0.4 | Compose 一键起与健康检查 | T05 | FR-11 | — | 7 个服务齐全；`compose config` 合法；nginx 关 `proxy_buffering` | F0.3 |

> 为什么先做 Milvus Demo（F0.2）：向量库的"写入能查回来"是后面一切的前提。若到 P2 才发现 pymilvus 版本不匹配，整个排期会被推翻（风险 R-06）。

### 阶段 P1 · 基础设施

| ID | 功能点 | WBS | 需求 | 模块 | 必写测试 | 断言 | 前置 |
|---|---|---|---|---|---|---|---|
| F1.1 | Go 骨架与统一响应 | T06 | FR-11 | `api-go/internal/{pkg,handler}` | `pkg/response_test.go` | 响应结构固定；错误码语义固定；panic 恢复带 `request_id` | F0.4 |
| F1.2 | 配置/日志/优雅退出/连接池 | T07 | FR-14 | `api-go/internal/pkg` | `pkg/config_test.go` | 环境变量覆盖；结构化日志；SIGTERM 优雅关闭 | F1.1 |
| F1.3 | JWT 登录与 RBAC | T08 | FR-15/16 | `api-go/internal/middleware` | `middleware/auth_test.go` | 无 Token 401；篡改 401；非 admin 403；JWT 含 `user_id/role/dept_id` | F1.2 |
| F1.4 | Python 骨架与健康检查 | T09 | FR-13 | `ai-service/app/{api,core}` | `tests/test_health.py` | `healthz` 200；无内部 Token 401；配置来自环境变量 | F0.4 |
| F1.5 | 管理端框架与登录页 | T10 | FR-15 | `web-admin/src/{router,utils}` | `utils/sse.test.ts` | 未登录跳登录带 redirect；登录写 sessionStorage；导航按 role | F0.1 |

### 阶段 P2 · 知识入库（风险最高阶段）

| ID | 功能点 | WBS | 需求 | 模块 | 必写测试 | 断言 | 前置 |
|---|---|---|---|---|---|---|---|
| F2.1 | 解析器 PDF/Word/Excel/HTML | T11 | FR-01 | `ai-service/app/parser` | `tests/test_parser.py` | 四格式同签名；Block 带 order/page；坏文件明确报错；不做切片 | F1.4 |
| F2.2 | OCR 与阅读顺序回填 | T12 | FR-01 | 同上 | `tests/test_ocr.py` | 图片文字进 Block；按 order 回填不追加末尾；低置信打标 | F2.1 |
| F2.3 | 四策略切片器 | T13 | FR-02 | `ai-service/app/splitter` | `tests/test_splitter.py` | 四策略参数生效；`section_path` 非空；seq 连续；overlap<chunk；纯函数 | F2.1 |
| F2.4 | Embedding 与批推理 | T14 | FR-03/05 | `ai-service/app/embedding` | `tests/test_embedding.py` | 1024 维归一化；batch=32；入库与查询同模型 | F1.4 |
| F2.5 | Milvus Collection 与写入 | T15 | FR-04 | `ai-service/app/pipeline` | `tests/test_milvus.py` | 三 collection 字段一致；HNSW+COSINE；按 chunk_id 查回原文 | F0.2、F2.4 |
| F2.6 | 任务状态机与 Celery | T16 | FR-12/14 | `api-go/internal/{model,service}`、`ai-service/tasks` | `model_test.go`、`service/task_test.go` | 五态守卫；重复提交返回已有 task；重试 3 次退避；写向量后才回写已入库 | F2.5 |
| F2.7 | 管理端条目 CRUD 与 scope 锁定 | T17 | FR-12/16 | `api-go/internal/{service,handler}` | `kb_test.go`、`kb_handler_test.go` | service 库只能 public；改条目重置待处理；删条目清向量；写审计 | F1.3、F2.6 |
| F2.8 | 任务页与进度轮询 | T18 | FR-12 | `api-go/internal/handler`、`web-admin` | `task_handler_test.go` | 5 态与 error_msg；进度 10/30/80/100；轮询 ≥2s 单定时器 | F2.6 |

> P2 的两个硬要求：**W4 结束前完成 50 条切片人工抽检**（R-01 对策）；**优先"能跑通"而非"能调优"**（R-08 对策）。语义切分与 OCR 增强都在可砍清单里。

### 阶段 P3 · 检索问答

| ID | 功能点 | WBS | 需求 | 模块 | 必写测试 | 断言 | 前置 |
|---|---|---|---|---|---|---|---|
| F3.1 | 检索接口：召回+标量过滤 | T19 | FR-06/17 | `api-go/internal/retriever`、`ai-service/app/pipeline` | `retriever_test.go`、`test_retrieve.py` | 客服 filter 硬编码；员工含 dept；过滤下推；recall_count ∈[10,20] | F2.5 |
| F3.2 | 重排与 600ms 降级 | T20 | FR-07 | `ai-service/app/reranker` | `tests/test_reranker.py` | Top3 稳定；超时返回召回序且 `degraded=True`；不抛错；空候选不调模型 | F3.1 |
| F3.3 | Prompt 编排与引用编号 | T21 | FR-08/09/21 | `ai-service/app/llm` | `tests/test_prompt.py` | 模板四段齐全；编号与 refs 对应；越界编号剔除；空 refs 不调 LLM | F3.2 |
| F3.4 | SSE 流式透传 | T22 | FR-10 | `api-go/internal/handler`、`ai-service/app/llm` | `sse_test.go`、`test_llm.py` | 每段 Flush；断开 cancel 上游；断流标 interrupted；四类帧齐全 | F3.3 |
| F3.5 | 多轮会话记忆 | T23 | FR-10 | `api-go/internal/service` | `service/chat_test.go` | 最近 6 轮入 Prompt；`(session_id,seq)` 唯一；按身份隔离 | F3.4 |
| F3.6 | 客服 H5 | T24 | FR-18 | `web-h5/src/features/h5` | `utils/sse.test.ts` | 免登录；无知识库切换；猜你想问；三态文案；停止生成 | F3.4 |
| F3.7 | 员工手册 H5 | T25 | FR-15/19 | `web-h5/src/{router,features}` | `utils/sse.test.ts` | 未登录跳登录不预加载；8 分类；机密显部门标签；登出清态 | F1.3、F3.4 |

> F3.1 的 filter 是**权限的地基**：它写在 `retriever.FromCtx` 里，P4 只是把它接进所有入口并验证。所以 F3.1 的断言里已经包含"客服 filter 硬编码"——不是等到 P4 才补。

### 阶段 P4 · 权限与三端联调（P0 红线）

| ID | 功能点 | WBS | 需求 | 模块 | 必写测试 | 断言 | 前置 |
|---|---|---|---|---|---|---|---|
| F4.1 | 三级权限过滤与服务端注入 | T26 | FR-17/18 | `retriever`、`middleware`、`pipeline` | `retriever_test.go`、`test_permission_filter.py` | `New` 不导出；**100 条越权问句命中 0**；`blocked_ids` 入库；话术不泄露 | F3.5 |
| F4.2 | 管理端检索测试页 | T27 | FR-17 | `handler`、`web-admin` | `retrieval_test_handler_test.go` | 身份可切换；显示"已拦截 N 条"不显示标题；预置 3 条问句 | F4.1 |
| F4.3 | 操作审计日志 | T28 | FR-14 | `service`、`handler` | `service/audit_test.go` | 写操作必审计；检索记 `retrieval_log`；仅 admin 可查 | F1.3 |
| F4.4 | 三端联调与样式走查 | T29 | FR-15/18/19 | `web-admin`、`web-h5` | 两端 `sse.test.ts` | 与原型一致（走查表签字）；AC-11/12/13 通过 | F4.1、F3.6、F3.7 |

> F4.1 是**唯一不可砍的功能点**。若这里超期，砍 F4.2 的员工身份切换（保留客户身份），但 F4.1 本体必须完整。

### 阶段 P5 · 测试与交付

| ID | 功能点 | WBS | 需求 | 断言 | 前置 |
|---|---|---|---|---|---|
| F5.1 | 单测补齐与覆盖率 | T30 | FR-11 | 核心模块 ≥60%；`go test -race` 与 `pytest` 全绿；无注释掉的测试 | F4.4 |
| F5.2 | 召回评测集与 Recall@3 | T31 | FR-11 | 200 条评测集；Recall@3 ≥85%；Recall@20 ≥95% | F5.1 |
| F5.3 | k6 压测与调优 | T32 | FR-11 | 20 并发 P95 首字 ≤3.5s；错误率 <1%；调优记录 | F5.1 |
| F5.4 | 部署复演与演示脚本 | T33 | FR-11 | 干净环境 10 分钟全链路；8 分钟演示可复现；AC 清单全过 | F5.2 |

## 三、取功能点的正确姿势

1. `python .agent/scripts/feature_gate.py --list` 看哪些"未开始"且前置"已通过"；
2. 按 ID 升序取**一个**（低 ID 优先，因为它是后面所有点的地基）；
3. 改代码前先看该点的 `断言` 列——那就是"做完的标准"；
4. 写完立刻跑 `--feature <ID>`，`PASS` 后更新 `progress.md`，再提交；
5. `FAIL` 就先写 `issue-log.md`，修完重跑，不带病前进。
