"""纯文本 / Markdown 解析：标题行保留 `#` 前缀（供 is_heading 识别），其余按空行分段。"""

from __future__ import annotations

import re

from ..types import Block
from .base import ParseError

HEADING_RE = re.compile(r"^(#{1,6})\s+\S")


def parse_text(file_path: str) -> list[Block]:
    try:
        with open(file_path, encoding="utf-8", errors="replace") as fh:
            raw = fh.read()
    except OSError as exc:
        raise ParseError("unreadable", f"读取文本失败: {exc}") from exc

    if not raw.strip():
        raise ParseError("empty", "文档内容为空")

    blocks: list[Block] = []
    buffer: list[str] = []

    def flush() -> None:
        if not buffer:
            return
        text = "\n".join(buffer).strip()
        buffer.clear()
        if text:
            blocks.append(Block(text=text, order=len(blocks)))

    for line in raw.splitlines():
        stripped = line.strip()
        if not stripped:
            flush()
            continue
        if HEADING_RE.match(stripped):
            flush()
            blocks.append(Block(text=stripped, order=len(blocks)))
            continue
        buffer.append(line.rstrip())
    flush()

    if not blocks:
        raise ParseError("empty", "文档内容为空")
    return blocks
