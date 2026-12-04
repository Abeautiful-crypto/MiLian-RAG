#!/usr/bin/env python3
"""原型图对齐当前实现（四端）：客服端加转人工演示、三端统一账号/部门口径、导航互通客服中心。"""

from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PROTO = ROOT / "docs/prototype"


def patch(path: str, edits: list[tuple[str, str]]) -> None:
    file = PROTO / path
    text = file.read_text(encoding="utf-8")
    changed = 0
    for old, new in edits:
        if new in text:
            continue  # 已打过补丁
        if old in text:
            text = text.replace(old, new, 1)
            changed += 1
        else:
            print("未命中:", path, "->", old[:60])
    file.write_text(text, encoding="utf-8")
    print(f"{path}: {changed} 处已更新")


# 客户问答端：导航互通客服中心 + 显式转人工演示（与实现文案一致）
patch("assistant-prototype.html", [
    ('<div class="navbar"><button class="back" onclick="toast(\'返回上一页\')" aria-label="返回"></button>米连智能客服<a class="switch" href="handbook-prototype.html">员工手册 →</a></div>',
     '<div class="navbar"><button class="back" onclick="toast(\'返回上一页\')" aria-label="返回"></button>米连智能客服'
     '<a class="switch" href="handbook-prototype.html" style="right:76px">手册</a>'
     '<a class="switch" href="service-center.html">客服中心 →</a></div>'),
    ("const GROUPS=[",
     "/* 显式要求人工客服：不检索、不返回资料，直接提示已转人工（与线上实现文案一致） */\n"
     "function isHandoff(q){const s=q.replace(/[\\s，。？?!！]/g,'');\n"
     "  if(/怎么|如何|怎样|哪里|在哪|电话|号码|多少|渠道|工作时间/.test(s))return false;\n"
     "  return /转人工|接人工|要人工|找人工|人工客服|人工服务|真人|客服人员/.test(s);}\n"
     "let ticket={no:1024,rank:1};\n"
     "const GROUPS=["),
    ("function findKB(q){",
     "function handoffKB(q){\n"
     "  ticket={no:1024,rank:1+(ticket.rank%2)};\n"
     "  return {\n"
     "    ans:'这个问题我先帮您转给人工客服，当前排在第 '+ticket.rank+' 位，接入后会在这里回复您，不用重复描述～',\n"
     "    src:['[1] 转人工 · 人工排队 ticket='+ticket.no+'（reason=user_request，priority=P2）',\n"
     "         '[2] 说明：转人工期间机器人暂停自动回复，坐席接入后直接对话']\n"
     "  };\n}\n"
     "function findKB(q){\n  if(isHandoff(q))return handoffKB(q);"),
])

# 统一管理端：导航互通客服中心 + 部门口径对齐（信息技术部）
patch("assistant-admin.html", [
    ('<div class="links"><a href="assistant-prototype.html">客服端 →</a><a href="handbook-prototype.html">员工手册端 →</a></div>',
     '<div class="links"><a href="assistant-prototype.html">客服端 →</a><a href="handbook-prototype.html">员工手册端 →</a>'
     '<a href="service-center.html">客服中心端 →</a></div>'),
    ("当前身份：员工（技术中心）· 可检索 public + staff",
     "当前身份：员工（信息技术部）· 可检索 public + staff"),
])

# 员工手册：演示身份对齐 seed_accounts（stafftech · 信息技术部）+ 导航互通客服中心
patch("handbook-prototype.html", [
    ('<span id="navbar-title">米连员工手册</span>\n    <a class="switch" href="assistant-prototype.html" id="switchlink">客服端 →</a>',
     '<span id="navbar-title">米连员工手册</span>\n    <a class="switch" href="assistant-prototype.html" id="switchlink" style="right:76px">客服端</a>'
     '\n    <a class="switch" href="service-center.html" id="svclink" style="display:none">客服中心 →</a>'),
    ("（默认身份：技术中心 · 陈春博）", "（默认身份：信息技术部 · 陈春博）"),
    ('<div class="meta" id="me-meta">技术中心 · 后端开发 · 工号 ML2026087</div>',
     '<div class="meta" id="me-meta">信息技术部 · 后端开发 · 工号 ML2026087</div>'),
    ("ME={name:'陈春博',dept:'技术中心',role:'后端开发',empNo:acc,loginAt:Date.now()};",
     "ME={name:'陈春博',dept:'信息技术部',role:'后端开发',empNo:acc,loginAt:Date.now()};\n"
     "  $('svclink').style.display='block';"),
    ("toast('登录成功，已按「技术中心」授权');", "toast('登录成功，已按「信息技术部」授权');"),
    ("esc(d.author||'技术中心')", "esc(d.author||'信息技术部')"),
])
