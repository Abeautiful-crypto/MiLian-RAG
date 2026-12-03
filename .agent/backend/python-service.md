# 05b · 模型服务约束（Python / ai-service）

> 当写 `ai-service/`、改解析器、加切片策略、调 Embedding/重排/Prompt、改 Celery 任务时遵循本文件。
> Go 侧边界见 `backend/constraints.md`，Collection 与模型版本见 `backend/tech-stack.md`。

## 1. 定位与边界

| 项 | 约定 |
|---|---|
| 定位 | **模型与数据加工**：解析、OCR、切片、Embedding、重排、LLM 编排 |
| 不做什么 | 不做鉴权、不做权限判断、不直接对外暴露（只监听内网 `8000`） |
| 谁调用它 | 只有 api-go，带 `X-Internal-Token`；无 Token 一律 401 |
| 接口契约 | `/internal/parse`、`/internal/embed`、`/internal/retrieve`、`/internal/rerank`、`/internal/generate`、`/internal/ingest`、`/internal/healthz` |
| 状态 | **无状态**（任务状态在 MySQL/Redis），可水平扩 worker |

> **关键边界**：权限过滤的**决策**在 Go（`retriever.FromCtx`），Python 只**执行**收到的 `filter` 表达式。Python 侧不得自行放宽或补全过滤条件——收到什么就查什么，缺 `filter` 直接 400。

## 2. 目录结构

```
ai-service/
├── app/
│   ├── api/            # 内部接口（FastAPI 路由）
│   ├── parser/         # pdf / docx / xlsx / html / ocr
│   ├── splitter/       # 四种策略 + 参数校验
│   ├── embedding/      # BGE-M3 封装（批推理）
│   ├── reranker/       # Cross-Encoder 封装（超时降级）
│   ├── llm/            # Provider 抽象 + 流式
│   ├── pipeline/       # 入库编排、检索编排
│   └── core/           # 配置、日志、异常、依赖注入
├── tasks/              # Celery worker 与任务定义
├── tests/              # pytest
└── pyproject.toml      # uv 管理
```

## 3. 统一数据结构（跨模块契约，不得私改字段）

```python
@dataclass
class Block:            # 解析产物
    text: str
    page: int | None
    order: int          # 阅读顺序，OCR 回填依赖它
    is_image_text: bool = False

@dataclass
class Chunk:            # 切片产物（必须字段，缺一不可）
    doc_id: str
    seq: int            # 文档内从 1 递增
    content: str
    section_path: str   # 如 "第四章 假期管理 > 年假规定"，标题层级策略下必非空
    doc_version: str
    kb_type: str
    scope: str
    dept_id: int
    category_id: int
    token_count: int
```

> `Chunk` 的 9 个字段是**引用溯源的最小集**（P7 坑）：少了 `section_path` 就无法展示条款位置，少了 `doc_version` 就无法区分新旧版本。

## 4. 解析器（parser）

| 要求 | 说明 |
|---|---|
| 统一入口 | `parse(file_path, mime) -> list[Block]`，四种格式同一签名 |
| 格式 | PDF（PyMuPDF，取文本 + 版面坐标）、Word（python-docx）、Excel（openpyxl，按行转文本）、HTML（BS4，去标签） |
| 图片 | PDF 内图片区域交 PaddleOCR，识别结果按**阅读顺序**回填（用 `order` 排序，不是简单追加到末尾） |
| 低置信 | OCR 置信度 <0.6 的片段标 `is_image_text=True` 并在 `content` 前加「[识别存疑]」（可砍，见 dev-plan §6.2） |
| 失败 | 加密 PDF、损坏文件返回明确错误码，不抛未捕获异常；单文件失败不影响批任务其余文件 |
| 禁止 | 在解析阶段做切片、做向量化、做业务判断 |

## 5. 切片器（splitter）

| 策略 | 参数 | 适用 | 实现要点 |
|---|---|---|---|
| `fixed` | chunk=500, overlap=80 | 无结构纯文本、会议记录 | 兜底策略，必须实现 |
| `recursive` | chunk=600, overlap=100 | 通用制度文档、FAQ | **默认策略**，按段落→句号→逗号回退 |
| `heading` | max_level=3 | 员工手册、规范类 | 按标题树切，**父标题写入 `section_path`** |
| `semantic` | threshold=0.75, window=3 | 长段落说明 | 相邻句向量相似度断点；成本最高，**可砍** |

铁律：

1. `seq` 在同一 `doc_id + doc_version` 内从 1 连续递增，不跳号；
2. `section_path` 用 ` > ` 连接层级，超过 512 字符截断；
3. overlap 不得 ≥ chunk（否则死循环）；
4. 切片**不做向量化**，也不写库——切片器是纯函数（输入 Blocks，输出 Chunks），可单测；
5. 空切片（`content.strip() == ""`）直接丢弃，不写库。

## 6. Embedding

| 要求 | 说明 |
|---|---|
| 模型 | BGE-M3，1024 维，**必须 L2 归一化**后写入 |
| 批处理 | `batch=32`，FP16；单批超时 30s |
| 一致性 | 入库与查询**同一模型、同一归一化方式**；模型标识写入 Collection 元数据 |
| 缓存 | 同一 query 5 分钟内命中 Redis 缓存（`emb:{sha1(text)}`），减少重复计算 |
| 降级 | Embedding 服务不可用 → Go 侧退关键词检索并标 `degraded=true`（Go 负责，Python 只报错） |
| 禁止 | 在查询侧用不同 `max_length` 或不同 pooling 方式（会造成同空间假设失效） |

## 7. 重排（reranker）

```python
async def rerank(query: str, candidates: list[Chunk], top_n: int = 3, timeout_ms: int = 600):
    try:
        scores = await asyncio.wait_for(_score(query, candidates), timeout=timeout_ms / 1000)
        return sorted_by_score(candidates, scores)[:top_n], False   # degraded=False
    except asyncio.TimeoutError:
        return candidates[:top_n], True                            # degraded=True，按召回序
```

| 要求 | 说明 |
|---|---|
| 超时 | 600ms，**超时返回召回序前 3 条并标 `degraded=True`**，不许抛错给上层（P4 坑） |
| 输入 | 只对 Go 传来的候选打分，不自行扩大候选集 |
| 输出 | 保留原 `chunk_id` 与分数，顺序稳定（同分按 `seq`） |
| 空候选 | 直接返回空，不调用模型 |

## 8. LLM 编排

| 要求 | 说明 |
|---|---|
| Provider 抽象 | `class LLMProvider(Protocol): async def stream(...) -> AsyncIterator[str]`；DeepSeek / Qwen / 本地 vLLM 各一个实现 |
| 温度 | `temperature=0.1`（知识问答固定低温） |
| Prompt | Jinja2 模板 `templates/qa.j2`，**规则与文案分离**；资料不足分支有独立模板 |
| 引用 | 资料按 `[1] [2] [3]` 编号注入；生成后校验答案中的编号是否都在给定范围内，越界编号**剔除并记日志** |
| 无资料 | `refs` 为空时**不调用 LLM**，直接返回固定话术（省 token 且防编造） |
| 断流 | 上游中断 → 保留已输出内容，抛 `StreamInterrupted` 让 Go 侧标 `interrupted` |
| 禁止 | 把知识内容写进 system prompt；用 `temperature>0.3` 做"更有创意"的回答 |

## 9. Celery 任务

| 要求 | 说明 |
|---|---|
| 幂等 | 任务 key = `doc_id + doc_version`；执行前检查是否已有 `已入库`，有则直接返回（P8 坑） |
| 重试 | 失败重试 3 次，指数退避（1s/4s/16s），超过置 `失败` 并写 `error_msg` |
| 原子性 | 向量全部写入成功后才回写 `已入库`；中途失败必须清理已写入的部分向量（按 `doc_id+version` 删） |
| 可见性 | 每个阶段更新任务进度（解析 10% / 切片 30% / 向量化 80% / 写入 100%），供管理端轮询 |
| 禁止 | 在任务里做权限判断；把大文件整个读进内存（流式分块处理） |

## 10. 测试（pytest）

- 每个模块必须有 `tests/test_<module>.py`（见 `general/unit-test.md` 2.2）。
- 默认单测**不加载真实模型权重**：用假 Embedding（返回固定维度随机向量）与假 reranker，保证 `pytest -q` 在无 GPU/无权重时也能跑。
- 真实模型测试用 `@pytest.mark.slow`，默认跳过，需要时 `pytest -m slow`。
- 集成测试（真实 Milvus）读 `MILVUS_TEST_URI`，未设置自动 `skip`。
- 提交前：`ruff check . && pytest -q` 全绿。

## 11. 一页速查

1. 收到 `filter` 了吗？缺了直接 400，不许自己补全或放宽。
2. `Chunk` 九个字段齐了吗？`section_path` 空了吗？
3. 切片器是纯函数吗？有没有偷偷做向量化或写库？
4. Embedding 归一化了吗？和查询侧同一模型吗？
5. 重排超时返回召回序了吗？标 `degraded` 了吗？
6. 无资料时是不是跳过了 LLM？
7. Celery 任务幂等了吗？失败清理了部分写入的向量吗？

## 12. 向量后端降级（2026-12-03 追加）

> 起因：MinIO 官方镜像下架，Milvus standalone 在部分环境起不来（见 `general/issue-log.md`）。

| 要求 | 说明 |
|---|---|
| 配置项 | `VECTOR_BACKEND=auto|milvus|local`；默认 `auto`（先连 Milvus，失败退本地） |
| 显式降级 | `healthz` 必须返回 `vector.backend` 与 `degraded`；检索响应同样带 `degraded=true` 与 `fallback_reason` |
| 禁止静默回退 | 不许"连不上就当没事"，必须有日志 + 响应标记 + 启动期告警 |
| 生产约束 | 生产环境 `VECTOR_BACKEND=milvus`；`local` 只允许演示/单测，且数据目录必须可清理 |
| 一致性 | 本地索引与 Milvus 使用**同一** Embedding provider / 维度 / 归一化方式 |
