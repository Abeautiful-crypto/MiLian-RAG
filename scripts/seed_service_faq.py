#!/usr/bin/env python3
"""给客服知识库补中文 FAQ（对外公开），让客服端能回答常见问题。

之前客服库只有一条英文 PDF，所以任何中文提问都只能拿那条原文作答。
"""

from __future__ import annotations

import sys
import time

import httpx

API = "http://127.0.0.1:8080/api/v1"

# (分类名, 标题, 正文)
FAQS = [
    (
        "售后服务",
        "退款政策",
        "退款政策：订单签收后 7 日内可申请无理由退款，商品需保持完好且配件齐全。"
        "运费不参与退款；审核一般在 1-3 个工作日内完成，退款原路退回。"
        "超过 7 日或已使用影响二次销售的商品不支持无理由退款，质量问题除外。",
    ),
    (
        "售后服务",
        "配送时效与运费",
        "配送时效：现货订单一般 3-5 天送达，偏远地区 5-7 天；下单后 48 小时内发货。"
        "满 99 元包邮，未满收取 8 元运费；偏远地区加收 5 元。物流停滞超过 3 天可联系客服催件。",
    ),
    (
        "售后服务",
        "售后换货与维修",
        "售后政策：签收 7 日内非人为损坏可无理由退货，15 日内质量问题可换货，"
        "一年内提供免费维修。申请时需在订单页提交问题照片，审核通过后按短信指引寄回。",
    ),
    (
        "价格与支付",
        "发票开具",
        "发票：订单完成后 30 日内可在「我的订单-申请发票」开具电子普通发票，"
        "填写抬头与税号后 1 个工作日内发送至预留邮箱。增值税专用发票需联系人工客服提交资质。",
    ),
    (
        "价格与支付",
        "优惠券与会员价",
        "价格规则：会员价与优惠券不可叠加，系统自动选择更优惠的一种；"
        "大促期间价格以下单页面展示为准。支持微信、支付宝、银行卡支付，暂不支持货到付款。",
    ),
    (
        "投诉与建议",
        "投诉与人工客服",
        "投诉与建议：可拨打 400-800-1234（9:00-21:00）或在小程序「我的-意见反馈」提交，"
        "客服在 24 小时内响应，48 小时内给出处理方案。",
    ),
    (
        "产品咨询",
        "产品保修与真伪",
        "产品咨询：所有商品均为官方渠道正品，支持官网防伪码查询；"
        "整机保修一年，配件保修六个月，保修期内非人为损坏免费维修。",
    ),
]


def main() -> int:
    login = httpx.post(f"{API}/auth/login", json={"username": "admin", "password": "admin123"}, timeout=10)
    if login.status_code != 200:
        print("管理员登录失败，先跑 go run ./cmd/seed")
        return 1
    headers = {"Authorization": f"Bearer {login.json()['data']['token']}"}

    categories = httpx.get(
        f"{API}/kb/categories", params={"kb_type": "service"}, headers=headers, timeout=20
    ).json()["data"]["items"]
    category_map = {item["name"]: item["id"] for item in categories}
    print("service categories:", category_map)

    titles = {title for _, title, _ in FAQS}
    existing = httpx.get(
        f"{API}/kb/documents", params={"kb_type": "service", "page_size": 100}, headers=headers, timeout=20
    ).json()["data"]["items"]
    for item in existing:
        if item["title"] in titles:
            httpx.delete(f"{API}/kb/documents/{item['id']}", headers=headers, timeout=30)

    created = 0
    for category, title, content in FAQS:
        payload = {
            "title": title,
            "kb_type": "service",
            "scope": "public",
            "category_id": category_map.get(category, 0),
            "content": content,
            "strategy": "recursive",
        }
        response = httpx.post(f"{API}/kb/documents", json=payload, headers=headers, timeout=30)
        body = response.json()
        if response.status_code == 200 and body.get("code") == 0:
            created += 1
        else:
            print("创建失败:", title, body.get("message"))
    print(f"created {created} FAQ documents")

    deadline = time.time() + 90
    while time.time() < deadline:
        tasks = httpx.get(f"{API}/tasks", params={"page_size": 100}, headers=headers, timeout=20).json()
        items = tasks.get("data", {}).get("items", [])
        running = [item for item in items if item["status"] in ("待处理", "处理中")]
        if not running:
            done = len([item for item in items if item["status"] == "已入库"])
            print(f"tasks: done={done} failed={len([i for i in items if i['status'] == '失败'])}")
            return 0
        time.sleep(2)
    print("等待入库超时")
    return 1


if __name__ == "__main__":
    sys.exit(main())
