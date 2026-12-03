"""解析器公共类型与工具。"""

from __future__ import annotations

from ..types import Block


class ParseError(Exception):
    """解析失败：带明确错误码，调用方转 4xx/5xx，不做未捕获异常。"""

    def __init__(self, code: str, message: str) -> None:
        super().__init__(message)
        self.code = code
        self.message = message


def normalize_blocks(blocks: list[Block]) -> list[Block]:
    """丢掉空块并按 order 归一化（保证 order 从 0 连续，阅读顺序稳定）。"""
    cleaned = [b for b in blocks if b.text and b.text.strip()]
    cleaned.sort(key=lambda b: (b.order, b.page or 0))
    result: list[Block] = []
    for idx, block in enumerate(cleaned):
        result.append(
            Block(
                text=block.text.strip(),
                order=idx,
                page=block.page,
                is_image_text=block.is_image_text,
            )
        )
    return result


def heading_markdown(level: int, text: str) -> str:
    """把标题统一成 Markdown 前缀，供 heading 切片策略识别（不扩展 Block 字段）。"""
    level = max(1, min(6, int(level)))
    return f"{'#' * level} {text.strip()}"


def is_heading(text: str) -> tuple[bool, int]:
    """识别 Markdown 标题，返回 (是否标题, 级别)。"""
    stripped = text.lstrip()
    level = 0
    while level < len(stripped) and level < 6 and stripped[level] == "#":
        level += 1
    if level > 0 and len(stripped) > level and stripped[level] == " ":
        return True, level
    return False, 0
