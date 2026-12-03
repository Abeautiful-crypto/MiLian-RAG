"""重排单测：Top3、稳定排序、600ms 超时降级（F3.2 / AC-05）。"""

from __future__ import annotations

import asyncio
import time

import pytest

from app.reranker import lexical_score, rerank


def make_candidates() -> list[dict]:
    return [
        {"chunk_id": "10_1", "seq": 1, "content": "年假天数按工龄计算，满一年五天。"},
        {"chunk_id": "10_2", "seq": 2, "content": "报销需要在三十日内提交发票。"},
        {"chunk_id": "10_3", "seq": 3, "content": "年假可以跨年度顺延，需审批。"},
        {"chunk_id": "10_4", "seq": 4, "content": "试用期为三个月。"},
    ]


def test_empty_candidates_returns_empty_without_scoring():
    calls = []

    def scorer(_q, _t):
        calls.append(1)
        return 1.0

    result = asyncio.run(rerank("年假", [], scorer=scorer))
    assert result.items == []
    assert result.degraded is False
    assert calls == []


def test_rerank_returns_top_n_sorted():
    result = asyncio.run(rerank("年假几天", make_candidates(), top_n=3))
    assert len(result.items) == 3
    assert result.degraded is False
    assert result.items[0]["chunk_id"] in {"10_1", "10_3"}
    scores = [item["score"] for item in result.items]
    assert scores == sorted(scores, reverse=True)


def test_rerank_timeout_degrades_to_recall_order():
    def slow_scorer(_q, _t):
        time.sleep(0.2)
        return 1.0

    start = time.perf_counter()
    result = asyncio.run(rerank("年假", make_candidates(), top_n=3, timeout_ms=50, scorer=slow_scorer))
    elapsed = time.perf_counter() - start

    assert result.degraded is True
    assert [item["chunk_id"] for item in result.items] == ["10_1", "10_2", "10_3"]
    assert "超时" in result.reason
    assert elapsed < 1.0, "超时必须快速返回，不能等到打分结束"


def test_rerank_scorer_exception_degrades_not_raises():
    def broken(_q, _t):
        raise RuntimeError("模型 OOM")

    result = asyncio.run(rerank("年假", make_candidates(), scorer=broken))
    assert result.degraded is True
    assert len(result.items) == 3
    assert "异常" in result.reason


def test_lexical_score_prefers_related_text():
    related = lexical_score("年假几天", "年假天数按工龄计算")
    unrelated = lexical_score("年假几天", "机房温度告警处理流程")
    assert related > unrelated


@pytest.mark.parametrize("top_n", [1, 2, 3])
def test_rerank_respects_top_n(top_n):
    result = asyncio.run(rerank("年假", make_candidates(), top_n=top_n))
    assert len(result.items) == top_n
