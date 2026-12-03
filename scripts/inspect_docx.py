#!/usr/bin/env python3
"""探查 docx 结构（章节标题 + 关键行），用于安全地增量修改需求/计划文档。"""

from __future__ import annotations

import sys

from docx import Document

KEYWORDS = ("客服", "转人工", "人工", "登录", "FR-", "AC-", "会话", "H5")


def main(path: str) -> None:
    doc = Document(path)
    print(f"=== {path} ===")
    print(f"paragraphs={len(doc.paragraphs)} tables={len(doc.tables)}")
    for index, para in enumerate(doc.paragraphs):
        text = para.text.strip()
        if not text:
            continue
        style = para.style.name
        is_heading = style.startswith("Heading") or style.startswith("标题")
        if is_heading or any(key in text for key in KEYWORDS):
            print(f"[{index}] ({style}) {text[:110]}")
    for table_index, table in enumerate(doc.tables):
        print(f"--- table {table_index}: rows={len(table.rows)} cols={len(table.columns)}")
        for row_index, row in enumerate(table.rows[:3]):
            cells = [cell.text.strip().replace("\n", " ")[:28] for cell in row.cells]
            print(f"    r{row_index}: {cells}")


if __name__ == "__main__":
    for file_path in sys.argv[1:]:
        main(file_path)
