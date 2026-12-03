"""OCR Provider：默认 noop（无权重环境不阻塞解析），生产用 PaddleOCR。

低置信（<0.6）片段：`is_image_text=True` 且正文前加「[识别存疑]」（可砍项，见 dev-plan §6.2）。
"""

from __future__ import annotations

from typing import Protocol

LOW_CONFIDENCE = 0.6
LOW_CONFIDENCE_PREFIX = "[识别存疑]"


class OCRProvider(Protocol):
    name: str

    def recognize(self, image_bytes: bytes) -> tuple[str, float]:
        """返回 (文本, 置信度)。无法识别时返回 ("", 0.0)。"""
        ...


class NoopOCR:
    """无 OCR 能力时的占位实现（显式标记 skipped，不假装识别成功）。"""

    name = "noop"

    def recognize(self, image_bytes: bytes) -> tuple[str, float]:
        return "", 0.0


class PaddleOCRProvider:
    """PaddleOCR 封装（惰性加载，缺依赖时退化为 Noop 语义）。"""

    name = "paddleocr"

    def __init__(self) -> None:
        self._engine = None
        self._failed = False

    def _load(self):
        if self._engine is None and not self._failed:
            try:
                from paddleocr import PaddleOCR  # 仅生产镜像安装

                self._engine = PaddleOCR(use_angle_cls=True, lang="ch", show_log=False)
            except Exception:  # noqa: BLE001 - 缺依赖/权重时显式降级
                self._failed = True
        return self._engine

    def recognize(self, image_bytes: bytes) -> tuple[str, float]:
        engine = self._load()
        if engine is None:
            return "", 0.0
        import io

        import numpy as np
        from PIL import Image

        image = np.array(Image.open(io.BytesIO(image_bytes)).convert("RGB"))
        result = engine.ocr(image, cls=True) or []
        lines: list[str] = []
        confidences: list[float] = []
        for page in result:
            for item in page or []:
                text, score = item[1][0], float(item[1][1])
                lines.append(text)
                confidences.append(score)
        if not lines:
            return "", 0.0
        return "\n".join(lines), min(confidences)


def get_ocr(provider: str = "noop") -> OCRProvider:
    if provider in ("paddle", "paddleocr"):
        return PaddleOCRProvider()
    return NoopOCR()


def decorate_ocr_text(text: str, confidence: float) -> str:
    """低置信文本加存疑标记（保留原文，便于人工复核）。"""
    text = (text or "").strip()
    if not text:
        return ""
    if confidence < LOW_CONFIDENCE:
        return f"{LOW_CONFIDENCE_PREFIX}{text}"
    return text
