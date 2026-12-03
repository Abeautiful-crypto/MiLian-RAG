"""重排：Cross-Encoder 打分取 TopN；超时按召回序降级并标 degraded（P4 坑）。

默认 scorer 为词面 n-gram 打分（无权重可跑）；生产可注入 bge-reranker-v2-m3。
"""

from __future__ import annotations

import asyncio
import logging
import unicodedata
from collections.abc import Callable
from dataclasses import dataclass, field

log = logging.getLogger("ai_service.reranker")

DEFAULT_TIMEOUT_MS = 600
DEFAULT_TOP_N = 3

Scorer = Callable[[str, str], float]


def _ngrams(text: str, n: int = 2) -> set[str]:
    normalized = "".join(unicodedata.normalize("NFKC", text or "").lower().split())
    if len(normalized) < n:
        return {normalized} if normalized else set()
    return {normalized[i : i + n] for i in range(len(normalized) - n + 1)}


def lexical_score(query: str, text: str) -> float:
    """词面打分：query 的 n-gram 在候选中的覆盖率（0~1）。"""
    q = _ngrams(query)
    if not q:
        return 0.0
    t = _ngrams(text)
    if not t:
        return 0.0
    overlap = len(q & t)
    # 覆盖率 + 轻微长度惩罚，避免长文本堆词占优
    return round(overlap / len(q) * (1.0 - min(len(text), 2000) / 10000), 6)


class CrossEncoderScorer:
    """bge-reranker-v2-m3 封装（惰性加载；不可用时退回词面打分）。"""

    name = "bge-reranker-v2-m3"

    def __init__(self, model_path: str = "BAAI/bge-reranker-v2-m3") -> None:
        self.model_path = model_path
        self._model = None
        self._failed = False

    def _load(self):
        if self._model is None and not self._failed:
            try:
                from sentence_transformers import CrossEncoder

                self._model = CrossEncoder(self.model_path)
            except Exception:  # noqa: BLE001
                self._failed = True
        return self._model

    def __call__(self, query: str, text: str) -> float:
        model = self._load()
        if model is None:
            return lexical_score(query, text)
        try:
            score = float(model.predict([(query, text)])[0])
        except Exception:  # noqa: BLE001
            return lexical_score(query, text)
        return round(score, 6)


@dataclass
class RerankResult:
    items: list[dict] = field(default_factory=list)
    degraded: bool = False
    reason: str = ""


async def rerank(
    query: str,
    candidates: list[dict],
    top_n: int = DEFAULT_TOP_N,
    timeout_ms: int = DEFAULT_TIMEOUT_MS,
    scorer: Scorer | None = None,
) -> RerankResult:
    """对候选打分并取 TopN；超时返回召回序并用 degraded 标记。"""
    if not candidates:
        return RerankResult(items=[], degraded=False)

    scorer = scorer or lexical_score
    try:
        scores = await asyncio.wait_for(
            asyncio.to_thread(lambda: [scorer(query, str(item.get("content", ""))) for item in candidates]),
            timeout=timeout_ms / 1000,
        )
    except TimeoutError:
        log.warning("rerank timeout after %sms, fallback to recall order", timeout_ms)
        return RerankResult(items=candidates[:top_n], degraded=True, reason=f"rerank 超时（{timeout_ms}ms）")
    except Exception as exc:  # noqa: BLE001 - 任何打分异常都降级，不抛 5xx
        log.warning("rerank failed, fallback: %s", exc)
        return RerankResult(items=candidates[:top_n], degraded=True, reason=f"rerank 异常: {exc}")

    ranked = sorted(
        zip(candidates, scores, strict=False),
        key=lambda pair: (-pair[1], int(pair[0].get("seq") or 0), str(pair[0].get("chunk_id", ""))),
    )
    items = []
    for candidate, score in ranked[:top_n]:
        enriched = dict(candidate)
        enriched["score"] = score
        items.append(enriched)
    return RerankResult(items=items, degraded=False)
