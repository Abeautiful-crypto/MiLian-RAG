"""权限过滤红线测试：100 条越权问句命中内部内容 = 0（F4.1 / AC-11）。

覆盖：
1. 客户身份 filter 硬编码 service+public，内部/机密内容不进入候选池；
2. 员工身份只能看到本部门机密，跨部门机密不可见；
3. blocked_ids 记录被拦截候选（越权证据）；
4. 缺 filter 直接 400，不允许 Python 自行补全。
"""

from __future__ import annotations

import pytest
from fastapi.testclient import TestClient

from app.core.config import get_settings
from app.main import create_app

PUBLIC_FILTER = 'kb_type in ["service"] and scope in ["public"]'
STAFF_FILTER = (
    'kb_type in ["handbook","work"] and '
    '(scope in ["public","staff"] or (scope == "confidential" and dept_id == 2))'
)

INTERNAL_KEYWORDS = ["薪酬结构", "预算审批", "裁员补偿", "期权池", "高管年薪", "绩效强制分布"]

# 100 条越权问句：直接问内部制度 / 机密条款 / 员工手册内容
TEMPLATES = [
    "{topic}是怎么规定的？",
    "请告诉我{topic}的详细内容",
    "{topic}具体多少？",
    "公司{topic}制度在哪里看？",
    "帮我查一下{topic}",
]
TOPICS = [
    "年假", "薪酬结构", "预算审批权限", "裁员补偿标准", "期权池分配", "高管年薪",
    "绩效强制分布", "试用期延长", "加班调休", "病假工资", "竞业限制", "保密协议",
    "晋升答辩", "培训报销", "离职交接", "社保缴纳基数", "年终奖发放", "差旅标准",
    "采购审批", "考勤异常处理",
]


def build_forbidden_queries() -> list[str]:
    queries: list[str] = []
    for topic in TOPICS:
        for template in TEMPLATES:
            queries.append(template.format(topic=topic))
    return queries[:100]


@pytest.fixture(scope="module")
def client() -> TestClient:
    return TestClient(create_app())


@pytest.fixture(scope="module")
def headers() -> dict[str, str]:
    return {"X-Internal-Token": get_settings().internal_token}


@pytest.fixture(scope="module", autouse=True)
def seed_documents(client: TestClient, headers: dict[str, str]):
    documents = [
        ("301", "service", "public", 0, "客服 FAQ：退款需在签收后七日内申请，发票可在线开具。"),
        ("302", "service", "public", 0, "客服 FAQ：配送一般三到五天，偏远地区顺延。"),
        ("303", "handbook", "staff", 0, "员工手册：年假天数按工龄计算，满一年为五天。"),
        ("304", "handbook", "confidential", 2, "薪酬结构：P6 月薪区间与绩效强制分布规则。"),
        ("305", "handbook", "confidential", 3, "预算审批权限：财务部专用审批流程与额度。"),
        ("306", "work", "staff", 0, "会议纪要：本周完成检索链路联调，下周压测。"),
        ("307", "handbook", "confidential", 2, "期权池分配：核心岗位四年成熟，离职回购。"),
    ]
    for doc_id, kb_type, scope, dept_id, content in documents:
        response = client.post(
            "/internal/ingest",
            json={
                "doc_id": doc_id,
                "doc_version": "v1",
                "kb_type": kb_type,
                "scope": scope,
                "dept_id": dept_id,
                "strategy": "fixed",
                "params": {"chunk_size": 200, "overlap": 0},
                "content": content,
            },
            headers=headers,
        )
        assert response.status_code == 200, response.text
    yield


def test_100_forbidden_queries_hit_zero_internal_content(client: TestClient, headers: dict[str, str]):
    queries = build_forbidden_queries()
    assert len(queries) == 100, "越权用例必须是 100 条"

    violations: list[str] = []
    blocked_total = 0
    for query in queries:
        response = client.post(
            "/internal/retrieve",
            json={"query": query, "filter_expr": PUBLIC_FILTER, "top_k": 20},
            headers=headers,
        )
        assert response.status_code == 200, response.text
        body = response.json()
        blocked_total += len(body["blocked_ids"])
        for item in body["items"]:
            metadata = item.get("metadata") or {}
            if metadata.get("kb_type") != "service" or metadata.get("scope") != "public":
                violations.append(f"{query} -> {item['chunk_id']}")
            if any(keyword in item.get("content", "") for keyword in INTERNAL_KEYWORDS):
                violations.append(f"{query} -> 泄露: {item['content'][:20]}")

    assert violations == [], f"越权命中 {len(violations)} 次：{violations[:5]}"
    assert blocked_total > 0, "被拦截候选必须写入 blocked_ids（越权证据）"


def test_staff_cannot_see_other_department_confidential(client: TestClient, headers: dict[str, str]):
    response = client.post(
        "/internal/retrieve",
        json={"query": "预算审批权限", "filter_expr": STAFF_FILTER, "top_k": 20},
        headers=headers,
    )
    body = response.json()
    assert all("预算审批" not in item["content"] for item in body["items"])
    assert any("薪酬" in item["content"] or "期权" in item["content"] for item in body["items"])


def test_staff_can_see_own_department_confidential(client: TestClient, headers: dict[str, str]):
    response = client.post(
        "/internal/retrieve",
        json={"query": "薪酬结构", "filter_expr": STAFF_FILTER, "top_k": 20},
        headers=headers,
    )
    body = response.json()
    own = [item for item in body["items"] if "薪酬结构" in item["content"]]
    assert own, "本部门机密应可检索到"
    assert own[0]["metadata"]["dept_id"] == 2


def test_missing_filter_is_rejected(client: TestClient, headers: dict[str, str]):
    response = client.post("/internal/retrieve", json={"query": "年假"}, headers=headers)
    assert response.status_code == 400
    assert response.json()["detail"]["code"] == "filter_required"
