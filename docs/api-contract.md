# 米连 RAG · 接口契约（P0 冻结）

> 版本：v1.0（F0.1 交付物）
> 依据：`docs/米连科技RAG企业知识库_需求分析文档.docx`（FR-01 ~ FR-21）、`docs/米连科技RAG企业知识库_项目开发计划_v2.docx`（16 个对外接口）、`.agent/backend/constraints.md`。
> 变更流程：任何字段/路径/权限调整必须先改本文件并走 `dev-plan.md §7`，代码不得先行。

---

## 0. 通用约定

### 0.1 统一响应（除 SSE 与文件下载）

```json
{ "code": 0, "message": "ok", "data": {}, "request_id": "8f3a1c2e..." }
```

| 字段 | 说明 |
|---|---|
| `code` | 0 成功；非 0 为业务错误码（见 0.3） |
| `message` | 人类可读，**不含资源存在性信息**（403 统一"无权访问"） |
| `data` | 业务数据；失败时为 `null` |
| `request_id` | 服务端生成（或透传入站 `X-Request-Id`），日志与响应一致 |

### 0.2 认证

- 管理端 / 员工端：`Authorization: Bearer <JWT>`；JWT 载荷固定 `user_id / role / dept_id / exp`。
- 客服 H5（匿名）：不登录，可带 `X-Anon-Id`（前端生成 UUID）；缺失时服务端生成并回写 `X-Anon-Id`。
- 服务间：`X-Internal-Token`（api-go → ai-service），缺失一律 401。

### 0.3 错误码（HTTP 与业务码分离）

| HTTP | 业务码 | 语义 |
|---|---|---|
| 400 | 40001 | 参数校验失败 |
| 401 | 40101 | 未登录 / Token 失效 / 内部 Token 缺失 |
| 403 | 40301 | 无权限（**不泄露资源是否存在**） |
| 404 | 40401 | 资源不存在（仅对有权者） |
| 409 | 40901 | 状态冲突（如非法状态迁移、任务进行中） |
| 429 | 42901 | 限流 |
| 500 | 50001 | 内部错误（带 `request_id`） |

### 0.4 分页

统一 `?page=1&page_size=20`，响应 `data: {items: [], total: 0, page: 1, page_size: 20}`；`page_size` 上限 100。

### 0.5 权限矩阵（三端身份 × 可见范围）

| 入口 | 身份 | 登录 | 可检索 kb_type | 可检索 scope | 服务端行为 |
|---|---|---|---|---|---|
| 客服 H5（`app_type=customer`） | 匿名客户 | 否 | `service`（**硬编码**） | `public`（**硬编码**） | 忽略请求中任何 `kb_type/scope/dept_id` |
| 员工手册 H5（`app_type=staff`） | 员工（JWT） | 是 | `handbook` + `work` | `public` / `staff` / `confidential`（仅 `dept_id` 相等） | filter 由 `retriever.FromCtx` 构造 |
| 统一管理端（`/admin`） | 管理员（JWT，`role=admin`） | 是 | 全部（可按 tab 跨库） | 全部 | 每次检索写 `audit_log` |

> 客服端传 `kb_type=handbook` 或 `scope=confidential`：**服务端忽略**，不报错、不生效（参数不可信铁律）。

---

## 1. 对外接口（16 个）

### 1.1 认证

#### API-01 `POST /api/v1/auth/login`
- 权限：公开
- 请求：`{ "username": "admin", "password": "******" }`
- 响应 `data`：`{ "token": "...", "expires_in": 7200, "user": {"id":1,"name":"系统管理员","role":"admin","dept_id":1,"dept_name":"信息技术部"} }`
- 失败：401（用户名或密码错误，不区分）；429（5 次失败/分钟）
- FR：FR-15；AC：AC-12

#### API-02 `GET /api/v1/auth/me`
- 权限：登录用户
- 响应 `data`：同 `user` 结构
- 失败：401
- FR：FR-15

### 1.2 问答（H5 两端共用）

#### API-03 `POST /api/v1/chat/stream`（SSE）
- 权限：匿名（`app_type=customer`）/ 员工 JWT（`app_type=staff`）
- 请求：
  ```json
  { "app_type": "customer", "question": "年假有几天", "session_id": "可选", "kb_type": "可传但被忽略（客服端）" }
  ```
- 响应：`text/event-stream`，帧协议见 §3
- 行为约束：
  - 客服端 filter = `service + public`；员工端 filter 由 JWT 推导
  - `refs` 为空 → 固定话术，**不调用 LLM**
  - 每次检索写 `retrieval_log`（含 `blocked_ids`）
- 失败：400（空问题）、401（staff 未登录）、429（10 QPS/身份）
- FR：FR-05/06/07/08/09/10/17/18/21；AC：AC-04/05/06/07/11

#### API-04 `GET /api/v1/chat/suggestions`
- 权限：匿名 / 员工
- 查询：`app_type=customer|staff`
- 响应 `data`：`{ "items": ["年假怎么申请", "报销流程是什么", "试用期多长时间", "加班有调休吗"] }`
- FR：FR-18

#### API-05 `GET /api/v1/chat/sessions`
- 权限：匿名（按 `X-Anon-Id`）/ 员工（按 `user_id`）
- 响应 `data`：`{items:[{id,title,app_type,message_count,updated_at}],total}`
- **隔离**：匿名只能看到 `anon_id` 自己的会话；员工只能看到 `user_id` 自己的会话
- FR：FR-10

#### API-06 `GET /api/v1/chat/sessions/{session_id}/messages`
- 权限：会话归属者（越界返回 404，不泄露存在性）
- 响应 `data`：`{items:[{seq,role,content,refs,interrupted,created_at}],total}`
- FR：FR-10；AC：AC-07

#### API-07 `POST /api/v1/chat/feedback`
- 权限：匿名 / 员工
- 请求：`{ "message_id": 12, "rating": "up|down", "comment": "可选" }`
- 响应 `data`：`{ "ok": true }`
- FR：FR-14（评价收集）；AC：AC-06

### 1.3 知识库条目（管理端）

#### API-08 `GET /api/v1/kb/documents`
- 权限：`admin` / `editor`
- 查询：`kb_type=service|handbook|work`（必填）、`status`、`scope`、`keyword`、分页
- 响应 `data`：`{items:[{id,title,kb_type,scope,dept_id,category_id,status,chunk_count,current_version,updated_at}],total,...}`
- FR：FR-12/20

#### API-09 `POST /api/v1/kb/documents`
- 权限：`admin` / `editor`
- 请求（JSON，先建条目后上传原件）：
  ```json
  { "title":"员工手册","kb_type":"handbook","scope":"staff","dept_id":0,"category_id":2,"content":"正文或空" }
  ```
  或 `multipart/form-data`（`file` + 元数据字段）
- **scope 锁定**：`kb_type=service` 时 `scope` 只能 `public`，越界 400
- 响应 `data`：`{ "id": 10, "status": "待处理", "task_id": 3 }`
- 写 `audit_log`（action=`kb.create`）
- FR：FR-12/16/20；AC：AC-13

#### API-10 `PUT /api/v1/kb/documents/{id}`
- 权限：`admin` / `editor`
- 请求：同 API-09 的可编辑字段
- 行为：修改后状态重置 `待处理`，旧向量置失效并重新入队
- 响应 `data`：`{ "id": 10, "status": "待处理", "task_id": 4 }`
- 写 `audit_log`（`kb.update`）
- FR：FR-12/16

#### API-11 `DELETE /api/v1/kb/documents/{id}`
- 权限：`admin` / `editor`
- 行为：删 Milvus 旧向量 → 状态置 `已失效`（软删）→ 写审计
- 响应 `data`：`{ "ok": true }`
- FR：FR-12；AC：AC-03

#### API-12 `POST /api/v1/kb/documents/{id}/ingest`
- 权限：`admin` / `editor`
- 请求：`{ "strategy": "fixed|recursive|heading|semantic", "chunk_size": 600, "overlap": 100, "max_level": 3, "threshold": 0.75 }`
- 响应 `data`：`{ "task_id": 7, "status": "待处理", "deduplicated": false }`
- **幂等**：同 `doc_id + version` 已有活跃任务时返回已有 `task_id`，`deduplicated=true`
- FR：FR-02/03/04/12；AC：AC-02/03/09

#### API-13 `GET /api/v1/kb/documents/{id}/chunks`
- 权限：`admin` / `editor`
- 响应 `data`：`{items:[{seq,content,section_path,token_count,is_image_text}],total}`
- FR：FR-04；AC：AC-01/02/03

#### API-14 `GET /api/v1/tasks`
- 权限：`admin` / `editor`
- 查询：`status`、`doc_id`、分页
- 响应 `data`：`{items:[{id,doc_id,doc_title,doc_version,status,progress,error_msg,retry_count,updated_at}],total}`
- FR：FR-12；AC：AC-09/10

### 1.4 管理端专项

#### API-15 `POST /api/v1/admin/retrieval-test`
- 权限：`admin`（仅此接口可跨库检索，必须写审计）
- 请求：`{ "query":"年假有几天", "identity":"customer|staff", "dept_id":2, "top_k":20 }`
- 响应 `data`：
  ```json
  { "recall_count":20, "rerank_count":3, "blocked_count":12,
    "degraded":false,
    "refs":[{"chunk_id":"10_1","doc_id":"10","title":"员工手册","version":"v1","section_path":"第四章 假期管理 > 年假规定","content":"...","score":0.83}],
    "blocked_ids":["9_1"], "latency_ms": 240 }
  ```
- **约束**：`identity=customer` 时候选池只含 `service+public`；被拦截项只回 `blocked_count` 与 `blocked_ids` 数量，**不回标题/摘要**
- FR：FR-17；AC：AC-11

#### API-16 `GET /api/v1/admin/audit-logs`
- 权限：`admin`
- 查询：`action`、`user_id`、时间范围、分页
- 响应 `data`：`{items:[{id,user_id,user_name,action,target_type,target_id,detail,ip,created_at}],total}`
- FR：FR-14；AC：AC-10

### 1.5 契约外辅助接口（不计入 16 个，但必须实现）

| 路径 | 用途 | 权限 |
|---|---|---|
| `GET /api/v1/healthz` | api-go 存活 | 公开 |
| `GET /api/v1/kb/categories?kb_type=` | 分类树（8 个制度分类 + 资料类型） | 登录 / 匿名客服只读 |
| `GET /api/v1/admin/stats` | 首页统计（条目数/切片数/任务数） | admin |
| `GET /api/v1/admin/inspect` | 巡检（MySQL 条目数 vs Milvus 切片数） | admin |
| `POST /api/v1/admin/documents/{id}/reindex` | 重建索引（等价 ingest） | admin |

---

## 2. 内部接口（api-go → ai-service，7 个）

| 路径 | 方法 | 入参 | 出参 |
|---|---|---|---|
| `/internal/healthz` | GET | — | `{status, deps:{milvus,model,llm}}` |
| `/internal/parse` | POST | `{file_path, mime}` | `{blocks:[{text,page,order,is_image_text}]}` |
| `/internal/embed` | POST | `{texts:[]}` | `{model,dim,vectors:[[]]}` |
| `/internal/retrieve` | POST | `{query, filter_expr, top_k}` | `{items:[{chunk_id,doc_id,content,score,meta}], blocked_ids:[]}` |
| `/internal/rerank` | POST | `{query, candidates:[], top_n:3, timeout_ms:600}` | `{items:[], degraded:bool}` |
| `/internal/generate` | POST（流式） | `{question, refs:[], history:[]}` | `text/event-stream`：`delta` / `DONE` |
| `/internal/ingest` | POST | `{doc_id, doc_version, kb_type, scope, dept_id, category_id, strategy, params, file_path, mime, callback_url}` | `{accepted:true}`（进度回写 MySQL） |

> Python 侧**只执行**收到的 `filter_expr`；缺失直接 400，不得自行补全或放宽（`python-service.md` §1）。

---

## 3. SSE 帧协议

```
data: {"type":"delta","delta":"年假"}\n\n
data: {"type":"refs","refs":[{"chunk_id":"10_1","doc_id":"10","title":"员工手册","version":"v1","section_path":"第四章 假期管理 > 年假规定","content":"..."}]}\n\n
data: {"type":"meta","degraded":false,"blocked_count":2,"latency_ms":812}\n\n
data: [DONE]\n\n
data: {"type":"error","code":50001,"message":"服务暂时不可用，请稍后重试","request_id":"..."}\n\n
```

| 要求 | 说明 |
|---|---|
| 逐段 Flush | 每写一帧 `Flush()`，禁止攒完整答案 |
| 顺序 | `refs` 在首个 `delta` 之前下发（前端先渲染来源） |
| 中断 | 客户端断开 → `ctx.Done()` → cancel 上游；已输出保留并落库标 `interrupted` |
| 三态 | 未命中：`refs:[]` + 固定话术；无权：不返回任何被拦截内容；失败：`type=error` + `request_id` |

---

## 4. 数据契约

### 4.1 Block（解析产物，Python）
`{ text: str, page: int|null, order: int, is_image_text: bool }`

### 4.2 Chunk（切片产物，Python）
```json
{ "doc_id":"10","seq":1,"content":"...","section_path":"第四章 假期管理 > 年假规定",
  "doc_version":"v1","kb_type":"handbook","scope":"staff","dept_id":0,
  "category_id":2,"token_count":312 }
```

### 4.3 Ref（引用，Go 组装，前端渲染）
```json
{ "chunk_id":"10_1","doc_id":"10","title":"员工手册","version":"v1",
  "section_path":"第四章 假期管理 > 年假规定","content":"年假天数按工龄计算……" }
```

---

## 5. 需求落点（FR-01 ~ FR-21 全覆盖）

| FR | 需求 | 落点接口/模块 | 验收 |
|---|---|---|---|
| FR-01 | 文档分析含图片识别 | `/internal/parse` + `app/parser`（PDF/DOCX/XLSX/HTML/OCR） | AC-01 |
| FR-02 | 多种切片方式 | `/internal/ingest`（strategy 参数）+ `app/splitter` | AC-02 |
| FR-03 | Embedding 向量化 | `/internal/embed` + `app/embedding` | AC-03 |
| FR-04 | 向量与原文入库 | `/internal/ingest` + `app/pipeline` + `kb_chunk` 表 | AC-03 |
| FR-05 | 问题向量化 | API-03（检索前 `embed`） | AC-04 |
| FR-06 | 召回 10~20 条 | API-03 / API-15 → `/internal/retrieve` | AC-04/05 |
| FR-07 | Cross-Encoder 重排取 3 | `/internal/rerank` + `app/reranker` | AC-05 |
| FR-08 | Prompt 编排 | `/internal/generate` + `app/llm/prompt.py` | AC-06 |
| FR-09 | 只依据材料、可溯源 | `refs` 契约 + 空召回话术 + 编号校验 | AC-06 |
| FR-10 | 流式 + 多轮记忆 | API-03 SSE + `chat_session/chat_message` + Redis 滑窗 | AC-07 |
| FR-11 | 上线前测试 | `.agent/scripts/feature_gate.py` + P5 四层测试 | AC-08 |
| FR-12 | 新规则入库 | API-09/10/12 + `kb_task` 状态机 | AC-09 |
| FR-13 | 新技术替换旧技术 | `llm.Provider` 接口 + 配置切换（不改代码） | AC-09 |
| FR-14 | 定期检查 | API-16 审计 + `/api/v1/admin/inspect` 巡检 | AC-10 |
| FR-15 | 员工登录 | API-01/02 + JWT 中间件 + H5 守卫 | AC-12 |
| FR-16 | 三级可见范围 | `kb_document.scope` + 管理端 scope 选择器 | AC-13 |
| FR-17 | 按范围过滤检索 | `retriever.FromCtx` + 下推 `filter_expr` | AC-11 |
| FR-18 | 客服仅公开 | 客服 filter 硬编码 `service+public` | AC-11 |
| FR-19 | 工作资料入库检索 | `kb_type=work` + 分类「报告/项目文档/会议纪要」 | AC-12 |
| FR-20 | 管理端按项目切换知识库 | 管理端 tab + API-08 的 `kb_type` 参数 | AC-13 |
| FR-21 | 回答标注来源与条款位置 | `refs.section_path` + 前端引用抽屉 | AC-06 |

## 6. 验收场景落点

| AC | 断言 | 主线接口 |
|---|---|---|
| AC-01 | 含图 PDF 的 OCR 文本进入切片 | API-12 → API-13 |
| AC-02 | 两种策略切片数/内容不同 | API-12（strategy）→ API-13 |
| AC-03 | 向量+原文入库；删除后不命中 | API-12 → API-11 → API-15 |
| AC-04 | 召回非空且条数=topK | API-15 |
| AC-05 | recall_count∈[10,20]、rerank_count=3、降级样例 | API-15 |
| AC-06 | 20 条抽查引用可定位原文 | API-03 + API-13 |
| AC-07 | 3 轮上下文继承 + 逐字输出 | API-03 + API-06 |
| AC-08 | 四层测试报告齐全 | P5 脚本 |
| AC-09 | 新增条目走完入库；换 LLM 只改配置 | API-12 + 配置 diff |
| AC-10 | 巡检报告（MySQL vs Milvus 数量） | `/api/v1/admin/inspect` |
| AC-11 | 100 条越权问句命中 0 | API-15（identity=customer）+ 越权脚本 |
| AC-12 | 未登录访问手册 401 | API-03（staff 无 Token） |
| AC-13 | 客服库 scope 锁定 public | API-09（越界 400） |

## 7. 版本与兼容

- 路径前缀 `/api/v1`；破坏性变更升 `/api/v2`，旧版保留一个阶段。
- 新增可选字段不算破坏性变更，但必须在本文档登记。
