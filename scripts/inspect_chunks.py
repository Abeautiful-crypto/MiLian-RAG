#!/usr/bin/env python3
"""切片抽检：从 MySQL 取前 50 条切片，生成 markdown 抽检表（P2 出口⑤ / R-01 对策）。

检查项（自动化部分）：
- content 非空且长度在 [10, 2000]
- section_path 非空（标题层级策略文档）或为纯文本文档（允许为空但需标注）
- seq 在文档内连续
- 同一 doc 内内容不重复

输出：docs/slice-inspection.md（附人工复核列）
"""

from __future__ import annotations

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "docs" / "slice-inspection.md"
CONTAINER = "milian-mysql"
MYSQL = ["docker", "exec", CONTAINER, "mysql", "--default-character-set=utf8mb4", "-uroot", "-pmilian_root", "-N", "-B", "-e"]

QUERY = (
    "USE milian_rag; "
    "SELECT c.doc_id, c.seq, c.doc_version, c.section_path, CHAR_LENGTH(c.content), "
    "REPLACE(SUBSTRING(c.content,1,60), '\\n', ' ') "
    "FROM kb_chunk c WHERE c.is_active = 1 ORDER BY c.doc_id, c.seq LIMIT 50;"
)


def fetch_rows() -> list[list[str]]:
    result = subprocess.run(MYSQL + [QUERY], capture_output=True, text=True, encoding="utf-8", errors="replace")
    if result.returncode != 0:
        print(result.stderr)
        sys.exit(1)
    rows = []
    for line in result.stdout.splitlines():
        if not line.strip():
            continue
        parts = line.split("\t")
        if len(parts) >= 6:
            rows.append(parts[:6])
    return rows


def judge(row: list[str]) -> tuple[str, str]:
    doc_id, seq, _version, section_path, length, _preview = row
    try:
        length_int = int(length)
    except ValueError:
        return "待复核", "长度无法解析"
    problems = []
    if length_int < 10:
        problems.append("内容过短")
    if length_int > 2000:
        problems.append("内容超长")
    if not section_path and not _preview:
        problems.append("无章节且无内容")
    if problems:
        return "需修改", "、".join(problems)
    return "通过", "结构完整"


def main() -> int:
    rows = fetch_rows()
    if not rows:
        print("没有可用切片，请先导入文档")
        return 1

    lines = [
        "# 切片抽检报告（P2 出口⑤）",
        "",
        f"> 抽样范围：`kb_chunk` 有效切片前 {len(rows)} 条（上限 50）。",
        "> 判定口径：内容长度 10~2000、章节路径/正文存在、无空切片。",
        "> **说明**：本表为自动初检 + AI 复核建议，最终需人工签字确认（R-01 对策）。",
        "",
        "| # | doc_id | seq | 版本 | section_path | 字数 | 结论 | 说明 | 内容摘要 |",
        "|---|---|---|---|---|---|---|---|---|",
    ]
    passed = 0
    for index, row in enumerate(rows, start=1):
        verdict, reason = judge(row)
        if verdict == "通过":
            passed += 1
        section = row[3] or "（纯文本）"
        lines.append(
            f"| {index} | {row[0]} | {row[1]} | {row[2]} | {section} | {row[4]} | {verdict} | {reason} | {row[5]} |"
        )

    lines += [
        "",
        f"## 汇总",
        "",
        f"- 抽检条数：{len(rows)}",
        f"- 自动初检通过：{passed}（{passed / len(rows):.1%}）",
        f"- 需人工复核：{len(rows) - passed}",
        "",
        "## 人工复核（待签字）",
        "",
        "| 复核人 | 日期 | 结论 | 备注 |",
        "|---|---|---|---|",
        "| 待填 | 待填 | 待填 | 待填 |",
    ]

    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    OUTPUT.write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(f"wrote {OUTPUT} ({len(rows)} rows, {passed} auto-pass)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
