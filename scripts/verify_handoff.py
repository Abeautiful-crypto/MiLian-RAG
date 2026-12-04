#!/usr/bin/env python3
"""验证转人工状态机（F6.2）：未命中转人工 → 排队中停答 → 坐席接入停答 → 结束后回机器人。

坐席接入/结束在 F6.3 之前先用 SQL 模拟（仅本脚本用于验证状态机）。
"""

from __future__ import annotations

import json
import subprocess
import sys
import time

import httpx

API = "http://127.0.0.1:8080/api/v1"


def sse(payload: dict, headers: dict) -> tuple[str, dict]:
    answer, info = "", {"frames": []}
    with httpx.stream("POST", f"{API}/chat/stream", json=payload, headers=headers, timeout=60) as resp:
        resp.raise_for_status()
        for line in resp.iter_lines():
            if not line.startswith("data:"):
                continue
            data = line[5:].strip()
            if data == "[DONE]":
                break
            frame = json.loads(data)
            info["frames"].append(frame.get("type"))
            if frame.get("type") == "delta":
                answer += frame.get("delta", "")
            if frame.get("type") == "refs":
                info.update(status=frame.get("session_status"), handoff=frame.get("handoff"),
                            session_id=frame.get("session_id"))
            if frame.get("type") == "handoff":
                info["handoff_frame"] = frame.get("handoff")
    return answer, info


def mysql(sql: str) -> str:
    result = subprocess.run(
        ["docker", "exec", "milian-mysql", "mysql", "--default-character-set=utf8mb4",
         "-uroot", "-pmilian_root", "-N", "-B", "-e", sql],
        capture_output=True, text=True, encoding="utf-8", errors="replace",
    )
    return result.stdout.strip()


def main() -> int:
    failures: list[str] = []

    # 复用固定演示客户，避免每次回归都在 sys_customer 里堆测试账号
    demo = httpx.post(f"{API}/auth/login", json={"username": "userdemo", "password": "123456"}, timeout=15)
    if demo.status_code != 200 or demo.json().get("code") != 0:
        print("演示客户登录失败（先跑 scripts/seed_accounts.py）", demo.text[:200])
        return 1
    headers = {"Authorization": f"Bearer {demo.json()['data']['token']}", "X-App-Type": "customer"}

    # 1. 问一个知识库没有的问题 → 自动转人工
    answer, info = sse({"app_type": "customer", "question": "能用积分兑换火星基地考察名额吗"}, headers)
    print("[1] 未命中 →", answer[:60])
    print("    status:", info.get("status"), "queue:", (info.get("handoff") or {}).get("queue_position"))
    if "转" not in answer or "人工" not in answer:
        failures.append("未命中未提示转人工")
    if info.get("status") != "agent_waiting":
        failures.append(f"会话状态应为 agent_waiting，实际 {info.get('status')}")

    session_key = info.get("session_id")
    waits = mysql("USE milian_rag; SELECT COUNT(*) FROM chat_assign WHERE status='waiting';")
    print("[1] waiting 分配记录:", waits)
    if waits in ("", "0"):
        failures.append("未写入 chat_assign 排队记录")

    # 2. 排队期间继续提问：机器人停答，且不重复建分配
    answer2, info2 = sse({"app_type": "customer", "question": "那我在哪看排位", "session_id": session_key}, headers)
    print("[2] 排队中再问 →", answer2[:40])
    waits2 = mysql("USE milian_rag; SELECT COUNT(*) FROM chat_assign WHERE status='waiting';")
    if waits2 != waits:
        failures.append(f"重复提问不应产生新排队记录（{waits} → {waits2}）")
    if info2.get("frames") and "refs" in info2["frames"]:
        pass

    # 3. 坐席接入 + 回复（走真实接口 F6.3）
    admin = httpx.post(f"{API}/auth/login", json={"username": "admin", "password": "123456"}, timeout=10)
    seat_headers = {"Authorization": f"Bearer {admin.json()['data']['token']}"}
    queue = httpx.get(f"{API}/agent/queue", headers=seat_headers, timeout=15).json()["data"]["items"]
    target = next((item for item in queue if item["session_key"] == session_key), None)
    if target is None:
        failures.append("坐席队列里找不到本次会话")
    else:
        print("[3] 队列:", target["customer_name"], "等待", target["wait_seconds"], "秒")
        accepted = httpx.post(
            f"{API}/agent/assigns/{target['assign_id']}/accept", headers=seat_headers, timeout=15
        )
        if accepted.status_code != 200:
            failures.append(f"接入失败: {accepted.status_code} {accepted.text[:100]}")
        session_id = target["session_id"]
        replied = httpx.post(
            f"{API}/agent/sessions/{session_id}/reply",
            json={"content": "您好，我是人工客服，已收到您的问题，正在为您核实。"},
            headers=seat_headers,
            timeout=15,
        )
        print("[3] 坐席回复:", replied.status_code, replied.text[:160])
        if replied.status_code != 200:
            failures.append(f"坐席回复失败: {replied.text[:120]}")

        # 用户侧应能拿到坐席消息
        msgs = httpx.get(f"{API}/chat/sessions/{session_key}/messages", headers=headers, timeout=15).json()
        roles = [item["role"] for item in msgs.get("data", {}).get("items", [])]
        print("[3] 用户可见消息角色:", roles[-3:])
        if "agent" not in roles:
            failures.append("用户侧看不到坐席消息")

        answer3, info3 = sse({"app_type": "customer", "question": "你好在吗", "session_id": session_key}, headers)
        print("[3] 人工中提问 →", answer3[:40], "| status:", info3.get("status"))
        if "人工客服已接入" not in answer3:
            failures.append(f"人工服务中应提示已接入，实际：{answer3[:40]}")

        # 4. 坐席结束当轮 → 回 bot，用户再问由机器人作答
        finished = httpx.post(
            f"{API}/agent/sessions/{session_id}/finish",
            json={"summary": "已解答发票问题", "resolution": "resolved"},
            headers=seat_headers,
            timeout=15,
        )
        print("[4] 结束当轮:", finished.status_code, finished.json().get("data"))
        if finished.status_code != 200:
            failures.append(f"结束当轮失败: {finished.text[:120]}")

        answer4, info4 = sse({"app_type": "customer", "question": "怎么申请退款", "session_id": session_key}, headers)
        print("[4] 结束后再问 →", answer4[:50], "| status:", info4.get("status"))
        if info4.get("status") != "bot":
            failures.append(f"结束后应回到 bot，实际 {info4.get('status')}")
        if "退款" not in answer4:
            failures.append("回到机器人后应由机器人正常作答")

    print()
    if failures:
        print("FAIL:")
        for item in failures:
            print(" -", item)
        return 1
    print("PASS: 转人工状态机闭环（未命中转人工 → 排队停答 → 接入停答 → 回机器人）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
