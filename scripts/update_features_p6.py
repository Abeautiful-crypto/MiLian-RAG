#!/usr/bin/env python3
"""把 P6（人工客服接入）功能点写入 .agent/workflow/features.json（幂等）。"""

from __future__ import annotations

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FEATURES = ROOT / ".agent" / "workflow" / "features.json"

NEW = [
    {
        "id": "F6.1",
        "stage": 6,
        "type": "unit",
        "title": "客服端账号与会话归属（登录/注册）",
        "rule_ref": "需求 FR-26 / AC-14，dev-plan P6 出口①",
        "wbs": ["T34"],
        "fr": ["FR-26"],
        "ac": ["AC-14"],
        "modules": ["api-go/internal/service", "api-go/internal/handler"],
        "test_files": ["api-go/internal/handler/auth_handler_test.go"],
        "files": ["web-h5/src/views/CustomerLogin.vue"],
        "requires": [],
        "assertions": [
            "客户可注册（role=customer）并用同一账号登录，密码 bcrypt 入库",
            "未登录调用 /chat/stream 返回 401，不允许匿名提问",
            "会话 chat_session.user_id 绑定登录用户，同一用户重复提问复用同一会话",
            "坐席可见用户昵称/手机号脱敏/历史会话数（不返回密码等敏感字段）",
        ],
        "commands": [
            {"name": "go auth", "cwd": "api-go", "cmd": ["go", "test", "-count=1", "-run", "TestRegister|TestLogin|TestCustomerSession", "./internal/handler/..."]}
        ],
    },
    {
        "id": "F6.2",
        "stage": 6,
        "type": "unit",
        "title": "转人工状态机与「机器人优先」回落",
        "rule_ref": "需求 FR-22~24、BR-09~12 / AC-15、AC-16，dev-plan P6 出口②",
        "wbs": ["T35"],
        "fr": ["FR-22", "FR-23", "FR-24"],
        "ac": ["AC-15", "AC-16"],
        "modules": ["api-go/internal/service"],
        "test_files": ["api-go/internal/service/handoff_test.go"],
        "files": ["api-go/internal/service/handoff.go"],
        "requires": ["F6.1"],
        "assertions": [
            "机器人未命中（recall=0 或相关度低于阈值）时自动转人工：bot → agent_waiting",
            "同一会话重复转人工幂等，返回既有排队号，不产生第二条分配",
            "agent_chatting 期间机器人停答：新消息只落库并推送给坐席，不调用 LLM",
            "坐席结束当轮后状态回 bot，用户再问仍先走机器人；仍未命中可再次转人工",
            "非法迁移（如 agent_waiting → closed 直接由机器人关闭）返回 409",
        ],
        "commands": [
            {"name": "go handoff", "cwd": "api-go", "cmd": ["go", "test", "-race", "-count=1", "-run", "TestHandoff", "./internal/service/..."]}
        ],
    },
    {
        "id": "F6.3",
        "stage": 6,
        "type": "unit",
        "title": "坐席端接口：队列/接入/回复/转接/结束",
        "rule_ref": "需求 FR-25 / AC-15、AC-17，dev-plan P6 出口③",
        "wbs": ["T36"],
        "fr": ["FR-25"],
        "ac": ["AC-15", "AC-17"],
        "modules": ["api-go/internal/handler", "api-go/internal/service"],
        "test_files": ["api-go/internal/handler/agent_handler_test.go"],
        "files": ["api-go/internal/handler/agent.go"],
        "requires": ["F6.2"],
        "assertions": [
            "待接入队列按「优先级 → 等待时长」排序，只返回未接入会话",
            "接入：agent_waiting → agent_chatting，同一会话不能被两个坐席接入（409）",
            "坐席回复写入 chat_message（role=agent），用户侧轮询/SSE 可实时拿到",
            "结束当轮写小结并把状态回 bot；关闭会话置 closed 并记录标注（已解决/知识空白）",
            "非本人接入的会话，坐席读取/回复一律 403（不泄露存在性）",
        ],
        "commands": [
            {"name": "go agent", "cwd": "api-go", "cmd": ["go", "test", "-count=1", "-run", "TestAgent", "./internal/handler/..."]}
        ],
    },
    {
        "id": "F6.4",
        "stage": 6,
        "type": "unit",
        "title": "坐席工作台前端（按原型 5 屏）",
        "rule_ref": "需求 FR-25，dev-plan P6 出口④；原型 docs/prototype/agent-console.html",
        "wbs": ["T37"],
        "fr": ["FR-25"],
        "ac": ["AC-15", "AC-17"],
        "modules": ["web-agent/src"],
        "test_files": ["web-agent/src/utils/queue.test.ts"],
        "files": ["web-agent/src/views/Console.vue"],
        "requires": ["F6.3"],
        "assertions": [
            "工作台三栏：会话队列 / 对话区 / 客户信息 + AI 建议；状态与排队信息来自接口",
            "坐席状态（在线/忙碌/离线）可切换，离线时不再分配新会话",
            "结束会话必须填写或生成小结，未填不允许提交",
            "所有按钮都有真实动作，无占位假数据（constraints.md §UI）",
        ],
        "commands": [
            {"name": "vitest", "cwd": "web-agent", "cmd": ["npm", "run", "test", "--", "--run"]},
            {"name": "build", "cwd": "web-agent", "cmd": ["npm", "run", "build"]},
        ],
    },
    {
        "id": "F6.5",
        "stage": 6,
        "type": "unit",
        "title": "用户侧转人工体验（排队 / 接入 / 回到机器人）",
        "rule_ref": "需求 FR-22~24 / AC-15、AC-16，dev-plan P6 出口④",
        "wbs": ["T38"],
        "fr": ["FR-22", "FR-23", "FR-24"],
        "ac": ["AC-15", "AC-16"],
        "modules": ["web-h5/src"],
        "test_files": ["web-h5/src/utils/handoff.test.ts"],
        "files": ["web-h5/src/components/ChatPanel.vue"],
        "requires": ["F6.2"],
        "assertions": [
            "机器人未命中时展示「已转人工 + 当前排位」，不额外弹矛盾文案",
            "坐席回复以「人工客服」身份渲染，与机器人消息视觉可区分",
            "坐席结束当轮后可继续提问，且首条仍由机器人回答",
            "用户主动点「转人工」时同一会话不重复排队",
        ],
        "commands": [
            {"name": "vitest", "cwd": "web-h5", "cmd": ["npm", "run", "test", "--", "--run"]},
            {"name": "build", "cwd": "web-h5", "cmd": ["npm", "run", "build"]},
        ],
    },
    {
        "id": "F6.6",
        "stage": 6,
        "type": "stage",
        "title": "转人工回归与验收（AC-14~17）",
        "rule_ref": "dev-plan P6 出口⑤，需求 AC-14~AC-17",
        "wbs": ["T39"],
        "fr": ["FR-22", "FR-23", "FR-24", "FR-25", "FR-26"],
        "ac": ["AC-14", "AC-15", "AC-16", "AC-17"],
        "modules": ["api-go", "ai-service", "web-h5", "web-agent"],
        "test_files": ["scripts/smoke_handoff.py"],
        "files": ["scripts/smoke_handoff.py"],
        "requires": ["F6.1", "F6.2", "F6.3", "F6.4", "F6.5"],
        "assertions": [
            "未登录提问 401；登录后可提问且会话归属本人",
            "机器人未命中自动转人工，坐席接入后回复，用户侧可见",
            "坐席结束当轮后用户再问，仍由机器人先答",
            "P0~P5 闸门全绿，越权红线（100 条越权问句零命中）不回退",
        ],
        "commands": [
            {"name": "go all", "cwd": "api-go", "cmd": ["go", "test", "-race", "-count=1", "./internal/..."]},
            {"name": "pytest", "cwd": "ai-service", "cmd": ["python", "-m", "pytest", "-q"]},
            {"name": "h5 build", "cwd": "web-h5", "cmd": ["npm", "run", "build"]},
            {"name": "agent build", "cwd": "web-agent", "cmd": ["npm", "run", "build"]}
        ],
    },
]


def main() -> None:
    data = json.loads(FEATURES.read_text(encoding="utf-8"))
    existing = {item["id"] for item in data["features"]}
    added = 0
    for item in NEW:
        if item["id"] not in existing:
            data["features"].append(item)
            added += 1
    data["plan_baseline"] = {
        "weeks": 9,
        "person_days": 45,
        "stages": 7,
        "wbs_tasks": 39,
        "fr": 26,
        "ac": 17,
        "gates": 7,
    }
    FEATURES.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"features total={len(data['features'])}, added={added}")


if __name__ == "__main__":
    main()
