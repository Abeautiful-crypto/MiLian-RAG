#!/usr/bin/env python3
"""初始化演示账号（幂等）：员工两个（不同部门）+ 确认客服/管理员。

用法：python scripts/seed_accounts.py
说明：bcrypt 单向哈希，库里只存密文；本脚本打印的是明文密码，仅用于演示环境。
"""

from __future__ import annotations

import subprocess

import bcrypt


def mysql(sql: str) -> str:
    result = subprocess.run(
        ["docker", "exec", "milian-mysql", "mysql", "--default-character-set=utf8mb4",
         "-uroot", "-pmilian_root", "-N", "-B", "-e", sql],
        capture_output=True, text=True, encoding="utf-8", errors="replace",
    )
    return result.stdout.strip()


def upsert_user(username: str, password: str, display_name: str, role: str, dept_id: int) -> None:
    password_hash = bcrypt.hashpw(password.encode(), bcrypt.gensalt(rounds=10)).decode()
    sql = (
        "USE milian_rag; INSERT INTO sys_user (username, password_hash, display_name, role, dept_id, status) "
        f"VALUES ('{username}', '{password_hash}', '{display_name}', '{role}', {dept_id}, 1) "
        f"ON DUPLICATE KEY UPDATE password_hash=VALUES(password_hash), display_name=VALUES(display_name), "
        f"role=VALUES(role), dept_id=VALUES(dept_id), status=1;"
    )
    mysql(sql)


def main() -> None:
    print("== 部门表 ==")
    print(mysql("USE milian_rag; SHOW TABLES LIKE '%dept%';") or "（无部门表，dept_id 仅作标识）")

    accounts = [
        # (用户名, 明文密码, 显示名, 角色, 部门)  部门见 sys_dept：1=信息技术部 5=客服中心
        ("staffkefu", "staff123456", "客服中心-王小红", "staff", 5),
        ("stafftech", "staff123456", "信息技术部-李工", "staff", 1),
        ("userdemo", "demo123456", "演示客户", "customer", 0),
    ]
    for username, password, display_name, role, dept_id in accounts:
        upsert_user(username, password, display_name, role, dept_id)

    print("== 当前账号 ==")
    print(mysql(
        "USE milian_rag; SELECT username, display_name, role, dept_id, status FROM sys_user "
        "WHERE username IN ('admin','staffkefu','stafftech','userdemo') ORDER BY role, username;"
    ))
    print("== 明文密码（仅演示环境） ==")
    for username, password, *_ in accounts:
        print(f"{username}: {password}")
    print("admin: admin123")


if __name__ == "__main__":
    main()
