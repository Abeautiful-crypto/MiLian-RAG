#!/usr/bin/env python3
"""演示数据灌入：20 篇制度文档（每篇 10 条要点）→ 约 200 条切片。

用途：为「切片抽检 50 条」「Recall@3 评测」「三端演示」提供足够语料。
前置：api-go + ai-service 已启动，demo 账号已 seed。
"""

from __future__ import annotations

import sys

import httpx

API = "http://127.0.0.1:8080/api/v1"

TOPICS = [
    ("入职与试用", "入职材料准备与试用期考核"),
    ("考勤管理", "打卡规则与异常处理"),
    ("假期管理", "年假病假事假与调休"),
    ("薪酬福利", "薪资发放与福利补贴"),
    ("绩效与晋升", "绩效考核与晋升答辩"),
    ("培训发展", "内训课程与外部培训报销"),
    ("保密与合规", "保密协议与合规红线"),
    ("离职管理", "离职交接与竞业限制"),
    ("报销制度", "差旅与日常费用报销"),
    ("采购流程", "采购申请与供应商管理"),
    ("信息安全", "账号权限与数据分级"),
    ("客户服务", "工单处理与服务话术"),
    ("产品发布", "版本发布与灰度策略"),
    ("项目管理", "里程碑与风险登记"),
    ("会议管理", "会议组织与纪要归档"),
    ("办公环境", "工位与会议室管理"),
    ("用车管理", "公务用车申请与费用"),
    ("礼品管理", "商务礼品登记与审批"),
    ("合同管理", "合同评审与用印流程"),
    ("应急预案", "故障分级与值班响应"),
]

ASPECTS = [
    "适用范围与生效时间",
    "申请入口与审批层级",
    "所需材料与填写要求",
    "时限要求与超期处理",
    "额度标准与计算方式",
    "特殊情况与例外审批",
    "常见问题与错误示例",
    "责任人与监督部门",
    "记录留存与审计要求",
    "违规处理与申诉渠道",
]


def build_content(topic: str, subtitle: str) -> str:
    lines = [f"# {topic}制度"]
    for index, aspect in enumerate(ASPECTS, start=1):
        lines.append(f"## 第{index}条 {aspect}")
        lines.append(
            f"本条款适用于全体员工的{topic}相关事项，由人力资源部与行政部共同监督执行。"
            f"{topic}的具体要求是：{subtitle}涉及{aspect}时，员工须在系统提交申请并由直属主管审批，"
            f"审批通过后按流程执行，相关记录保存不少于三年，违规将按公司制度处理。"
        )
    return "\n".join(lines)


def main() -> int:
    login = httpx.post(f"{API}/auth/login", json={"username": "admin", "password": "admin123"}, timeout=10)
    if login.status_code != 200:
        print("管理员登录失败，请先执行 go run ./cmd/seed")
        return 1
    headers = {"Authorization": f"Bearer {login.json()['data']['token']}"}

    # 用数据库里的真实分类 ID（8 个制度分类），分类问答才能命中
    categories = httpx.get(
        f"{API}/kb/categories", params={"kb_type": "handbook"}, headers=headers, timeout=20
    ).json()["data"]["items"]
    category_map = {item["name"]: item["id"] for item in categories}
    print("handbook categories:", category_map)

    # 幂等：先删掉历史同名条目（分类 ID 修正后需要重新入库）
    titles = {f"{topic}制度" for topic, _ in TOPICS}
    existing = httpx.get(
        f"{API}/kb/documents", params={"kb_type": "handbook", "page_size": 200}, headers=headers, timeout=30
    ).json()["data"]["items"]
    removed = 0
    for item in existing:
        if item["title"] in titles:
            httpx.delete(f"{API}/kb/documents/{item['id']}", headers=headers, timeout=30)
            removed += 1
    if removed:
        print(f"reset {removed} demo documents")

    created = 0
    for topic, subtitle in TOPICS:
        payload = {
            "title": f"{topic}制度",
            "kb_type": "handbook",
            "scope": "staff",
            "category_id": category_map.get(topic, 0),
            "content": build_content(topic, subtitle),
            "strategy": "heading",
        }
        response = httpx.post(f"{API}/kb/documents", json=payload, headers=headers, timeout=30)
        if response.status_code != 200 or response.json().get("code") != 0:
            print("创建失败:", topic, response.text[:200])
            continue
        created += 1

    print(f"created {created} documents, waiting for ingest...")

    import time

    deadline = time.time() + 120
    while time.time() < deadline:
        tasks = httpx.get(f"{API}/tasks", params={"page_size": 100}, headers=headers, timeout=20).json()
        items = tasks.get("data", {}).get("items", [])
        running = [task for task in items if task["status"] in ("待处理", "处理中")]
        if not running:
            done = len([task for task in items if task["status"] == "已入库"])
            failed = len([task for task in items if task["status"] == "失败"])
            print(f"tasks: total={len(items)} done={done} failed={failed}")
            return 0 if failed == 0 else 1
        time.sleep(2)
    print("等待入库超时")
    return 1


if __name__ == "__main__":
    sys.exit(main())
