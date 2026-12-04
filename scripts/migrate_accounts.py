#!/usr/bin/env python3
"""账号分表迁移（幂等）：sys_user 只留内部账号，员工/客户分别进 sys_staff / sys_customer。

同时：统一演示密码为 123456、删除批量测试账号、清理其孤儿会话。
ID 段约定：sys_user 1~9999；sys_customer 100000+；sys_staff 200000+。
历史三条账号保留原 id（16/17/18），避免 chat_session.user_id 失效。
"""

from __future__ import annotations

import subprocess

import bcrypt

DB = ["docker", "exec", "milian-mysql", "mysql", "--default-character-set=utf8mb4",
      "-uroot", "-pmilian_root", "-N", "-B", "-e"]

KEEP_STAFF = ("staffkefu", "stafftech")
KEEP_CUSTOMER = "userdemo"


def mysql(sql: str) -> str:
    result = subprocess.run(DB + [sql], capture_output=True, text=True,
                            encoding="utf-8", errors="replace")
    if result.returncode != 0 and "Warning" not in result.stderr:
        print("  [warn]", result.stderr.strip()[:160])
    return result.stdout.strip()


def hash_of(password: str) -> str:
    return bcrypt.hashpw(password.encode(), bcrypt.gensalt(rounds=10)).decode()


DDL = """
USE milian_rag;
CREATE TABLE IF NOT EXISTS `sys_staff` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `username`      VARCHAR(64)  NOT NULL,
  `password_hash` VARCHAR(100) NOT NULL COMMENT 'bcrypt',
  `display_name`  VARCHAR(64)  NOT NULL DEFAULT '',
  `dept_id`       BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `status`        TINYINT NOT NULL DEFAULT 1,
  `last_login_at` DATETIME NULL,
  `created_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_staff_username` (`username`),
  KEY `idx_staff_dept` (`dept_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 AUTO_INCREMENT=200001 COMMENT='员工账号（可登录员工手册，客服中心部门可兼坐席）';
CREATE TABLE IF NOT EXISTS `sys_customer` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `username`      VARCHAR(64)  NOT NULL,
  `password_hash` VARCHAR(100) NOT NULL COMMENT 'bcrypt',
  `display_name`  VARCHAR(64)  NOT NULL DEFAULT '',
  `status`        TINYINT NOT NULL DEFAULT 1,
  `last_login_at` DATETIME NULL,
  `created_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_customer_username` (`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 AUTO_INCREMENT=100001 COMMENT='C 端客户账号（智能客服/转人工）';
"""


def main() -> None:
    print("== 1. 建表 ==")
    mysql(DDL)

    print("== 2. 迁移保留账号（保留原 id） ==")
    staff_list = ",".join(f"'{name}'" for name in KEEP_STAFF)
    mysql(
        "USE milian_rag; "
        "INSERT INTO sys_staff (id, username, password_hash, display_name, dept_id, status, last_login_at, created_at, updated_at) "
        "SELECT id, username, password_hash, display_name, dept_id, status, last_login_at, created_at, updated_at "
        f"FROM sys_user WHERE role='staff' AND username IN ({staff_list}) "
        "ON DUPLICATE KEY UPDATE username=VALUES(username); "
        "INSERT INTO sys_customer (id, username, password_hash, display_name, status, last_login_at, created_at, updated_at) "
        "SELECT id, username, password_hash, display_name, status, last_login_at, created_at, updated_at "
        f"FROM sys_user WHERE role='customer' AND username='{KEEP_CUSTOMER}' "
        "ON DUPLICATE KEY UPDATE username=VALUES(username);"
    )

    print("== 3. 记录孤儿会话后清理测试账号 ==")
    # 被删账号的 user_id 先记下来，用于清孤儿会话
    orphan_ids = mysql(
        "USE milian_rag; SELECT GROUP_CONCAT(id) FROM sys_user WHERE role IN ('staff','customer');"
    )
    mysql("USE milian_rag; DELETE FROM sys_user WHERE role IN ('staff','customer');")
    if orphan_ids and orphan_ids != "NULL":
        mysql(
            "USE milian_rag; "
            f"DELETE FROM chat_message WHERE session_id IN (SELECT id FROM (SELECT id FROM chat_session WHERE user_id IN ({orphan_ids})) t); "
            f"DELETE FROM chat_session WHERE user_id IN ({orphan_ids});"
        )

    print("== 4. sys_user 角色收窄为 admin/editor ==")
    mysql("USE milian_rag; ALTER TABLE sys_user DROP CHECK ck_user_role;")
    mysql("USE milian_rag; ALTER TABLE sys_user MODIFY COLUMN `role` ENUM('admin','editor') NOT NULL DEFAULT 'admin';")
    mysql("USE milian_rag; ALTER TABLE sys_user ADD CONSTRAINT ck_user_role CHECK (`role` IN ('admin','editor'));")

    print("== 5. 统一演示密码 123456 ==")
    pwd = "123456"
    mysql(f"USE milian_rag; UPDATE sys_user SET password_hash='{hash_of(pwd)}' WHERE username='admin';")
    mysql(
        "USE milian_rag; "
        f"UPDATE sys_staff SET password_hash='{hash_of(pwd)}' WHERE username='staffkefu'; "
        f"UPDATE sys_staff SET password_hash='{hash_of(pwd)}' WHERE username='stafftech'; "
        f"UPDATE sys_customer SET password_hash='{hash_of(pwd)}' WHERE username='{KEEP_CUSTOMER}';"
    )

    print("== 结果 ==")
    for table in ("sys_user", "sys_staff", "sys_customer"):
        rows = mysql(f"USE milian_rag; SELECT id, username, display_name FROM {table} ORDER BY id;")
        print(f"[{table}]")
        print(rows or "(空)")


if __name__ == "__main__":
    main()
