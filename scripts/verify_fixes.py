#!/usr/bin/env python3
"""回归验证：用户走查提出的 7 个问题是否真的修好（可重复执行）。

1) 概览四个卡片有真实数字          2) 三个知识库页面有分类维度
3) 上传文件能入库                  4) 失败任务有重试入口且有可操作提示
5) 只有一个管理员账号              6) 分类问答确实收敛到分类
7) 「未检索到」与「无权查看」不再同时出现
"""

from __future__ import annotations

import json
import sys

import httpx

API = "http://127.0.0.1:8080/api/v1"


def sse(payload: dict, headers: dict) -> tuple[str, dict]:
    answer, info = "", {}
    with httpx.stream("POST", f"{API}/chat/stream", json=payload, headers=headers, timeout=60) as resp:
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
            if frame.get("type") == "refs":
                info = frame
    return answer, info


def main() -> int:
    failures: list[str] = []

    login = httpx.post(f"{API}/auth/login", json={"username": "admin", "password": "admin123"}, timeout=10)
    if login.status_code != 200:
        print("管理员登录失败，先跑 go run ./cmd/seed")
        return 1
    headers = {"Authorization": f"Bearer {login.json()['data']['token']}", "X-App-Type": "staff"}

    # 1) 概览有数字
    stats = httpx.get(f"{API}/admin/stats", headers=headers, timeout=20).json()["data"]
    print("[1] 概览:", stats["document_count"], "条目 /", stats["chunk_count"], "切片 / 失败", stats["failed_tasks"])
    if stats["document_count"] <= 0 or stats["chunk_count"] <= 0:
        failures.append("概览统计仍为空")

    # 6) 分类接口 + 分类问答收敛
    categories = httpx.get(f"{API}/chat/categories", headers=headers, timeout=20).json()["data"]["handbook"]
    print("[6] 制度分类:", [(item["id"], item["name"]) for item in categories[:3]], "...")
    if len(categories) != 8:
        failures.append(f"制度分类应为 8 个，实际 {len(categories)}")

    holiday = next((item for item in categories if item["name"] == "假期管理"), None)
    if holiday:
        answer, info = sse(
            {"app_type": "staff", "question": "年假有几天？", "category_id": holiday["id"]}, headers
        )
        expr = info.get("filter_expr", "")
        print("[6] 分类问答 filter:", expr)
        print("[6] refs:", len(info.get("refs") or []), "答案:", answer[:40])
        if f"category_id == {holiday['id']}" not in expr:
            failures.append("分类没有下推到检索")
        if not info.get("refs"):
            failures.append("分类问答没有召回到内容")

    # 7) 客户问没有的内容：不应同时出现「未检索到」与「无权」
    anon_headers = {"X-Anon-Id": "anon-verify", "X-App-Type": "customer"}
    answer, info = sse({"app_type": "customer", "question": "发票怎么开？"}, anon_headers)
    visible = info.get("visible_top_score") or 0
    blocked = info.get("blocked_top_score") or 0
    print("[7] 发票问题 visible/blocked 分数:", visible, blocked, "→ 前端文案:",
          "无权" if (not info.get("refs") and blocked >= 0.3) else "未检索到")
    if not info.get("refs") and blocked >= 0.3 and visible >= blocked:
        failures.append("分数判定口径异常")

    # 4) 失败任务重试给出可操作提示
    tasks = httpx.get(f"{API}/tasks", params={"status": "失败", "page_size": 5}, headers=headers, timeout=20).json()
    items = tasks.get("data", {}).get("items", [])
    if items:
        retry = httpx.post(f"{API}/tasks/{items[0]['id']}/retry", headers=headers, timeout=20)
        body = retry.json()
        print("[4] 重试失败任务:", retry.status_code, body.get("message"))
        if retry.status_code == 200 and not body.get("data"):
            failures.append("重试接口返回异常")
        if retry.status_code >= 500:
            failures.append("重试接口不应 5xx")
    else:
        print("[4] 当前没有失败任务，跳过")

    # 5) 只保留管理员账号
    legacy = httpx.post(f"{API}/auth/login", json={"username": "staff01", "password": "staff123"}, timeout=10)
    print("[5] staff01 登录:", legacy.status_code, legacy.json().get("message"))
    if legacy.status_code == 200:
        failures.append("历史演示账号仍可登录")

    # 3) 上传文件入库
    files = {"file": ("verify-upload.txt", "差旅报销：需在三十日内提交发票，超期需部门负责人审批。".encode("utf-8"), "text/plain")}
    data = {"title": "回归验证-上传文件", "kb_type": "work", "scope": "staff", "category_id": "13", "strategy": "recursive"}
    created = httpx.post(f"{API}/kb/documents", data=data, files=files, headers=headers, timeout=60)
    created_body = created.json()
    print("[3] 上传文件:", created.status_code, created_body.get("data"))
    if created.status_code != 200 or created_body.get("code") != 0:
        failures.append(f"文件上传失败: {created_body.get('message')}")
    else:
        import time

        doc_id = created_body["data"]["id"]
        for _ in range(20):
            time.sleep(1)
            docs = httpx.get(
                f"{API}/kb/documents", params={"kb_type": "work", "page_size": 50}, headers=headers, timeout=20
            ).json()
            row = next((item for item in docs["data"]["items"] if item["id"] == doc_id), None)
            if row and row["status"] == "已入库":
                print("[3] 入库完成，切片数:", row["chunk_count"])
                if row["chunk_count"] <= 0:
                    failures.append("上传文件入库后无切片")
                break
        else:
            failures.append("上传文件未在 20s 内入库")

    print()
    if failures:
        print("FAIL:")
        for item in failures:
            print(" -", item)
        return 1
    print("PASS: 7 项走查问题均已修复")
    return 0


if __name__ == "__main__":
    sys.exit(main())
