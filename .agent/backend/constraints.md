# 04 · 后端约束（Go 业务层）

> 当写 Go 代码、加接口、改检索编排、改条目状态机、处理权限时遵循本文件。
> 模型服务见 `backend/python-service.md`，技术栈锁定见 `backend/tech-stack.md`，权限的产品语义见 `frontend/permission.md`。

## 0. 前提假设

| 项 | 假设 |
|---|---|
| 语言 / 框架 | **Go 1.22 + Gin 1.10** |
| 定位 | 业务与流量：知识库 CRUD、鉴权、任务派发、检索编排、SSE 网关、审计 |
| 不做的事 | **不加载任何模型**（Embedding / Rerank / LLM / OCR 全在 ai-service），不做文档解析 |
| 元数据 | MySQL 8.0（GORM 1.25），`deploy/sql/schema.sql` 为唯一 DDL 来源 |
| 向量 | Milvus 2.4（pymilvus 在 Python 侧；Go 只通过 ai-service 的 `/internal/*` 间接触达） |
| 需求锚点 | FR-01 ~ FR-21；AC-01 ~ AC-13 |

> **边界铁律**：Go 侧**不直连 Milvus**。所有向量操作（写入、检索、删除）都经 ai-service 的内部接口。理由：模型与向量库的版本必须同侧锁定，Go 直连会导致"换 Embedding 时两边版本不一致"（P3 坑）。

## 1. 工程结构

```
api-go/
├── cmd/server/main.go            # 入口装配（不写业务）
├── internal/
│   ├── handler/                  # 路由、参数绑定、响应输出、SSE
│   ├── service/                  # 业务编排（kb / chat / task / admin）
│   ├── middleware/               # JWT、RBAC、日志、限流、恢复、request_id
│   ├── retriever/                # 检索器 + 权限过滤（构造函数不导出）
│   ├── model/                    # GORM 模型 + 条目状态机
│   └── pkg/                      # 响应封装、错误码、SSE 工具、分页
├── configs/                      # config.yaml（Viper，支持环境变量覆盖）
└── docs/                         # swag 生成的 OpenAPI
```

- 包名全小写、单数；一个文件一个职责；`handler` 不写业务逻辑，`service` 不碰 `gin.Context`。
- 依赖方向：`handler → service → retriever/model`，反向依赖一律禁止（`model` 不认识 `service`）。

## 2. 关键编码铁律（违反即打回）

| # | 铁律 | 要求 | 反例（禁止） |
|---|---|---|---|
| **1** | **权限在入口** | 检索必须用 `retriever.FromCtx(ctx)` 构造的实例；`NewRetriever(filter)` **不导出**给 handler；业务层拿不到"无过滤"能力 | handler 里手拼 `Filter{}`，或提供一个 `SearchAll()` 方便调试 |
| **2** | **参数不可信** | 客服端（匿名）的 filter **硬编码** `kb_type=[service]`、`scope=[public]`，忽略请求里的任何 `kb_type`/`scope`/`dept_id` | `filter.Scope = c.Query("scope")` |
| **3** | **模型边界** | Go 不加载模型、不直连 Milvus；全部走 ai-service `/internal/*`，带服务间 Token；超时必须降级或明确报错 | 在 Go 里引 onnx/cgo 跑 Embedding |
| **4** | **引用必须落地** | 回答必须带 `refs`（`doc_id`/`chunk_id`/`title`/`version`/`section_path`）；`refs` 为空时走"未检索到"话术，**不得调用 LLM 自由发挥** | 只返回纯文本答案 |
| **5** | **流式不缓冲** | SSE 每段 `c.Writer.Flush()`；客户端断开要 `cancel()` 上游 context；**禁止攒完整答案再一次性返回** | `io.ReadAll` 后一次 `Write` |
| **6** | **降级要显式** | 重排超时（600ms）→ 按召回序取 Top3 并标 `degraded=true`；Embedding 失败 → 退关键词检索并标 `degraded`；LLM 断流 → 保留已输出并标 `interrupted` | 超时直接 500；或悄悄降级不标记 |
| **7** | **状态机集中** | 条目状态迁移只能经 `model.Transition(from, to)` 守卫：`待处理→处理中→已入库/失败→已失效`；非法迁移返回明确错误 | 各处 `doc.Status = "已入库"` |
| **8** | **任务幂等** | 同 `doc_id + version` 只允许一个活跃任务（MySQL 唯一索引兜底）；重复提交返回已有 `task_id`，不新建 | 每次点"向量化"都插一条新任务 |
| **9** | **删除清向量** | 删除条目或上传新版本时，必须调 ai-service 删旧向量并置 `已失效`；只删 MySQL 行视为未完成 | 只 `db.Delete(&doc)` |
| **10** | **消息幂等** | `chat_message` 对 `(session_id, seq)` 建唯一索引；流式中断落已输出部分并标 `interrupted` | 断流时丢弃整条消息，或重复落库 |
| **11** | **审计必写** | 管理端所有写操作写 `audit_log`（谁、什么动作、哪个对象、IP）；每次检索写 `retrieval_log`（query、recall_ids、rerank_ids、**blocked_ids**、top_score） | 无日志；或只记成功不记被拦截 |
| **12** | **事务边界** | 条目 + 任务同事务创建；**向量写入成功后**才回写 `status=已入库` 与 `chunk_count` | 先回写已入库，再异步写向量（中间态对外可见） |
| **13** | **统一错误码** | 响应固定 `{code, message, data, request_id}`；401 未登录 / 403 无权 / 404 不存在 / 409 状态冲突 / 429 限流 / 500 内部；**403 不得泄露资源是否存在** | 到处 `c.JSON(500, err)` |
| **14** | **时间服务端为准** | 超时、重试、限流窗口用服务端时间 | 信任客户端时间戳 |
| **15** | **JSON 列不写空串** | `params_json` / `refs_json` 等 JSON 列必须写合法 JSON（空对象写 `"{}"`）或 NULL；MySQL 8 拒绝 `""`（Error 3140） | `ParamsJSON: ""` 直接入库 |

## 3. 权限实现（本项目的核心，单独展开）

```go
// internal/retriever/retriever.go
// 检索器只允许由中间件构造；构造函数不导出，业务层拿不到"无过滤"实例。
func FromCtx(ctx context.Context) (*Retriever, error) {
    id := auth.FromContext(ctx) // 登录态由 JWT 中间件写入，前端不可伪造
    if id == nil {
        return nil, ErrUnauthenticated
    }

    var f Filter
    if !id.LoggedIn {
        // 客服端：写死 service + public，忽略请求中的任何 kb/scope 参数
        f = Filter{KbType: []string{"service"}, Scope: []string{"public"}}
    } else {
        // 员工端：handbook + work；public/staff 全开，confidential 需部门匹配
        f = Filter{
            KbType: []string{"handbook", "work"},
            Scope:  []string{"public", "staff", "confidential"},
            DeptID: id.DeptID, // confidential 必须 dept_id 相等
        }
    }
    return &Retriever{filter: f}, nil
}
```

| 要求 | 说明 |
|---|---|
| `retriever.New` 小写 | 同包内可用，跨包不可见；`handler`/`service` 只能 `FromCtx` |
| 过滤下推到向量检索 | filter 转成 Milvus 的标量表达式（`kb_type in [...] and (scope in [...] or dept_id == X)`），**在召回阶段排除**，不是查完再过滤 |
| `blocked_ids` 记录 | 被过滤掉的候选 ID 记入 `retrieval_log`，作为越权测试的证据（AC-11） |
| 管理端例外 | 管理端可按所选知识库跨库检索，但**每次调用必须写 audit_log**，且仅 `role=admin` |

## 4. 命名 / 注释 / 日志

- 状态、角色、scope、kb_type 用**常量**，禁止魔法字符串散落（`ScopePublic` 而非 `"public"`）。
- 公共函数写 Go doc；状态迁移处注释"对应 FR-XX"。
- 日志结构化（zap，key=value），关键动作必打：`request_id`、`user_id`、`doc_id`、`task_id`、`session_id`、`recall_count`、`rerank_count`、`blocked_count`、`latency_ms`、`degraded`。
- **禁止**把用户问题全文、答案全文以 INFO 级别刷屏（PII 与体积）；需要时用 DEBUG 且脱敏。

## 5. 并发、超时与资源

- 所有外部调用（ai-service、MySQL、Redis）必须带 `context.WithTimeout`：解析/向量化 60s，检索 3s，重排 1s，LLM 首字 10s、总时长 60s。
- HTTP 客户端复用（`http.Client` 单例 + 连接池），禁止每次 `&http.Client{}`。
- 限流：按 `user_id` / `anon_id` + 接口维度，Redis 滑动窗口；问答接口默认 10 QPS/身份。
- goroutine 必须有退出路径（`ctx.Done()`），禁止裸 `go func()` 无回收。

## 6. 静态检查（提交前必过）

- `gofmt -l` 无输出、`go vet ./...` 退出 0、`golangci-lint run` 零 error。
- 单测：`go test -race -count=1 ./...` 全绿（见 `general/unit-test.md`）。

## 7. 后端一页速查

1. 检索走的是 `retriever.FromCtx` 吗？业务层能 new 出无过滤实例吗？
2. 前端传的 `kb_type`/`scope` 被忽略了吗？
3. 回答带 `refs` 吗？`refs` 空时是不是走了"未检索到"而不是让 LLM 编？
4. 重排/Embedding 超时降级并标记了吗？SSE 每段 Flush 了吗？
5. 状态迁移过 `Transition` 了吗？任务幂等靠唯一索引了吗？删条目清向量了吗？
6. `audit_log` 与 `retrieval_log`（含 `blocked_ids`）写了吗？

## §转人工（人工客服）铁律（2026-12-03 增补，P6）

1. **状态机是唯一裁判**：`bot → agent_waiting → agent_chatting → bot | closed`，其余迁移一律 409。状态只能经 `handoff.Transition` 修改，禁止 handler 直接改 `chat_session.status`。
2. **机器人优先不可改写**：坐席结束的是"当轮"（`agent_chatting → bot`），不是"永久转人工"。用户下一次提问必须先走机器人检索；只有再次未命中才回到 `agent_waiting`。
3. **人工期间机器人停答**：`agent_chatting` 状态下 `/chat/stream` 不得调用 LLM、不得生成引用，只把用户消息落库并推送给坐席；否则会出现"人机同时抢答"。
4. **转人工幂等**：同一会话重复触发返回既有排队号（同 `chat_assign` 记录），不允许产生两条 in-flight 分配。
5. **上下文最小化**：转人工携带最近 6 轮对话 + 引用摘要；被拦截内容只带条数（`blocked_count`），**不带标题与原文**。
6. **坐席越权 = 404**：非本人接入的会话，读取与回复一律 403/404，且响应体不泄露会话是否存在。
7. **结束必须留痕**：`agent_chatting → closed` 必须写小结与标注（已解决 / 知识空白），并落 `audit_log`。
8. **排队兜底**：等待 >3 分钟升级主管并向用户推送排位提醒；单坐席接待上限默认 5，超限不再分配。

## §UI 界面入口必须有真实行为（2026-12-03 增补）

走查发现「概览卡片恒为 -」「分类点进去是普通问答」「失败任务没有重试」等问题后追加：

1. **禁止纯装饰入口**：页面上的按钮、分类、统计卡片必须对应真实接口或真实过滤条件；没有实现就不许渲染。
2. **分类必须参与检索**：分类入口要把 `category_id` 下推到检索过滤（只收窄不放宽），不能只是导航。
3. **失败必须可处置**：任何异步失败（任务、上传、生成）都要给出「为什么失败 + 下一步怎么做」，并提供重试入口；源文件丢失时直接提示重新上传，而不是让用户反复点重试。
4. **提示不许自相矛盾**：同一轮回答里不得同时出现「未检索到」与「无权查看」；用 `visible_top_score` / `blocked_top_score` 判定文案。
5. **账号最小化**：只保留一个管理员账号（存 `sys_user`，bcrypt），不内置多角色演示账号。

## 账号分表与客服中心铁律（v1.6，2026-12-04）

1. `sys_user` 只放 admin/editor；员工在 `sys_staff`；C 端客户在 `sys_customer`。注册接口只写 `sys_customer`。
2. 三表 id 段不重叠：sys_user 1~9999、sys_customer 100000+、sys_staff 200000+；`chat_session.user_id` 引用全局 id，历史账号保留原 id（16/17/18）不做迁移。
3. 用户名三表联合唯一；认证按 sys_user → sys_staff → sys_customer 顺序查找，**role 由所属表决定**，禁止由前端传入 role。
4. 客服中心是独立页面（`/service/login` + `/service`），不与员工手册共用；客服中心部门（`dept_id=5`）员工也可登录员工手册，但只有该部门员工与 admin 可操作 `/agent/*`（`RequireAgent`）。
5. 演示环境统一密码 `123456`，账号由 `scripts/seed_accounts.py` 幂等初始化；回归脚本复用固定演示账号，不得批量注册随机账号污染用户表。

## 客服中心与转人工补充铁律（用户走查 5，2026-12-04）

1. 坐席工作台**只在 H5 客服中心独立页面**（`/service`）；管理端只做知识库/任务/审计等管理，不提供客服工作台入口与路由。
2. 用户**显式要求人工客服**（"转人工""我转接到人工客服""要人工服务"等）时，机器人不得检索、不得生成、不得返回知识库资料与引用，必须直接入队（`reason=user_request`，优先级 2），并由 SSE 输出排队提示与排位。
3. "如何联系人工客服""客服电话是多少"等**咨询类**问句仍由知识库作答，不得被误判为转人工。
4. 客服中心的操作反馈用短时自动消失的轻提示，不做常驻大色块；grid 列表容器必须 `align-content: start` 避免行被拉伸。
