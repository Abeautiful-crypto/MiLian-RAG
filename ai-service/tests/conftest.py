"""pytest 全局夹具：默认不依赖真实 Milvus / 模型权重（T4 零外部依赖）。"""

from __future__ import annotations

import os
import tempfile
from pathlib import Path

_TMP = Path(tempfile.mkdtemp(prefix="milian_ai_test_"))

os.environ.setdefault("APP_ENV", "test")
os.environ.setdefault("INTERNAL_TOKEN", "test-internal-token")
os.environ.setdefault("VECTOR_BACKEND", "local")
os.environ.setdefault("VECTOR_DIR", str(_TMP / "vectors"))
os.environ.setdefault("EMBEDDING_PROVIDER", "hash")
os.environ.setdefault("LLM_PROVIDER", "mock")
