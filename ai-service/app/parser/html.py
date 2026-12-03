"""HTML 解析（BeautifulSoup）：按文档顺序抽取标题、段落、列表与表格行。"""

from __future__ import annotations

from ..types import Block
from .base import ParseError, heading_markdown, normalize_blocks

BLOCK_TAGS = {"h1", "h2", "h3", "h4", "h5", "h6", "p", "li", "tr", "blockquote", "pre"}


def parse_html(path: str) -> list[Block]:
    try:
        from bs4 import BeautifulSoup
    except ImportError as exc:  # pragma: no cover
        raise ParseError("dependency_missing", "缺少 beautifulsoup4 依赖") from exc

    try:
        with open(path, encoding="utf-8", errors="ignore") as fh:
            raw = fh.read()
    except OSError as exc:
        raise ParseError("unreadable", f"HTML 文件无法读取: {exc}") from exc

    soup = BeautifulSoup(raw, "html.parser")
    for tag in soup(["script", "style", "noscript"]):
        tag.decompose()

    blocks: list[Block] = []
    order = 0
    for element in soup.find_all(list(BLOCK_TAGS)):
        if element.name == "tr":
            cells = [cell.get_text(" ", strip=True) for cell in element.find_all(["td", "th"])]
            text = " | ".join([cell for cell in cells if cell])
        else:
            text = element.get_text(" ", strip=True)
        if not text:
            continue
        if element.name.startswith("h") and len(element.name) == 2 and element.name[1].isdigit():
            text = heading_markdown(int(element.name[1]), text)
        blocks.append(Block(text=text, order=order))
        order += 1

    if not blocks:
        raise ParseError("empty", "HTML 没有可解析的文本")
    return normalize_blocks(blocks)
