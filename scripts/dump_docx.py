#!/usr/bin/env python3
"""把 docx 的段落与表格全文导出为 UTF-8 文本（便于在 IDE 里阅读与精确定位）。"""

from __future__ import annotations

import sys
from pathlib import Path

from docx import Document


def main(src: str, dst: str) -> None:
    doc = Document(src)
    lines: list[str] = [f"# {Path(src).name}", ""]
    for index, para in enumerate(doc.paragraphs):
        text = para.text.strip()
        if text:
            lines.append(f"[P{index}] ({para.style.name}) {text}")
    for table_index, table in enumerate(doc.tables):
        lines.append("")
        lines.append(f"=== TABLE {table_index} ({len(table.rows)}x{len(table.columns)}) ===")
        for row_index, row in enumerate(table.rows):
            cells = [cell.text.strip().replace("\n", " / ") for cell in row.cells]
            lines.append(f"[T{table_index}R{row_index}] " + " | ".join(cells))
    Path(dst).write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(f"wrote {dst} ({len(lines)} lines)")


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
