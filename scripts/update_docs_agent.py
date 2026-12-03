#!/usr/bin/env python3
"""按 2026-12-03 需求变更（客服端登录 + 人工客服接入 + 机器人优先回落）更新两份 docx。

变更要点：
1. 智能客服改为需登录（账号用于会话归属与转人工），不再是"无需登录"；
2. 机器人答不上来 → 自动转人工；人工结束后用户再问 → 机器人先答，仍未命中再转人工；
3. 新增坐席工作台（队列/接入/回复/转接/结束小结）；
4. 需求/计划/验收/风险同步补条目。

幂等：脚本先备份 .bak，重复执行会重复追加——只跑一次。
"""

from __future__ import annotations

import shutil
from pathlib import Path

from docx import Document
from docx.shared import Pt

ROOT = Path(__file__).resolve().parents[1]
REQ = ROOT / "docs" / "米连科技RAG企业知识库_需求分析文档.docx"
PLAN = ROOT / "docs" / "米连科技RAG企业知识库_项目开发计划.docx"
TAG = "本次调整（2026-12-03）"


def backup(path: Path) -> None:
    bak = path.with_suffix(".docx.bak")
    if not bak.exists():
        shutil.copy2(path, bak)
        print(f"backup -> {bak.name}")


def set_cell(cell, text: str) -> None:
    cell.text = text
    for para in cell.paragraphs:
        for run in para.runs:
            run.font.size = Pt(9)


def add_row(table, values: list[str]) -> None:
    row = table.add_row()
    for index, value in enumerate(values):
        if index < len(row.cells):
            set_cell(row.cells[index], value)


def table_lacks(table, token: str) -> bool:
    """幂等守卫：表里已有该编号就不再追加。"""
    return not any(token in row.cells[0].text for row in table.rows)


def update_requirements() -> None:
    backup(REQ)
    doc = Document(str(REQ))

    # 1) 2.1 建设目标：客服入口不再"无需登录"
    for para in doc.paragraphs:
        if para.text.startswith("智能客服：面向外部客户的问答项目"):
            para.text = (
                "智能客服：面向外部客户的问答项目，依托客服知识库生成回答。"
                "本次调整后需登录使用（账号用于会话归属与转人工识别），仅检索公开范围内容；"
                "机器人无法回答时自动转入人工客服，人工结束当轮解答后，用户再次提问仍先由机器人作答。"
            )
            print("updated: 2.1 智能客服定位")

    # 2) 表 1-1 入口形态
    for table in doc.tables:
        for row in table.rows:
            if row.cells[0].text.strip() == "入口形态":
                for cell in row.cells[1:]:
                    if "无需登录" in cell.text:
                        set_cell(cell, "面向客户的问答入口，需登录后使用（账号用于会话归属与转人工）")
                print("updated: 表1-1 入口形态")

    # 3) FR 表（FR-15~21）追加 FR-22~26
    for table in doc.tables:
        header = " ".join(cell.text for cell in table.rows[0].cells)
        if "编号" in header and "需求描述" in header and len(table.columns) == 4:
            if any("FR-21" in row.cells[0].text for row in table.rows) and table_lacks(table, "FR-22"):
                add_row(table, ["FR-22", "系统应在智能客服回答无法命中知识库时，自动将会话转入人工客服队列，并向用户提示已转人工", "智能客服", TAG])
                add_row(table, ["FR-23", "人工客服应答期间，机器人暂停自动回答，用户消息直达坐席", "智能客服", TAG])
                add_row(table, ["FR-24", "人工客服结束当轮解答后，用户再次提问应先由机器人作答；机器人仍无法命中时再次转入人工", "智能客服", TAG])
                add_row(table, ["FR-25", "系统应提供坐席工作台：待接入队列、接入会话、回复、转接、结束并生成会话小结", "智能客服", TAG])
                add_row(table, ["FR-26", "智能客服的会话应归属登录用户；未登录不可发起提问，坐席可见该用户基础信息与历史会话数", "智能客服", TAG])
                print("added: FR-22 ~ FR-26")

    # 4) BR 表追加
    for table in doc.tables:
        if any("BR-08" in row.cells[0].text for row in table.rows) and table_lacks(table, "BR-09"):
            add_row(table, ["BR-09", "机器人未命中（召回为空，或候选相关度低于阈值）即触发转人工，不向用户暴露内部过滤细节", TAG])
            add_row(table, ["BR-10", "人工接入后机器人停答，直至坐席结束当轮；结束后回到「机器人优先」策略", TAG])
            add_row(table, ["BR-11", "转人工必须携带最近 6 轮对话与命中引用摘要，用户无需重复描述", TAG])
            add_row(table, ["BR-12", "同一用户同时只保留一个进行中的客服会话，避免坐席重复接入", TAG])
            print("added: BR-09 ~ BR-12")

    # 5) 验收场景表追加
    for table in doc.tables:
        if any("AC-13" in row.cells[0].text for row in table.rows) and table_lacks(table, "AC-14"):
            add_row(table, ["AC-14", "客户未登录访问智能客服", "要求先登录；登录后会话归属该用户，坐席可见其基本信息", TAG])
            add_row(table, ["AC-15", "机器人答不上来", "自动转人工，坐席可接入并回复；期间机器人不再抢答，用户消息直达坐席", TAG])
            add_row(table, ["AC-16", "人工回答后用户继续提问", "先由机器人作答，命中即结束；仍无法命中再次转入人工", TAG])
            add_row(table, ["AC-17", "坐席结束会话", "生成会话小结，会话状态关闭，用户可再次发起并重新走机器人优先", TAG])
            print("added: AC-14 ~ AC-17")

    # 6) 文末追加章节
    doc.add_page_break()
    doc.add_heading("十二、本次调整：客服端登录与人工客服接入（2026-12-03）", level=1)
    doc.add_paragraph(
        "本节为 2026-12-03 需求变更，优先级高于 2.1、5.4 中原「客服端无需登录」的表述，"
        "涉及条目为 FR-22 至 FR-26、BR-09 至 BR-12、AC-14 至 AC-17。"
    )
    doc.add_paragraph("业务动机：机器人受知识库覆盖度限制，无法回答的问题此前只能引导用户拨打 400 电话，用户体验断裂；改为在线转人工后，坐席可直接接管同一会话，一次进线解决。")
    doc.add_paragraph("核心规则（机器人优先 → 无解转人工 → 人工后回到机器人优先）：")
    rules = doc.add_table(rows=1, cols=3)
    try:
        rules.style = "Table Grid"
    except KeyError:
        pass
    for index, title in enumerate(["环节", "用户感知", "系统行为"]):
        set_cell(rules.rows[0].cells[index], title)
    for row in [
        ["第 1 步：机器人作答", "逐字输出 + 参考来源", "召回→重排→生成，回答带引用"],
        ["第 2 步：未命中转人工", "「已为您转人工，当前排位 N」", "会话状态置 agent_waiting，进入坐席队列"],
        ["第 3 步：坐席接入", "「晓雯已接入」", "状态置 agent_chatting，机器人停答，消息直达坐席"],
        ["第 4 步：坐席结束当轮", "「本次已解答，还有问题随时问我」", "状态回到 bot；用户新提问仍先由机器人作答"],
        ["第 5 步：仍未命中", "再次转人工（同一坐席优先）", "24 小时内同一用户优先分配给上次坐席"],
    ]:
        add_row(rules, row)
    doc.add_paragraph("会话状态流转：bot → agent_waiting → agent_chatting → bot（当轮结束）或 closed（用户离开/坐席结束会话）。状态机迁移必须有守卫，非法迁移返回 409。")
    doc.add_paragraph("权限与隐私：坐席只能看到自己接入的会话；转人工上下文包含最近 6 轮对话与引用摘要，不包含用户无权查看的被拦截内容（仅携带条数）。")
    doc.add_paragraph("非功能补充：排队超过 3 分钟自动升级主管；首响目标 ≤ 30 秒；坐席单次接待上限 5 个会话（可配置）。")

    doc.save(str(REQ))
    print(f"saved {REQ.name}")


def update_plan() -> None:
    backup(PLAN)
    doc = Document(str(PLAN))

    # 1) 阶段表（表 4-1）追加 P6
    for table in doc.tables:
        if any("P5 测试与交付" in row.cells[0].text for row in table.rows):
            add_row(table, [
                "P6 人工客服接入（增量）",
                "W9（5 人日）",
                "客服端登录、转人工状态机、坐席工作台、用户侧排队与接入、回归",
                "坐席端页面 + 转人工链路 + 回归报告",
                "机器人未命中自动转人工、坐席回复、人工后回到机器人优先的闭环可演示",
            ])
            print("added: 阶段表 P6")

    # 2) WBS 追加 T34~T39
    for table in doc.tables:
        if any("T33" in row.cells[0].text for row in table.rows):
            add_row(table, ["T34", "客服端账号与会话归属（登录/注册、会话绑定 user_id）", "P6", "1.0", "T08", "登录可用"])
            add_row(table, ["T35", "转人工状态机与触发策略（未命中判定、状态守卫、幂等）", "P6", "1.5", "T34", "状态机 + 单测"])
            add_row(table, ["T36", "坐席端接口：队列/接入/回复/转接/结束小结", "P6", "1.5", "T35", "接口可用"])
            add_row(table, ["T37", "坐席工作台前端（按原型 5 屏）", "P6", "1.0", "T36", "坐席端页面"])
            add_row(table, ["T38", "用户侧转人工体验（排队、接入、回到机器人优先）", "P6", "1.0", "T35", "H5 闭环"])
            add_row(table, ["T39", "转人工回归与验收（AC-14~17）", "P6", "0.5", "T37、T38", "回归报告"])
            print("added: WBS T34 ~ T39")

    # 3) 数据表追加坐席相关表
    for table in doc.tables:
        if any("audit_log" in row.cells[0].text for row in table.rows) and len(table.columns) == 4:
            add_row(table, ["agent_seat", "会话域", "坐席账号与状态（在线/忙碌/离线、接待上限）", "id, user_id, status, max_sessions, dept_id"])
            add_row(table, ["chat_assign", "会话域", "转人工排队与分配记录", "id, session_id, seat_id, priority, status, queued_at, assigned_at, closed_at"])
            print("added: 数据表 agent_seat / chat_assign")

    # 4) 接口清单追加
    for table in doc.tables:
        header = " ".join(cell.text for cell in table.rows[0].cells)
        if "接口" in header and len(table.columns) == 4 and any("chat/stream" in row.cells[0].text for row in table.rows):
            add_row(table, ["POST /api/v1/auth/register", "客户注册", "公开", "customer 角色，注册后可直接登录"])
            add_row(table, ["POST /api/v1/chat/handoff", "申请转人工", "登录用户", "幂等：同会话重复调用返回同一排队号"])
            add_row(table, ["GET /api/v1/agent/queue", "坐席待接入队列", "坐席", "按优先级 + 等待时长排序"])
            add_row(table, ["POST /api/v1/agent/sessions/:id/accept", "接入会话", "坐席", "agent_waiting → agent_chatting"])
            add_row(table, ["POST /api/v1/agent/sessions/:id/reply", "坐席回复", "坐席", "写入 chat_message，用户侧实时可见"])
            add_row(table, ["POST /api/v1/agent/sessions/:id/close", "结束当轮/会话", "坐席", "生成小结，状态回 bot 或 closed"])
            print("added: 接口 6 条")

    # 5) 文末追加章节
    doc.add_page_break()
    doc.add_heading("十一、变更记录：人工客服接入（2026-12-03）", level=1)
    doc.add_paragraph(
        "本变更为需求 FR-22~FR-26 的工程落地，新增阶段 P6（W9，5 人日），不改变 P0~P5 已交付范围。"
        "范围冻结清单中「在线人工坐席」由二期提前到本期实现，其余二期项不变。"
    )
    doc.add_paragraph("why：机器人未命中时只能引导电话，体验断裂且无法沉淀问题；在线转人工可复用同一会话上下文，并为知识补录提供真实数据。")
    doc.add_paragraph("状态流转与守卫：")
    flow = doc.add_table(rows=1, cols=3)
    try:
        flow.style = "Table Grid"
    except KeyError:
        pass
    for index, title in enumerate(["迁移", "触发", "守卫"]):
        set_cell(flow.rows[0].cells[index], title)
    for row in [
        ["bot → agent_waiting", "机器人未命中 / 用户点「转人工」", "同会话无进行中分配；幂等返回已有排队号"],
        ["agent_waiting → agent_chatting", "坐席接入", "坐席在线且未超接待上限；同一会话只能一个坐席"],
        ["agent_chatting → bot", "坐席结束当轮", "必须写小结；会话仍保留"],
        ["agent_chatting → closed", "用户离开或坐席关闭", "写摘要与标注（已解决/知识空白）"],
        ["agent_waiting → agent_waiting", "超时 3 分钟", "升级主管，向用户推送排位提醒"],
    ]:
        add_row(flow, row)
    doc.add_paragraph("性能与容量：首响 ≤30 秒，排队超时 3 分钟升级；坐席单次接待上限 5；转人工消息复用现有 SSE 通道，不新增长连接类型。")
    doc.add_paragraph("测试与验收：新增 AC-14~AC-17，回归 P0~P5 全部闸门；越权红线（客户 100 条越权问句零命中）不得回退。")

    try:
        doc.save(str(PLAN))
        print(f"saved {PLAN.name}")
    except PermissionError:
        alt = PLAN.with_name(PLAN.stem + "_v2.docx")
        doc.save(str(alt))
        print(f"{PLAN.name} 被 WPS/Word 占用，已另存为 {alt.name}（关闭后可用 v2 覆盖原文件）")


if __name__ == "__main__":
    update_requirements()
    update_plan()
