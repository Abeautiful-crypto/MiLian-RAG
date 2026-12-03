"""LLM Provider：Mock（无 Key 可演示，抽取式+引用）/ OpenAI 兼容（DeepSeek、Qwen、vLLM）。"""

from __future__ import annotations

import json
import logging
from collections.abc import AsyncIterator
from typing import Protocol

import httpx

from ..core.config import get_settings
from ..reranker.reranker import lexical_score
from .prompt import NO_ANSWER_TEXT, build_messages

log = logging.getLogger("ai_service.llm")

CHUNK_SIZE = 2


class LLMProvider(Protocol):
    name: str

    async def stream(self, messages: list[dict[str, str]]) -> AsyncIterator[str]: ...


def _first_sentence(text: str, limit: int = 160) -> str:
    cleaned = " ".join((text or "").split())
    for sep in ("。", "！", "？", "\n", ";", "；"):
        idx = cleaned.find(sep)
        if 0 <= idx < limit:
            return cleaned[: idx + 1]
    return cleaned[:limit]


class MockProvider:
    """无 API Key 时的确定性回答：从最相关资料抽取一句并带引用编号。

    价值：演示"只依据材料 + 可溯源"，而不是让模型自由发挥。
    """

    name = "mock"

    def __init__(self, chunk_size: int = CHUNK_SIZE) -> None:
        self.chunk_size = max(1, chunk_size)

    def _compose(self, messages: list[dict[str, str]], refs: list[dict]) -> str:
        question = ""
        for message in reversed(messages):
            if message.get("role") == "user":
                question = message.get("content", "")
                break
        # user 消息是完整 Prompt，这里只取【用户问题】段做相关性打分
        if "【用户问题】" in question:
            question = question.split("【用户问题】", 1)[1].strip()
        if not refs:
            return NO_ANSWER_TEXT
        best_index = 0
        best_score = -1.0
        for idx, ref in enumerate(refs):
            score = lexical_score(question, str(ref.get("content", "")))
            if score > best_score:
                best_score, best_index = score, idx
        ref = refs[best_index]
        sentence = _first_sentence(str(ref.get("content", "")))
        title = ref.get("title") or "资料"
        section = ref.get("section_path") or ""
        where = f"《{title}》" + (f"·{section}" if section else "")
        return f"根据资料[{best_index + 1}]（{where}）：{sentence}"

    async def stream(
        self, messages: list[dict[str, str]], refs: list[dict] | None = None
    ) -> AsyncIterator[str]:
        answer = self._compose(messages, refs or [])
        for start in range(0, len(answer), self.chunk_size):
            yield answer[start : start + self.chunk_size]


class OpenAICompatibleProvider:
    """OpenAI 兼容协议（DeepSeek / Qwen / vLLM），只改配置即可切换（FR-13）。"""

    name = "openai"

    def __init__(
        self,
        base_url: str,
        api_key: str,
        model: str,
        temperature: float = 0.1,
        max_tokens: int = 1024,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.api_key = api_key
        self.model = model
        self.temperature = temperature
        self.max_tokens = max_tokens

    async def stream(self, messages: list[dict[str, str]]) -> AsyncIterator[str]:
        payload = {
            "model": self.model,
            "messages": messages,
            "temperature": self.temperature,
            "max_tokens": self.max_tokens,
            "stream": True,
        }
        headers = {"Authorization": f"Bearer {self.api_key}", "Content-Type": "application/json"}
        timeout = httpx.Timeout(60.0, connect=10.0)
        async with httpx.AsyncClient(timeout=timeout) as client:
            async with client.stream(
                "POST", f"{self.base_url}/chat/completions", json=payload, headers=headers
            ) as resp:
                if resp.status_code != 200:
                    body = (await resp.aread()).decode("utf-8", "ignore")
                    raise RuntimeError(f"LLM 返回 {resp.status_code}: {body[:300]}")
                async for line in resp.aiter_lines():
                    if not line or not line.startswith("data:"):
                        continue
                    data = line[5:].strip()
                    if data == "[DONE]":
                        break
                    try:
                        chunk = json.loads(data)
                    except json.JSONDecodeError:
                        continue
                    choices = chunk.get("choices") or []
                    if not choices:
                        continue
                    delta = choices[0].get("delta", {}).get("content")
                    if delta:
                        yield delta


def get_provider() -> LLMProvider:
    settings = get_settings()
    if settings.llm_provider == "openai" and settings.llm_base_url:
        return OpenAICompatibleProvider(
            base_url=settings.llm_base_url,
            api_key=settings.llm_api_key,
            model=settings.llm_model,
            temperature=settings.llm_temperature,
            max_tokens=settings.llm_max_tokens,
        )
    return MockProvider()


async def stream_answer(
    question: str,
    refs: list[dict],
    history: list[dict[str, str]] | None = None,
    rounds: int = 6,
    provider: LLMProvider | None = None,
) -> AsyncIterator[str]:
    """统一入口：空 refs 直接返回固定话术，**不调用 LLM**（防编造）。"""
    if not refs:
        yield NO_ANSWER_TEXT
        return
    provider = provider or get_provider()
    messages = build_messages(question, refs, history, rounds)
    if isinstance(provider, MockProvider):
        async for piece in provider.stream(messages, refs):
            yield piece
        return
    async for piece in provider.stream(messages):
        yield piece
