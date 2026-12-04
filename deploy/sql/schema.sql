-- ============================================================
-- 米连科技 RAG 企业知识库 · MySQL 8.0 DDL（唯一 DDL 来源）
-- 依据：docs/api-contract.md、.agent/backend/tech-stack.md §3
-- 执行：mysql -h127.0.0.1 -uroot -p < deploy/sql/schema.sql
-- 特性：10 张表 / 任务幂等唯一索引 / 消息幂等唯一索引 / 枚举约束
-- ============================================================

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

CREATE DATABASE IF NOT EXISTS `milian_rag`
  DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;

USE `milian_rag`;

-- 1. 部门 -----------------------------------------------------
CREATE TABLE IF NOT EXISTS `sys_dept` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`       VARCHAR(64)  NOT NULL,
  `parent_id`  BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_dept_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='部门';

-- 2. 用户 -----------------------------------------------------
CREATE TABLE IF NOT EXISTS `sys_user` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `username`      VARCHAR(64)  NOT NULL COMMENT '登录名/工号',
  `password_hash` VARCHAR(100) NOT NULL COMMENT 'bcrypt',
  `display_name`  VARCHAR(64)  NOT NULL DEFAULT '',
  `role`          ENUM('admin','editor') NOT NULL DEFAULT 'admin',
  `dept_id`       BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `status`        TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用 0 停用',
  `last_login_at` DATETIME NULL,
  `created_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_username` (`username`),
  KEY `idx_user_dept` (`dept_id`),
  CONSTRAINT `ck_user_role` CHECK (`role` IN ('admin','editor'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='内部账号（管理员/编辑）；员工与客户见下方分表';

-- 2.1 员工账号（可登录员工手册；客服中心 dept_id=5 可兼坐席）--------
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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 AUTO_INCREMENT=200001 COMMENT='员工账号';

-- 2.2 C 端客户账号（智能客服 / 转人工）--------------------------------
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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 AUTO_INCREMENT=100001 COMMENT='C 端客户账号';

-- id 段约定：sys_user 1~9999 / sys_customer 100000+ / sys_staff 200000+。
-- 历史演示账号保留原 id（16/17/18），chat_session.user_id 无需迁移。

-- 3. 知识分类 -------------------------------------------------
CREATE TABLE IF NOT EXISTS `kb_category` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `kb_type`    ENUM('service','handbook','work') NOT NULL,
  `name`       VARCHAR(64) NOT NULL,
  `parent_id`  BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `sort`       INT NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_category_type_name` (`kb_type`,`name`),
  KEY `idx_category_type` (`kb_type`),
  CONSTRAINT `ck_category_kb_type` CHECK (`kb_type` IN ('service','handbook','work'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='知识分类（8 制度分类 + 资料类型）';

-- 4. 知识条目 -------------------------------------------------
CREATE TABLE IF NOT EXISTS `kb_document` (
  `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `kb_type`         ENUM('service','handbook','work') NOT NULL,
  `title`           VARCHAR(255) NOT NULL,
  `category_id`     BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `scope`           ENUM('public','staff','confidential') NOT NULL DEFAULT 'public',
  `dept_id`         BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT 'confidential 限部门，0 不限',
  `status`          ENUM('待处理','处理中','已入库','失败','已失效') NOT NULL DEFAULT '待处理',
  `current_version` VARCHAR(32) NOT NULL DEFAULT 'v1',
  `file_name`       VARCHAR(255) NOT NULL DEFAULT '',
  `file_path`       VARCHAR(512) NOT NULL DEFAULT '',
  `file_size`       BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `mime`            VARCHAR(128) NOT NULL DEFAULT '',
  `content`         MEDIUMTEXT NULL COMMENT '纯文本条目正文（无附件时）',
  `chunk_count`     INT NOT NULL DEFAULT 0,
  `created_by`      BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `deleted_at`      DATETIME NULL,
  `created_at`      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_doc_type_status` (`kb_type`,`status`),
  KEY `idx_doc_scope_dept` (`scope`,`dept_id`),
  KEY `idx_doc_category` (`category_id`),
  KEY `idx_doc_updated` (`updated_at`),
  CONSTRAINT `ck_doc_kb_type` CHECK (`kb_type` IN ('service','handbook','work')),
  CONSTRAINT `ck_doc_scope` CHECK (`scope` IN ('public','staff','confidential')),
  CONSTRAINT `ck_doc_status` CHECK (`status` IN ('待处理','处理中','已入库','失败','已失效')),
  CONSTRAINT `ck_doc_service_public` CHECK (`kb_type` <> 'service' OR `scope` = 'public')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='知识条目（元数据真相源）';

-- 5. 切片（MySQL 侧的原文备份，向量在 Milvus） ------------------
CREATE TABLE IF NOT EXISTS `kb_chunk` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `chunk_id`      VARCHAR(64) NOT NULL COMMENT '{doc_id}_{seq}',
  `doc_id`        BIGINT UNSIGNED NOT NULL,
  `doc_version`   VARCHAR(32) NOT NULL,
  `seq`           INT NOT NULL,
  `content`       MEDIUMTEXT NOT NULL,
  `section_path`  VARCHAR(512) NOT NULL DEFAULT '',
  `token_count`   INT NOT NULL DEFAULT 0,
  `is_image_text` TINYINT NOT NULL DEFAULT 0,
  `is_active`     TINYINT NOT NULL DEFAULT 1,
  `created_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_chunk_id` (`chunk_id`),
  UNIQUE KEY `uk_chunk_doc_seq` (`doc_id`,`doc_version`,`seq`),
  KEY `idx_chunk_doc` (`doc_id`),
  CONSTRAINT `ck_chunk_seq` CHECK (`seq` >= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='切片原文备份（引用展示与巡检比对）';

-- 6. 向量化任务 -----------------------------------------------
CREATE TABLE IF NOT EXISTS `kb_task` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `doc_id`      BIGINT UNSIGNED NOT NULL,
  `doc_version` VARCHAR(32) NOT NULL,
  `status`      ENUM('待处理','处理中','已入库','失败','已失效') NOT NULL DEFAULT '待处理',
  `progress`    TINYINT NOT NULL DEFAULT 0 COMMENT '10/30/80/100',
  `strategy`    VARCHAR(16) NOT NULL DEFAULT 'recursive',
  `params_json` JSON NULL,
  `error_msg`   VARCHAR(1024) NOT NULL DEFAULT '',
  `retry_count` TINYINT NOT NULL DEFAULT 0,
  -- 活跃任务唯一：只有 待处理/处理中 参与唯一（NULL 不参与），实现 doc_id+version 幂等
  `active_key`  VARCHAR(96) GENERATED ALWAYS AS (
                  CASE WHEN `status` IN ('待处理','处理中')
                       THEN CONCAT(`doc_id`, ':', `doc_version`) ELSE NULL END
                ) STORED,
  `created_by`  BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `created_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_task_active` (`active_key`),
  KEY `idx_task_doc` (`doc_id`,`doc_version`),
  KEY `idx_task_status` (`status`),
  CONSTRAINT `ck_task_status` CHECK (`status` IN ('待处理','处理中','已入库','失败','已失效')),
  CONSTRAINT `ck_task_progress` CHECK (`progress` BETWEEN 0 AND 100)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='向量化任务（五态状态机）';

-- 7. 会话 -----------------------------------------------------
CREATE TABLE IF NOT EXISTS `chat_session` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `session_key` VARCHAR(64) NOT NULL COMMENT '对外暴露的会话 ID',
  `app_type`    ENUM('customer','staff') NOT NULL,
  `user_id`     BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `anon_id`     VARCHAR(64) NOT NULL DEFAULT '',
  `title`       VARCHAR(128) NOT NULL DEFAULT '',
  -- 转人工状态机：bot → agent_waiting → agent_chatting → bot | closed
  `status`      ENUM('bot','agent_waiting','agent_chatting','closed') NOT NULL DEFAULT 'bot',
  `seat_id`     BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '接入坐席，0 表示未分配',
  `created_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_session_key` (`session_key`),
  KEY `idx_session_user` (`user_id`),
  KEY `idx_session_anon` (`anon_id`),
  KEY `idx_session_status` (`status`),
  CONSTRAINT `ck_session_app` CHECK (`app_type` IN ('customer','staff'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='会话（按身份隔离 + 转人工状态）';

-- 7.1 转人工排队与分配 ----------------------------------------
CREATE TABLE IF NOT EXISTS `chat_assign` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `session_id`  BIGINT UNSIGNED NOT NULL,
  `seat_id`     BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '接入坐席，0 表示排队中',
  `status`      ENUM('waiting','assigned','closed') NOT NULL DEFAULT 'waiting',
  `reason`      VARCHAR(64) NOT NULL DEFAULT '' COMMENT 'unresolved / user_request / timeout',
  `priority`    TINYINT NOT NULL DEFAULT 1 COMMENT '2=高 1=中 0=低',
  `summary`     VARCHAR(512) NOT NULL DEFAULT '' COMMENT '坐席结束时的小结',
  `resolution`  VARCHAR(32) NOT NULL DEFAULT '' COMMENT 'resolved / partial / escalated / knowledge_gap',
  `queued_at`   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `assigned_at` DATETIME NULL,
  `closed_at`   DATETIME NULL,
  PRIMARY KEY (`id`),
  KEY `idx_assign_session` (`session_id`),
  KEY `idx_assign_status` (`status`, `priority`, `queued_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='转人工排队与分配';

-- 8. 消息（幂等：(session_id, seq) 唯一） ----------------------
CREATE TABLE IF NOT EXISTS `chat_message` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `session_id`   BIGINT UNSIGNED NOT NULL,
  `seq`          INT NOT NULL,
  `role`         ENUM('user','assistant','agent') NOT NULL,
  `content`      MEDIUMTEXT NOT NULL,
  `refs_json`    JSON NULL,
  `status`       ENUM('ok','interrupted','failed') NOT NULL DEFAULT 'ok',
  `degraded`     TINYINT NOT NULL DEFAULT 0,
  `feedback`     ENUM('','up','down') NOT NULL DEFAULT '',
  `created_at`   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_msg_session_seq` (`session_id`,`seq`),
  KEY `idx_msg_session` (`session_id`),
  CONSTRAINT `ck_msg_role` CHECK (`role` IN ('user','assistant','agent')),
  CONSTRAINT `ck_msg_seq` CHECK (`seq` >= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='消息（session_id+seq 幂等）';

-- 9. 检索日志（含 blocked_ids，越权证据） ----------------------
CREATE TABLE IF NOT EXISTS `retrieval_log` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `request_id`    VARCHAR(64) NOT NULL DEFAULT '',
  `session_key`   VARCHAR(64) NOT NULL DEFAULT '',
  `app_type`      VARCHAR(16) NOT NULL DEFAULT '',
  `user_id`       BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `anon_id`       VARCHAR(64) NOT NULL DEFAULT '',
  `query`         VARCHAR(512) NOT NULL,
  `filter_expr`   VARCHAR(1024) NOT NULL DEFAULT '',
  `recall_ids`    JSON NULL,
  `rerank_ids`    JSON NULL,
  `blocked_ids`   JSON NULL,
  `recall_count`  INT NOT NULL DEFAULT 0,
  `rerank_count`  INT NOT NULL DEFAULT 0,
  `blocked_count` INT NOT NULL DEFAULT 0,
  `top_score`     DOUBLE NOT NULL DEFAULT 0,
  `degraded`      TINYINT NOT NULL DEFAULT 0,
  `latency_ms`    INT NOT NULL DEFAULT 0,
  `created_at`    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_rlog_created` (`created_at`),
  KEY `idx_rlog_user` (`user_id`),
  KEY `idx_rlog_app` (`app_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='检索日志（含被拦截 ID）';

-- 10. 审计日志 ------------------------------------------------
CREATE TABLE IF NOT EXISTS `audit_log` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `user_id`     BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `user_name`   VARCHAR(64) NOT NULL DEFAULT '',
  `action`      VARCHAR(64) NOT NULL,
  `target_type` VARCHAR(32) NOT NULL DEFAULT '',
  `target_id`   VARCHAR(64) NOT NULL DEFAULT '',
  `detail`      VARCHAR(1024) NOT NULL DEFAULT '',
  `ip`          VARCHAR(64) NOT NULL DEFAULT '',
  `created_at`  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_audit_user` (`user_id`),
  KEY `idx_audit_action` (`action`),
  KEY `idx_audit_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='操作审计（管理端写操作必写）';

SET FOREIGN_KEY_CHECKS = 1;

-- ============================================================
-- 基础数据（幂等）
-- ============================================================

INSERT INTO `sys_dept` (`id`,`name`,`parent_id`) VALUES
  (1,'信息技术部',0),(2,'人力资源部',0),(3,'财务部',0),(4,'市场部',0),(5,'客服中心',0)
ON DUPLICATE KEY UPDATE `name`=VALUES(`name`);

-- 演示账号统一密码 123456：由 scripts/seed_accounts.py 用 bcrypt 写入三张账号表

-- 客服知识分类（service）：对外公开的常见问题
INSERT INTO `kb_category` (`kb_type`,`name`,`sort`) VALUES
  ('service','产品咨询',1),('service','售后服务',2),('service','价格与支付',3),('service','投诉与建议',4)
ON DUPLICATE KEY UPDATE `sort`=VALUES(`sort`);

-- 员工手册分类（handbook）：8 个制度分类
INSERT INTO `kb_category` (`kb_type`,`name`,`sort`) VALUES
  ('handbook','入职与试用',1),('handbook','考勤管理',2),('handbook','假期管理',3),('handbook','薪酬福利',4),
  ('handbook','绩效与晋升',5),('handbook','培训发展',6),('handbook','保密与合规',7),('handbook','离职管理',8)
ON DUPLICATE KEY UPDATE `sort`=VALUES(`sort`);

-- 工作资料分类（work）：报告 / 项目文档 / 会议纪要
INSERT INTO `kb_category` (`kb_type`,`name`,`sort`) VALUES
  ('work','报告',1),('work','项目文档',2),('work','会议纪要',3)
ON DUPLICATE KEY UPDATE `sort`=VALUES(`sort`);
