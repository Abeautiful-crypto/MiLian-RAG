#!/usr/bin/env python3
"""把 P6 四个功能点标记为已通过并追加阶段小结。"""

from __future__ import annotations

from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PATH = ROOT / ".agent" / "workflow" / "progress.md"

text = PATH.read_text(encoding="utf-8")
pairs = [
    ("| P6 | F6.3 坐席端接口 | unit | 未开始 | — | — | P6 |", "| P6 | F6.3 坐席端接口 | unit | 已通过 | gate-records/F6.3.json | 2026-12-03 | P6 |"),
    ("| P6 | F6.4 坐席工作台前端 | unit | 未开始 | — | — | P6 |", "| P6 | F6.4 坐席工作台前端 | unit | 已通过 | gate-records/F6.4.json | 2026-12-03 | P6 |"),
    ("| P6 | F6.5 用户侧转人工体验 | unit | 未开始 | — | — | P6 |", "| P6 | F6.5 用户侧转人工体验 | unit | 已通过 | gate-records/F6.5.json | 2026-12-03 | P6 |"),
    ("| P6 | F6.6 转人工回归与验收 | stage | 未开始 | — | — | P6 |", "| P6 | F6.6 转人工回归与验收 | stage | 已通过 | gate-records/F6.6.json | 2026-12-03 | P6 |"),
]
for old, new in pairs:
    if old in text:
        text = text.replace(old, new)
    else:
        print("未命中（可能已更新）:", old[:24])

text += """
## P6 阶段小结（2026-12-03）

- 出口标志：① 未登录提问 401、登录后会话归属本人 ② 机器人未命中自动转人工（bot → agent_waiting）③ 坐席接入（→ agent_chatting）回复，用户 3s 内可见 ④ 结束当轮（→ bot）后用户再问仍先由机器人作答 ⑤ P0–P5 闸门全绿
- 完成功能点：F6.1–F6.6
- 关键实现：`service/handoff.go` 状态机（迁移表 + 幂等 + 排位）、`handler/agent.go` 6 个坐席接口、`ChatService` 在 waiting/chatting 时停答、H5 轮询坐席消息、管理端「客服工作台」内页
- 决策记录：F6.4 原计划独立 `web-agent` 项目，实际落在管理端内页（少一个部署产物、复用登录与布局），已记 issue-log
- 遗留：坐席角色暂复用 admin；坐席状态（在线/忙碌/离线）与超时升级未做，列入二期
"""

PATH.write_text(text, encoding="utf-8")
print("progress updated")
