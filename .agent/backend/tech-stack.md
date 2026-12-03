# 05 · 技术栈约束

> 当涉及选型、加依赖、改 Milvus Collection、换 Embedding/LLM、调参、写迁移时遵循本文件。
> 本项目的核心难点不是"用多少组件"，而是**权限不越界**与**答案可溯源**——所有选型与用法必须服务这两件事。
> Go 编码铁律见 `backend/constraints.md`，Python 侧约定见 `backend/python-service.md`。

## 1. 技术栈总表（按层，与计划 3.1 一致）

| 层 | 组件 | 版本 | 职责 |
|---|---|---|---|
| 客户端 | Vue 3 + TS 5.4 + Vite 5.2 + Element Plus 2.7 + Pinia 2.1 | 见锁定表 | 管理端 SPA |
| 客户端 | Vue 3 + Vant 4.9 + postcss-px-to-viewport 1.1 | 见锁定表 | 客服 / 员工手册 H5（390px） |
| 接入 | Nginx 1.25 | — | 静态托管、API 反代、SSE 透传（`proxy_buffering off`） |
| 业务 | Go 1.22 + Gin 1.10 + GORM 1.25 | 见锁定表 | 知识库、鉴权、任务、检索编排、SSE |
| 业务 | Viper 1.19 / Zap 1.27 / jwt 5.2 / validator 10.20 | 见锁定表 | 配置、日志、鉴权、校验 |
| 业务 | asynq 0.24（Redis） | — | 向量化任务派发（Go 侧入队） |
| 业务 | minio-go 7.0 | — | 原件上传下载 |
| 模型 | Python 3.11 + FastAPI 0.111 + Uvicorn 0.30 + uv 0.2 | 见锁定表 | 内部推理 API |
| 模型 | PyMuPDF 1.24 / python-docx 1.1 / openpyxl 3.1 / BS4 4.12 | — | 文档解析 |
| 模型 | PaddleOCR 2.8 | — | 图片文字识别 |
| 模型 | langchain-text-splitters 0.2 + 自研 | — | 多策略切片 |
| 模型 | BGE-M3（1024 维） | 权重 2.0 | 切片与问题向量化 |
| 模型 | bge-reranker-v2-m3 | 权重 2.0 | Cross-Encoder 精排 Top3 |
| 模型 | DeepSeek-V3 / Qwen2.5-72B-Instruct | — | 生成（OpenAI 兼容协议） |
| 模型 | Celery 5.4 / pymilvus 2.4 / Jinja2 3.1 | — | 异步任务、向量库、Prompt 模板 |
| 存储 | MySQL 8.0 | — | 元数据真相源（10 张表） |
| 存储 | Milvus 2.4（standalone） | — | 切片向量 + 原文 + 标量字段 |
| 存储 | Redis 7.2 | — | 会话、限流、asynq/Celery broker |
| 存储 | MinIO（2024 版） | — | 原始文档与解析中间产物 |
| 质量 | testify 1.9 / go-sqlmock / pytest 8.2 / Vitest 1.6 | — | 三层单测 |
| 质量 | golangci-lint / ruff / ESLint | — | 静态检查 |
| 质量 | k6 0.51 | — | 压测（20 并发，P95 首字） |
| 运维 | Docker 24 + Compose 2.24 / Prometheus 2.51 + Grafana 10 | — | 一键起栈、指标（**可砍，见 dev-plan §6.2**） |

## 2. 版本锁定（升级必须先过回归）

| 组件 | 锁定版本 | 锁定方式 | 升级注意 |
|---|---|---|---|
| Go | 1.22.x | `go.mod` `go 1.22` | 1.23 变更 `for range` 语义，暂不升 |
| Gin | v1.10.x | `go.mod` | 升 v2 需全量改 import |
| GORM | v1.25.x | `go.mod` | 大版本会改 `Association` 行为 |
| MySQL | 8.0.x | compose 镜像 `mysql:8.0` | 8.4 默认认证插件变化，需改 DSN |
| Milvus | v2.4.x | compose 镜像 | **与 pymilvus 严格配套**，跨小版本可能改 index 参数 |
| pymilvus | 2.4.x | `uv.lock` | 必须与 Milvus 服务端同小版本 |
| Redis | 7.2.x | compose 镜像 | asynq/Celery 均兼容 7.x |
| Python | 3.11.x | `.python-version` | 3.12 部分推理库轮子缺失 |
| BGE-M3 权重 | 2.0 | `models/` 目录 + `embedding_model` 元数据 | 换权重 = 换向量空间，必须重建 |
| bge-reranker-v2-m3 | 2.0 | 同上 | 可独立升级，不影响已存向量 |
| Vue / Vite / Element Plus / Vant | 3.4 / 5.2 / 2.7 / 4.9 | `package.json` + `pnpm-lock.yaml` | Vant 4 与 Vue 3 绑定，勿混用 Vant 2 |

> 原则：**锁小版本，不锁到补丁**；升级必须跑一遍 AC-03/04/05（向量往返）与 AC-11（越权），否则不许合。

## 3. 三个 Collection（物理隔离是第一层权限）

| Collection | 承载 | 谁可检索 | 备注 |
|---|---|---|---|
| `kb_service` | 客服知识（`kb_type=service`） | 客服端（匿名）+ 员工端 | 只存 `scope=public` |
| `kb_handbook` | 员工手册（`kb_type=handbook`） | 员工端 + 管理端 | `scope` ∈ public/staff/confidential |
| `kb_work` | 工作资料（`kb_type=work`） | 员工端 + 管理端 | 同上，周报/月报/项目文档/会议纪要 |

### 3.1 字段定义（三个 Collection 完全一致，便于复用代码）

| 字段 | 类型 | 说明 |
|---|---|---|
| `chunk_id` | VarChar(64) **主键** | `{doc_id}_{seq}`，全局唯一 |
| `doc_id` | VarChar(64) | 条目 ID，删除时按此批量删 |
| `vector` | FloatVector(1024) | BGE-M3 输出，**必须 L2 归一化** |
| `content` | VarChar(8192) | 切片原文（溯源与 Prompt 都用它） |
| `kb_type` | VarChar(16) | service / handbook / work |
| `scope` | VarChar(16) | public / staff / confidential |
| `dept_id` | Int64 | 机密级部门；`0` 表示不限制 |
| `category_id` | Int64 | 分类（8 个制度分类 + 资料类型） |
| `doc_version` | VarChar(32) | 条目版本，换版本即换 `chunk_id` 前缀 |
| `seq` | Int64 | 文档内切片序号，从 1 递增 |
| `section_path` | VarChar(512) | 章节路径（`第四章 假期管理 > 年假规定`），引用展示用 |
| `updated_at` | Int64 | Unix 秒 |

### 3.2 索引与检索参数

```text
index_type: HNSW
metric_type: COSINE
params: { M: 16, efConstruction: 200 }
search params: { ef: 64 }
标量索引: scope, dept_id, doc_id, category_id
```

- 过滤表达式下推到检索（不是查完再过滤）：
  `kb_type in ["service"] and scope in ["public"]`
- 员工端机密级：`(scope in ["public","staff"]) or (scope == "confidential" and dept_id == <当前部门>)`
- **同一 Collection 内必须同一 Embedding 模型**，否则向量不可比（P3 坑）。

## 4. 换 Embedding 模型的唯一合法流程

换模型 = 换向量空间，**不存在"增量兼容"**。必须按顺序走完：

1. 新模型跑通 `/internal/embed`，确认维度与归一化方式；
2. 新建 Collection（`kb_service_v2` 等），写入 `embedding_model` / `dim` 元数据；
3. 全量重灌：按 `kb_document` 逐条重新解析→切片→向量化→写入新 Collection；
4. 双读比对：同一批 20 条 query 在新旧 Collection 上跑 Recall@3，新库不低于旧库 −2%；
5. 切流量：改配置 `milvus.collection_prefix`，重启 api-go；旧 Collection 保留 7 天后删除。

**禁止**：直接往旧 Collection 里混写新模型向量；用"重新向量化部分文档"代替全量重灌。

## 5. 换 LLM 的唯一合法方式

- 走 `llm.Provider` 接口 + OpenAI 兼容协议，切换只改 `config.yaml` 的 `base_url` / `model` / `api_key`；
- **禁止**在业务代码里出现 `if model == "deepseek"` 之类的分支；
- 切换后必须重跑 AC-06（引用抽查 20 条）与 AC-09（只改配置即可切换）。

## 6. 检索参数（默认值，全部配置化）

| 参数 | 默认 | 作用 | 调整边界 |
|---|---|---|---|
| `recall_top_k` | 20 | Milvus 召回候选数 | Recall@20 <95% 上调至 30，上限 50 |
| `rerank_top_n` | 3 | 交给 LLM 的切片数 | **固定 3**（与 FR-07 一致） |
| `score_threshold` | 0.35 | 召回相似度下限 | 误召多上调，漏召多下调 |
| `rerank_timeout` | 600ms | 重排超时 | 超时按召回序取 3，**不许报错** |
| `history_rounds` | 6 | 带入 Prompt 的历史轮数 | 超 6 轮摘要压缩（可砍，降级为 3 轮原文） |
| `temperature` | 0.1 | 生成随机性 | **知识问答固定 ≤0.2**，不许调高 |

## 7. 依赖引入审批（防止技术栈漂移）

新增任何依赖前先回答三问，答不上来就不加：

1. 现有依赖能否实现？（80% 的情况能）
2. 它带来的运行负担（镜像体积、内存、启动时间）是否可接受？
3. 出问题时有替代方案吗？

**明确不引入**：Kafka / RabbitMQ（asynq + Celery 已够）、Elasticsearch（Milvus 标量过滤 + MySQL 全文足够）、LangChain 全框架（只用 text-splitters）、任何前端 UI 全家桶（Element Plus / Vant 已定）。

## 8. 禁止项速查

1. 禁止 Go 直连 Milvus 或加载模型（一律走 ai-service）。
2. 禁止同一 Collection 混用不同 Embedding 模型。
3. 禁止用 Redis 存切片原文或向量（真相在 Milvus + MySQL）。
4. 禁止把 `score_threshold` 调到能"召回一切"来让演示好看。
5. 禁止用 `FLOAT` 存相似度阈值以外的精度敏感值（本项目无金额，但延迟/耗时统计用整数毫秒）。
6. 禁止在 Prompt 里硬编码知识内容（知识只在库里）。
7. 禁止提交模型权重文件到 Git（`models/` 进 `.gitignore`，用脚本下载）。
