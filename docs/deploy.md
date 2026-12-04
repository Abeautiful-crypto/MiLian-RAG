# 部署与复演手册

> 目标：干净环境 **10 分钟内**起全栈并跑通「入库 → 检索 → 问答 → 越权拦截」。
> 依据：`.agent/general/dev-plan.md` P5 出口④、`.agent/backend/tech-stack.md`。

## 1. 环境要求

| 组件 | 版本 | 说明 |
|---|---|---|
| Docker + Compose | 24+ / 2.24+ | 一键起栈 |
| Go | 1.22+ | 构建 api-go |
| Python | 3.11+ | 运行 ai-service（镜像内固定 3.11） |
| Node | 20+ | 构建 web-admin / web-h5 |
| 可用端口 | 3307 / 6380 / 9002 / 19531 / 8000 / 8080 / 8088 | 避开本机已有 MySQL/Redis |

## 2. 一键起栈（推荐）

```bash
cp deploy/.env.example deploy/.env          # 按需改密钥
docker compose -f deploy/docker-compose.yml up -d --build
docker compose -f deploy/docker-compose.yml ps      # 等待全部 healthy
```

启动顺序由 `depends_on + healthcheck` 保证：
`mysql / redis / minio(S3) / etcd` → `milvus` → `ai-service` → `api-go` → `nginx`。

### 2.1 服务与端口

| 服务 | 容器 | 端口 | 用途 |
|---|---|---|---|
| mysql | milian-mysql | 3307→3306 | 元数据真相源（启动自动执行 `deploy/sql/schema.sql`） |
| redis | milian-redis | 6380→6379 | 限流 / 缓存 |
| minio（S3 网关） | milian-minio | 9002→8333 | Milvus 对象存储（MinIO 官方镜像已下架，改用 SeaweedFS，见 issue-log） |
| etcd | milian-etcd | 内部 | Milvus 元数据 |
| milvus | milian-milvus | 19531→19530 | 向量库 |
| ai-service | milian-ai | 8000 | 解析 / 切片 / Embedding / 重排 / LLM（仅内网） |
| api-go | milian-api | 8080 | 业务 API + SSE |
| nginx | milian-nginx | 8088→80 | 三端静态站点 + API 反代（`proxy_buffering off`） |

访问：
- 客服 H5：<http://localhost:8088/>
- 员工手册 H5：<http://localhost:8088/staff/>
- 管理端：<http://localhost:8088/admin/>

### 2.2 初始化演示账号

```bash
cd api-go && go run ./cmd/seed
# 演示账号统一密码 123456：admin（管理端）、staffkefu（客服中心/坐席）、stafftech（信息技术部）、userdemo（C 端客户）
```

## 3. 本地开发模式（不用容器跑业务）

```bash
# 1) 只起依赖
docker compose -f deploy/docker-compose.yml up -d mysql redis minio etcd milvus

# 2) 初始化库表（容器首次启动已自动执行；重建时手动）
docker exec -i milian-mysql mysql --default-character-set=utf8mb4 -uroot -pmilian_root < deploy/sql/schema.sql

# 3) ai-service
cd ai-service
pip install -r requirements-dev.txt          # 生产镜像用 requirements.txt
export INTERNAL_TOKEN=dev-internal-token MILVUS_URI=http://127.0.0.1:19531
export EMBEDDING_PROVIDER=hash LLM_PROVIDER=mock
uvicorn app.main:app --host 127.0.0.1 --port 8000

# 4) api-go
cd api-go
go run ./cmd/server           # 读 configs/config.yaml，环境变量可覆盖

# 5) 前端
cd web-admin && npm i && npm run dev     # 5173，/api 代理到 8080
cd web-h5    && npm i && npm run dev     # 5174
```

## 4. 健康检查与冒烟

```bash
curl -s http://127.0.0.1:8080/api/v1/healthz          # {"deps":{"mysql":"up","redis":"up"}}
curl -s -H "X-Internal-Token: dev-internal-token" \
     http://127.0.0.1:8000/internal/healthz            # 含 vector.backend / embedding.model
python scripts/smoke_e2e.py                            # 端到端：客服/员工/管理端检索测试
```

## 5. 配置项（环境变量优先于 YAML）

| 变量 | 默认 | 说明 |
|---|---|---|
| `MYSQL_DSN` | `root:milian_root@tcp(127.0.0.1:3307)/milian_rag?...` | 元数据库 |
| `JWT_SECRET` | dev 值 | 生产必须替换 |
| `INTERNAL_TOKEN` | dev 值 | api-go ↔ ai-service |
| `EMBEDDING_PROVIDER` | `hash` | `hash`（无权重可跑）/ `bge-m3`（需权重） |
| `VECTOR_BACKEND` | `auto` | `auto` / `milvus` / `local`；降级会在 healthz 显式标记 |
| `LLM_PROVIDER` | `mock` | `mock`（抽取式、带引用）/ `openai`（兼容协议） |
| `LLM_BASE_URL` / `LLM_MODEL` / `LLM_API_KEY` | 空 | 切换模型只改这三项，不改代码（FR-13） |

## 6. 常见问题

| 现象 | 原因 | 处理 |
|---|---|---|
| `minio/minio` 拉取被拒 | MinIO 官方镜像已下架 | 已改用 `chrislusf/seaweedfs` 的 S3 网关，服务名仍是 `minio` |
| `healthz` 显示 `vector.backend=local`、`degraded=true` | Milvus 不可达 | 检查 milvus 容器；生产必须 `VECTOR_BACKEND=milvus` |
| 检索结果为空 | 未入库 / 过滤范围不匹配 | 看 `GET /api/v1/tasks` 状态是否「已入库」 |
| 中文写库报 `Data truncated` | mysql 客户端字符集 | 加 `--default-character-set=utf8mb4` |
| 任务失败 `Invalid JSON text` | JSON 列写了空串 | 已修复：空参数写 `"{}"` |

## 7. 复演验收清单（10 分钟）

1. `docker compose up -d --build` → `ps` 全 healthy（≤6 分钟）
2. `go run ./cmd/seed` → 4 个演示账号
3. 管理端登录 → 新建条目（正文）→ 任务页看到「已入库」
4. 客服 H5 提问 → 逐字输出 + 参考来源
5. 检索测试页切「客户」问「年假有几天」→ 显示已拦截 N 条
6. 员工 H5 登录 → 问年假 → 引用带章节路径
7. `python scripts/smoke_e2e.py` → PASS
