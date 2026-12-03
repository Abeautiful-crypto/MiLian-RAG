"""app/pipeline + 向量存储单测（F2.5 / AC-03）。

默认使用本地索引（零外部依赖）；设置 MILVUS_TEST_URI 后追加真实 Milvus 用例。
"""

from __future__ import annotations

import os

import pytest

from app.embedding import HashEmbedder
from app.pipeline import ingest_document
from app.pipeline.ingest import build_records
from app.vector.store import LocalVectorStore, VectorRecord, get_vector_store


@pytest.fixture()
def embedder():
    return HashEmbedder(dim=1024)


@pytest.fixture()
def store(tmp_path):
    return LocalVectorStore(tmp_path / "vectors")


def make_records(embedder, store, *, doc_id="10", version="v1", kb_type="handbook", scope="staff"):
    return ingest_document(
        doc_id=doc_id,
        doc_version=version,
        kb_type=kb_type,
        scope=scope,
        dept_id=0,
        category_id=3,
        strategy="fixed",
        params={"chunk_size": 80, "overlap": 0},
        embedder=embedder,
        store=store,
        content="年假天数按工龄计算。\n满一年不满十年为五天。\n报销需在三十日内提交。",
    )


def test_ingest_writes_vectors_and_returns_chunks(embedder, store):
    result = make_records(embedder, store)
    assert result.chunk_count >= 1
    assert len(result.chunks) == result.chunk_count
    assert store.count(doc_id="10") == result.chunk_count
    assert result.degraded is True  # 本地后端必须显式标记


def test_search_returns_original_content_and_metadata(embedder, store):
    result = make_records(embedder, store)
    query_vector = embedder.embed([result.chunks[0].content])[0]
    hits = store.search(query_vector, 'kb_type in ["handbook"] and scope in ["staff"]', top_k=3)

    assert hits
    top = hits[0]
    assert top.chunk_id == result.chunks[0].chunk_id
    assert top.content in [c.content for c in result.chunks]
    assert top.metadata["embedding_model"] == embedder.name
    assert top.metadata["section_path"] is not None


def test_metadata_records_embedding_model_and_dim(embedder, store):
    make_records(embedder, store)
    stats = store.stats()
    assert embedder.name in stats["embedding_model"]
    assert 1024 in stats["dim"]
    assert stats["by_kb_type"]["handbook"] >= 1


def test_filter_is_pushed_down_before_scoring(embedder, store):
    make_records(embedder, store, doc_id="10", kb_type="handbook", scope="staff")
    make_records(embedder, store, doc_id="11", kb_type="service", scope="public")

    query = embedder.embed(["年假天数"])[0]
    service_hits = store.search(query, 'kb_type in ["service"] and scope in ["public"]', top_k=10)
    assert service_hits
    assert all(hit.metadata["kb_type"] == "service" for hit in service_hits)

    staff_only = store.search(query, 'scope in ["confidential"] and dept_id == 2', top_k=10)
    assert staff_only == []


def test_delete_by_doc_removes_hits(embedder, store):
    result = make_records(embedder, store)
    query = embedder.embed([result.chunks[0].content])[0]
    assert store.search(query, 'kb_type in ["handbook"]', top_k=5)

    removed = store.delete_by_doc("10", "v1")
    assert removed == result.chunk_count
    assert store.search(query, 'kb_type in ["handbook"]', top_k=5) == []


def test_reingest_same_version_does_not_duplicate(embedder, store):
    first = make_records(embedder, store)
    second = make_records(embedder, store)
    assert first.chunk_count == second.chunk_count
    assert store.count(doc_id="10") == second.chunk_count


def test_build_records_rejects_length_mismatch(embedder):
    from app.types import Chunk

    chunk = Chunk(
        doc_id="1",
        seq=1,
        content="x",
        section_path="",
        doc_version="v1",
        kb_type="handbook",
        scope="staff",
        dept_id=0,
        category_id=0,
    )
    with pytest.raises(ValueError):
        build_records([chunk], [], embedder.name)


def test_empty_content_raises(embedder, store):
    from app.parser.base import ParseError

    with pytest.raises(ParseError):
        ingest_document(
            doc_id="1",
            doc_version="v1",
            kb_type="handbook",
            scope="staff",
            dept_id=0,
            category_id=0,
            strategy="recursive",
            params={},
            embedder=embedder,
            store=store,
            content="   ",
        )


def test_get_vector_store_auto_falls_back_to_local(embedder, tmp_path):
    store, reason = get_vector_store(
        backend="auto",
        milvus_uri="http://127.0.0.1:1",
        data_dir=str(tmp_path / "v"),
        dim=1024,
        embedding_model=embedder.name,
    )
    assert store.backend == "local"
    assert reason


@pytest.mark.skipif(not os.getenv("MILVUS_TEST_URI"), reason="需要真实 Milvus（设置 MILVUS_TEST_URI）")
def test_real_milvus_write_and_search(embedder):
    uri = os.environ["MILVUS_TEST_URI"]
    store, reason = get_vector_store(
        backend="milvus", milvus_uri=uri, data_dir="", dim=1024, embedding_model=embedder.name, prefix="test_"
    )
    assert reason == ""
    records = [
        VectorRecord(
            chunk_id=f"test_{i}",
            doc_id="99",
            vector=embedder.embed([text])[0],
            content=text,
            kb_type="handbook",
            scope="staff",
            embedding_model=embedder.name,
            seq=i,
        )
        for i, text in enumerate(["年假规定", "报销规定"], start=1)
    ]
    store.upsert(records)
    hits = store.search(embedder.embed(["年假规定"])[0], 'kb_type in ["handbook"]', top_k=2)
    assert hits and hits[0].content == "年假规定"
    store.delete_by_doc("99")
