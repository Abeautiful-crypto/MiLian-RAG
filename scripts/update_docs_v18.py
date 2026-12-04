#!/usr/bin/env python3
"""用户走查 6：四端原型图对齐实现 + 需求分析/开发计划 docx 同步（幂等）。"""

from __future__ import annotations

from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

ISSUE_MARKER = "### [2026-12-04] 用户走查 6"
ISSUE_TEXT = """
### [2026-12-04] 用户走查 6：四端原型图对齐实现 + 需求/计划文档同步

- 分类标签：#计划变更 #文档 #原型 #用户走查
- 1) 原型图按当前代码重做：新增 `docs/prototype/service-center.html`（客服中心独立登录页 + 坐席工作台，含优先级/排位/接入/回复/结束小结/轻提示）；`assistant-prototype.html` 补显式转人工演示与客服中心导航；`assistant-admin.html`、`handbook-prototype.html` 补客服中心入口并将演示身份对齐 seed_accounts（信息技术部）；删除已下线的 `agent-console.html` 与其 5 张旧截图。
- 2) 需求分析文档 docx：FR-25 坐席工作台落点改为「H5 客服中心独立页面（/service），管理端不提供」；智能客服条目补「显式要求转人工直接入队、机器人不作答不返回资料」与账号三表/统一密码口径。
- 3) 项目开发计划 v2 docx：原型图口径三端→四端；P6 任务「坐席工作台前端」改 H5 独立页；表清单 sys_user 改内部账号、sys_staff/sys_customer 分表、agent_seat 取消（排队只记 chat_assign）；索引说明改 username 三表各自唯一；P6 变更说明追加 2026-12-04 走查修订记录。
- 是否上升为约束：沿用走查 5 已立的「客服中心与转人工补充铁律」，无新增。
"""

PROGRESS_MARKER = "## 用户走查 6（2026-12-04）"
PROGRESS_TEXT = """
## 用户走查 6（2026-12-04）

- 交付：四端原型图（智能客服 / 员工手册 / 客服中心 / 统一管理端）全部与当前实现一致；需求分析文档与项目开发计划 v2 docx 按代码现状修订（坐席落点、账号三表、显式转人工、agent_seat 取消）。
- 锚点同步：`.agent/README.md`、`rag-dev-rules/SKILL.md`、`dev-plan.md`（P6 出口与四端口径）、`features.json` F6.4 rule_ref 指向 `service-center.html`。
"""


def append_once(path: Path, marker: str, text: str) -> None:
    current = path.read_text(encoding="utf-8")
    if marker in current:
        print("已存在，跳过:", path.name)
        return
    path.write_text(current.rstrip() + "\n" + text, encoding="utf-8")
    print("已追加:", path.name)


def main() -> None:
    append_once(ROOT / ".agent/general/issue-log.md", ISSUE_MARKER, ISSUE_TEXT)
    append_once(ROOT / ".agent/workflow/progress.md", PROGRESS_MARKER, PROGRESS_TEXT)


if __name__ == "__main__":
    main()
