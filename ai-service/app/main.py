"""ai-service 入口（FastAPI）。仅监听内网，所有 /internal/* 需 X-Internal-Token。"""

from __future__ import annotations

import logging

from fastapi import FastAPI
from fastapi.responses import JSONResponse

from . import __version__
from .api import router as internal_router
from .core.config import get_settings

logging.basicConfig(
    level=logging.INFO,
    format='{"ts":"%(asctime)s","level":"%(levelname)s","logger":"%(name)s","msg":"%(message)s"}',
)


def create_app() -> FastAPI:
    settings = get_settings()
    app = FastAPI(
        title="米连 RAG 模型服务",
        version=__version__,
        docs_url="/internal/docs",
        openapi_url="/internal/openapi.json",
    )
    app.include_router(internal_router, prefix="/internal")

    @app.exception_handler(Exception)
    async def unhandled_exception_handler(_request, exc: Exception) -> JSONResponse:  # noqa: ANN001
        logging.getLogger("ai_service").exception("unhandled error: %s", exc)
        return JSONResponse(status_code=500, content={"code": 50001, "message": "内部服务错误"})

    @app.get("/healthz")
    def root_healthz() -> dict:
        # 容器/负载均衡用的轻量存活探针（不触达模型与向量库）。
        return {"status": "ok", "service": "ai-service", "version": __version__, "env": settings.app_env}

    return app


app = create_app()
