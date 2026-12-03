#!/usr/bin/env python3
"""把 F6.4 从独立 web-agent 项目改为管理端内页（少一个部署产物，复用登录与布局）。"""

from __future__ import annotations

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PATH = ROOT / ".agent" / "workflow" / "features.json"

data = json.loads(PATH.read_text(encoding="utf-8"))
for feature in data["features"]:
    if feature["id"] != "F6.4":
        continue
    feature["title"] = "坐席工作台（管理端内页，按原型落地）"
    feature["rule_ref"] = "需求 FR-25 / AC-15、AC-17；原型 docs/prototype/agent-console.html"
    feature["modules"] = ["web-admin/src"]
    feature["test_files"] = ["web-admin/src/utils/agent.test.ts"]
    feature["files"] = ["web-admin/src/views/agent/AgentConsole.vue"]
    feature["assertions"] = [
        "待接入队列按优先级与等待时长排序，3s 刷新",
        "点击接入后会话进入 agent_chatting，对话区可见历史消息",
        "坐席回复写入 chat_message(role=agent)，用户侧轮询可见",
        "结束当轮必须先填小结，结束后状态回 bot（用户再问仍先由机器人作答）",
        "所有按钮都有真实接口，无占位数据（constraints.md §UI）",
    ]
    feature["commands"] = [
        {"name": "vitest", "cwd": "web-admin", "cmd": ["npm", "run", "test", "--", "--run"]},
        {"name": "build", "cwd": "web-admin", "cmd": ["npm", "run", "build"]},
    ]
    print("patched F6.4")

PATH.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print("saved features.json")
