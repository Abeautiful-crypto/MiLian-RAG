"""向量后端：Milvus（生产）/ 本地索引（降级，必须显式标记）。"""

from .store import (
    LocalVectorStore,
    MilvusVectorStore,
    VectorRecord,
    VectorStore,
    get_vector_store,
)

__all__ = [
    "LocalVectorStore",
    "MilvusVectorStore",
    "VectorRecord",
    "VectorStore",
    "get_vector_store",
]
