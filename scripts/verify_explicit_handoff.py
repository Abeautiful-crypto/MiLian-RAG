#!/usr/bin/env python3
"""用户走查 5 端到端验证：显式要求人工 → 直接入队；咨询类问句仍走知识库。

同时清理本脚本产生的会话/排队记录，保持演示环境干净。
"""

from __future__ import annotations

import json
import subprocess
import sys

import httpx

API = "http://127.0.0.1:8080/api/v1"
MYSQL = ["docker", "exec", "milian-mysql", "mysql", "--default-character-set=utf8mb4",
         "-uroot", "-pmilian_root", "-N", "-B", "-e"]


def mysql(sql: str) -> str:
    result = subprocess.run(MYSQL + [sql], capture_output=True, text=True,
                            encoding="utf-8", errors="replace")
    return result.stdout.strip()


def ask(question: str, headers: dict) -> tuple[str, dict]:
    answer, info = "", {"frames": [], "refs": {}}
    with httpx.stream("POST", f"{API}/chat/stream", json={"app_type": "customer", "question": question},
                      headers=headers, timeout=60) as resp:
        resp.raise_for_status()
        for line in resp.iter_lines():
            if not line.startswith("data:"):
                continue
            raw = line[5:].strip()
            if raw == "[DONE]":
                break
            frame = json.loads(raw)
            info["frames"].append(frame.get("type"))
            if frame.get("type") == "delta":
                answer += frame.get("delta", "")
            if frame.get("type") == "refs":
                info["refs"] = frame
    return answer, info


def count_user_request() -> int:
    value = mysql("USE milian_rag; SELECT COUNT(*) FROM chat_assign WHERE reason='user_request';")
    return int(value or 0)


def cleanup(session_keys: list[str]) -> None:
    keys = ",".join(f"'{key}'" for key in session_keys if key)
    if not keys:
        return
    mysql(
        "USE milian_rag; "
        f"DELETE FROM chat_assign WHERE session_id IN (SELECT id FROM (SELECT id FROM chat_session WHERE session_key IN ({keys})) t); "
        f"DELETE FROM chat_message WHERE session_id IN (SELECT id FROM (SELECT id FROM chat_session WHERE session_key IN ({keys})) t); "
        f"DELETE FROM chat_session WHERE session_key IN ({keys});"
    )


def main() -> int:
    failures: list[str] = []
    login = httpx.post(f"{API}/auth/login", json={"username": "userdemo", "password": "123456"}, timeout=15)
    if login.status_code != 200 or login.json().get("code") != 0:
        print("演示客户登录失败（先跑 scripts/seed_accounts.py）")
        return 1
    headers = {"Authorization": f"Bearer {login.json()['data']['token']}", "X-App-Type": "customer"}
    before = count_user_request()
    session_keys: list[str] = []

    # 1. 显式要求接入人工：不得返回知识库资料与引用
    answer, info = ask("我转接到人工客服", headers)
    refs = info["refs"]
    session_keys.append(str(refs.get("session_id") or ""))
    print("[1] 显式转人工 →", answer[:60])
    print("    status:", refs.get("session_status"), "recall:", refs.get("recall_count"),
          "handoff:", bool(refs.get("handoff")))
    for forbidden in ("根据资料", "参考来源", "《", "本回答基于"):
        if forbidden in answer:
            failures.append(f"显式转人工仍返回知识库内容（含 {forbidden}）")
    if "人工" not in answer or "排在第" not in answer:
        failures.append("应给出含排位的转人工提示")
    if refs.get("session_status") != "agent_waiting":
        failures.append(f"会话应为 agent_waiting，实际 {refs.get('session_status')}")
    if refs.get("recall_count") not in (0, None):
        failures.append(f"不应发生检索，recall_count={refs.get('recall_count')}")
    if not refs.get("handoff") or "handoff" not in info["frames"]:
        failures.append("应输出 handoff 排队票据")
    after_explicit = count_user_request()
    if after_explicit != before + 1:
        failures.append(f"应新增 1 条 user_request 排队记录，实际 {before} → {after_explicit}")
    priority = mysql(
        "USE milian_rag; SELECT priority FROM chat_assign WHERE reason='user_request' ORDER BY id DESC LIMIT 1;"
    )
    if priority != "2":
        failures.append(f"用户主动请求应优先级 2，实际 {priority}")

    # 2. 咨询类问句：仍由知识库作答，不误转人工
    answer2, info2 = ask("如何联系人工客服？", headers)
    session_keys.append(str(info2["refs"].get("session_id") or ""))
    print("[2] 咨询类 →", answer2[:60])
    print("    status:", info2["refs"].get("session_status"), "recall:", info2["refs"].get("recall_count"))
    if count_user_request() != after_explicit:
        failures.append("咨询类问句被误判为显式转人工")
    if info2["refs"].get("recall_count") in (0, None):
        failures.append("咨询类问句应走知识库检索")

    cleanup(session_keys)
    print("\n已清理本次验证产生的会话与排队记录")
    if failures:
        print("FAIL:")
        for item in failures:
            print(" -", item)
        return 1
    print("PASS: 显式要求人工直接入队（不返回资料），咨询类仍走知识库")
    return 0


if __name__ == "__main__":
    sys.exit(main())
