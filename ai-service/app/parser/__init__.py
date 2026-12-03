"""文档解析：PDF / Word / Excel / HTML + 图片 OCR（FR-01）。

统一入口：`parse(file_path, mime) -> list[Block]`，解析阶段**不做切片、不做向量化**。
"""

from .base import ParseError, normalize_blocks
from .dispatch import parse

__all__ = ["ParseError", "normalize_blocks", "parse"]
