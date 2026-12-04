#!/usr/bin/env python3
"""把回归脚本里的演示密码统一为 123456（文档另有整行说明）。"""

from __future__ import annotations

from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FILES = [
    "scripts/verify_fixes.py", "scripts/smoke_e2e.py", "scripts/seed_service_faq.py",
    "scripts/seed_demo.py", "scripts/verify_handoff.py",
]
OLD = ["admin123", "staff123456", "demo123456", "cust123456"]

for relative in FILES:
    path = ROOT / relative
    text = path.read_text(encoding="utf-8")
    before = text
    for old in OLD:
        text = text.replace(old, "123456")
    if text != before:
        path.write_text(text, encoding="utf-8")
        print("patched", relative)
print("统一密码：123456")
