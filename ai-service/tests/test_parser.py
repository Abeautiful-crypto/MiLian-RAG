"""app/parser 单测：四种格式统一签名、Block 字段、异常路径（FR-01 / AC-01）。"""

from __future__ import annotations

import base64

import pytest

from app.parser import ParseError, parse
from app.parser.base import is_heading
from app.types import Block

PNG_1PX = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
)


@pytest.fixture()
def pdf_path(tmp_path):
    import pymupdf

    path = tmp_path / "handbook.pdf"
    doc = pymupdf.open()
    page = doc.new_page()
    page.insert_text((72, 72), "Chapter 4 Leave Policy", fontsize=14)
    page.insert_text((72, 110), "Annual leave is 5 days for the first year.", fontsize=11)
    doc.save(str(path))
    doc.close()
    return str(path)


@pytest.fixture()
def docx_path(tmp_path):
    from docx import Document

    path = tmp_path / "handbook.docx"
    doc = Document()
    doc.add_heading("第四章 假期管理", level=1)
    doc.add_paragraph("年假天数按工龄计算。")
    doc.add_heading("年假规定", level=2)
    doc.add_paragraph("满一年不满十年为五天。")
    table = doc.add_table(rows=2, cols=2)
    table.cell(0, 0).text = "工龄"
    table.cell(0, 1).text = "年假天数"
    table.cell(1, 0).text = "1-10 年"
    table.cell(1, 1).text = "5 天"
    doc.save(str(path))
    return str(path)


@pytest.fixture()
def xlsx_path(tmp_path):
    from openpyxl import Workbook

    path = tmp_path / "budget.xlsx"
    wb = Workbook()
    ws = wb.active
    ws.title = "差旅标准"
    ws.append(["城市", "住宿上限"])
    ws.append(["北京", 600])
    wb.save(str(path))
    return str(path)


@pytest.fixture()
def html_path(tmp_path):
    path = tmp_path / "policy.html"
    path.write_text(
        "<html><body><h2>报销制度</h2><p>费用发生后三十日内提交。</p>"
        "<ul><li>附发票原件</li></ul><script>alert(1)</script></body></html>",
        encoding="utf-8",
    )
    return str(path)


def test_pdf_parse_returns_blocks_with_page_and_order(pdf_path):
    blocks = parse(pdf_path, "application/pdf")
    assert blocks, "PDF 应解析出文本"
    assert all(isinstance(b, Block) for b in blocks)
    assert [b.order for b in blocks] == list(range(len(blocks)))
    assert all(b.page == 1 for b in blocks)
    assert any("Annual leave" in b.text for b in blocks)


def test_docx_parse_keeps_heading_and_table(docx_path):
    blocks = parse(docx_path)
    texts = [b.text for b in blocks]
    assert texts[0].startswith("# 第四章 假期管理")
    assert "## 年假规定" in texts
    assert any("工龄" in t and "年假天数" in t for t in texts)


def test_xlsx_parse_sheet_as_heading(xlsx_path):
    blocks = parse(xlsx_path)
    assert blocks[0].text.startswith("# 差旅标准")
    assert any("北京" in b.text and "600" in b.text for b in blocks)


def test_html_parse_strips_script_and_keeps_heading(html_path):
    blocks = parse(html_path)
    texts = [b.text for b in blocks]
    assert any(t.startswith("## 报销制度") for t in texts)
    assert any("三十日" in t for t in texts)
    assert all("alert" not in t for t in texts)


def test_parse_missing_file_raises(tmp_path):
    with pytest.raises(ParseError) as exc:
        parse(str(tmp_path / "nope.pdf"))
    assert exc.value.code == "not_found"


def test_parse_unsupported_type_raises(tmp_path):
    path = tmp_path / "a.txt"
    path.write_text("hello", encoding="utf-8")
    with pytest.raises(ParseError) as exc:
        parse(str(path))
    assert exc.value.code == "unsupported"


def test_parse_encrypted_pdf_raises(tmp_path):
    import pymupdf

    path = tmp_path / "locked.pdf"
    doc = pymupdf.open()
    page = doc.new_page()
    page.insert_text((72, 72), "secret", fontsize=12)
    doc.save(str(path), encryption=pymupdf.PDF_ENCRYPT_AES_256, user_pw="u", owner_pw="o")
    doc.close()

    with pytest.raises(ParseError) as exc:
        parse(str(path))
    assert exc.value.code == "encrypted"


def test_parse_corrupted_pdf_raises(tmp_path):
    path = tmp_path / "broken.pdf"
    path.write_bytes(b"%PDF-1.4 not really a pdf")
    with pytest.raises(ParseError):
        parse(str(path))


def test_parse_does_not_chunk(pdf_path):
    blocks = parse(pdf_path)
    assert not hasattr(blocks[0], "seq"), "解析阶段不得产出切片"
    assert not hasattr(blocks[0], "section_path")


def test_is_heading_helper():
    assert is_heading("## 年假规定") == (True, 2)
    assert is_heading("普通段落") == (False, 0)
    assert is_heading("#没有空格") == (False, 0)
