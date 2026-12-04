---
name: rag-dev-rules
description: 米连科技 RAG 企业知识库的 AI 开发约束（按 general/backend/frontend/workflow 分文件夹存放）。当进行本项目开发、写 Go/Python 代码、改切片与检索、调权限、加测试、提测、提交时加载，约束技术栈、后端铁律、三级权限、验收标准、开发计划、逐功能点闸门与单测要求。触发词：开发 / 实现 / 写代码 / 加接口 / 切片 / 检索 / RAG / 权限 / 越权 / 向量化 / 提测 / 提交 / 排期 / 阶段。
---

# 米连 RAG 企业知识库 · AI 开发约束（加载入口）

本 Skill 封装本项目的 AI 辅助开发约束。**任何一次写代码 / 加测试 / 提交前，先读 `.agent/README.md`（总索引），再按本次改动类型跳到对应文件夹下的文件。**

## 加载顺序（每次任务开始前）

1. **`.agent/README.md`** —— 总索引，确认本次改动属于 general / backend / frontend / workflow。
2. **`.agent/general/principles.md`** —— 总纲：需求是唯一裁判、权限在入口、可溯源底线、计划是契约、问题沉淀机制。
3. **`.agent/general/dev-plan.md`** —— **开发计划约束**：6 阶段进入/出口、四向追溯、每周检查点、范围冻结、超期先砍范围、变更流程。
4. **`.agent/general/feature-gate.md`** —— 逐功能点闸门（S1–S8），PASS 才能推进。
5. 专项文件：
   - 写 Go → `backend/constraints.md`（14 条铁律）+ `backend/tech-stack.md`（版本锁定 / Collection / 换模型流程）
   - 写 ai-service → `backend/python-service.md`（Chunk 契约、切片、重排降级、Celery 幂等）
   - 写前端 → `frontend/code-style.md` + `frontend/ui-style.md` + `frontend/permission.md`
   - 取任务 → `workflow/feature-points.md`
   - 提交前 → `general/acceptance.md` + `general/git-convention.md`
6. 遇到任何 bug / 竞态 / 歧义：**先写 `.agent/general/issue-log.md` 再动手修**。

## 三条不可退让（本项目的立身之本）

| 不可退让 | 判定 |
|---|---|
| **三级权限隔离** | 客户身份 100 条越权问句命中内部内容 = 0，否则阻断发布 |
| **引用可溯源** | 每个回答带 `refs`，能点回切片原文；空 refs 必须走"未检索到" |
| **端到端可演示** | 干净环境 `docker compose up` 后 10 分钟内跑通全链路 |

## 执行纪律

1. 确认本次改动对应**哪个功能点 / 哪条 FR / 哪个阶段**；`features.json` 里没有就不做。
2. 确认本阶段**出口标志**还差哪条；没达成不许开下一阶段。
3. 写代码 → 立刻跑 `python .agent/scripts/feature_gate.py --feature <ID>` → `PASS` 后更新 `progress.md` → 按 `git-convention.md` 提交。
4. `FAIL` → 先写 `issue-log.md`，只修本点问题，原功能点重跑闸门，禁止带病前进。
5. 超期 +0.5 人日 → 记 issue-log，按 `dev-plan.md §6` 先砍范围（红线不可砍）。

> 需求锚点：`docs/米连科技RAG企业知识库_需求分析文档.docx`（FR-01~21）
> 计划锚点：`docs/米连科技RAG企业知识库_项目开发计划_v2.docx`（8 周 / 40 人日 / 6 阶段 / 33 任务；旧版已删除，.bak 备份保留）
> 原型锚点：`docs/prototype/`（智能客服 H5 / 员工手册 H5 / 客服中心 H5 独立页 / 管理端，390px）
