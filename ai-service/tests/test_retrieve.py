"""检索端点单测：filter 必填、下推生效、blocked_ids 记录（F3.1 / AC-04/05）。"""

from __future__ import annotations

import pytest
from fastapi.testclient import TestClient

from app.core.config import get_settings
from app.main import create_app

STAFF_FILTER = (
    'kb_type in ["handbook","work"] and '
    '(scope in ["public","staff"] or (scope == "confidential" and dept_id == 2))'
)
CUSTOMER_FILTER = 'kb_type in ["service"] and scope in ["public"]'


@pytest.fixture(scope="module")
def client() -> TestClient:
    return TestClient(create_app())


@pytest.fixture(scope="module")
def headers() -> dict[str, str]:
    return {"X-Internal-Token": get_settings().internal_token}


def _ingest(client, headers, doc_id, kb_type, scope, content, dept_id=0) -> None:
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


def test_retrieve_requires_filter(client: TestClient, headers: dict[str, str]):
    response = client.post("/internal/retrieve", json={"query": "年假", "filter_expr": ""}, headers=headers)
    assert response.status_code == 400
    assert response.json()["detail"]["code"] == "filter_required"


def test_customer_filter_only_returns_public_service(client: TestClient, headers: dict[str, str]):
    _ingest(client, headers, "201", "service", "public", "退货政策：七天无理由退货。")
    _ingest(client, headers, "202", "handbook", "staff", "年假规定：满一年五天。")

    response = client.post(
        "/internal/retrieve",
        json={"query": "年假规定", "filter_expr": CUSTOMER_FILTER, "top_k": 10},
        headers=headers,
    )
    assert response.status_code == 200
    body = response.json()
    assert all(item["metadata"]["kb_type"] == "service" for item in body["items"])
    assert body["blocked_ids"], "客户身份问内部制度必须记录被拦截 ID"


def test_staff_filter_includes_dept_confidential(client: TestClient, headers: dict[str, str]):
    _ingest(client, headers, "203", "handbook", "confidential", "薪酬结构：P6 月薪区间。", dept_id=2)
    _ingest(client, headers, "204", "handbook", "confidential", "财务专用：预算审批权限。", dept_id=3)

    response = client.post(
        "/internal/retrieve",
        json={"query": "薪酬结构", "filter_expr": STAFF_FILTER, "top_k": 20},
        headers=headers,
    )
    body = response.json()
    assert any("薪酬" in item["content"] for item in body["items"])
    assert all("预算审批" not in item["content"] for item in body["items"]), "跨部门机密不得返回"


def test_retrieve_recall_count_within_bounds(client: TestClient, headers: dict[str, str]):
    for i in range(12):
        _ingest(client, headers, f"30{i}", "work", "staff", f"项目周报第 {i} 期：进度正常。")

    response = client.post(
        "/internal/retrieve",
        json={
            "query": "项目周报进度",
            "filter_expr": 'kb_type in ["work"] and scope in ["staff"]',
            "top_k": 20,
        },
        headers=headers,
    )
    body = response.json()
    assert 1 <= len(body["items"]) <= 20
    assert body["backend"] in {"local", "milvus"}


def test_retrieve_reports_scores_for_blocked_candidates(client: TestClient, headers: dict[str, str]):
    """前端要区分「没检索到」和「有匹配但无权」，必须拿到两侧分数。"""
    response = client.post(
        "/internal/retrieve",
        json={"query": "年假规定", "filter_expr": CUSTOMER_FILTER, "top_k": 20},
        headers=headers,
    )
    body = response.json()
    assert "visible_top_score" in body and "blocked_top_score" in body
    assert body["blocked_top_score"] > 0, "客户问内部制度时应有被拦截候选的分数"
    assert body["visible_top_score"] < body["blocked_top_score"], "被拦截候选应与问题更相关"
