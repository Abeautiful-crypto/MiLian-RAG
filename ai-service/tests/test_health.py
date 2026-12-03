"""app/api + app/core 单测：健康检查、内部 Token、环境变量配置（F1.4）。"""

from __future__ import annotations

import pytest
from fastapi.testclient import TestClient

from app.core.config import Settings, get_settings
from app.main import create_app


@pytest.fixture(scope="module")
def client() -> TestClient:
    return TestClient(create_app())


@pytest.fixture(scope="module")
def token() -> str:
    return get_settings().internal_token


def test_healthz_requires_internal_token(client: TestClient):
    response = client.get("/internal/healthz")
    assert response.status_code == 401


def test_healthz_rejects_wrong_token(client: TestClient):
    response = client.get("/internal/healthz", headers={"X-Internal-Token": "wrong-token"})
    assert response.status_code == 401


def test_healthz_returns_dependency_status(client: TestClient, token: str):
    response = client.get("/internal/healthz", headers={"X-Internal-Token": token})
    assert response.status_code == 200
    body = response.json()
    assert body["status"] == "ok"
    assert body["service"] == "ai-service"
    deps = body["deps"]
    assert deps["embedding"]["dim"] == 1024
    assert deps["embedding"]["ready"] is True
    assert deps["vector"]["backend"] in {"local", "milvus"}
    # 降级必须显式：本地后端一定带 degraded=True 与原因
    if deps["vector"]["backend"] == "local":
        assert deps["vector"]["degraded"] is True
    assert deps["llm"]["provider"] == "mock"


def test_root_healthz_is_lightweight(client: TestClient):
    response = client.get("/healthz")
    assert response.status_code == 200
    assert response.json()["status"] == "ok"


def test_settings_load_from_env(monkeypatch):
    monkeypatch.setenv("EMBEDDING_PROVIDER", "bge-m3")
    monkeypatch.setenv("RERANK_TIMEOUT_MS", "800")
    monkeypatch.setenv("LLM_MODEL", "qwen2.5-72b-instruct")
    settings = Settings()
    assert settings.embedding_provider == "bge-m3"
    assert settings.rerank_timeout_ms == 800
    assert settings.llm_model == "qwen2.5-72b-instruct"


def test_settings_defaults_are_locked():
    settings = Settings()
    assert settings.embedding_dim == 1024
    assert settings.rerank_top_n == 3
    assert settings.recall_top_k == 20
    assert settings.llm_temperature <= 0.2
