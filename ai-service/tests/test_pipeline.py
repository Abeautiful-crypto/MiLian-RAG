"""pipeline / vector / filter 聚合测试（F5.1 覆盖率门禁）。"""

from __future__ import annotations

import pytest

from app.embedding import HashEmbedder
from app.parser.base import ParseError
from app.pipeline import ingest_document
from app.pipeline.ingest import build_records
from app.vector.filter import FilterError, evaluate, extract_values, parse_filter
from app.vector.store import LocalVectorStore, VectorRecord, get_vector_store


@pytest.fixture()
def embedder() -> HashEmbedder:
    return HashEmbedder(dim=1024)


@pytest.fixture()
def store(tmp_path) -> LocalVectorStore:
    return LocalVectorStore(tmp_path / "vectors")


def test_filter_parse_and_evaluate():
    ast = parse_filter('kb_type in ["service"] and scope in ["public"]')
    assert evaluate(ast, {"kb_type": "service", "scope": "public"}) is True
    assert evaluate(ast, {"kb_type": "handbook", "scope": "public"}) is False

    ast2 = parse_filter('(scope in ["public","staff"]) or (scope == "confidential" and dept_id == 2)')
    assert evaluate(ast2, {"scope": "staff", "dept_id": 0}) is True
    assert evaluate(ast2, {"scope": "confidential", "dept_id": 2}) is True
    assert evaluate(ast2, {"scope": "confidential", "dept_id": 3}) is False


def test_filter_extract_kb_types():
    ast = parse_filter('kb_type in ["handbook","work"] and scope in ["staff"]')
    assert extract_values(ast, "kb_type") == ["handbook", "work"]


@pytest.mark.parametrize(
    "expr",
    [
        "malicious_field in [1]",
        "kb_type in [",
        "kb_type >< 1",
        "kb_type in [1 2]",
    ],
)
def test_filter_invalid_expression_rejected(expr):
    with pytest.raises(FilterError):
        parse_filter(expr)


def test_filter_empty_means_no_filter():
    assert parse_filter("") is None
    assert evaluate(None, {"anything": 1}) is True


def test_store_upsert_search_delete_cycle(embedder, store):
    text = "年假天数按工龄计算。"
    records = [
        VectorRecord(
            chunk_id="1_1", doc_id="1", vector=embedder.embed_one(text), content=text,
            kb_type="handbook", scope="staff", doc_version="v1", seq=1,
            section_path="假期管理", embedding_model=embedder.name,
        )
    ]
    assert store.upsert(records) == 1
    hits = store.search(embedder.embed_one("年假"), 'kb_type in ["handbook"]', top_k=5)
    assert hits and hits[0].chunk_id == "1_1"
    assert store.count() == 1
    assert store.count("1") == 1

    stats = store.stats()
    assert stats["backend"] == "local"
    assert stats["by_kb_type"]["handbook"] == 1

    assert store.delete_by_doc("1") == 1
    assert store.search(embedder.embed_one("年假"), 'kb_type in ["handbook"]', top_k=5) == []


def test_store_threshold_filters_low_scores(embedder, store):
    store.upsert([
        VectorRecord(
            chunk_id="2_1", doc_id="2", vector=embedder.embed_one("机房温度告警"),
            content="机房温度告警", kb_type="service", scope="public", embedding_model=embedder.name,
        )
    ])
    hits = store.search(embedder.embed_one("年假规定"), 'kb_type in ["service"]', top_k=5, threshold=0.99)
    assert hits == []


def test_ingest_with_file_path(tmp_path, embedder, store):
    from docx import Document

    path = tmp_path / "policy.docx"
    doc = Document()
    doc.add_heading("第五章 报销", level=1)
    doc.add_paragraph("报销需在三十日内提交发票。")
    doc.save(str(path))

    result = ingest_document(
        doc_id="9", doc_version="v1", kb_type="handbook", scope="staff", dept_id=0, category_id=0,
        strategy="heading", params={"chunk_size": 200, "overlap": 0},
        embedder=embedder, store=store, file_path=str(path),
    )
    assert result.chunk_count == 1
    assert result.chunks[0].section_path == "第五章 报销"
    assert result.degraded is True


def test_ingest_rejects_unknown_strategy(embedder, store):
    with pytest.raises(ValueError):
        ingest_document(
            doc_id="10", doc_version="v1", kb_type="work", scope="staff", dept_id=0, category_id=0,
            strategy="magic", params={}, embedder=embedder, store=store, content="内容",
        )


def test_build_records_propagates_metadata(embedder):
    from app.types import Chunk

    chunks = [
        Chunk(
            doc_id="1", seq=1, content="x", section_path="s", doc_version="v2",
            kb_type="work", scope="staff", dept_id=2, category_id=3,
        )
    ]
    records = build_records(chunks, [embedder.embed_one("x")], embedder.name)
    assert records[0].doc_version == "v2"
    assert records[0].dept_id == 2
    assert records[0].embedding_model == embedder.name


def test_ingest_empty_raises_parse_error(embedder, store):
    with pytest.raises(ParseError):
        ingest_document(
            doc_id="11", doc_version="v1", kb_type="work", scope="staff", dept_id=0, category_id=0,
            strategy="recursive", params={}, embedder=embedder, store=store, content="",
        )


def test_get_vector_store_local_backend(tmp_path, embedder):
    store, reason = get_vector_store(
        backend="local", milvus_uri="", data_dir=str(tmp_path / "v"), dim=1024, embedding_model=embedder.name
    )
    assert store.backend == "local"
    assert reason == ""
