"""Prompt 编排与引用编号（FR-08/FR-09/FR-21）。

模板四段：回答规则 → 检索资料（[1][2][3]）→ 历史对话 → 用户问题。
"""

from __future__ import annotations

import re
from typing import Any

NO_ANSWER_TEXT = "未检索到相关内容，建议联系人工客服（400-800-1234）"

SYSTEM_RULES = """你是米连科技企业知识库助手，必须严格遵守：
1. 只能依据下方【检索资料】回答，不得使用资料之外的知识，不得编造。
2. 每个结论后必须标注来源编号，如 [1]、[2]；编号必须来自资料清单，不得自造。
3. 资料不足以回答时，直接说明"未检索到相关内容"，不要猜测。
4. 回答使用简体中文，简洁分点，不超过 300 字。
5. 涉及内部制度时，说明适用部门与条款位置（若资料提供）。"""

CITATION_RE = re.compile(r"\[(\d+)\]")


def format_refs(refs: list[dict[str, Any]]) -> str:
    lines: list[str] = []
    for idx, ref in enumerate(refs, start=1):
        section = ref.get("section_path") or ""
        title = ref.get("title") or ref.get("doc_id") or "资料"
        content = (ref.get("content") or "").strip()
        header = f"[{idx}] 《{title}》"
        if section:
            header += f" · {section}"
        lines.append(f"{header}\n{content}")
    return "\n\n".join(lines)


def format_history(history: list[dict[str, str]] | None, rounds: int = 6) -> str:
    if not history:
        return "（无历史对话）"
    recent = history[-rounds * 2 :]
    lines = []
    for item in recent:
        role = "用户" if item.get("role") == "user" else "助手"
        content = (item.get("content") or "").strip()
        if content:
            lines.append(f"{role}：{content}")
    return "\n".join(lines) if lines else "（无历史对话）"


def render_prompt(
    question: str,
    refs: list[dict[str, Any]],
    history: list[dict[str, str]] | None = None,
    rounds: int = 6,
) -> str:
    """渲染完整 Prompt（四段齐全，便于单测断言）。"""
    return (
        "【回答规则】\n"
        f"{SYSTEM_RULES}\n\n"
        "【检索资料】\n"
        f"{format_refs(refs) if refs else '（无）'}\n\n"
        "【历史对话】\n"
        f"{format_history(history, rounds)}\n\n"
        "【用户问题】\n"
        f"{question.strip()}"
    )


def build_messages(
    question: str,
    refs: list[dict[str, Any]],
    history: list[dict[str, str]] | None = None,
    rounds: int = 6,
) -> list[dict[str, str]]:
    return [
        {"role": "system", "content": SYSTEM_RULES},
        {"role": "user", "content": render_prompt(question, refs, history, rounds)},
    ]


def collect_citation_indexes(answer: str) -> list[int]:
    return [int(match) for match in CITATION_RE.findall(answer or "")]


def sanitize_citations(answer: str, ref_count: int) -> tuple[str, list[int]]:
    """剔除越界引用编号（返回清理后文本与越界编号列表）。"""
    removed: list[int] = []

    def replace(match: re.Match[str]) -> str:
        idx = int(match.group(1))
        if 1 <= idx <= ref_count:
            return match.group(0)
        removed.append(idx)
        return ""

    cleaned = CITATION_RE.sub(replace, answer or "")
    if removed:
        cleaned = re.sub(r"[ \t]{2,}", " ", cleaned)
    return cleaned, removed
