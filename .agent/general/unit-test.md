# 03 · 模块单元测试强制规范

> **定位**：把"开发的模块要有单元测试"落成**逐模块可检查**的规则，并与计划里的覆盖率门槛（核心模块 ≥60%）、`-race`、AC 验收对齐。
> **触发**：新建模块、往模块加源文件、改模块行为、修 bug、补功能点。
> **配套**：`general/feature-gate.md`（S2/S3 直接读本文件）、`scripts/feature_gate.py`、`general/acceptance.md`。

## 1. 一句话规则

**每个被开发的模块都必须有单元测试；没有对应测试文件的模块，功能点闸门直接 FAIL，不允许"先写实现、测试以后补"。**

## 2. 模块清单与对应测试（本项目结构）

### 2.1 Go 业务层（`api-go/`）

| 模块包 | 职责 | 必须存在的测试文件 | 覆盖要点 |
|---|---|---|---|
| `internal/model` | GORM 模型、条目状态机、枚举常量 | `model_test.go` | 状态迁移合法/非法、`scope` 取值校验、时间字段 |
| `internal/middleware` | JWT、RBAC、日志、限流、恢复 | `middleware_test.go` | 无 Token 401、越权 403、`request_id` 透传 |
| `internal/retriever` | 检索器与**权限过滤**（不导出构造函数） | `retriever_test.go` | 客服 filter 硬编码、员工 filter 含 dept、参数不可信 |
| `internal/service` | 知识库、会话、任务、检索编排 | `service_test.go` + `kb_test.go` + `chat_test.go` | 条目 CRUD、任务幂等、引用组装、删除清向量 |
| `internal/handler` | 路由、参数绑定、SSE 输出 | `handler_test.go` | 状态码矩阵、SSE Flush、参数校验错误码 |
| `internal/pkg` | 响应封装、错误码、SSE 工具 | `pkg_test.go` | 统一响应结构、错误码映射 |

### 2.2 Python 模型服务（`ai-service/`）

| 模块 | 职责 | 必须存在的测试文件 | 覆盖要点 |
|---|---|---|---|
| `app/parser` | PDF/Word/Excel/HTML 解析、OCR | `tests/test_parser.py` | 四种格式、图片提取、阅读顺序 |
| `app/splitter` | 四种切片策略 | `tests/test_splitter.py` | 参数生效、`section_path` 非空、overlap 正确 |
| `app/embedding` | BGE-M3 封装、批推理 | `tests/test_embedding.py` | 维度 1024、归一化、batch 分批 |
| `app/reranker` | Cross-Encoder、超时降级 | `tests/test_reranker.py` | 打分排序、600ms 超时返回召回序 |
| `app/llm` | Provider 抽象、流式调用 | `tests/test_llm.py` | 流式 chunk、断流处理、Provider 切换 |
| `app/pipeline` | 入库编排、任务执行 | `tests/test_pipeline.py` | 五态迁移、失败重试 3 次、幂等 |

### 2.3 前端（`web-admin/`、`web-h5/`）

| 对象 | 要求 |
|---|---|
| `utils/`（SSE 解析、引用格式化、时间/token 格式化） | 必须有 `*.test.ts`（Vitest），纯函数可单测 |
| 页面级写操作（新增条目、提交任务、删除） | 不硬塞组件测试；改为在 AC 验收里给出可复现断言 |
| 权限守卫（路由守卫、按钮禁用） | 至少一条断言覆盖"越权入口不可达" |

> 豁免清单**只允许**：`cmd/server/main.go`（入口装配）、`deploy/sql/*.sql`（DDL）、`migrations/`、`docs/`、纯生成文件（`docs/swagger/`）。新增模块一律纳入检查，不得自行扩充豁免。

## 3. 测试写法（Go / Python 双栈）

| 规则 | 要求 |
|---|---|
| **T1 一一对应** | 每个含业务源码的包至少 1 个测试文件；新增源文件要补对应测试，不能全堆一个文件 |
| **T2 命名** | Go：`Test<模块>_<行为>`；Python：`test_<行为>_<条件>`。见名知义，禁止 `test1`/`testA` |
| **T3 表驱动** | 权限矩阵、状态迁移、切片策略、错误码用表驱动用例，一条断言一个用例名 |
| **T4 零外部依赖** | 默认单测不依赖真实 MySQL/Milvus/Redis/模型权重。Go 用 `go-sqlmock` + 接口 mock；Python 用 `monkeypatch` + 假向量；真实集成测试须读环境变量，未设置自动 `skip` |
| **T5 测试隔离** | 集成测试库与开发库分离（`*_test` 后缀）；Milvus 集成测试用独立 collection（`*_test`），跑完清理 |
| **T6 竞态** | 涉及并发（任务重复提交、SSE 并发、限流）的测试必须能 `-race` 跑通 |
| **T7 固定命令** | Go：`go test -race -count=1 ./...`；Python：`pytest -q`。`-count=1` 禁用缓存，避免假绿 |
| **T8 覆盖率** | 核心模块（`retriever`/`service`/`splitter`/`pipeline`）≥60%（计划 7.3 门禁），提交前 `make coverage` |

## 4. 必测不变量矩阵（本项目专属，每个功能点自己认领）

| 不变量 | 至少要有的一条断言 | 对应文件 |
|---|---|---|
| **权限不越权** | 匿名身份问"年假规定"，召回结果全部 `kb_type=service` 且 `scope=public`；`blocked` 命中数 ≥1 | `retriever_test.go`、AC-11 |
| **参数不可信** | 请求体带 `kb_type=handbook` / `scope=confidential`，检索器仍只查 `service+public` | `retriever_test.go` |
| **引用完整** | 任一回答的 `refs` 非空，且每个 `chunk_id` 能在 `kb_chunk` 查到原文 | `service_test.go`、AC-06 |
| **无资料不编造** | 空召回时返回固定话术，`refs == []`，不调用 LLM 或 LLM 输出被拦截 | `chat_test.go` |
| **切片不丢章节** | 标题层级策略下每个 chunk 的 `section_path` 非空且父标题正确 | `test_splitter.py`、AC-02 |
| **切片可溯源** | chunk 必带 `doc_id`/`seq`/`version`，`seq` 在文档内唯一递增 | `test_splitter.py` |
| **删文档清向量** | 删除条目后同一 query 不再命中旧 chunk（状态置 `已失效`） | `service_test.go`、AC-03 |
| **任务幂等** | 同 `doc_id + version` 重复提交只产生 1 个活跃任务，返回已有 task_id | `service_test.go` |
| **重排降级** | 模拟重排超时，返回 3 条且 `degraded=true`，接口不 5xx | `test_reranker.py`、AC-05 |
| **Embedding 一致** | 写入与查询使用同一模型版本，维度与 collection 元数据一致 | `test_embedding.py` |
| **状态机守卫** | 非法迁移（如 `已失效 → 已入库`）返回明确错误，不静默改状态 | `model_test.go` |

> 不变量类逻辑先写断言再写实现（TDD 倾向）；断言可以先红，但闸门必须最终全绿。

## 5. 前端模块的等价要求

1. 每个写操作（新增/编辑/删除条目、提交向量化、删除会话）在 `acceptance.md` 的 AC 里要有可复现断言。
2. 路由守卫与按钮禁用必须有断言覆盖（AC-12 未登录拦截、AC-13 scope 锁定）。
3. 流式渲染的解析函数（`parseSSE`）必须是可单测纯函数，覆盖：正常 chunk、`[DONE]`、半包、错误帧。
4. 引入 Vitest 后，新模块必须纳入 `test_files`，不得只在验收脚本里"间接覆盖"。

## 6. 检查命令

```bash
# Go
cd api-go && gofmt -l . && go vet ./... && go test -race -count=1 ./...
# Python
cd ai-service && ruff check . && pytest -q
# 前端
cd web-admin && npm run test -- --run
# 闸门（内含 S2/S3 的测试文件存在性检查）
python .agent/scripts/feature_gate.py --feature F2.3
```

## 7. 与闸门的关系

`feature-gate.md` 的 S2/S3 直接读本文件的模块清单与豁免规则。两者是同一件事的两面：**本文件规定"什么算有单测"，闸门规定"没有就不许往前走"**。
