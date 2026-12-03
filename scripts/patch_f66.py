#!/usr/bin/env python3
"""F6.6 回归命令对齐现状（坐席内页在 web-admin，验证脚本为 verify_handoff.py）。"""

from __future__ import annotations

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PATH = ROOT / ".agent" / "workflow" / "features.json"

data = json.loads(PATH.read_text(encoding="utf-8"))
for feature in data["features"]:
    if feature["id"] != "F6.6":
        continue
    feature["modules"] = ["api-go", "ai-service", "web-h5", "web-admin"]
    feature["test_files"] = ["scripts/verify_handoff.py"]
    feature["files"] = ["scripts/verify_handoff.py"]
    feature["commands"] = [
        {"name": "go all", "cwd": "api-go", "cmd": ["go", "test", "-race", "-count=1", "./internal/..."]},
        {"name": "pytest", "cwd": "ai-service", "cmd": ["python", "-m", "pytest", "-q"]},
        {"name": "h5 build", "cwd": "web-h5", "cmd": ["npm", "run", "build"]},
        {"name": "admin build", "cwd": "web-admin", "cmd": ["npm", "run", "build"]},
    ]
    print("patched F6.6")

PATH.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print("saved")
