"""入库编排：解析 → 切片 → 向量化 → 写 Milvus（FR-03/FR-04）。"""

from .ingest import IngestResult, ingest_document

__all__ = ["IngestResult", "ingest_document"]
