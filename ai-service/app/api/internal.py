"""内部接口：healthz / parse / embed / retrieve / rerank / generate / ingest。"""

from __future__ import annotations

import logging

from fastapi import APIRouter, Depends

from .. import __version__
from ..core.config import get_settings
from ..core.security import require_internal_token
from ..embedding import get_embedder
from ..vector.store import get_vector_store

log = logging.getLogger("ai_service.internal")

router = APIRouter(dependencies=[Depends(require_internal_token)])


@router.get("/healthz")
def healthz() -> dict:
    """健康检查：返回服务版本、模型与向量后端状态（降级必须显式）。"""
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
