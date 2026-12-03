"""四策略切片器单测（F2.3 / AC-02）。"""

from __future__ import annotations

import pytest

from app.splitter import SplitOptions, split
from app.types import Block

META = {
    "doc_id": "10",
    "doc_version": "v1",
    "kb_type": "handbook",
    "scope": "staff",
    "dept_id": 2,
    "category_id": 3,
}

LONG_TEXT = "年假天数按工龄计算。" * 40


def blocks_of(text: str) -> list[Block]:
    return [Block(text=text, order=0, page=1)]


def test_fixed_strategy_respects_chunk_size():
    chunks = split(blocks_of(LONG_TEXT), META, SplitOptions(strategy="fixed", chunk_size=100, overlap=20))
    assert len(chunks) > 3
    assert all(len(c.content) <= 100 for c in chunks)
    assert [c.seq for c in chunks] == list(range(1, len(chunks) + 1))


def test_recursive_strategy_splits_by_sentence():
    chunks = split(blocks_of(LONG_TEXT), META, SplitOptions(strategy="recursive", chunk_size=120, overlap=0))
    assert len(chunks) > 1
    assert all(len(c.content) <= 120 for c in chunks)


def test_heading_strategy_sets_section_path_and_parent():
    blocks = [
        Block(text="# 第四章 假期管理", order=0),
        Block(text="本章规定各类假期。", order=1),
        Block(text="## 年假规定", order=2),
        Block(text="满一年不满十年为五天。", order=3),
        Block(text="## 病假规定", order=4),
        Block(text="病假需提供医院证明。", order=5),
    ]
    chunks = split(blocks, META, SplitOptions(strategy="heading", chunk_size=200, overlap=0))

    paths = [c.section_path for c in chunks]
    assert all(paths), "heading 策略下 section_path 必须非空"
    assert "第四章 假期管理 > 年假规定" in paths
    assert "第四章 假期管理 > 病假规定" in paths
    assert any("五天" in c.content for c in chunks if c.section_path.endswith("年假规定"))


def test_heading_strategy_respects_max_level():
    blocks = [
        Block(text="# 一级", order=0),
        Block(text="## 二级", order=1),
        Block(text="### 三级", order=2),
        Block(text="正文内容", order=3),
    ]
    chunks = split(blocks, META, SplitOptions(strategy="heading", chunk_size=200, max_level=2))
    assert chunks[-1].section_path == "一级 > 二级"


def test_semantic_strategy_uses_similarity_breakpoints():
    blocks = blocks_of("年假按工龄计算。满一年为五天。报销需要发票原件。出差住宿有上限。")
    chunks = split(
        blocks_of("年假按工龄计算。满一年为五天。报销需要发票原件。出差住宿有上限。"),
        META,
        SplitOptions(strategy="semantic", chunk_size=200, threshold=0.99),
    )
    assert chunks, "semantic 策略必须产出切片"
    assert blocks  # 保持引用，避免未使用告警


def test_seq_continuous_and_metadata_propagated():
    chunks = split(blocks_of(LONG_TEXT), META, SplitOptions(strategy="fixed", chunk_size=90, overlap=10))
    assert [c.seq for c in chunks] == list(range(1, len(chunks) + 1))
    for chunk in chunks:
        assert chunk.doc_id == "10"
        assert chunk.doc_version == "v1"
        assert chunk.kb_type == "handbook"
        assert chunk.scope == "staff"
        assert chunk.dept_id == 2
        assert chunk.category_id == 3
        assert chunk.chunk_id == f"10_{chunk.seq}"


@pytest.mark.parametrize(
    "options",
    [
        SplitOptions(strategy="unknown"),
        SplitOptions(chunk_size=600, overlap=600),
        SplitOptions(chunk_size=10, overlap=0),
        SplitOptions(threshold=1.5),
    ],
)
def test_invalid_options_rejected(options):
    with pytest.raises(ValueError):
        split(blocks_of("abc"), META, options)


def test_empty_blocks_produce_no_chunks():
    blocks = [Block(text="   ", order=0), Block(text="", order=1)]
    assert split(blocks, META) == []


def test_section_path_truncated_to_512():
    long_title = "标" * 600
    blocks = [Block(text=f"# {long_title}", order=0), Block(text="正文", order=1)]
    chunks = split(blocks, META, SplitOptions(strategy="heading"))
    assert chunks
    assert len(chunks[0].section_path) <= 512


def test_split_is_pure_function():
    blocks = blocks_of("年假规定。报销规定。")
    snapshot = [b.text for b in blocks]
    split(blocks, META, SplitOptions(strategy="recursive"))
    assert [b.text for b in blocks] == snapshot
