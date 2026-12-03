"""Embedding Provider。

- `bge-m3`：生产模型，1024 维，L2 归一化；
- `hash`：无权重环境的确定性替代（字符 n-gram 特征哈希 + 符号哈希，L2 归一化）。
  仅用于单测/无 GPU 演示，接口与维度完全一致，切换不改变上层代码。

约束（python-service.md §6）：入库与查询必须使用同一 provider 与同一归一化方式。
"""

from __future__ import annotations

import hashlib
import math
import unicodedata
from typing import Protocol

TOKEN_WEIGHTS: tuple[tuple[int, float], ...] = ((1, 1.0), (2, 1.6), (3, 1.2))


def normalize_text(text: str) -> str:
    """全角转半角、统一小写、压缩空白；不改变语义。"""
    s = unicodedata.normalize("NFKC", text or "").lower()
    return " ".join(s.split())


def l2_normalize(vec: list[float]) -> list[float]:
    norm = math.sqrt(sum(v * v for v in vec))
    if norm == 0:
        return vec
    return [v / norm for v in vec]


class BaseEmbedder(Protocol):
    name: str
    dim: int

    def embed(self, texts: list[str]) -> list[list[float]]: ...


class HashEmbedder:
    """确定性特征哈希 Embedding（无外部依赖，可跨进程复现）。"""

    def __init__(self, dim: int = 1024, name: str = "bge-m3-hash") -> None:
        if dim <= 0:
            raise ValueError("dim 必须为正整数")
        self.dim = dim
        self.name = name

    def embed_one(self, text: str) -> list[float]:
        vec = [0.0] * self.dim
        s = normalize_text(text)
        if not s:
            return vec
        chars = s.replace(" ", "")
        for n, weight in TOKEN_WEIGHTS:
            for i in range(len(chars) - n + 1):
                token = chars[i : i + n]
                digest = hashlib.blake2b(token.encode("utf-8"), digest_size=8).digest()
                idx = int.from_bytes(digest[:4], "little") % self.dim
                sign = 1.0 if digest[4] & 1 else -1.0
                vec[idx] += sign * weight
        return l2_normalize(vec)

    def embed(self, texts: list[str]) -> list[list[float]]:
        return [self.embed_one(t) for t in texts]


class BGEM3Embedder:
    """BGE-M3（需 sentence-transformers 与本地权重，默认不可用）。"""

    def __init__(self, model_path: str = "BAAI/bge-m3", dim: int = 1024, batch: int = 32) -> None:
        self.name = "bge-m3"
        self.dim = dim
        self.batch = batch
        self.model_path = model_path
        self._model = None

    def _load(self):
        if self._model is None:
            from sentence_transformers import SentenceTransformer  # 延迟导入，缺失不阻塞启动

            self._model = SentenceTransformer(self.model_path)
        return self._model

    def embed(self, texts: list[str]) -> list[list[float]]:
        if not texts:
            return []
        model = self._load()
        vectors: list[list[float]] = []
        for start in range(0, len(texts), self.batch):
            batch = texts[start : start + self.batch]
            arr = model.encode(batch, normalize_embeddings=True, batch_size=self.batch)
            vectors.extend([list(map(float, row)) for row in arr])
        return vectors


def get_embedder(provider: str = "hash", dim: int = 1024, model_path: str = "BAAI/bge-m3") -> BaseEmbedder:
    p = (provider or "hash").lower()
    if p in ("bge-m3", "bgem3", "bge"):
        return BGEM3Embedder(model_path=model_path, dim=dim)
    return HashEmbedder(dim=dim)
