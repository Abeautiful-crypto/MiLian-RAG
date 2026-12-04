# 问题沉淀 · AI 自主学习库（dev-log）

> **定位（重要）**：本文件是 AI 的**自主学习经验库**，不是一次性记录。目的是让 AI **跨会话持续积累**——把每次踩过的坑、根因、解决方式沉淀下来，**下次遇到同类问题先检索本库复用经验**，而不是从零排查。
> 每条务必打**分类标签**（如 `#权限 #检索入口 #切片 #向量库 #SSE #降级 #排期偏差`），便于检索。
> **机制**：开发中遇到的任何 bug、竞态、设计冲突、需求歧义，**先写本条再动手修**；修完回填"解决"与"是否上升为约束"。规则见 `general/principles.md` 第 3 节。

---

## 预置：本项目已识别的预防性坑（开发时对照规避）

| # | 坑 | 后果 | 防御（已写入对应约束） |
|---|---|---|---|
| **P1** | 权限过滤写在业务方法里，或某条新接口忘了加判断 | 内部资料外泄，P0 事故 | 检索器只由中间件构造、不导出无过滤实例（`backend/constraints.md` 铁律-1、`frontend/permission.md`） |
| **P2** | 信任前端传的 `kb_type` / `scope` / `dept_id` | 客服端传 `handbook` 即可读内部制度 | 客服端硬编码 `service+public`，忽略请求参数（铁律-2） |
| **P3** | 换 Embedding 模型后未重建索引 | 新旧向量不在同一空间，检索全面失效 | 模型版本写入 collection 元数据，换模型强制全量重建（`backend/tech-stack.md` §4） |
| **P4** | 重排超时未降级，直接抛错 | 问答接口 500，演示中断 | 600ms 超时后按召回序取 Top3，标 `degraded=true`（铁律-6、`python-service.md`） |
| **P5** | SSE 被 Nginx / Gin 缓冲 | 逐字输出退化成一坨，演示效果全失 | Nginx `proxy_buffering off`、Gin 每段 `Flush`（铁律-5） |
| **P6** | 删除文档只删 MySQL，没删向量 | 已删除内容仍被召回，且引用指向空原文 | 删除/换版本必须删旧向量并置 `已失效`（铁律-9） |
| **P7** | 切片不带 `section_path` | 引用只能显示文档名，无法定位到条款 | 切片器强制输出 `doc_id/seq/version/section_path`（`python-service.md`） |
| **P8** | 同一文档重复提交向量化任务 | 重复向量、召回重复条目、引用编号错乱 | `doc_id+version` 唯一活跃任务，重复提交返回已有 task（铁律-8） |
| **P9** | 流式中断后仍落库完整消息 / 重复落库 | 历史记录与实际输出不一致 | 断流时落已输出部分并标 `interrupted`；消息表 `session_id+seq` 唯一（铁律-10） |

> 另外三条来自计划第八章风险表，开发时优先关注：**R-01 切片质量**（W4 抽检 50 条）、**R-04 权限写漏**（100 条越权问句进 CI）、**R-08 P2 超期**（优先"能跑通"而非"能调优"）。

---

## 开发问题记录（模板）

### [YYYY-MM-DD] 问题简述
- 分类标签：（如 `#权限 #检索入口 #切片 #SSE #降级 #排期偏差`）
- 现象：
- 复现步骤：
- 根因：
- 解决：
- 是否上升为约束：是 / 否（若是，摘一句补进 `backend/constraints.md` / `backend/python-service.md` / `frontend/*.md`）
- 关联需求：FR-XX / AC-XX / 阶段 PX

---

## —— 以下为实际开发中追加的问题（按时间倒序）——

### [2026-12-03] #计划变更：新增 P6 人工客服接入（FR-22~26 / AC-14~17）

- 分类标签：#计划变更 #需求变更 #转人工
- 变更来源：用户明确要求——"智能客服回答不上来直接交给人工客服；人工回答完后用户继续提问，先由智能客服回答，能答就结束，答不上来再转人工"。
- 影响分析：
  1. 客服 H5 从"免登录"改为"需登录"（会话归属 + 坐席识别用户），AC-11 由"匿名可问"改为"未登录 401"；
  2. 会话新增状态 `agent_waiting` / `agent_chatting`，`chat_session` 增 `status`、`chat_assign` 记录排队与分配；
  3. 新增坐席端（第四个前端产物）与 6 个接口；
  4. 转人工触发依赖"未命中判定"，与 F3.1 的召回为空/低分口径耦合，需要统一阈值常量；
  5. 基线变化：8 周 40 人日 → 9 周 45 人日；FR 21→26、AC 13→17、WBS 33→39、闸门 6→7。
- 备选方案（已选 A）：
  - A（采纳）在线转人工 + 机器人优先回落，增量 5 人日；
  - B 只做"留言工单 + 电话回访"，不占用坐席，但体验断裂、无法沉淀对话；
  - C 永久转人工（一旦转人工不再回机器人），实现最简单但违背用户明确要求。
- 落地：需求文档 §12、开发计划 §11 已追加章节与表行；`dev-plan.md` §2/§3/§5 已更新；`features.json` 新增 F6.1–F6.6。
- 是否上升为约束：是，见 `constraints.md §转人工铁律`。
- 关联需求：FR-22~FR-26、AC-14~AC-17；阶段 P6。

### [2026-12-03] 演示走查暴露 7 个问题（页面/入口/文案/账号体系）

- 分类标签：#验收 #演示 #前端 #账号
- 现象（用户走查）：
  1. 客服端答"发票怎么开"时先回"未检索到"，又弹"该内容不在您的查阅范围内"——两段话互相矛盾；
  2. 管理端概览四个统计卡片恒为 `-`（`/admin/stats` 未实现，前端写死占位）；
  3. 客服知识库 / 员工手册 / 工作资料三页长得一模一样（同一个 KbList，没有分类维度）；
  4. 任务页失败任务只展示原始报错（`data\uploads\...pdf 不存在`），没有重试入口；
  5. 新增条目只支持粘贴正文，没有文件上传（后端已支持 multipart，前端没做）；
  6. 账号体系过度设计：admin/editor/staff01/staff02 四个演示账号 + 两个登录页提示；
  7. 员工端 8 个制度分类点进去就是普通问答，分类没有参与检索（纯装饰）。
- 根因：
  1. 前端只按 `blocked_count > 0` 判"无权"，未比较被拦截候选与可见候选的相关度；
  2. `GET /admin/stats` 未实现；
  3. KbList 未接 `category_id` 维度；
  4. 无 `POST /tasks/:id/retry`，前端也无重试按钮；
  5. 前端未实现 multipart 上传；
  6. seed 造了 4 个账号，但需求只需要一个管理员；
  7. ChatPanel 不接收分类，检索过滤表达式里没有 `category_id`。
- 处理：见本次提交（stats/retry/upload/分类过滤/blocked 分数判定/单一管理员账号）。
- 是否上升为约束：是——**界面上的每个入口都必须有真实数据或真实动作，禁止纯装饰**（写入 `backend/constraints.md` §UI）。
- 关联需求：FR-14、FR-19、AC-11、AC-14；阶段 P4/P5 回归。

### [2026-12-03] 多轮记忆未用 Redis 滑动窗口，改用 MySQL 最近 6 轮原文
- 分类标签：#多轮 #Redis #降级
- 现象：按设计应为 Redis 滑动窗口存会话上下文，实际实现读取 MySQL `chat_message` 最近 12 条。
- 根因：演示环境 Redis 仅承担限流/缓存，会话真相源在 MySQL；引入双写会带来一致性风险，且计划 §6.2 第 7 条允许"多轮摘要压缩降级为最近 3 轮原文"。
- 解决：以 MySQL 为单一真相源，`ChatService.loadHistory` 固定取 `history_rounds(6)*2` 条消息；`(session_id, seq)` 唯一索引保证幂等；断流消息标 `interrupted`。Redis 保留给限流与后续缓存。
- 是否上升为约束：否（属于计划允许的降级口径，已在 progress.md W6 记录）。
- 关联需求：FR-10；AC-07；阶段 P3。

### [2026-12-03] MySQL JSON 列拒绝空字符串，导致任务创建失败（Error 3140）
- 分类标签：#任务 #MySQL #入库
- 现象：创建条目返回 200 但 `task_id` 缺失；日志 `Invalid JSON text: "The document is empty." for column 'kb_task.params_json'`。
- 复现步骤：POST /api/v1/kb/documents（无 strategy 参数）→ 自动入队失败，条目停在待处理。
- 根因：`model.Task.ParamsJSON` 是 string，零值为 `""`；MySQL 8 的 JSON 列不接受空字符串（必须 NULL 或合法 JSON）。
- 解决：`Submit` 写入前用 `marshalParams` 归一化，空参数写 `"{}"`；非法序列化也降级为 `"{}"`。
- 是否上升为约束：是 —— `backend/constraints.md` 已加：JSON 列字段必须写 `"{}"` 或 NULL，禁止空串。
- 关联需求：FR-12；AC-09；阶段 P2。

### [2026-12-03] 闸门在 Windows 上找不到 npm（CreateProcess 不解析 .cmd）
- 分类标签：#工具链 #闸门 #Windows
- 现象：`feature_gate.py --feature F1.5` 报"命令未找到: npm（未安装或不在 PATH）"，但终端里 `npm` 正常。
- 复现步骤：在 Windows 执行 `python .agent/scripts/feature_gate.py --feature F1.5`。
- 根因：`subprocess.run(["npm", ...])` 在 Windows 走 CreateProcess，只在无扩展名时补 `.exe`，不会补 `.cmd`；npm 实际是 `npm.cmd`。
- 解决：`run_command` 中先用 `shutil.which(cmd[0])` 解析绝对路径再执行；**不改变任何判定标准**，只修复可执行文件解析。
- 是否上升为约束：否（属于闸门执行器的平台兼容修复）。
- 关联需求：FR-11；阶段 P1。

### [2026-12-03] F0.2 闸门 S2 必然失败：模块有声明但没有测试文件
- 分类标签：#闸门 #清单定义 #测试
- 现象：`feature_gate.py --feature F0.2` 在 S2 直接 FAIL："1 个模块但未声明测试文件"。
- 复现步骤：F0.2 的 `modules=["ai-service/app/embedding"]`、`test_files=[]`，S2 规则为 `mods and not tests → FAIL`。
- 根因：P0 的 F0.2 只写了 smoke 脚本，未把 `embedding` 模块的单测纳入清单；而 `unit-test.md` 2.2 本就要求 `ai-service/app/embedding` 必须有 `tests/test_embedding.py`。
- 解决：补 `ai-service/tests/test_embedding.py`（维度/归一化/确定性/分批/空输入），并在 features.json 的 F0.2 `test_files` 中声明该文件。**不是降低标准，是把漏掉的必写测试补上**。
- 是否上升为约束：否（现有 `unit-test.md` 已明确要求）。
- 关联需求：FR-03/FR-05；AC-03；阶段 P0。

### [2026-12-03] MinIO 镜像不可获取，Milvus standalone 起不来
- 分类标签：#向量库 #环境 #降级
- 现象：`docker compose up milvus` 失败；`docker pull minio/minio:*` 返回 `pull access denied`，`quay.io/minio/minio` 返回 401 UNAUTHORIZED。
- 复现步骤：`docker pull minio/minio:latest` → denied；`docker pull quay.io/minio/minio:latest` → 401。
- 根因：MinIO 官方已从 Docker Hub 下架镜像仓库，本机网络访问 quay.io 匿名拉取被拒；Milvus 2.4 standalone 强依赖 etcd + MinIO（S3）。
- 解决：`deploy/docker-compose.yml` 的 `minio` 服务改用 **SeaweedFS S3 网关**（`chrislusf/seaweedfs`，只依赖 S3 协议），Milvus 实测 `healthy`，F0.2 在真实 Milvus 上跑通（backend=milvus、count=3、top1 3/3、embedding_model/dim 从 collection 读回）；同时 ai-service 保留 `VECTOR_BACKEND=auto|milvus|local`，Milvus 不可达时退本地索引并在 `healthz` 与检索响应中显式标 `degraded=true`。
- 是否上升为约束：是 —— 已在 `backend/python-service.md` §12 补充"向量后端可降级但必须显式标记，禁止静默回退"。
- 关联需求：FR-04、FR-06；AC-03/04；阶段 P0/P2。

### [2026-12-03] 管理端三个知识库列表串库：客服库显示 23 条 handbook + work 分类

- 分类标签：#前端 #路由 #验收
- 现象：从「员工手册/工作资料」切到「客服知识库」，列表仍是上一个库的数据，左侧分类变成 work 的（报告/项目文档/会议纪要），条目数每次切换都在变（2 / 23 交替）。
- 根因：`/kb/:kbType` 复用同一个 `KbList` 组件实例，`onMounted` 不再触发；`router-view` 也未按路径重建。
- 定位证据：后端 `GET /kb/documents?kb_type=service` 恒为 2 条、`GET /kb/categories?kb_type=service` 恒为 4 个，过滤本身正确。
- 修复：`Layout.vue` 的 `router-view` 加 `:key="$route.fullPath"`；`KbList` 增加 `watch(() => props.kbType)` 重置筛选并重拉分类与列表。
- 是否上升为约束：是——**列表页必须对路由参数变化重新取数**（已并入 constraints.md §UI 第 6 条）。

### [2026-12-03] F6.4 坐席工作台落点调整：独立 web-agent → 管理端内页

- 分类标签：#计划变更 #前端 #P6
- 原计划：新建第四个前端产物 `web-agent`（独立端口与构建）。
- 实际：落在 `web-admin` 的 `/agent` 内页（`views/agent/AgentConsole.vue`）。
- 理由：坐席与管理员目前是同一账号体系（都需 admin），独立项目会重复登录、布局与部署流水线；内页复用现有鉴权与菜单，少一个容器与一套构建脚本。
- 影响：FR-25 / AC-15、AC-17 不变；`features.json` F6.4 的 modules/test_files/commands 已同步为 `web-admin`；dev-plan「四端」表述改为「三前端 + 管理端内页」。
- 是否上升为约束：否（工程实现选择，不影响需求口径）。

### [2026-12-04] 账号分表 + 客服中心独立页 + 统一演示密码

- 分类标签：#计划变更 #数据结构 #前端 #P6 #用户走查
- 触发：用户指出 sys_user 里测试账号太多、密码密文看不懂、客户与员工混装一表、客服中心应与员工手册分页面。
- 处理：① 统一四个演示账号密码为 `123456` 并删除批量测试账号及其孤儿会话；② 新建 `sys_staff` / `sys_customer`，`sys_user` 收窄为 admin/editor，认证层按三表查找、注册写客户表、队列 JOIN 改双表；③ H5 新增 `/service/login` 与 `/service` 独立客服中心，客服中心部门员工可兼坐席，普通员工/客户访问 `/agent/*` 返回 403；④ 客服账号仍可从 `/staff/login` 登录员工手册。
- 影响：FR-22~26 / AC-14~17 口径不变；新增约束见 `constraints.md §账号分表与客服中心铁律`；DDL 见 `deploy/sql/schema.sql` 2.1/2.2；迁移脚本 `scripts/migrate_accounts.py`。
- 是否上升为约束：是（账号归属与客服中心入口）。

### [2026-12-04] 用户走查 5：管理端工作台下线、显式转人工、提示区美化

- 分类标签：#计划变更 #缺陷 #前端 #P6 #用户走查
- ① 管理端 `/admin/agent`「客服工作台」删除：客服中心已独立为 H5 `/service`，管理端再放一套工作台属于重复入口。影响：F6.4 落点由 `web-admin` 改为 `web-h5`，闸门 `test_files/files/commands` 同步（断言不变）。备选：保留只读入口 / 保留死代码不挂菜单——均被"管理端就不需要"否决。
- ② 缺陷：用户发「我转接到人工客服」，机器人仍检索并回复《发票开具》《你好》等资料与引用。根因：只有"未命中阈值"会触发转人工，显式转人工意图未识别。修复：新增 `IsExplicitHandoff`，命中后跳过检索与生成，直接 `Request(user_request, priority=2)`；"如何联系人工客服？"等咨询类问句仍走知识库。
- ③ 缺陷：`/service` 关闭会话后出现大块黄色提示区。根因：`service__body` 为 grid 且未设 `align-content`，行被拉伸；notice 常驻且面积过大。修复：改 2.6s 自动消失的轻量 toast，并加 `align-content: start`。
- 是否上升为约束：是（"管理端不提供坐席工作台"、"显式要求人工时机器人不得作答"）。

### [2026-12-04] 用户走查 6：四端原型图对齐实现 + 需求/计划文档同步

- 分类标签：#计划变更 #文档 #原型 #用户走查
- 1) 原型图按当前代码重做：新增 `docs/prototype/service-center.html`（客服中心独立登录页 + 坐席工作台，含优先级/排位/接入/回复/结束小结/轻提示）；`assistant-prototype.html` 补显式转人工演示与客服中心导航；`assistant-admin.html`、`handbook-prototype.html` 补客服中心入口并将演示身份对齐 seed_accounts（信息技术部）；删除已下线的 `agent-console.html` 与其 5 张旧截图。
- 2) 需求分析文档 docx：FR-25 坐席工作台落点改为「H5 客服中心独立页面（/service），管理端不提供」；智能客服条目补「显式要求转人工直接入队、机器人不作答不返回资料」与账号三表/统一密码口径。
- 3) 项目开发计划 v2 docx：原型图口径三端→四端；P6 任务「坐席工作台前端」改 H5 独立页；表清单 sys_user 改内部账号、sys_staff/sys_customer 分表、agent_seat 取消（排队只记 chat_assign）；索引说明改 username 三表各自唯一；P6 变更说明追加 2026-12-04 走查修订记录。
- 是否上升为约束：沿用走查 5 已立的「客服中心与转人工补充铁律」，无新增。
