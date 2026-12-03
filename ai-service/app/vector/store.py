"""向量存储：Milvus（生产）与本地索引（降级）。

硬约束：
1. 三个 collection（`kb_service` / `kb_handbook` / `kb_work`）字段一致；
2. 过滤在召回阶段下推（本地后端在打分前过滤，Milvus 用 expr）；
3. 降级必须显式暴露 `backend` / `degraded`，禁止静默回退（issue-log 2026-12-03）。
"""

from __future__ import annotations

import json
import math
import os
import tempfile
import time
from dataclasses import asdict, dataclass, field
from pathlib import Path
from typing import Any, Protocol

from ..types import SearchHit
from .filter import evaluate, extract_values, parse_filter

KB_TYPES = ("service", "handbook", "work")


@dataclass
class VectorRecord:
    chunk_id: str
    doc_id: str
    vector: list[float]
    content: str
    kb_type: str
    scope: str
    doc_version: str = "v1"
    seq: int = 1
    section_path: str = ""
    dept_id: int = 0
    category_id: int = 0
    is_image_text: bool = False
    embedding_model: str = ""
    updated_at: int = field(default_factory=lambda: int(time.time()))

    def meta(self) -> dict[str, Any]:
        data = asdict(self)
        data.pop("vector", None)
        return data


class VectorStore(Protocol):
    backend: str
    degraded: bool

    def upsert(self, records: list[VectorRecord]) -> int: ...

    def delete_by_doc(self, doc_id: str, doc_version: str | None = None) -> int: ...

    def search(
        self, query_vector: list[float], filter_expr: str, top_k: int, threshold: float = 0.0
    ) -> list[SearchHit]: ...

    def count(self, doc_id: str | None = None) -> int: ...

    def stats(self) -> dict[str, Any]: ...


def _dot(a: list[float], b: list[float]) -> float:
    return sum(x * y for x, y in zip(a, b, strict=False))


def _cosine(a: list[float], b: list[float]) -> float:
    na = math.sqrt(sum(x * x for x in a))
    nb = math.sqrt(sum(y * y for y in b))
    if na == 0 or nb == 0:
        return 0.0
    return _dot(a, b) / (na * nb)


class LocalVectorStore:
    """文件型本地索引（JSON），用于单测与 Milvus 不可用时的降级演示。"""

    backend = "local"
    degraded = True

    def __init__(self, data_dir: str | Path) -> None:
        self.dir = Path(data_dir)
        self.dir.mkdir(parents=True, exist_ok=True)
        self.path = self.dir / "chunks.json"
        self._cache: dict[str, dict[str, Any]] | None = None

    def _load(self) -> dict[str, dict[str, Any]]:
        if self._cache is not None:
            return self._cache
        if not self.path.exists():
            self._cache = {}
            return self._cache
        try:
            raw = json.loads(self.path.read_text(encoding="utf-8"))
            self._cache = {item["chunk_id"]: item for item in raw.get("items", [])}
        except (json.JSONDecodeError, KeyError, OSError):
            self._cache = {}
        return self._cache

    def _flush(self) -> None:
        items = list(self._load().values())
        payload = {"items": items, "updated_at": int(time.time())}
        self.dir.mkdir(parents=True, exist_ok=True)
        fd, tmp = tempfile.mkstemp(dir=str(self.dir), suffix=".tmp")
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            json.dump(payload, fh, ensure_ascii=False)
        os.replace(tmp, self.path)

    def upsert(self, records: list[VectorRecord]) -> int:
        data = self._load()
        for rec in records:
            data[rec.chunk_id] = rec.meta() | {"vector": rec.vector}
        self._flush()
        return len(records)

    def delete_by_doc(self, doc_id: str, doc_version: str | None = None) -> int:
        data = self._load()
        targets = [
            cid
            for cid, item in data.items()
            if item.get("doc_id") == doc_id
            and (doc_version is None or item.get("doc_version") == doc_version)
        ]
        for cid in targets:
            data.pop(cid, None)
        if targets:
            self._flush()
        return len(targets)

    def search(
        self, query_vector: list[float], filter_expr: str, top_k: int, threshold: float = 0.0
    ) -> list[SearchHit]:
        ast = parse_filter(filter_expr)
        hits: list[SearchHit] = []
        for item in self._load().values():
            if not evaluate(ast, item):
                continue
            score = _dot(query_vector, item.get("vector", [])) if item.get("vector") else 0.0
            if score < threshold:
                continue
            meta = {k: v for k, v in item.items() if k not in ("vector", "content")}
            hits.append(
                SearchHit(
                    chunk_id=item["chunk_id"],
                    doc_id=str(item.get("doc_id", "")),
                    content=item.get("content", ""),
                    score=round(float(score), 6),
                    metadata=meta,
                )
            )
        hits.sort(key=lambda h: (-h.score, int(h.metadata.get("seq") or 0)))
        return hits[:top_k]

    def count(self, doc_id: str | None = None) -> int:
        data = self._load()
        if doc_id is None:
            return len(data)
        return sum(1 for item in data.values() if str(item.get("doc_id")) == str(doc_id))

    def stats(self) -> dict[str, Any]:
        data = self._load()
        by_kb: dict[str, int] = {}
        for item in data.values():
            by_kb[item.get("kb_type", "")] = by_kb.get(item.get("kb_type", ""), 0) + 1
        models = {item.get("embedding_model", "") for item in data.values()}
        dims = {len(item.get("vector") or []) for item in data.values()}
        return {
            "backend": self.backend,
            "degraded": self.degraded,
            "count": len(data),
            "by_kb_type": by_kb,
            "embedding_model": sorted(m for m in models if m),
            "dim": sorted(d for d in dims if d),
            "path": str(self.path),
        }


class MilvusVectorStore:
    """Milvus 2.4（pymilvus MilvusClient）。三个 collection 物理隔离。"""

    backend = "milvus"
    degraded = False

    def __init__(self, uri: str, dim: int, prefix: str = "kb_", embedding_model: str = "") -> None:
        from pymilvus import MilvusClient  # 延迟导入，本地后端不需要

        self.uri = uri
        self.dim = dim
        self.prefix = prefix
        self.embedding_model = embedding_model
        self.client = MilvusClient(uri=uri, timeout=10)

    def _collection(self, kb_type: str) -> str:
        return f"{self.prefix}{kb_type}" if kb_type in KB_TYPES else f"{self.prefix}service"

    def _ensure(self, collection: str) -> None:
        if self.client.has_collection(collection):
            return
        self.client.create_collection(
            collection_name=collection,
            dimension=self.dim,
            metric_type="COSINE",
            primary_field_name="chunk_id",
            id_type="string",
            max_length=64,
            vector_field_name="vector",
            auto_id=False,
            enable_dynamic_field=True,
            # 强一致：写入后立即可检索（Demo / 验收要求，避免 flush 时序问题）
            consistency_level="Strong",
        )

    def upsert(self, records: list[VectorRecord]) -> int:
        grouped: dict[str, list[dict[str, Any]]] = {}
        for rec in records:
            collection = self._collection(rec.kb_type)
            grouped.setdefault(collection, []).append(
                {
                    "chunk_id": rec.chunk_id,
                    "vector": rec.vector,
                    "doc_id": rec.doc_id,
                    "content": rec.content,
                    "kb_type": rec.kb_type,
                    "scope": rec.scope,
                    "doc_version": rec.doc_version,
                    "seq": rec.seq,
                    "section_path": rec.section_path,
                    "dept_id": rec.dept_id,
                    "category_id": rec.category_id,
                    "is_image_text": rec.is_image_text,
                    "embedding_model": rec.embedding_model,
                    "updated_at": rec.updated_at,
                }
            )
        total = 0
        for collection, rows in grouped.items():
            self._ensure(collection)
            self.client.upsert(collection_name=collection, data=rows)
            total += len(rows)
        return total

    def _collections(self) -> list[str]:
        return [self._collection(kb) for kb in KB_TYPES]

    def delete_by_doc(self, doc_id: str, doc_version: str | None = None) -> int:
        expr = f'doc_id == "{doc_id}"'
        if doc_version:
            expr += f' and doc_version == "{doc_version}"'
        removed = 0
        for collection in self._collections():
            if not self.client.has_collection(collection):
                continue
            res = self.client.delete(collection_name=collection, filter=expr)
            if isinstance(res, dict):
                removed += int(res.get("delete_count", 0) or 0)
        return removed

    def search(
        self, query_vector: list[float], filter_expr: str, top_k: int, threshold: float = 0.0
    ) -> list[SearchHit]:
        ast = parse_filter(filter_expr)
        wanted = extract_values(ast, "kb_type") or list(KB_TYPES)
        hits: list[SearchHit] = []
        for kb in wanted:
            collection = self._collection(str(kb))
            if not self.client.has_collection(collection):
                continue
            rows = self.client.search(
                collection_name=collection,
                data=[query_vector],
                filter=filter_expr or "",
                limit=top_k,
                output_fields=["*"],
                search_params={"metric_type": "COSINE", "params": {"ef": 64}},
            )
            for row in (rows[0] if rows else []):
                entity = row.get("entity", {})
                score = float(row.get("distance", 0.0))
                if score < threshold:
                    continue
                hits.append(
                    SearchHit(
                        chunk_id=str(row.get("id", "")),
                        doc_id=str(entity.get("doc_id", "")),
                        content=str(entity.get("content", "")),
                        score=round(score, 6),
                        metadata={k: v for k, v in entity.items() if k != "content"},
                    )
                )
        hits.sort(key=lambda h: (-h.score, int(h.metadata.get("seq") or 0)))
        return hits[:top_k]

    def count(self, doc_id: str | None = None) -> int:
        total = 0
        for collection in self._collections():
            if not self.client.has_collection(collection):
                continue
            if doc_id is None:
                total += int(self.client.get_collection_stats(collection).get("row_count", 0))
            else:
                total += len(
                    self.client.query(
                        collection_name=collection,
                        filter=f'doc_id == "{doc_id}"',
                        output_fields=["chunk_id"],
                        limit=16384,
                    )
                )
        return total

    def stats(self) -> dict[str, Any]:
        by_kb: dict[str, int] = {}
        models: set[str] = set()
        dims: set[int] = set()
        for kb in KB_TYPES:
            collection = self._collection(kb)
            if not self.client.has_collection(collection):
                continue
            try:
                rows = self.client.query(collection_name=collection, filter="", output_fields=["count(*)"])
                by_kb[kb] = int(rows[0].get("count(*)", 0)) if rows else 0
                sample = self.client.query(
                    collection_name=collection,
                    filter="",
                    output_fields=["chunk_id", "embedding_model", "vector"],
                    limit=1,
                )
                for item in sample:
                    if item.get("embedding_model"):
                        models.add(str(item["embedding_model"]))
                    if item.get("vector"):
                        dims.add(len(item["vector"]))
            except Exception:  # noqa: BLE001 - 空 collection / 未加载时以 0 计
                by_kb.setdefault(kb, 0)
        if not models:
            models.add(self.embedding_model)
        if not dims:
            dims.add(self.dim)
        return {
            "backend": self.backend,
            "degraded": self.degraded,
            "count": sum(by_kb.values()),
            "by_kb_type": by_kb,
            "embedding_model": sorted(m for m in models if m),
            "dim": sorted(d for d in dims if d),
            "uri": self.uri,
        }


_STORE: VectorStore | None = None
_STORE_SIGNATURE: tuple[str, str, str, int] = ("", "", "", 0)


def get_vector_store(
    backend: str = "auto",
    milvus_uri: str = "http://127.0.0.1:19531",
    data_dir: str = "data/vectors",
    dim: int = 1024,
    embedding_model: str = "bge-m3",
    prefix: str = "kb_",
    fallback_reason: str = "",
) -> tuple[VectorStore, str]:
    """返回 (store, 实际后端)。auto：Milvus 不可达则退本地，并把原因返回给调用方标记 degraded。"""
    global _STORE, _STORE_SIGNATURE

    signature = (backend, milvus_uri, data_dir, dim)
    if _STORE is not None and _STORE_SIGNATURE == signature:
        return _STORE, fallback_reason

    if backend in ("milvus", "auto"):
        try:
            store = MilvusVectorStore(milvus_uri, dim, prefix, embedding_model)
            _STORE, _STORE_SIGNATURE = store, signature
            return store, ""
        except Exception as exc:  # noqa: BLE001 - 降级需要捕获任意连接错误
            if backend == "milvus":
                raise
            reason = f"milvus 不可用，退本地索引: {exc}"
            store = LocalVectorStore(data_dir)
            _STORE, _STORE_SIGNATURE = store, signature
            return store, reason

    store = LocalVectorStore(data_dir)
    _STORE, _STORE_SIGNATURE = store, signature
    return store, ""
