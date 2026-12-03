#!/usr/bin/env python3
"""逐功能点闸门执行器（米连 RAG）

用法：
    python .agent/scripts/feature_gate.py --list
    python .agent/scripts/feature_gate.py --feature F2.3 --dry-run
    python .agent/scripts/feature_gate.py --feature F2.3
    python .agent/scripts/feature_gate.py --stage 2

退出码：0 = PASS，1 = FAIL，2 = 用法/环境错误。
规则定义见 .agent/general/feature-gate.md。
"""

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
from datetime import datetime, timezone, timedelta

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
AGENT = os.path.join(ROOT, ".agent")
FEATURES_PATH = os.path.join(AGENT, "workflow", "features.json")
RECORDS_DIR = os.path.join(AGENT, "workflow", "gate-records")

ZERO_TEST_PATTERNS = [
    "no test files",
    "no tests ran",
    "no tests to run",
    "collected 0 items",
    "0 passed",
    "0 tests",
]
TZ = timezone(timedelta(hours=8))

# Windows 控制台默认 GBK，npm/vitest 输出含 ✓ 等 UTF-8 符号会崩；统一转 UTF-8。
if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")


def now_iso():
    return datetime.now(TZ).isoformat(timespec="seconds")


def load_features():
    with open(FEATURES_PATH, encoding="utf-8") as f:
        return json.load(f)


def find_feature(data, fid):
    for f in data["features"]:
        if f["id"].upper() == fid.upper():
            return f
    return None


def record_path(fid):
    return os.path.join(RECORDS_DIR, fid + ".json")


def read_record(fid):
    p = record_path(fid)
    if not os.path.exists(p):
        return None
    try:
        with open(p, encoding="utf-8") as f:
            return json.load(f)
    except Exception:
        return None


def status_of(fid):
    r = read_record(fid)
    if not r:
        return "未开始"
    return "已通过" if r.get("result") == "PASS" else "闸门失败"


def check_requires(feature):
    missing = []
    for rid in feature.get("requires", []):
        r = read_record(rid)
        if not r or r.get("result") != "PASS":
            missing.append(rid)
    if missing:
        return False, "前置未通过: " + ", ".join(missing)
    return True, "前置全部已通过"


def check_paths(paths, label):
    if not paths:
        return True, "无{0}要求".format(label)
    missing = [p for p in paths if not os.path.isfile(os.path.join(ROOT, p))]
    if missing:
        return False, "缺失{0}: {1}".format(label, ", ".join(missing))
    empty = [p for p in paths if os.path.getsize(os.path.join(ROOT, p)) == 0]
    if empty:
        return False, "空文件: " + ", ".join(empty)
    return True, "{0} {1} 个均存在".format(label, len(paths))


def run_command(spec):
    cwd = os.path.join(ROOT, spec["cwd"]) if spec.get("cwd") else ROOT
    if not os.path.isdir(cwd):
        return False, "目录不存在: {0}".format(spec.get("cwd")), -1, ""
    cmd = list(spec["cmd"])
    # Windows 上 npm / k6 等是 .cmd / .exe 包装器，CreateProcess 不会自动补扩展名；
    # 先用 shutil.which 解析成绝对路径（不改变任何判定标准）。
    resolved = shutil.which(cmd[0])
    if resolved:
        cmd[0] = resolved
    try:
        p = subprocess.run(
            cmd,
            cwd=cwd,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=spec.get("timeout", 1800),
        )
    except FileNotFoundError:
        return False, "命令未找到: {0}（未安装或不在 PATH）".format(cmd[0]), -1, ""
    except subprocess.TimeoutExpired:
        return False, "超时", -1, ""

    out = (p.stdout or "") + (p.stderr or "")
    tail = "\n".join([ln for ln in out.strip().splitlines() if ln.strip()][-12:])

    if spec.get("expect_empty"):
        ok = p.returncode == 0 and (p.stdout or "").strip() == ""
        detail = "输出为空" if ok else "有输出或退出码非 0"
        return ok, detail, p.returncode, tail

    if p.returncode != 0:
        return False, "退出码 {0}".format(p.returncode), p.returncode, tail

    low = out.lower()
    for pat in ZERO_TEST_PATTERNS:
        if pat in low:
            return False, "0 测试命中（{0}）".format(pat), p.returncode, tail
    return True, "退出码 0", p.returncode, tail


def run_gate(feature, dry_run=False, manual_note=""):
    fid = feature["id"]
    ftype = feature.get("type", "unit")
    checks = []

    def add(name, ok, detail="", **extra):
        item = {"name": name, "ok": bool(ok), "detail": detail}
        item.update(extra)
        checks.append(item)
        print("  [{0}] {1} — {2}".format("PASS" if ok else "FAIL", name, detail))
        return ok

    print("\n=== 闸门 {0} · {1}（阶段 P{2}，type={3}）===".format(
        fid, feature["title"], feature["stage"], ftype))

    # S1 前置（干跑时只提示，不阻断，便于预览命令）
    ok, detail = check_requires(feature)
    add("S1 前置功能点", ok, detail)
    if not ok and not dry_run:
        return checks, False

    # S2 模块有测试（unit / stage）
    if ftype in ("unit", "stage"):
        mods = feature.get("modules", [])
        tests = feature.get("test_files", [])
        if mods and not tests:
            add("S2 模块单测", False, "{0} 个模块但未声明测试文件".format(len(mods)))
            return checks, False
        add("S2 模块单测", True, "{0} 模块 / {1} 测试文件".format(len(mods), len(tests)))

    # S3 测试文件 / 交付文件存在
    ok, detail = check_paths(feature.get("test_files", []), "测试文件")
    add("S3 专项测试", ok, detail)
    if not ok and not dry_run:
        return checks, False

    ok, detail = check_paths(feature.get("files", []), "交付文件")
    add("S3 交付文件", ok, detail)
    if not ok and not dry_run:
        return checks, False

    # S4/S5 命令
    cmds = feature.get("commands", [])
    if dry_run:
        for spec in cmds:
            print("  [DRY] {0}: {1}  (cwd={2})".format(
                spec.get("name", "cmd"), " ".join(spec["cmd"]), spec.get("cwd", ".")))
        print("\n干跑结束，未执行任何命令。")
        return checks, True

    if cmds:
        for spec in cmds:
            ok, detail, code, tail = run_command(spec)
            add("S4/S5 " + spec.get("name", "cmd"), ok, detail, exit=code)
            if tail:
                print("        └ " + tail.replace("\n", "\n        "))
            if not ok:
                return checks, False
    else:
        add("S4/S5 命令", True, "无命令（doc/artifact 型闸门）")

    # S6/S7 人工确认（仅 stage）
    if ftype == "stage":
        if not manual_note.strip():
            add("S6/S7 覆盖率与AC", False,
                "stage 型闸门必须用 --confirm-s6s7 说明覆盖率与 AC 核对结果")
            return checks, False
        add("S6/S7 覆盖率与AC", True, manual_note.strip())

    return checks, True


def write_record(feature, checks, passed, manual_note=""):
    os.makedirs(RECORDS_DIR, exist_ok=True)
    rec = {
        "feature": feature["id"],
        "title": feature["title"],
        "stage": "P{0}".format(feature["stage"]),
        "type": feature.get("type", "unit"),
        "result": "PASS" if passed else "FAIL",
        "at": now_iso(),
        "checks": checks,
        "notes": manual_note.strip(),
    }
    with open(record_path(feature["id"]), "w", encoding="utf-8") as f:
        json.dump(rec, f, ensure_ascii=False, indent=2)
    return record_path(feature["id"])


def cmd_list(data):
    print("{0:<6} {1:<4} {2:<10} {3:<6} {4}".format("ID", "阶段", "状态", "类型", "标题"))
    print("-" * 86)
    for f in data["features"]:
        print("{0:<6} {1:<4} {2:<10} {3:<6} {4}".format(
            f["id"], "P{0}".format(f["stage"]), status_of(f["id"]),
            f.get("type", "unit"), f["title"]))
    total = len(data["features"])
    done = sum(1 for f in data["features"] if status_of(f["id"]) == "已通过")
    print("-" * 86)
    print("进度：{0}/{1} 已通过".format(done, total))
    return 0


def main():
    ap = argparse.ArgumentParser(description="逐功能点闸门")
    ap.add_argument("--list", action="store_true", help="列出全部功能点与状态")
    ap.add_argument("--feature", help="功能点 ID，如 F2.3")
    ap.add_argument("--stage", type=int, help="按阶段顺序跑（遇 FAIL 停止）")
    ap.add_argument("--dry-run", action="store_true", help="只打印将执行的命令")
    ap.add_argument("--confirm-s6s7", default="", help="stage 型闸门必填：覆盖率与 AC 核对说明")
    args = ap.parse_args()

    if not os.path.isfile(FEATURES_PATH):
        print("找不到 {0}".format(FEATURES_PATH))
        return 2

    data = load_features()

    if args.list:
        return cmd_list(data)

    if args.feature:
        feat = find_feature(data, args.feature)
        if not feat:
            print("未找到功能点 {0}".format(args.feature))
            return 2
        checks, ok = run_gate(feat, args.dry_run, args.confirm_s6s7)
        if args.dry_run:
            return 0
        path = write_record(feat, checks, ok, args.confirm_s6s7)
        print("\n结果：{0}".format("PASS" if ok else "FAIL"))
        print("证据：{0}".format(os.path.relpath(path, ROOT)))
        if not ok:
            print("提示：闸门 FAIL → 先写 .agent/general/issue-log.md，再修复，然后重跑本命令。")
        return 0 if ok else 1

    if args.stage is not None:
        feats = [f for f in data["features"] if f["stage"] == args.stage]
        if not feats:
            print("阶段 {0} 没有功能点".format(args.stage))
            return 2
        for f in feats:
            checks, ok = run_gate(f, args.dry_run, args.confirm_s6s7)
            if args.dry_run:
                continue
            write_record(f, checks, ok, args.confirm_s6s7)
            if not ok:
                print("\n阶段 {0} 在 {1} 处中断（FAIL）".format(args.stage, f["id"]))
                return 1
        print("\n阶段 {0} 全部通过".format(args.stage))
        return 0

    ap.print_help()
    return 2


if __name__ == "__main__":
    sys.exit(main())
