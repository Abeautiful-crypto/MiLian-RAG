"""切片策略：fixed / recursive / heading / semantic。

铁律（python-service.md §5）：
1. seq 在 doc_id+doc_version 内从 1 连续递增；
2. section_path 用 " > " 连接，超过 512 字符截断；
3. overlap < chunk_size；
4. 纯函数，不写库、不向量化；
5. 空切片丢弃。
"""

from __future__ import annotations

import math
from dataclasses import dataclass, field

from ..parser.base import is_heading
from ..types import Block, Chunk

STRATEGIES = ("fixed", "recursive", "heading", "semantic")
SEPARATORS = ("\n\n", "\n", "。", "！", "？", "；", "，")
MAX_SECTION_PATH = 512


@dataclass
class SplitOptions:
    strategy: str = "recursive"
    chunk_size: int = 600
    overlap: int = 100
    max_level: int = 3
    threshold: float = 0.75
    window: int = 3
    embedder: object | None = field(default=None, repr=False)

    def validate(self) -> None:
        if self.strategy not in STRATEGIES:
            raise ValueError(f"未知切片策略: {self.strategy}")
        if self.chunk_size < 50:
            raise ValueError("chunk_size 不能小于 50")
        if self.overlap < 0:
            raise ValueError("overlap 不能为负")
        if self.overlap >= self.chunk_size:
            raise ValueError("overlap 必须小于 chunk_size，否则会死循环")
        if self.max_level < 1 or self.max_level > 6:
            raise ValueError("max_level 取值范围 1~6")
        if not 0 < self.threshold <= 1:
            raise ValueError("threshold 取值范围 (0, 1]")


def _fixed(text: str, size: int, overlap: int) -> list[str]:
    text = text.strip()
    if not text:
        return []
    if len(text) <= size:
        return [text]
    step = max(1, size - overlap)
    pieces: list[str] = []
    start = 0
    while start < len(text):
        piece = text[start : start + size].strip()
        if piece:
            pieces.append(piece)
        if start + size >= len(text):
            break
        start += step
    return pieces


def _pack(parts: list[str], sep: str, size: int) -> list[str]:
    chunks: list[str] = []
    buf = ""
    for part in parts:
        part = part.strip()
        if not part:
            continue
        candidate = f"{buf}{sep}{part}" if buf else part
        if len(candidate) <= size:
            buf = candidate
            continue
        if buf:
            chunks.append(buf)
        if len(part) <= size:
            buf = part
        else:
            chunks.extend(_recursive_cut(part, size))
            buf = ""
    if buf:
        chunks.append(buf)
    return chunks


def _recursive_cut(text: str, size: int) -> list[str]:
    for sep in SEPARATORS:
        if sep in text:
            return _pack(text.split(sep), sep, size)
    return _fixed(text, size, 0)


def _recursive(text: str, size: int, overlap: int) -> list[str]:
    base = _recursive_cut(text, size)
    if overlap <= 0 or len(base) <= 1:
        return base
    # 追加前一段尾部 overlap，保证跨片语义连续
    result = [base[0]]
    for idx in range(1, len(base)):
        tail = base[idx - 1][-overlap:]
        result.append(f"{tail}{base[idx]}")
    return result


def _heading_sections(blocks: list[Block], max_level: int) -> list[tuple[str, list[str]]]:
    sections: list[tuple[str, list[str]]] = []
    stack: list[tuple[int, str]] = []
    path = ""
    buffer: list[str] = []

    def flush() -> None:
        nonlocal buffer
        if buffer:
            sections.append((path, list(buffer)))
            buffer = []

    for block in blocks:
        is_head, level = is_heading(block.text)
        if is_head:
            flush()
            title = block.text.lstrip("#").strip()
            stack = [item for item in stack if item[0] < level]
            stack.append((level, title))
            stack = stack[:max_level]
            path = " > ".join(item[1] for item in stack)
        else:
            buffer.append(block.text)
    flush()
    return sections


def _sentences(text: str) -> list[str]:
    pieces: list[str] = []
    buf = ""
    for ch in text:
        buf += ch
        if ch in "。！？!?；;\n":
            if buf.strip():
                pieces.append(buf.strip())
            buf = ""
    if buf.strip():
        pieces.append(buf.strip())
    return pieces


def _semantic(text: str, size: int, threshold: float, embedder) -> list[str]:
    sentences = _sentences(text)
    if len(sentences) <= 1:
        return _fixed(text, size, 0)

    vectors = None
    if embedder is not None:
        try:
            vectors = embedder.embed(sentences)
        except Exception:  # noqa: BLE001 - 向量不可用时退化为长度切分
            vectors = None

    groups: list[list[str]] = []
    current: list[str] = []
    for idx, sentence in enumerate(sentences):
        if not current:
            current.append(sentence)
            continue
        breakpoint_detected = False
        if vectors is not None and idx < len(vectors) and idx - 1 < len(vectors):
            a, b = vectors[idx - 1], vectors[idx]
            dot = sum(x * y for x, y in zip(a, b, strict=False))
            norm_a = math.sqrt(sum(x * x for x in a)) or 1.0
            norm_b = math.sqrt(sum(y * y for y in b)) or 1.0
            similarity = dot / (norm_a * norm_b)
            breakpoint_detected = similarity < threshold
        if breakpoint_detected or len("".join(current)) + len(sentence) > size:
            groups.append(current)
            current = [sentence]
        else:
            current.append(sentence)
    if current:
        groups.append(current)
    return ["".join(group) for group in groups if "".join(group).strip()]


def _truncate_path(path: str) -> str:
    return path[:MAX_SECTION_PATH] if path else ""


def split(blocks: list[Block], meta: dict, options: SplitOptions | None = None) -> list[Chunk]:
    """把 Blocks 切成 Chunks。meta 需含 doc_id/doc_version/kb_type/scope/dept_id/category_id。"""
    opts = options or SplitOptions()
    opts.validate()

    doc_id = str(meta.get("doc_id", ""))
    doc_version = str(meta.get("doc_version", "v1"))
    kb_type = str(meta.get("kb_type", ""))
    scope = str(meta.get("scope", "public"))
    dept_id = int(meta.get("dept_id", 0) or 0)
    category_id = int(meta.get("category_id", 0) or 0)

    pieces: list[tuple[str, str]] = []  # (section_path, content)

    if opts.strategy == "fixed":
        text = "\n".join(b.text for b in blocks)
        pieces = [("", item) for item in _fixed(text, opts.chunk_size, opts.overlap)]
    elif opts.strategy == "recursive":
        text = "\n".join(b.text for b in blocks)
        pieces = [("", item) for item in _recursive(text, opts.chunk_size, opts.overlap)]
    elif opts.strategy == "heading":
        for path, texts in _heading_sections(blocks, opts.max_level):
            for item in _fixed("\n".join(texts), opts.chunk_size, opts.overlap):
                pieces.append((path, item))
    else:  # semantic
        text = "\n".join(b.text for b in blocks)
        pieces = [("", item) for item in _semantic(text, opts.chunk_size, opts.threshold, opts.embedder)]

    chunks: list[Chunk] = []
    seq = 0
    for path, content in pieces:
        content = (content or "").strip()
        if not content:
            continue
        seq += 1
        chunks.append(
            Chunk(
                doc_id=doc_id,
                seq=seq,
                content=content,
                section_path=_truncate_path(path),
                doc_version=doc_version,
                kb_type=kb_type,
                scope=scope,
                dept_id=dept_id,
                category_id=category_id,
                token_count=len(content),
            )
        )
    return chunks
