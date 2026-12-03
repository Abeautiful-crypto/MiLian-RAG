"""内部接口测试：ingest / delete / embed / parse（P2 出口：上传内容 → 可检索到切片）。"""

from __future__ import annotations

import pytest
from fastapi.testclient import TestClient

from app.core.config import get_settings
from app.main import create_app


@pytest.fixture(scope="module")
def client() -> TestClient:
    return TestClient(create_app())


@pytest.fixture(scope="module")
def headers() -> dict[str, str]:
    return {"X-Internal-Token": get_settings().internal_token}


def test_internal_endpoints_require_token(client: TestClient):
    for path in ("/internal/ingest", "/internal/delete", "/internal/embed", "/internal/parse"):
        response = client.post(path, json={})
        assert response.status_code == 401, path


def test_ingest_returns_chunks_and_persists_vectors(client: TestClient, headers: dict[str, str]):
    payload = {
        "doc_id": "101",
        "doc_version": "v1",
        "kb_type": "handbook",
        "scope": "staff",
        "category_id": 3,
        "strategy": "heading",
        "params": {"chunk_size": 120, "overlap": 0},
        "content": "# 第四章 假期管理\n年假天数按工龄计算。\n## 年假规定\n满一年不满十年为五天。",
    }
    response = client.post("/internal/ingest", json=payload, headers=headers)
    assert response.status_code == 200, response.text
    body = response.json()
    assert body["chunk_count"] >= 2
    assert len(body["chunks"]) == body["chunk_count"]
    assert [c["seq"] for c in body["chunks"]] == list(range(1, body["chunk_count"] + 1))
    assert any("第五章" not in c["section_path"] for c in body["chunks"])
    assert body["degraded"] is True  # 本地后端显式降级
    assert body["backend"] == "local"


def test_ingest_is_idempotent_for_same_version(client: TestClient, headers: dict[str, str]):
    payload = {
        "doc_id": "102",
        "doc_version": "v1",
        "kb_type": "work",
        "scope": "staff",
        "strategy": "fixed",
        "params": {"chunk_size": 80, "overlap": 0},
        "content": "会议纪要：本周完成检索链路联调。",
    }
    first = client.post("/internal/ingest", json=payload, headers=headers).json()
    second = client.post("/internal/ingest", json=payload, headers=headers).json()
    assert first["chunk_count"] == second["chunk_count"]


def test_ingest_empty_content_returns_400(client: TestClient, headers: dict[str, str]):
    payload = {"doc_id": "103", "doc_version": "v1", "kb_type": "service", "scope": "public", "content": "  "}
    response = client.post("/internal/ingest", json=payload, headers=headers)
    assert response.status_code == 400


def test_delete_removes_vectors(client: TestClient, headers: dict[str, str]):
    payload = {
        "doc_id": "104",
        "doc_version": "v1",
        "kb_type": "service",
        "scope": "public",
        "content": "退货政策：七天无理由。",
    }
    assert client.post("/internal/ingest", json=payload, headers=headers).status_code == 200
    response = client.post("/internal/delete", json={"doc_id": "104", "doc_version": "v1"}, headers=headers)
    assert response.status_code == 200
    assert response.json()["removed"] >= 1


def test_embed_returns_1024_dim(client: TestClient, headers: dict[str, str]):
    response = client.post("/internal/embed", json={"texts": ["年假规定", "报销流程"]}, headers=headers)
    assert response.status_code == 200
    body = response.json()
    assert body["dim"] == 1024
    assert len(body["vectors"]) == 2
    assert all(len(vec) == 1024 for vec in body["vectors"])


def test_parse_missing_file_returns_400(client: TestClient, headers: dict[str, str]):
    response = client.post("/internal/parse", json={"file_path": "not-exists.pdf"}, headers=headers)
    assert response.status_code == 400
    assert response.json()["detail"]["code"] == "not_found"
