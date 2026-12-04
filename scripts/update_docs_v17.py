#!/usr/bin/env python3
"""用户走查 5：变更/缺陷留痕 + F6.4 闸门落点同步（幂等）。"""

from __future__ import annotations

from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

ISSUE_MARKER = "### [2026-12-04] 用户走查 5"
ISSUE_TEXT = """
### [2026-12-04] 用户走查 5：管理端工作台下线、显式转人工、提示区美化

- 分类标签：#计划变更 #缺陷 #前端 #P6 #用户走查
- ① 管理端 `/admin/agent`「客服工作台」删除：客服中心已独立为 H5 `/service`，管理端再放一套工作台属于重复入口。影响：F6.4 落点由 `web-admin` 改为 `web-h5`，闸门 `test_files/files/commands` 同步（断言不变）。备选：保留只读入口 / 保留死代码不挂菜单——均被"管理端就不需要"否决。
- ② 缺陷：用户发「我转接到人工客服」，机器人仍检索并回复《发票开具》《你好》等资料与引用。根因：只有"未命中阈值"会触发转人工，显式转人工意图未识别。修复：新增 `IsExplicitHandoff`，命中后跳过检索与生成，直接 `Request(user_request, priority=2)`；"如何联系人工客服？"等咨询类问句仍走知识库。
- ③ 缺陷：`/service` 关闭会话后出现大块黄色提示区。根因：`service__body` 为 grid 且未设 `align-content`，行被拉伸；notice 常驻且面积过大。修复：改 2.6s 自动消失的轻量 toast，并加 `align-content: start`。
- 是否上升为约束：是（"管理端不提供坐席工作台"、"显式要求人工时机器人不得作答"）。
"""

CONSTRAINTS_MARKER = "## 客服中心与转人工补充铁律（用户走查 5"
CONSTRAINTS_TEXT = """
## 客服中心与转人工补充铁律（用户走查 5，2026-12-04）

1. 坐席工作台**只在 H5 客服中心独立页面**（`/service`）；管理端只做知识库/任务/审计等管理，不提供客服工作台入口与路由。
2. 用户**显式要求人工客服**（"转人工""我转接到人工客服""要人工服务"等）时，机器人不得检索、不得生成、不得返回知识库资料与引用，必须直接入队（`reason=user_request`，优先级 2），并由 SSE 输出排队提示与排位。
3. "如何联系人工客服""客服电话是多少"等**咨询类**问句仍由知识库作答，不得被误判为转人工。
4. 客服中心的操作反馈用短时自动消失的轻提示，不做常驻大色块；grid 列表容器必须 `align-content: start` 避免行被拉伸。
"""

PROGRESS_MARKER = "## 用户走查 5（2026-12-04）"
PROGRESS_TEXT = """
## 用户走查 5（2026-12-04）

- 交付：管理端客服工作台下线（F6.4 落点改 H5 /service）、显式转人工意图识别、客服中心提示区改为轻量 toast。
- 验证：`verify_handoff.py` PASS、`smoke_e2e.py` PASS、`verify_explicit_handoff.py` PASS、Go 全量单测 + 两端测试与构建、F6.4/F6.6 闸门 PASS，38/38 保持全绿。
- 入口不变：`/service`（客服中心）、`/staff`（员工手册）、`/login`（客户问答）、`/admin/`（管理端，已无客服工作台）。
"""


def append_once(path: Path, marker: str, text: str) -> None:
    current = path.read_text(encoding="utf-8")
    if marker in current:
        print("已存在，跳过:", path.name)
        return
    path.write_text(current.rstrip() + "\n" + text, encoding="utf-8")
    print("已追加:", path.name)


def patch_f64() -> None:
    """只改 F6.4 段落内的落点，断言与功能点数量不变。"""
    path = ROOT / ".agent/workflow/features.json"
    text = path.read_text(encoding="utf-8")
    start = text.index('"id": "F6.4"')
    end = text.index('"id": "F6.5"', start)
    segment = text[start:end]
    if "客服中心工作台（H5 独立页面）" in segment:
        print("F6.4 已同步，跳过")
        return
    segment = segment.replace(
        '"title": "坐席工作台（管理端内页，按原型落地）"',
        '"title": "客服中心工作台（H5 独立页面）"',
    ).replace(
        '"rule_ref": "需求 FR-25 / AC-15、AC-17；原型 docs/prototype/agent-console.html"',
        '"rule_ref": "需求 FR-25 / AC-15、AC-17；用户走查 5 变更：管理端不再提供客服工作台，落点改为 web-h5 /service"',
    ).replace('"web-admin/src"', '"web-h5/src"')
    segment = segment.replace(
        '"web-admin/src/utils/agent.test.ts"', '"web-h5/src/utils/service.test.ts"'
    ).replace(
        '"web-admin/src/views/agent/AgentConsole.vue"', '"web-h5/src/views/ServiceCenter.vue"'
    )
    segment = segment.replace('"cwd": "web-admin"', '"cwd": "web-h5"')
    path.write_text(text[:start] + segment + text[end:], encoding="utf-8")
    print("已同步 F6.4 落点")


def main() -> None:
    append_once(ROOT / ".agent/general/issue-log.md", ISSUE_MARKER, ISSUE_TEXT)
    append_once(ROOT / ".agent/backend/constraints.md", CONSTRAINTS_MARKER, CONSTRAINTS_TEXT)
    append_once(ROOT / ".agent/workflow/progress.md", PROGRESS_MARKER, PROGRESS_TEXT)
    patch_f64()


if __name__ == "__main__":
    main()
