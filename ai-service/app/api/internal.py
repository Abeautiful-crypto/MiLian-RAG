"""内部接口：healthz / parse / embed / ingest / delete / retrieve / rerank / generate。

鉴权：全部要求 X-Internal-Token（缺失 401）。
边界：权限过滤由 Go 决策，本层只执行收到的 filter_expr；缺 filter 直接 400。
"""

from __future__ import annotations

import json
import logging
from typing import Any

from fastapi import APIRouter, Depends, HTTPException
from fastapi.responses import StreamingResponse
from pydantic import BaseModel, Field

from .. import __version__
from ..core.config import get_settings
from ..core.security import require_internal_token
from ..embedding import get_embedder
from ..llm import NO_ANSWER_TEXT, stream_answer
from ..llm.citations import StreamCitationFilter
from ..parser import parse
from ..parser.base import ParseError
from ..pipeline import ingest_document
from ..pipeline.ingest import IngestResult
from ..reranker import rerank
from ..vector.store import get_vector_store

log = logging.getLogger("ai_service.internal")

router = APIRouter(dependencies=[Depends(require_internal_token)])


def _deps():
    settings = get_settings()
    embedder = get_embedder(settings.embedding_provider, settings.embedding_dim)
    store, reason = get_vector_store(
        backend=settings.vector_backend,
        milvus_uri=settings.milvus_uri,
        data_dir=settings.vector_dir,
        dim=settings.embedding_dim,
        embedding_model=embedder.name,
        prefix=settings.collection_prefix,
    )
    return settings, embedder, store, reason


@router.get("/healthz")
def healthz() -> dict:
    """健康检查：返回服务版本、模型与向量后端状态（降级必须显式）。"""
    settings, embedder, store, reason = _deps()
    stats = store.stats()
    deps = {
        "embedding": {
            "provider": settings.embedding_provider,
            "model": embedder.name,
            "dim": settings.embedding_dim,
            "ready": True,
        },
        "vector": {
            "backend": stats.get("backend"),
            "degraded": stats.get("degraded"),
            "count": stats.get("count"),
            "fallback_reason": reason,
        },
        "llm": {
            "provider": settings.llm_provider,
            "model": settings.llm_model,
            "ready": settings.llm_provider == "mock" or bool(settings.llm_base_url),
        },
    }
    return {
        "status": "ok",
        "service": "ai-service",
        "version": __version__,
        "env": settings.app_env,
        "deps": deps,
    }


class ParseIn(BaseModel):
    file_path: str
    mime: str = ""


@router.post("/parse")
def parse_document(payload: ParseIn) -> dict[str, Any]:
    try:
        blocks = parse(payload.file_path, payload.mime)
    except ParseError as exc:
        raise HTTPException(status_code=400, detail={"code": exc.code, "message": exc.message}) from exc
    return {"blocks": [block.to_dict() for block in blocks]}


class EmbedIn(BaseModel):
    texts: list[str] = Field(default_factory=list)


@router.post("/embed")
def embed(payload: EmbedIn) -> dict[str, Any]:
    _, embedder, _, _ = _deps()
    vectors = embedder.embed(payload.texts)
    return {"model": embedder.name, "dim": embedder.dim, "vectors": vectors}


class IngestIn(BaseModel):
    # Go 侧 doc_id 是 uint64，这里同时接受数字与字符串（统一转 str 后使用）
    doc_id: int | str
    doc_version: str = "v1"
    kb_type: str
    scope: str = "public"
    dept_id: int = 0
    category_id: int = 0
    strategy: str = "recursive"
    params: dict[str, Any] = Field(default_factory=dict)
    file_path: str = ""
    mime: str = ""
    content: str = ""


def _serialize(result: IngestResult) -> dict[str, Any]:
    return {
        "doc_id": result.doc_id,
        "doc_version": result.doc_version,
        "chunk_count": result.chunk_count,
        "degraded": result.degraded,
        "backend": result.vector_backend,
        "message": result.degraded_reason,
        "chunks": [
            {
                "seq": chunk.seq,
                "content": chunk.content,
                "section_path": chunk.section_path,
                "token_count": chunk.token_count,
                "is_image_text": chunk.is_image_text,
            }
            for chunk in result.chunks
        ],
    }


@router.post("/ingest")
def ingest(payload: IngestIn) -> dict[str, Any]:
    """同步执行 解析→切片→向量化→写库；全部成功才返回（由 Go 回写已入库）。"""
    _, embedder, store, _ = _deps()
    try:
        result = ingest_document(
            doc_id=str(payload.doc_id),
            doc_version=payload.doc_version,
            kb_type=payload.kb_type,
            scope=payload.scope,
            dept_id=payload.dept_id,
            category_id=payload.category_id,
            strategy=payload.strategy,
            params=payload.params,
            embedder=embedder,
            store=store,
            file_path=payload.file_path,
            mime=payload.mime,
            content=payload.content,
        )
    except ParseError as exc:
        raise HTTPException(status_code=400, detail={"code": exc.code, "message": exc.message}) from exc
    log.info("ingest done doc_id=%s chunks=%d backend=%s", payload.doc_id, result.chunk_count, store.backend)
    return _serialize(result)


class RetrieveIn(BaseModel):
    query: str
    filter_expr: str = ""
    top_k: int = 20


@router.post("/retrieve")
def retrieve(payload: RetrieveIn) -> dict[str, Any]:
    """召回：过滤表达式由 Go 决策，本层只执行；缺 filter 直接 400（python-service.md §1）。"""
    if not payload.filter_expr.strip():
        raise HTTPException(
            status_code=400,
            detail={"code": "filter_required", "message": "filter_expr 不可为空，权限过滤必须由调用方下推"},
        )
    _, embedder, store, _ = _deps()
    top_k = max(1, min(payload.top_k or 20, 100))
    query_vector = embedder.embed([payload.query])[0]
    hits = store.search(query_vector, payload.filter_expr, top_k)
    # 被拦截候选：同一 query 的宽检索与过滤检索差集（用于 retrieval_log.blocked_ids）
    wide = store.search(query_vector, "", top_k)
    filtered_ids = {hit.chunk_id for hit in hits}
    blocked_hits = [hit for hit in wide if hit.chunk_id not in filtered_ids]
    # 分数用于前端区分「没检索到」与「有内部匹配但无权」（避免两句矛盾文案）
    visible_top = max((hit.score for hit in hits), default=0.0)
    blocked_top = max((hit.score for hit in blocked_hits), default=0.0)
    return {
        "items": [hit.to_dict() for hit in hits],
        "blocked_ids": [hit.chunk_id for hit in blocked_hits],
        "visible_top_score": round(float(visible_top), 6),
        "blocked_top_score": round(float(blocked_top), 6),
        "backend": store.backend,
        "degraded": bool(getattr(store, "degraded", False)),
    }


class RerankIn(BaseModel):
    query: str
    candidates: list[dict[str, Any]] = Field(default_factory=list)
    top_n: int = 3
    timeout_ms: int = 600


@router.post("/rerank")
async def rerank_endpoint(payload: RerankIn) -> dict[str, Any]:
    result = await rerank(payload.query, payload.candidates, payload.top_n, payload.timeout_ms)
    return {"items": result.items, "degraded": result.degraded, "reason": result.reason}


class GenerateIn(BaseModel):
    question: str
    refs: list[dict[str, Any]] = Field(default_factory=list)
    history: list[dict[str, str]] = Field(default_factory=list)


def _sse(payload: dict[str, Any]) -> str:
    return f"data: {json.dumps(payload, ensure_ascii=False)}\n\n"


@router.post("/generate")
async def generate(payload: GenerateIn):
    """流式生成：空 refs 走固定话术（不调 LLM）；越界引用编号在流中剔除。"""
    settings = get_settings()

    async def event_stream():
        if not payload.refs:
            yield _sse({"type": "delta", "delta": NO_ANSWER_TEXT})
            yield "data: [DONE]\n\n"
            return
        citation = StreamCitationFilter(len(payload.refs))
        try:
            async for piece in stream_answer(
                payload.question, payload.refs, payload.history, settings.history_rounds
            ):
                visible = citation.feed(piece)
                if visible:
                    yield _sse({"type": "delta", "delta": visible})
            tail = citation.flush()
            if tail:
                yield _sse({"type": "delta", "delta": tail})
            if citation.removed:
                log.warning("removed out-of-range citations: %s", citation.removed)
            yield "data: [DONE]\n\n"
        except Exception as exc:  # noqa: BLE001 - 断流要显式告知前端
            log.exception("generate failed: %s", exc)
            yield _sse({"type": "error", "message": "服务暂时不可用，请稍后重试"})

    return StreamingResponse(event_stream(), media_type="text/event-stream")


class DeleteIn(BaseModel):
    doc_id: int | str
    doc_version: str = ""


@router.post("/delete")
def delete_document(payload: DeleteIn) -> dict[str, Any]:
    _, _, store, _ = _deps()
    doc_id = str(payload.doc_id)
    removed = store.delete_by_doc(doc_id, payload.doc_version or None)
    log.info("delete vectors doc_id=%s version=%s removed=%d", doc_id, payload.doc_version, removed)
    return {"removed": removed, "backend": store.backend}
