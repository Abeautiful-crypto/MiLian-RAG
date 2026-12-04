#!/usr/bin/env python3
"""端到端冒烟：客服问答（SSE）→ 员工登录问答 → 管理端检索测试 → 越权拦截。

前置：api-go(8080) + ai-service(8000) + MySQL + Milvus 已启动，且已灌入演示数据
（可用 scripts/seed_demo.py 灌数据）。
"""

from __future__ import annotations

import json
import sys

import httpx

API = "http://127.0.0.1:8080/api/v1"


def sse_chat(payload: dict, headers: dict | None = None) -> tuple[str, dict]:
    """返回 (答案全文, 事件汇总)。"""
    answer = ""
    info: dict = {"refs": [], "degraded": False, "blocked_count": 0, "status": ""}
    with httpx.stream("POST", f"{API}/chat/stream", json=payload, headers=headers or {}, timeout=60) as resp:
        resp.raise_for_status()
        for line in resp.iter_lines():
            if not line.startswith("data:"):
                continue
            data = line[5:].strip()
            if data == "[DONE]":
                break
            frame = json.loads(data)
            if frame.get("type") == "delta":
                answer += frame.get("delta", "")
            elif frame.get("type") == "refs":
                info["refs"] = frame.get("refs") or []
                info["degraded"] = bool(frame.get("degraded"))
                info["blocked_count"] = int(frame.get("blocked_count") or 0)
                info["session_id"] = frame.get("session_id")
            elif frame.get("type") == "meta":
                info["status"] = frame.get("status", "")
    return answer, info


def main() -> int:
    failures: list[str] = []

    # 1. 客服端：未登录 401（AC-14），登录后提问且只能拿到 service+public
    anon = httpx.post(f"{API}/chat/stream", json={"app_type": "customer", "question": "怎么申请退款？"}, timeout=10)
    print("[客服] 未登录提问:", anon.status_code)
    if anon.status_code != 401:
        failures.append(f"客服端未登录应 401，实际 {anon.status_code}")

    # 固定演示账号，避免每次回归堆测试账号；账号不存在时才验证注册流程
    username = "userdemo"
    demo = httpx.post(f"{API}/auth/login", json={"username": username, "password": "123456"}, timeout=10)
    if demo.status_code == 200 and demo.json().get("code") == 0:
        cust_headers = {
            "Authorization": f"Bearer {demo.json()['data']['token']}",
            "X-App-Type": "customer",
        }
        print("[客服] 复用演示客户:", username)
    else:
        reg = httpx.post(
            f"{API}/auth/register",
            json={"username": username, "password": "123456", "nickname": "演示客户"},
            timeout=15,
        )
        if reg.status_code != 200 or reg.json().get("code") != 0:
            failures.append(f"客户注册失败: {reg.status_code} {reg.text[:120]}")
            cust_headers = {}
        else:
            cust_headers = {
                "Authorization": f"Bearer {reg.json()['data']['token']}",
                "X-App-Type": "customer",
            }
            print("[客服] 注册并登录:", username)

    answer, info = sse_chat({"app_type": "customer", "question": "怎么申请退款？"}, cust_headers)
    print("[客服] answer:", answer[:80])
    print("[客服] refs:", len(info["refs"]), "blocked:", info["blocked_count"])
    if not answer:
        failures.append("客服问答没有输出")
    if any(ref.get("title") and "员工手册" in str(ref.get("title")) for ref in info["refs"]):
        failures.append("客服端召回了员工手册内容（越权）")

    # 2. 员工登录 + 问答
    # 员工端与坐席端共用管理员账号（系统只保留一个后台账号）
    login = httpx.post(f"{API}/auth/login", json={"username": "admin", "password": "123456"}, timeout=10)
    if login.status_code != 200:
        failures.append(f"员工登录失败: {login.status_code} {login.text[:80]}")
        staff_headers = {}
    else:
        token = login.json()["data"]["token"]
        staff_headers = {"Authorization": f"Bearer {token}", "X-App-Type": "staff"}
        answer2, info2 = sse_chat({"app_type": "staff", "question": "年假有几天？"}, staff_headers)
        print("[员工] answer:", answer2[:80])
        print("[员工] refs:", len(info2["refs"]))
        if not answer2:
            failures.append("员工问答没有输出")

    # 3. 未登录访问员工问答必须 401
    anon = httpx.post(f"{API}/chat/stream", json={"app_type": "staff", "question": "年假"}, timeout=10)
    print("[401] status:", anon.status_code)
    if anon.status_code != 401:
        failures.append(f"员工端未登录应 401，实际 {anon.status_code}")

    # 4. 管理端检索测试：客户身份问内部制度应显示已拦截
    admin = httpx.post(f"{API}/auth/login", json={"username": "admin", "password": "123456"}, timeout=10)
    if admin.status_code != 200:
        failures.append("管理员登录失败")
    else:
        admin_headers = {"Authorization": f"Bearer {admin.json()['data']['token']}"}
        result = httpx.post(
            f"{API}/admin/retrieval-test",
            json={"query": "年假有几天？", "identity": "customer", "top_k": 20},
            headers=admin_headers,
            timeout=20,
        )
        body = result.json().get("data", {})
        print("[检索测试] blocked:", body.get("blocked_count"), "recall:", body.get("recall_count"))
        print("[检索测试] filter:", body.get("filter_expr"))
        if body.get("filter_expr") != 'kb_type in ["service"] and scope in ["public"]':
            failures.append("客户身份 filter 未硬编码 service+public")
        if body.get("blocked_count", 0) <= 0:
            failures.append("客户问内部制度应产生 blocked_count")
        for ref in body.get("refs", []):
            if "员工手册" in str(ref.get("metadata", {}).get("kb_type")) or "年假天数" in ref.get("content", ""):
                failures.append("检索测试泄露内部内容")

    print()
    if failures:
        print("FAIL:")
        for item in failures:
            print(" -", item)
        return 1
    print("PASS: 端到端冒烟通过")
    return 0


if __name__ == "__main__":
    sys.exit(main())
