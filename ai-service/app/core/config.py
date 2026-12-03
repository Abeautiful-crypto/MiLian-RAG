"""配置：全部来自环境变量（可被 .env 覆盖），不硬编码内网地址。"""

from __future__ import annotations

from functools import lru_cache

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(
        env_file=".env",
        env_file_encoding="utf-8",
        extra="ignore",
        case_sensitive=False,
    )

    app_env: str = "local"
    ai_host: str = "0.0.0.0"
    ai_port: int = 8000
    internal_token: str = "dev-internal-token"

    mysql_dsn: str = "root:milian_root@tcp(127.0.0.1:3307)/milian_rag?charset=utf8mb4"
    redis_addr: str = "127.0.0.1:6380"

    # 向量后端：auto 先试 Milvus，失败退本地（必须显式标 degraded）
    milvus_uri: str = "http://127.0.0.1:19531"
    vector_backend: str = "auto"
    vector_dir: str = "data/vectors"
    collection_prefix: str = "kb_"

    # Embedding：hash（无权重可跑，确定性）/ bge-m3（真实模型）
    embedding_provider: str = "hash"
    embedding_model: str = "bge-m3"
    embedding_dim: int = 1024
    embedding_batch: int = 32

    rerank_model: str = "bge-reranker-v2-m3"
    rerank_timeout_ms: int = 600
    recall_top_k: int = 20
    rerank_top_n: int = 3
    score_threshold: float = 0.0
    history_rounds: int = 6

    llm_provider: str = "mock"
    llm_base_url: str = ""
    llm_model: str = "deepseek-chat"
    llm_api_key: str = ""
    llm_temperature: float = 0.1
    llm_timeout_s: int = 60
    llm_max_tokens: int = 1024

    max_upload_mb: int = 50


@lru_cache
def get_settings() -> Settings:
    return Settings()
