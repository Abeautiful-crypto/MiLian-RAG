"""统一解析入口：四种格式同一签名，解析阶段不做切片/向量化。"""

from __future__ import annotations

import os

from ..types import Block
from .base import ParseError
from .docx import parse_docx
from .html import parse_html
from .ocr import OCRProvider, get_ocr
from .pdf import parse_pdf
from .text import parse_text
from .xlsx import parse_xlsx

MIME_BY_EXT = {
    ".pdf": "application/pdf",
    ".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
    ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    ".html": "text/html",
    ".htm": "text/html",
    ".txt": "text/plain",
    ".md": "text/markdown",
    ".markdown": "text/markdown",
}

SUPPORTED = set(MIME_BY_EXT.values()) | {"application/msword", "application/vnd.ms-excel"}
TEXT_MIMES = {"text/plain", "text/markdown"}


def detect_mime(path: str, mime: str = "") -> str:
    if mime:
        return mime.split(";")[0].strip().lower()
    return MIME_BY_EXT.get(os.path.splitext(path)[1].lower(), "")


def parse(file_path: str, mime: str = "", ocr: OCRProvider | None = None) -> list[Block]:
    """按 MIME/扩展名选择解析器；不支持或文件异常时抛 ParseError。"""
    if not file_path or not os.path.isfile(file_path):
        raise ParseError("not_found", f"文件不存在: {file_path}")

    resolved = detect_mime(file_path, mime)
    ext = os.path.splitext(file_path)[1].lower()

    if resolved == "application/pdf" or ext == ".pdf":
        return parse_pdf(file_path, ocr=ocr if ocr is not None else get_ocr("noop"))
    if "wordprocessingml" in resolved or ext == ".docx":
        return parse_docx(file_path)
    if "spreadsheetml" in resolved or ext == ".xlsx":
        return parse_xlsx(file_path)
    if resolved == "text/html" or ext in (".html", ".htm"):
        return parse_html(file_path)
    if resolved in TEXT_MIMES or ext in (".txt", ".md", ".markdown"):
        return parse_text(file_path)
    raise ParseError("unsupported", f"不支持的文件类型: {resolved or ext or 'unknown'}")
