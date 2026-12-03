"""Excel 解析（openpyxl）：每个 sheet 作为一级标题，逐行转成 "单元格 | 单元格" 文本。"""

from __future__ import annotations

from ..types import Block
from .base import ParseError, heading_markdown, normalize_blocks

MAX_ROWS = 5000


def parse_xlsx(path: str) -> list[Block]:
    try:
        from openpyxl import load_workbook
    except ImportError as exc:  # pragma: no cover
        raise ParseError("dependency_missing", "缺少 openpyxl 依赖") from exc

    try:
        workbook = load_workbook(path, read_only=True, data_only=True)
    except Exception as exc:  # noqa: BLE001
        raise ParseError("corrupted", f"Excel 文件无法打开: {exc}") from exc

    blocks: list[Block] = []
    order = 0
    try:
        for sheet in workbook.worksheets:
            blocks.append(Block(text=heading_markdown(1, sheet.title), order=order))
            order += 1
            for row_index, row in enumerate(sheet.iter_rows(values_only=True)):
                if row_index >= MAX_ROWS:
                    break
                values = [str(cell).strip() for cell in row if cell is not None and str(cell).strip()]
                if not values:
                    continue
                blocks.append(Block(text=" | ".join(values), order=order))
                order += 1
    finally:
        workbook.close()

    if not blocks:
        raise ParseError("empty", "Excel 没有可解析的内容")
    return normalize_blocks(blocks)
