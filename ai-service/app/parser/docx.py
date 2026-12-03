"""Word 解析（python-docx）：段落与表格按文档原始顺序输出，标题转 Markdown 前缀。"""

from __future__ import annotations

from ..types import Block
from .base import ParseError, heading_markdown, normalize_blocks


def _heading_level(style_name: str) -> int:
    name = (style_name or "").strip().lower()
    if not name.startswith("heading"):
        return 0
    parts = name.split()
    if len(parts) >= 2 and parts[-1].isdigit():
        return max(1, min(6, int(parts[-1])))
    return 1


def parse_docx(path: str) -> list[Block]:
    try:
        from docx import Document
        from docx.table import Table
        from docx.text.paragraph import Paragraph
    except ImportError as exc:  # pragma: no cover
        raise ParseError("dependency_missing", "缺少 python-docx 依赖") from exc

    try:
        document = Document(path)
    except Exception as exc:  # noqa: BLE001
        raise ParseError("corrupted", f"Word 文档无法打开: {exc}") from exc

    blocks: list[Block] = []
    order = 0

    for child in document.element.body.iterchildren():
        tag = child.tag.rsplit("}", 1)[-1]
        if tag == "p":
            paragraph = Paragraph(child, document)
            text = (paragraph.text or "").strip()
            if not text:
                continue
            level = _heading_level(paragraph.style.name if paragraph.style is not None else "")
            if level:
                text = heading_markdown(level, text)
            blocks.append(Block(text=text, order=order))
            order += 1
        elif tag == "tbl":
            table = Table(child, document)
            for row in table.rows:
                cells = [cell.text.strip().replace("\n", " ") for cell in row.cells]
                line = " | ".join([cell for cell in cells if cell])
                if line:
                    blocks.append(Block(text=line, order=order))
                    order += 1

    if not blocks:
        raise ParseError("empty", "Word 文档没有可解析的文本")
    return normalize_blocks(blocks)
