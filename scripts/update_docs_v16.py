#!/usr/bin/env python3
"""同步 v1.6 变更到 .agent 文档（幂等，带 marker 防重复追加）。"""

from __future__ import annotations

from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

CONSTRAINTS_MARKER = "## 账号分表与客服中心铁律（v1.6"
CONSTRAINTS_TEXT = """
## 账号分表与客服中心铁律（v1.6，2026-12-04）

1. `sys_user` 只放 admin/editor；员工在 `sys_staff`；C 端客户在 `sys_customer`。注册接口只写 `sys_customer`。
2. 三表 id 段不重叠：sys_user 1~9999、sys_customer 100000+、sys_staff 200000+；`chat_session.user_id` 引用全局 id，历史账号保留原 id（16/17/18）不做迁移。
3. 用户名三表联合唯一；认证按 sys_user → sys_staff → sys_customer 顺序查找，**role 由所属表决定**，禁止由前端传入 role。
4. 客服中心是独立页面（`/service/login` + `/service`），不与员工手册共用；客服中心部门（`dept_id=5`）员工也可登录员工手册，但只有该部门员工与 admin 可操作 `/agent/*`（`RequireAgent`）。
5. 演示环境统一密码 `123456`，账号由 `scripts/seed_accounts.py` 幂等初始化；回归脚本复用固定演示账号，不得批量注册随机账号污染用户表。
"""

ISSUE_MARKER = "### [2026-12-04] 账号分表 + 客服中心独立页"
ISSUE_TEXT = """
### [2026-12-04] 账号分表 + 客服中心独立页 + 统一演示密码

- 分类标签：#计划变更 #数据结构 #前端 #P6 #用户走查
- 触发：用户指出 sys_user 里测试账号太多、密码密文看不懂、客户与员工混装一表、客服中心应与员工手册分页面。
- 处理：① 统一四个演示账号密码为 `123456` 并删除批量测试账号及其孤儿会话；② 新建 `sys_staff` / `sys_customer`，`sys_user` 收窄为 admin/editor，认证层按三表查找、注册写客户表、队列 JOIN 改双表；③ H5 新增 `/service/login` 与 `/service` 独立客服中心，客服中心部门员工可兼坐席，普通员工/客户访问 `/agent/*` 返回 403；④ 客服账号仍可从 `/staff/login` 登录员工手册。
- 影响：FR-22~26 / AC-14~17 口径不变；新增约束见 `constraints.md §账号分表与客服中心铁律`；DDL 见 `deploy/sql/schema.sql` 2.1/2.2；迁移脚本 `scripts/migrate_accounts.py`。
- 是否上升为约束：是（账号归属与客服中心入口）。
"""

PROGRESS_MARKER = "## 用户走查 4（2026-12-04）"
PROGRESS_TEXT = """
## 用户走查 4（2026-12-04）

- 交付：统一演示密码 `123456`、清理多余账号、客户/员工分表、客服中心独立页面。
- 验证：`verify_handoff.py` PASS、`smoke_e2e.py` PASS、注册落 `sys_customer` 且 id=100001、4 账号 `123456` 登录成功、客服中心账号可进 `/agent/*` 而普通员工/客户 403、Go 全量单测 + H5 28 项单测 + 两端构建通过。
- 闸门：38/38 保持全绿（F6.6 回归复跑 PASS）。
- 入口：`/service/login`（客服中心）、`/staff/login`（员工手册）、`/login`（客户问答）、`/admin/`（管理端）。
"""


def append_once(path: Path, marker: str, text: str) -> None:
    current = path.read_text(encoding="utf-8")
    if marker in current:
        print("已存在，跳过:", path.name)
        return
    path.write_text(current.rstrip() + "\n" + text, encoding="utf-8")
    print("已追加:", path.name)


def main() -> None:
    append_once(ROOT / ".agent/backend/constraints.md", CONSTRAINTS_MARKER, CONSTRAINTS_TEXT)
    append_once(ROOT / ".agent/general/issue-log.md", ISSUE_MARKER, ISSUE_TEXT)
    append_once(ROOT / ".agent/workflow/progress.md", PROGRESS_MARKER, PROGRESS_TEXT)

    # 功能点数量不变（38 个），F6.4 的坐席工作台口径不变：H5 新增的是同一能力的独立入口页


if __name__ == "__main__":
    main()
