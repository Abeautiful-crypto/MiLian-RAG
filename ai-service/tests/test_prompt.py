"""Prompt 编排与引用编号单测（F3.3 / AC-06）。"""

from __future__ import annotations

from app.llm import NO_ANSWER_TEXT, build_messages, render_prompt, sanitize_citations
from app.llm.citations import StreamCitationFilter

REFS = [
    {
        "chunk_id": "10_1",
        "title": "员工手册",
        "section_path": "第四章 假期管理 > 年假规定",
        "content": "满一年五天。",
    },
    {"chunk_id": "10_2", "title": "员工手册", "section_path": "第五章 报销", "content": "三十日内提交。"},
    {"chunk_id": "10_3", "title": "工作资料", "section_path": "会议纪要", "content": "本周完成联调。"},
]


def test_prompt_contains_four_sections():
    prompt = render_prompt("年假有几天", REFS, [{"role": "user", "content": "上一轮问题"}])
    for section in ("【回答规则】", "【检索资料】", "【历史对话】", "【用户问题】"):
        assert section in prompt
    assert "不得编造" in prompt
    assert "年假有几天" in prompt


def test_prompt_numbers_refs_in_order():
    prompt = render_prompt("报销怎么弄", REFS)
    assert "[1] 《员工手册》 · 第四章 假期管理 > 年假规定" in prompt
    assert "[2] 《员工手册》 · 第五章 报销" in prompt
    assert "[3] 《工作资料》 · 会议纪要" in prompt


def test_build_messages_has_system_and_user():
    messages = build_messages("年假", REFS)
    assert messages[0]["role"] == "system"
    assert messages[1]["role"] == "user"
    assert "【检索资料】" in messages[1]["content"]


def test_no_answer_text_is_fixed_phrase():
    assert "未检索到" in NO_ANSWER_TEXT


def test_sanitize_citations_removes_out_of_range():
    answer = "年假五天[1]，报销三十日[2]，另外见[9]和[0]。"
    cleaned, removed = sanitize_citations(answer, ref_count=3)
    assert "[9]" not in cleaned and "[0]" not in cleaned
    assert "[1]" in cleaned and "[2]" in cleaned
    assert removed == [9, 0]


def test_stream_citation_filter_handles_split_tokens():
    filter_ = StreamCitationFilter(ref_count=2)
    assert filter_.feed("年假[") == "年假"
    assert filter_.feed("1] 五天") == "[1] 五天"
    assert filter_.feed("，见[7") == "，见"
    assert filter_.feed("]违规") == "违规"
    assert filter_.flush() == ""
    assert filter_.removed == [7]


def test_stream_citation_filter_flushes_tail():
    filter_ = StreamCitationFilter(ref_count=1)
    assert filter_.feed("结论[") == "结论"
    assert filter_.flush() == "["
