"""PDF 解析（PyMuPDF）：文本 + 图片 OCR 按阅读顺序回填。"""

from __future__ import annotations

from ..types import Block
from .base import ParseError, normalize_blocks
from .ocr import OCRProvider, decorate_ocr_text


def parse_pdf(path: str, ocr: OCRProvider | None = None) -> list[Block]:
    try:
        import pymupdf as fitz
    except ImportError as exc:  # pragma: no cover - 生产镜像已安装
        raise ParseError("dependency_missing", "缺少 PyMuPDF 依赖") from exc

    try:
        doc = fitz.open(path)
    except Exception as exc:  # noqa: BLE001 - 损坏文件统一转 ParseError
        raise ParseError("corrupted", f"PDF 无法打开: {exc}") from exc

    if getattr(doc, "needs_pass", False):
        doc.close()
        raise ParseError("encrypted", "PDF 已加密，请提供解密后的文件")

    blocks: list[Block] = []
    order = 0
    try:
        for page_no, page in enumerate(doc, start=1):
            items: list[tuple[float, float, str, object]] = []
            payload = page.get_text("dict")
            for raw in payload.get("blocks", []):
                bbox = raw.get("bbox", (0.0, 0.0, 0.0, 0.0))
                if raw.get("type") == 0:
                    text = "".join(
                        span.get("text", "")
                        for line in raw.get("lines", [])
                        for span in line.get("spans", [])
                    )
                    if text.strip():
                        items.append((float(bbox[1]), float(bbox[0]), "text", text))
                else:
                    items.append((float(bbox[1]), float(bbox[0]), "image", raw))
            # 按页内阅读顺序（先上后下、先左后右）排序，OCR 结果据此回填而不是追加末尾
            items.sort(key=lambda item: (round(item[0], 1), item[1]))

            for _, _, kind, payload_item in items:
                if kind == "text":
                    blocks.append(Block(text=str(payload_item), order=order, page=page_no))
                    order += 1
                    continue
                if ocr is None:
                    continue
                image_bytes = payload_item.get("image") if isinstance(payload_item, dict) else None
                if not image_bytes:
                    continue
                text, confidence = ocr.recognize(image_bytes)
                decorated = decorate_ocr_text(text, confidence)
                if decorated:
                    blocks.append(
                        Block(text=decorated, order=order, page=page_no, is_image_text=True)
                    )
                    order += 1
    finally:
        doc.close()

    if not blocks:
        raise ParseError("empty", "PDF 未解析出任何文本（可能是扫描件，需 OCR）")
    return normalize_blocks(blocks)
