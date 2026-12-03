"""入库编排（纯编排，不碰 MySQL）：解析 → 切片 → Embedding → 写向量库。

约束：
- 向量全部写入成功后才返回成功，由调用方（Go）回写 `已入库`（铁律-12）；
- 同一 doc_version 重跑时先删旧向量，避免重复召回；
- 向量库降级（local）必须显式标记 degraded。
"""

from __future__ import annotations

import logging
from dataclasses import dataclass, field

from ..embedding.provider import BaseEmbedder
from ..parser import parse
from ..parser.base import ParseError
from ..splitter import SplitOptions, split
from ..types import Block, Chunk
from ..vector.store import VectorRecord, VectorStore

log = logging.getLogger("ai_service.pipeline")


@dataclass
class IngestResult:
    doc_id: str
    doc_version: str
    chunk_count: int
    degraded: bool
    vector_backend: str
    chunks: list[Chunk] = field(default_factory=list)
    degraded_reason: str = ""


def _blocks_from_content(content: str) -> list[Block]:
    lines = [line.strip() for line in (content or "").splitlines()]
    blocks: list[Block] = []
    order = 0
    for line in lines:
        if not line:
            continue
        blocks.append(Block(text=line, order=order))
        order += 1
    return blocks


def build_records(chunks: list[Chunk], vectors: list[list[float]], model: str) -> list[VectorRecord]:
    if len(chunks) != len(vectors):
        raise ValueError("切片数与向量数不一致")
    records: list[VectorRecord] = []
    for chunk, vector in zip(chunks, vectors, strict=True):
        records.append(
            VectorRecord(
                chunk_id=chunk.chunk_id,
                doc_id=str(chunk.doc_id),
                vector=vector,
                content=chunk.content,
                kb_type=chunk.kb_type,
                scope=chunk.scope,
                doc_version=chunk.doc_version,
                seq=chunk.seq,
                section_path=chunk.section_path,
                dept_id=chunk.dept_id,
                category_id=chunk.category_id,
                is_image_text=chunk.is_image_text,
                embedding_model=model,
            )
        )
    return records


def ingest_document(
    *,
    doc_id: str,
    doc_version: str,
    kb_type: str,
    scope: str,
    dept_id: int,
    category_id: int,
    strategy: str,
    params: dict | None,
    embedder: BaseEmbedder,
    store: VectorStore,
    file_path: str = "",
    mime: str = "",
    content: str = "",
    ocr=None,
) -> IngestResult:
    params = params or {}
    options = SplitOptions(
        strategy=strategy or "recursive",
        chunk_size=int(params.get("chunk_size", 600)),
        overlap=int(params.get("overlap", 100)),
        max_level=int(params.get("max_level", 3)),
        threshold=float(params.get("threshold", 0.75)),
        window=int(params.get("window", 3)),
        embedder=embedder if (strategy or "recursive") == "semantic" else None,
    )

    if file_path:
        blocks = parse(file_path, mime, ocr=ocr)
    elif content.strip():
        blocks = _blocks_from_content(content)
    else:
        raise ParseError("empty", "既没有文件也没有正文，无法入库")

    meta = {
        "doc_id": str(doc_id),
        "doc_version": doc_version,
        "kb_type": kb_type,
        "scope": scope,
        "dept_id": dept_id,
        "category_id": category_id,
    }
    chunks = split(blocks, meta, options)
    if not chunks:
        raise ParseError("empty", "切片结果为空，请检查文档内容或切片参数")

    vectors = embedder.embed([chunk.content for chunk in chunks])
    records = build_records(chunks, vectors, embedder.name)

    # 同一版本重跑：先清理旧向量，避免重复召回（铁律-9）
    if doc_version:
        store.delete_by_doc(str(doc_id), doc_version)
    store.upsert(records)

    degraded = bool(getattr(store, "degraded", False))
    reason = "向量后端降级为本地索引" if degraded else ""
    if degraded:
        log.warning("vector store degraded: backend=%s doc_id=%s", store.backend, doc_id)

    return IngestResult(
        doc_id=str(doc_id),
        doc_version=doc_version,
        chunk_count=len(chunks),
        degraded=degraded,
        vector_backend=store.backend,
        chunks=chunks,
        degraded_reason=reason,
    )
