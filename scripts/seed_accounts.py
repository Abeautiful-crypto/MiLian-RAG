#!/usr/bin/env python3
"""初始化/重置演示账号（幂等）：账号分表版，统一密码 123456。

表结构：
  sys_user     admin（内部管理员）
  sys_staff    staffkefu（客服中心，可进客服中心工作台）、stafftech（信息技术部）
  sys_customer userdemo（C 端客户）

用法：python scripts/seed_accounts.py
说明：bcrypt 单向哈希，库里只存密文；这里打印的明文仅用于演示环境。
"""

from __future__ import annotations

import subprocess

import bcrypt

DB = ["docker", "exec", "milian-mysql", "mysql", "--default-character-set=utf8mb4",
      "-uroot", "-pmilian_root", "-N", "-B", "-e"]
PASSWORD = "123456"


def mysql(sql: str) -> str:
    result = subprocess.run(DB + [sql], capture_output=True, text=True,
                            encoding="utf-8", errors="replace")
    return result.stdout.strip()


def upsert(table: str, username: str, display_name: str, dept_id: int | None = None) -> None:
    password_hash = bcrypt.hashpw(PASSWORD.encode(), bcrypt.gensalt(rounds=10)).decode()
    columns = "username, password_hash, display_name"
    values = f"'{username}', '{password_hash}', '{display_name}'"
    if dept_id is not None:
        columns += ", dept_id"
        values += f", {dept_id}"
    mysql(
        f"USE milian_rag; INSERT INTO {table} ({columns}, status) VALUES ({values}, 1) "
        f"ON DUPLICATE KEY UPDATE password_hash=VALUES(password_hash), "
        f"display_name=VALUES(display_name), status=1;"
    )


def main() -> None:
    upsert("sys_user", "admin", "系统管理员", 1)
    upsert("sys_staff", "staffkefu", "客服中心-王小红", 5)
    upsert("sys_staff", "stafftech", "信息技术部-李工", 1)
    upsert("sys_customer", "userdemo", "演示客户")

    print("== 当前账号（分表） ==")
    for table in ("sys_user", "sys_staff", "sys_customer"):
        columns = "id, username, display_name" if table == "sys_customer" else "id, username, display_name, dept_id"
        print(f"[{table}]")
        print(mysql(f"USE milian_rag; SELECT {columns} FROM {table} ORDER BY id;") or "(空)")
    print(f"== 统一密码：{PASSWORD}（四个账号相同） ==")
    print("admin / staffkefu / stafftech / userdemo")


if __name__ == "__main__":
    main()
