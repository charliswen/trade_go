-- ============================================================================
-- 迁移脚本：终端用户统一编号转换、标准化资料主档案与上游通道用户编号复用映射
-- 涉及库：trade_merchant / trade_channel / trade_payin / trade_payout（幂等可重复执行）
-- ============================================================================

SET NAMES utf8mb4;

-- 1. trade_merchant: 新增商户终端用户主档案表
USE `trade_merchant`;

CREATE TABLE IF NOT EXISTS `t_merchant_end_user` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '所属商户ID',
  `merchant_user_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '商户侧原始用户编号(单商户内唯一)',
  `platform_user_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '平台统一格式用户编号(如 EU+yyMMdd+序列, 上传给上游使用)',
  `user_source` tinyint(4) NOT NULL DEFAULT '1' COMMENT '编号来源(1:商户显式上传; 2:代付老商户开关按收款账号兜底生成)',
  `first_name` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '名(已规范化)',
  `last_name` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '姓(已规范化)',
  `full_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '完整姓名(已规范化)',
  `email` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '邮箱(已校验或平台补全)',
  `phone` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '手机号(E.164或合规号段)',
  `country_code` char(2) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '两位ISO国家码(大写)',
  `state` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '省/州',
  `city` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '城市',
  `street1` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '详细街道地址',
  `postal_code` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '邮政编码',
  `birthday` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '出生日期(YYYY-MM-DD, 可选)',
  `profile_source` tinyint(4) NOT NULL DEFAULT '1' COMMENT '资料来源(1:商户原始校验通过; 2:含平台自动补全字段)',
  `generated_fields` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '由平台自动补全的字段名列表(逗号分隔)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_merchant_user` (`merchant_id`,`merchant_user_id`),
  UNIQUE KEY `uk_platform_user_no` (`platform_user_no`),
  KEY `idx_merchant_created` (`merchant_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户终端用户统一编号与标准化资料主档案表';

-- 2. trade_channel: 新增用户×上游通道账户编号复用映射表
USE `trade_channel`;

CREATE TABLE IF NOT EXISTS `t_channel_user_binding` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `platform_user_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '平台统一格式用户编号(EU...)',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '归属商户ID(冗余检索)',
  `merchant_user_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '商户原始用户编号(冗余检索)',
  `channel_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '自定义上游通道编码',
  `account_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '上游子商户/MID账户编码',
  `biz_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '业务类型(1:代收; 2:代付)',
  `upstream_user_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '上游通道返回的用户/受益人编号或Token',
  `uploaded_profile_json` text COLLATE utf8mb4_unicode_ci COMMENT '实际上传给上游并建档成功的标准化用户信息快照(JSON, 不含敏感卡号)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '绑定状态(1:生效可复用; 2:失效需重建)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_ch_acct_biz` (`platform_user_no`,`channel_code`,`account_code`,`biz_type`),
  KEY `idx_merchant_user` (`merchant_id`,`merchant_user_id`),
  KEY `idx_upstream_user` (`channel_code`,`upstream_user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='平台用户与上游通道用户编号及建档资料复用映射表';

-- 3. trade_payin: t_payin_order 新增 platform_user_no 及索引
USE `trade_payin`;

DROP PROCEDURE IF EXISTS `sp_migrate_payin_user_no_20261212`;
DELIMITER $$
CREATE PROCEDURE `sp_migrate_payin_user_no_20261212`()
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = DATABASE() AND table_name = 't_payin_order' AND column_name = 'platform_user_no'
  ) THEN
    ALTER TABLE `t_payin_order`
      ADD COLUMN `platform_user_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '平台统一格式用户编号(EU...)' AFTER `member_id`,
      ADD KEY `idx_platform_user_no` (`platform_user_no`);
  END IF;
END$$
DELIMITER ;
CALL `sp_migrate_payin_user_no_20261212`();
DROP PROCEDURE IF EXISTS `sp_migrate_payin_user_no_20261212`;

-- 4. trade_payout: t_payout_merchant_policy 新增 allow_empty_member_id；t_payout_order 新增 member_id & platform_user_no
USE `trade_payout`;

DROP PROCEDURE IF EXISTS `sp_migrate_payout_user_no_20261212`;
DELIMITER $$
CREATE PROCEDURE `sp_migrate_payout_user_no_20261212`()
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = DATABASE() AND table_name = 't_payout_merchant_policy' AND column_name = 'allow_empty_member_id'
  ) THEN
    ALTER TABLE `t_payout_merchant_policy`
      ADD COLUMN `allow_empty_member_id` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否允许代付不传用户编号(0:强校验必传; 1:兼容老商户按收款账号兜底生成)' AFTER `unclaimed_enabled`;
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = DATABASE() AND table_name = 't_payout_order' AND column_name = 'member_id'
  ) THEN
    ALTER TABLE `t_payout_order`
      ADD COLUMN `member_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '商户原始用户编号(老商户允许不传时按收款账号兜底生成)' AFTER `payee_name`;
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = DATABASE() AND table_name = 't_payout_order' AND column_name = 'platform_user_no'
  ) THEN
    ALTER TABLE `t_payout_order`
      ADD COLUMN `platform_user_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '平台统一格式用户编号(EU...)' AFTER `member_id`,
      ADD KEY `idx_platform_user_no` (`platform_user_no`);
  END IF;
END$$
DELIMITER ;
CALL `sp_migrate_payout_user_no_20261212`();
DROP PROCEDURE IF EXISTS `sp_migrate_payout_user_no_20261212`;
