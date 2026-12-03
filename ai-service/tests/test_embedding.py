"""app/embedding 单测：维度、归一化、确定性、批处理、一致性（FR-03/FR-05）。"""

from __future__ import annotations

import math

import pytest

from app.embedding import HashEmbedder, get_embedder


def _norm(vec: list[float]) -> float:
    return math.sqrt(sum(v * v for v in vec))


def test_embedding_dim_is_1024_and_l2_normalized():
    embedder = HashEmbedder(dim=1024)
    vec = embedder.embed_one("年假天数按工龄计算")
    assert len(vec) == 1024
    assert abs(_norm(vec) - 1.0) < 1e-6


@pytest.mark.parametrize(
    ("text", "expected_dim"),
    [("报销需要发票", 1024), ("annual leave policy", 1024), ("试用期三个月", 1024)],
)
def test_embedding_shape_for_various_texts(text, expected_dim):
    embedder = HashEmbedder(dim=1024)
    vectors = embedder.embed([text])
    assert len(vectors) == 1
    assert len(vectors[0]) == expected_dim
    assert abs(_norm(vectors[0]) - 1.0) < 1e-6


def test_embedding_is_deterministic():
    embedder = HashEmbedder(dim=1024)
    a = embedder.embed_one("同一段文本必须得到同一向量")
    b = HashEmbedder(dim=1024).embed_one("同一段文本必须得到同一向量")
    assert a == b


def test_embedding_empty_text_returns_zero_vector():
    embedder = HashEmbedder(dim=1024)
    vec = embedder.embed_one("   ")
    assert len(vec) == 1024
    assert all(v == 0 for v in vec)


def test_embedding_batch_handles_partial_last_batch(monkeypatch):
    embedder = HashEmbedder(dim=1024)
    texts = [f"第{i}条制度说明" for i in range(70)]
    vectors = embedder.embed(texts)
    assert len(vectors) == 70
    assert all(len(v) == 1024 for v in vectors)


def test_similar_text_scores_higher_than_unrelated():
    embedder = HashEmbedder(dim=1024)
    base = embedder.embed_one("年假天数按工龄计算")
    near = embedder.embed_one("年假天数按照工龄来计算")
    far = embedder.embed_one("服务器机房温度告警处理流程")
    dot = lambda a, b: sum(x * y for x, y in zip(a, b, strict=False))  # noqa: E731
    assert dot(base, near) > dot(base, far)


def test_get_embedder_falls_back_to_hash():
    embedder = get_embedder("unknown-provider", dim=1024)
    assert isinstance(embedder, HashEmbedder)
    assert embedder.name == "bge-m3-hash"
