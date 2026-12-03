# 02 · 逐功能点测试闸门

> **定位**：把 `principles.md` 的"闭环优先"与 `dev-plan.md` 的"出口不达标不推进"落成**可检查、留证据、卡进度**的硬闸门。
> **触发**：任何一次功能开发、改接口、改切片/检索/权限逻辑、修 bug。
> **配套**：`workflow/features.json`（功能点清单）、`scripts/feature_gate.py`（执行器）、`workflow/progress.md`（进度）、`general/unit-test.md`（单测要求）。

## 1. 一句话规则

**AI 开发完一个功能点后，必须立刻测试这个功能点；测试结果 `PASS` 之前，禁止进入下一功能点、禁止开下一阶段。**

这不是"最后统一跑一遍测试"，而是**每个功能点各自跑一次闸门**，且结果落盘留证。

## 2. 功能点状态机

| 状态 | 含义 | 允许的动作 |
|---|---|---|
| `未开始` | 清单中待开发 | 取该点（须前置全部 `已通过`） |
| `开发中` | 正在写实现与单测 | 只允许改本功能点涉及的模块 |
| `待验证` | 代码写完，尚未跑闸门 | **只能跑闸门**，不得开新功能点 |
| `闸门失败` | 测试未通过 | 写 `issue-log` → 修复 → 回到 `待验证` |
| `已通过` | 闸门 `PASS` 且证据落盘 | 更新 `progress.md`、提交，然后才能取下一个 |

合法迁移只有：`未开始 → 开发中 → 待验证 → (闸门失败 → 待验证)* → 已通过`。
**禁止** `待验证 → 开发中(下一个)`、`闸门失败 → 已通过`、`未开始 → 已通过`。

## 3. 闸门检查项（缺一即 FAIL）

| # | 检查项 | 判定方式 |
|---|---|---|
| **S1** | 前置功能点全部 `已通过` | 读 `workflow/gate-records/<前置ID>.json` 的 `result == "PASS"` |
| **S2** | 本功能点涉及的**每个模块都有测试** | `test_files` 声明文件存在且非空（Go `*_test.go` / Python `test_*.py` / 前端 `*.test.ts`） |
| **S3** | 该功能点的专项测试存在 | `features.json` 的 `test_files` 逐个存在 |
| **S4** | 格式与静态检查 | `gofmt -l` 无输出、`go vet ./...` 退出 0、`ruff check` 退出 0 |
| **S5** | 功能点测试通过 | `go test -run '<正则>'` / `pytest -k '<表达式>'` 退出 0，且**至少命中 1 个测试**（"0 tests ran" 判 FAIL） |
| **S6** | 覆盖率不回退（阶段/交付点） | 核心模块 ≥60%（`acceptance.md` 门禁），新增代码不得拉低 |
| **S7** | 验收场景（阶段出口/交付点） | `acceptance.md` 对应 AC 断言通过，需服务已启动 |
| **S8** | 证据落盘 | 写 `workflow/gate-records/<ID>.json`：时间、功能点、命令、退出码、输出摘要 |

> `type: "unit"` 执行 S1–S5、S8；`type: "stage"`（阶段出口）额外执行 S6/S7；`type: "doc"`（P0 设计类）执行 S1、S3（文件存在）、S8。

## 4. 证据格式（脚本生成，AI 不得手改）

```json
{
  "feature": "F2.3",
  "result": "PASS",
  "at": "2026-12-08T10:20:00+08:00",
  "stage": "P2",
  "checks": [
    {"name": "S1 requires", "ok": true, "detail": "F2.1 已通过"},
    {"name": "S4 go vet", "ok": true, "exit": 0},
    {"name": "S5 unit", "ok": true, "exit": 0, "tests_hit": 12}
  ],
  "notes": "四策略切片器，标题层级策略 section_path 非空断言通过"
}
```

**"已测过"只认这个文件**。口头说"我测过了""应该没问题"一律不算；`progress.md` 必须与证据一致。

## 5. 失败处理（强制顺序）

1. 闸门 `FAIL` → **立刻停止**，不碰下一个功能点的任何文件。
2. 按 `issue-log.md` 模板追加一条：现象、复现、根因、解决、是否上升为约束、关联 FR/AC/阶段。
3. 只修本功能点的问题；若修复暴露规则漏洞，同步补进 `backend/constraints.md` / `backend/python-service.md` / `frontend/*.md`。
4. **原功能点重跑闸门**，直到 `PASS`。禁止用"改断言""跳过依赖""注释测试""改阈值"换绿灯。
5. 回填 issue-log 的"解决"字段。

## 6. 明确禁止（违反即本次交付作废）

| 禁止行为 | 为什么 |
|---|---|
| 写完 3 个功能点再一起测 | 失败时无法定位是哪个改动引入 |
| 测试没过就说"已完成/已通过" | 违反"不伪造结果" |
| 用 `-run` 拼不存在的正则制造 "0 tests PASS" | 脚本已把 0 命中判 FAIL |
| 只跑 `go build` 当测试通过 | 编译 ≠ 功能正确 |
| 用 mock 数据证明权限已拦截，但没跑真实 100 条越权问句 | 权限是本项目 P0，必须真跑（AC-11） |
| 闸门失败期间顺手改别的模块 | 污染定位，扩大范围 |
| 改 `features.json` 的 `run`/`test_files` 来绕过失败 | 等同于改考题 |

## 7. 与其它文件的分工

| 文件 | 管什么 |
|---|---|
| `general/dev-plan.md` | 阶段级门禁：6 个阶段的出口标志、每周检查点、超期处置（计划层） |
| **本文件** | 功能点级门禁：状态机、S1–S8、证据、失败处理（执行层） |
| `general/unit-test.md` | 哪些模块必须有测试、必测不变量矩阵、覆盖率门槛 |
| `general/acceptance.md` | 提交前通用门槛 + AC-01~13 + 6 项质量门禁 |
| `scripts/feature_gate.py` | 把上述规则变成一条命令与一个退出码 |

> 三层关系：**阶段门禁（计划）→ 功能点闸门（本文件）→ 提交门槛（acceptance）**。上一层的出口由下一层的全绿构成。

## 8. 命令速查

```bash
python .agent/scripts/feature_gate.py --list              # 列出全部功能点与状态
python .agent/scripts/feature_gate.py --feature F2.3 --dry-run   # 预演将执行什么
python .agent/scripts/feature_gate.py --feature F2.3      # 跑闸门（必做）
python .agent/scripts/feature_gate.py --stage 2           # 跑整阶段（需该阶段全部单点已通过）
```

退出码：`0 = PASS`，`1 = FAIL`，`2 = 用法/环境错误`。**只有 0 才能推进。**
