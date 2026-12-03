# 08 · 前端代码规范

> 当写页面、写组件、改交互、处理数据时遵循本文件。视觉见 `frontend/ui-style.md`，权限见 `frontend/permission.md`，接口契约见 `backend/constraints.md`。

## 1. 技术栈与目录

| 端 | 技术 | 基准 |
|---|---|---|
| 管理端 `web-admin/` | Vue 3.4 + TS 5.4 + Vite 5.2 + Element Plus 2.7 + Pinia 2.1 + Vue Router 4.3 + ECharts 5.5 | 1440 宽 |
| 客服 H5 `web-h5/`（customer 入口） | Vue 3 + Vant 4.9 + postcss-px-to-viewport | 390 宽 |
| 员工手册 H5 `web-h5/`（staff 入口） | 同上 | 390 宽 |

```
src/
├── api/            # 接口封装：统一错误处理、Token 注入、401 跳登录
├── components/     # 纯展示组件（不发起写请求）
├── features/       # 按端分模块：admin/{kb,task,audit,retrieval-test}、h5/{chat,handbook}
├── stores/         # Pinia：登录态、知识库筛选、任务轮询
├── utils/          # sse.ts / refs.ts / format.ts（纯函数，必须有单测）
├── styles/         # 设计变量（见 ui-style.md）
└── router/         # 路由 + 守卫（见 permission.md）
```

- 两个 H5 入口共用一套组件，靠 `app_type`（`customer` / `staff`）区分行为，**不复制两份代码**。
- 管理端与 H5 不共享构建产物，各自独立 `vite.config.ts`。

## 2. 命名规范

- 变量/函数 `camelCase`；组件 `PascalCase`；页面文件 `kebab-case`（`kb-document-list.vue`）。
- 枚举值用常量，禁止魔法字符串：`KB_TYPE.SERVICE` 而非 `"service"` 散落。
- CSS 类：BEM 或 `kebab-case` + 模块前缀（`.kb-card__title`），禁止无前缀裸类名。
- 接口函数命名对齐后端语义：`fetchDocuments` / `createDocument` / `submitIngest` / `streamChat`。

## 3. 状态管理（单一真相源）

- 登录态、当前知识库 Tab、任务轮询句柄放 Pinia；**禁止**多个组件各拷一份再手动同步。
- 派生数据（如"待向量化条目数"）用 `computed`，不单独存。
- 任务轮询统一在 `stores/task.ts` 里管：同一 `taskId` 只允许一个定时器，组件卸载不销毁全局轮询（否则切页就断）。

## 4. SSE 消费（本项目最容易出错的地方）

```ts
// utils/sse.ts —— 必须是纯函数，可单测
export function parseSSE(buffer: string): { events: SSEEvent[]; rest: string }
```

| 要求 | 说明 |
|---|---|
| 用 `fetch` + `ReadableStream` | 不用 `EventSource`（它不支持 POST 与自定义 Header） |
| 半包处理 | 按 `\n\n` 切分，最后不完整的一段留在 `rest` 拼下次，**不许丢弃** |
| 帧格式 | `data: {"delta":"..."}` / `data: {"refs":[...]}` / `data: [DONE]` / `data: {"error":"..."}` |
| 中断 | 提供"停止生成"按钮，调 `AbortController.abort()`；已输出内容保留 |
| 首字 | 3s 内无首字显示"正在检索…"，10s 无响应提示重试（不许无限转圈） |
| 重试 | 失败可重试一次，重试时清空本次未完成的增量 |

> 禁止把整个响应 `await res.text()` 再渲染——那就等于放弃了流式（P5 坑）。

## 5. 安全渲染（LLM 输出必须当不可信内容）

| 要求 | 说明 |
|---|---|
| **禁止 `v-html` 渲染模型输出** | LLM 输出可能含 HTML/脚本，必须按纯文本渲染（`{{ }}` 或 `textContent`） |
| 若需 Markdown | 用 `marked` + `DOMPurify` 双重处理，且白名单只留 `p/ul/ol/li/strong/em/code` |
| 引用角标 | 用自定义组件渲染 `[1]`，点击传 `chunk_id` 打开抽屉，**不拼 HTML 字符串** |
| Token | 存 `sessionStorage`（非 `localStorage`），刷新即需重登；登出即清 |
| 敏感配置 | `baseURL` 走 `import.meta.env`，禁止硬编码内网地址 |

## 6. 请求层

- Axios 实例统一：`baseURL`、超时（普通 15s，SSE 单独 120s）、`request_id` 透传、401 → 清 Token + 跳登录、403 → 统一"无权访问"提示（**不显示资源名**）。
- 错误提示统一走 toast（Element Plus `ElMessage` / Vant `showToast`），禁止 `alert`。
- 所有写操作按钮在请求中 `loading` + 禁用，防重复提交（对应后端任务幂等）。

## 7. 禁止项（违反即打回）

- 禁止 `v-html` 直接渲染模型输出或用户输入。
- 禁止前端做权限判断后就不管后端（前端隐藏只是体验，后端必须独立校验）。
- 禁止把 `kb_type` / `scope` 当"权限参数"传给后端并期望它生效（后端会忽略，客服端尤其如此）。
- 禁止在组件里直接 `axios.get('/api/...')` 绕过 `api/` 层。
- 禁止把轮询间隔设 <1s（打爆后端）；任务轮询 2s 起步，指数退避到 10s。
- 禁止一个 commit 混多个不相关页面的改动。
