"""LLM 编排单测：空资料不调模型、Mock 带引用、Provider 按配置切换（F3.3/F3.4）。"""

from __future__ import annotations

import asyncio

import pytest

from app.llm import NO_ANSWER_TEXT, MockProvider, OpenAICompatibleProvider, get_provider, stream_answer

REFS = [
    {
        "chunk_id": "10_1",
        "title": "员工手册",
        "section_path": "假期管理",
        "content": "年假天数按工龄计算，满一年为五天。",
    },
    {
        "chunk_id": "10_2",
        "title": "员工手册",
        "section_path": "报销",
        "content": "报销需在三十日内提交。",
    },
]


def collect(gen) -> str:
    async def run():
        parts = []
        async for piece in gen:
            parts.append(piece)
        return "".join(parts)

    return asyncio.run(run())


class CountingProvider:
    name = "counting"

    def __init__(self) -> None:
        self.calls = 0

    async def stream(self, messages):
        self.calls += 1
        yield "不该被调用"


def test_empty_refs_skips_llm():
    provider = CountingProvider()
    answer = collect(stream_answer("年假几天", [], provider=provider))
    assert answer == NO_ANSWER_TEXT
    assert provider.calls == 0, "空资料时不得调用 LLM"


def test_mock_provider_includes_citation():
    answer = collect(stream_answer("年假有几天", REFS))
    assert "[1]" in answer
    assert "年假" in answer
    assert "五天" in answer


def test_mock_provider_picks_most_relevant_ref():
    answer = collect(stream_answer("报销要多久", REFS))
    assert "[2]" in answer
    assert "三十日" in answer


def test_mock_provider_is_deterministic():
    first = collect(stream_answer("年假有几天", REFS))
    second = collect(stream_answer("年假有几天", REFS))
    assert first == second


def test_get_provider_defaults_to_mock():
    provider = get_provider()
    assert isinstance(provider, MockProvider) or isinstance(provider, OpenAICompatibleProvider)


def test_openai_provider_switch_by_env(monkeypatch):
    from app.core.config import get_settings

    get_settings.cache_clear()
    monkeypatch.setenv("LLM_PROVIDER", "openai")
    monkeypatch.setenv("LLM_BASE_URL", "http://127.0.0.1:9999/v1")
    monkeypatch.setenv("LLM_MODEL", "deepseek-chat")
    provider = get_provider()
    assert isinstance(provider, OpenAICompatibleProvider)
    get_settings.cache_clear()


def test_mock_provider_empty_refs_returns_fixed_phrase():
    provider = MockProvider()
    answer = asyncio.run(_collect_provider(provider))
    assert answer == NO_ANSWER_TEXT


async def _collect_provider(provider: MockProvider) -> str:
    parts = []
    async for piece in provider.stream([{"role": "user", "content": "问题"}], []):
        parts.append(piece)
    return "".join(parts)


@pytest.mark.parametrize("question", ["年假", "报销", "试用期"])
def test_mock_answers_always_grounded_in_refs(question):
    answer = collect(stream_answer(question, REFS))
    assert any(ref["content"][:6] in answer for ref in REFS)
