"""召回评测：200 条评测集，Recall@3 ≥85%、Recall@20 ≥95%（F5.2 / AC-08）。"""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from app.embedding import HashEmbedder
from app.vector.store import LocalVectorStore, VectorRecord
from eval.build import build_corpus, build_eval_set


def _load_eval_set() -> list[dict]:
    path = Path(__file__).resolve().parents[1] / "eval" / "eval_set.jsonl"
    items = []
    with path.open(encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if line:
                items.append(json.loads(line))
    return items


@pytest.fixture(scope="module")
def indexed(tmp_path_factory):
    embedder = HashEmbedder(dim=1024)
    store = LocalVectorStore(tmp_path_factory.mktemp("eval_vectors"))
    corpus = build_corpus()
    records = [
        VectorRecord(
            chunk_id=f"{chunk['doc_id']}_{chunk['seq']}",
            doc_id=chunk["doc_id"],
            vector=embedder.embed_one(chunk["content"]),
            content=chunk["content"],
            kb_type=chunk["kb_type"],
            scope=chunk["scope"],
            doc_version="v1",
            seq=chunk["seq"],
            section_path=chunk["section_path"],
            embedding_model=embedder.name,
        )
        for chunk in corpus
    ]
    store.upsert(records)
    return embedder, store, corpus


def test_eval_set_has_200_items():
    items = _load_eval_set()
    assert len(items) == 200, f"评测集必须 200 条，实际 {len(items)}"
    assert all(item["query"] and item["expected_chunk_id"] for item in items)
    # 与语料一致，避免评测集与索引内容漂移
    expected_ids = {item["expected_chunk_id"] for item in build_eval_set()}
    assert expected_ids == {item["expected_chunk_id"] for item in items}


def test_recall_at_3_above_85_percent(indexed):
    embedder, store, _ = indexed
    items = _load_eval_set()
    hits = 0
    for item in items:
        vector = embedder.embed_one(item["query"])
        results = store.search(vector, 'kb_type in ["handbook"] and scope in ["staff"]', top_k=3)
        if any(hit.chunk_id == item["expected_chunk_id"] for hit in results):
            hits += 1
    recall = hits / len(items)
    print(f"Recall@3 = {recall:.3%} ({hits}/{len(items)})")
    assert recall >= 0.85, f"Recall@3 未达标: {recall:.3%}"


def test_recall_at_20_above_95_percent(indexed):
    embedder, store, _ = indexed
    items = _load_eval_set()
    hits = 0
    for item in items:
        vector = embedder.embed_one(item["query"])
        results = store.search(vector, 'kb_type in ["handbook"] and scope in ["staff"]', top_k=20)
        if any(hit.chunk_id == item["expected_chunk_id"] for hit in results):
            hits += 1
    recall = hits / len(items)
    print(f"Recall@20 = {recall:.3%} ({hits}/{len(items)})")
    assert recall >= 0.95, f"Recall@20 未达标: {recall:.3%}"


def test_retrieval_respects_permission_filter(indexed):
    embedder, store, _ = indexed
    vector = embedder.embed_one("年假规定是什么")
    results = store.search(vector, 'kb_type in ["service"] and scope in ["public"]', top_k=20)
    assert results == [], "员工手册语料不得出现在客服过滤结果中"
