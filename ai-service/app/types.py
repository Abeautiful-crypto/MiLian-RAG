"""跨模块统一数据结构（不得私改字段，见 .agent/backend/python-service.md §3）。"""

from __future__ import annotations

from dataclasses import asdict, dataclass, field


@dataclass
class Block:
    """解析产物。order 是阅读顺序，OCR 回填依赖它。"""

    text: str
    order: int
    page: int | None = None
    is_image_text: bool = False

    def to_dict(self) -> dict:
        return asdict(self)


@dataclass
class Chunk:
    """切片产物：9 个字段是引用溯源的最小集。"""

    doc_id: str
    seq: int
    content: str
    section_path: str
    doc_version: str
    kb_type: str
    scope: str
    dept_id: int
    category_id: int
    token_count: int = 0
    is_image_text: bool = False
    chunk_id: str = ""

    def __post_init__(self) -> None:
        if not self.chunk_id:
            self.chunk_id = f"{self.doc_id}_{self.seq}"

    def to_dict(self) -> dict:
        return asdict(self)


@dataclass
class Ref:
    """引用（返回给 Go 组装、前端渲染）。"""

    chunk_id: str
    doc_id: str
    title: str = ""
    version: str = ""
    section_path: str = ""
    content: str = ""
    score: float = 0.0
    metadata: dict = field(default_factory=dict)

    def to_dict(self) -> dict:
        return asdict(self)


@dataclass
class SearchHit:
    chunk_id: str
    doc_id: str
    content: str
    score: float
    metadata: dict = field(default_factory=dict)

    def to_dict(self) -> dict:
        return asdict(self)
