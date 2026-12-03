"""OCR 与阅读顺序回填单测（F2.2 / AC-01）。"""

from __future__ import annotations

import base64

import pytest

from app.parser import parse
from app.parser.ocr import (
    LOW_CONFIDENCE_PREFIX,
    NoopOCR,
    PaddleOCRProvider,
    decorate_ocr_text,
    get_ocr,
)

PNG_1PX = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
)


class FakeOCR:
    name = "fake"

    def __init__(self, text: str, confidence: float = 0.95) -> None:
        self.text = text
        self.confidence = confidence
        self.calls = 0

    def recognize(self, image_bytes: bytes) -> tuple[str, float]:
        self.calls += 1
        return self.text, self.confidence


@pytest.fixture()
def pdf_with_image(tmp_path):
    import pymupdf

    path = tmp_path / "with_image.pdf"
    doc = pymupdf.open()
    page = doc.new_page()
    page.insert_text((72, 60), "Before image paragraph", fontsize=12)
    page.insert_image(pymupdf.Rect(72, 100, 200, 200), stream=PNG_1PX)
    page.insert_text((72, 320), "After image paragraph", fontsize=12)
    doc.save(str(path))
    doc.close()
    return str(path)


def test_ocr_text_is_inserted_in_reading_order(pdf_with_image):
    ocr = FakeOCR("图片中的年假条款")
    blocks = parse(pdf_with_image, "application/pdf", ocr=ocr)

    assert ocr.calls >= 1
    texts = [b.text for b in blocks]
    assert "图片中的年假条款" in texts
    image_index = texts.index("图片中的年假条款")
    assert image_index > 0
    # 按阅读顺序回填：图片文字在"之后段落"之前，而不是追加到末尾
    after_index = next(i for i, t in enumerate(texts) if "After image" in t)
    assert image_index < after_index
    assert blocks[image_index].is_image_text is True
    assert [b.order for b in blocks] == list(range(len(blocks)))


def test_low_confidence_text_is_marked(pdf_with_image):
    blocks = parse(pdf_with_image, "application/pdf", ocr=FakeOCR("看不清的条款", 0.4))
    marked = [b for b in blocks if b.is_image_text]
    assert marked, "低置信 OCR 结果应保留并打标"
    assert marked[0].text.startswith(LOW_CONFIDENCE_PREFIX)


def test_noop_ocr_skips_images(pdf_with_image):
    blocks = parse(pdf_with_image, "application/pdf", ocr=NoopOCR())
    assert all(not b.is_image_text for b in blocks)


def test_get_ocr_provider_selection():
    assert isinstance(get_ocr("noop"), NoopOCR)
    assert isinstance(get_ocr("paddleocr"), PaddleOCRProvider)


def test_decorate_ocr_text():
    assert decorate_ocr_text("", 0.9) == ""
    assert decorate_ocr_text("清晰文本", 0.95) == "清晰文本"
    assert decorate_ocr_text("模糊文本", 0.5) == f"{LOW_CONFIDENCE_PREFIX}模糊文本"
