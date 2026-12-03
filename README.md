# MiLian-RAG · 米连科技企业知识库

一套 RAG 底座支撑两个入口与一个管理端：

| 入口 | 用户 | 是否登录 | 可见范围 |
|---|---|---|---|
| 客服 H5 | 外部客户 | 否 | 仅 `service + public`（硬编码） |
| 员工手册 H5 | 内部员工 | 是 | `handbook + work`，`confidential` 限本部门 |
| 管理端 | 管理员 / 编辑 | 是 | 全部（跨库检索需审计） |

三条不可退让的底线：**权限在入口**、**回答可溯源**、**降级显式**。

## 架构

```
web-h5 (客服 / 员工, Vue3 + Vant)
web-admin (Vue3 + Element Plus)
        │  /api/v1
        ▼
   nginx (proxy_buffering off, SSE)
        ▼
   api-go (Gin + GORM)：鉴权 / 知识条目 / 任务 / 检索编排 / SSE / 审计
        │  /internal/*  (X-Internal-Token)
        ▼
   ai-service (FastAPI)：解析 / OCR / 切片 / Embedding / 重排 / LLM
        │
        ├── MySQL 8.0（元数据真相源，10 张表）
        ├── Milvus 2.4（三 collection：kb_service / kb_handbook / kb_work）
        ├── Redis 7.2（限流 / 缓存）
        └── S3（SeaweedFS，Milvus 对象存储）
```

## 快速开始

```bash
cp deploy/.env.example deploy/.env
docker compose -f deploy/docker-compose.yml up -d --build
cd api-go && go run ./cmd/seed          # admin/admin123, editor/editor123, staff01/staff123
python scripts/smoke_e2e.py             # 端到端冒烟
```

访问：客服 <http://localhost:8088/> ｜ 员工 <http://localhost:8088/staff/> ｜ 管理端 <http://localhost:8088/admin/>

详细部署与本地开发方式见 [`docs/deploy.md`](docs/deploy.md)，演示流程见 [`docs/demo-script.md`](docs/demo-script.md)。

## 目录

| 路径 | 说明 |
|---|---|
| `api-go/` | Go 业务层（handler / service / retriever / model / repository） |
| `ai-service/` | Python 模型服务（parser / splitter / embedding / vector / reranker / llm / pipeline） |
| `web-admin/` | 管理端（条目 CRUD、任务轮询、检索测试、审计） |
| `web-h5/` | 客服与员工 H5（共用组件，按 `app_type` 区分） |
| `deploy/` | `docker-compose.yml`、`nginx.conf`、`sql/schema.sql`、k6 脚本 |
| `docs/` | 接口契约、部署手册、演示脚本、切片抽检报告、原型 |
| `.agent/` | 开发约束、功能点清单、闸门脚本与证据（`workflow/gate-records/`） |

## 质量状态（截至 2026-12-03）

- 功能点闸门：**32/32 通过**（`python .agent/scripts/feature_gate.py --list`）
- 单测覆盖率：retriever 94%、service 65.7%、model 67.6%；Python 总 81%
- 越权红线：客服身份 100 条越权问句命中 **0**（`ai-service/tests/test_permission_filter.py`）
- 召回评测：200 条评测集 Recall@3 = 100%（自建半自动评测集）
- 压测：k6 20 并发，失败率 0%，TTFB p95 ≈ 1.04s（≤3.5s）

## 本地无模型权重时

默认 `EMBEDDING_PROVIDER=hash`（确定性特征哈希）与 `LLM_PROVIDER=mock`（抽取式 + 引用），
保证无 GPU / 无权重也能完整演示。切换真实模型只改环境变量：

```bash
EMBEDDING_PROVIDER=bge-m3
LLM_PROVIDER=openai LLM_BASE_URL=https://api.deepseek.com/v1 LLM_MODEL=deepseek-chat LLM_API_KEY=***
```

## 范围外（本期不做）

多租户 / SaaS、知识图谱、对话式 Agent 工具调用、文档级 ACL、在线标注与反馈训练、原生 App。
新想法请进 `docs/backlog-v2.md`，不直接进本期范围。
