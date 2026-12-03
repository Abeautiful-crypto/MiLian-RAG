"""Embedding 封装（入库与查询必须同一模型、同一归一化方式）。"""

from .provider import BaseEmbedder, BGEM3Embedder, HashEmbedder, get_embedder

__all__ = ["BaseEmbedder", "BGEM3Embedder", "HashEmbedder", "get_embedder"]
