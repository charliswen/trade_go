-- ============================================================================
-- 迁移脚本：ledger 模块 P0 资金安全与幂等加固
-- 1. 拆分提现冻结类型 freeze_type=5（隔离于人工冻结 freeze_type=4），并回填历史 WD* 冻结记录；
-- 2. t_ledger_withdraw_order 新增 ext_request_id 唯一幂等索引（防重复提现双倍冻资）；
-- 3. t_ledger_deposit_order / t_ledger_adjust_order 将 ext_request_id 升级为可空 UNIQUE 索引消除并发竞态。
-- 涉及库：trade_ledger（幂等可重复执行）
-- ============================================================================

SET NAMES utf8mb4;
USE `trade_ledger`;

-- 1. 更新冻结类型注释并回填历史提现冻结台账（WD 前缀 -> freeze_type=5）
ALTER TABLE `t_ledger_freeze_record`
  MODIFY COLUMN `freeze_type` tinyint(4) NOT NULL COMMENT '冻结类型(1:代付冻结; 2:拒付冻结; 3:退款冻结; 4:风控/人工冻结; 5:提现冻结)';

UPDATE `t_ledger_freeze_record`
   SET `freeze_type` = 5
 WHERE `freeze_type` = 4 AND `biz_no` LIKE 'WD%';

-- 2. 幂等为提现/内充/调账单补齐唯一 ext_request_id 索引
DROP PROCEDURE IF EXISTS `sp_migrate_ledger_p0_20261212`;
DELIMITER $$
CREATE PROCEDURE `sp_migrate_ledger_p0_20261212`()
BEGIN
  -- 2.1 t_ledger_withdraw_order.ext_request_id + UNIQUE KEY
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = DATABASE() AND table_name = 't_ledger_withdraw_order' AND column_name = 'ext_request_id'
  ) THEN
    ALTER TABLE `t_ledger_withdraw_order`
      ADD COLUMN `ext_request_id` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '外部幂等请求唯一标识(防重复提现与双倍冻资)' AFTER `source_channel`;
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM information_schema.statistics
    WHERE table_schema = DATABASE() AND table_name = 't_ledger_withdraw_order' AND index_name = 'uk_ext_request_id'
  ) THEN
    ALTER TABLE `t_ledger_withdraw_order`
      ADD UNIQUE KEY `uk_ext_request_id` (`ext_request_id`);
  END IF;

  -- 2.2 t_ledger_deposit_order.ext_request_id -> DEFAULT NULL + UNIQUE KEY
  ALTER TABLE `t_ledger_deposit_order`
    MODIFY COLUMN `ext_request_id` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '外部幂等请求唯一标识(防重复创建与审批)';
  UPDATE `t_ledger_deposit_order` SET `ext_request_id` = NULL WHERE `ext_request_id` = '';

  IF EXISTS (
    SELECT 1 FROM information_schema.statistics
    WHERE table_schema = DATABASE() AND table_name = 't_ledger_deposit_order' AND index_name = 'idx_ext_request_id'
  ) THEN
    ALTER TABLE `t_ledger_deposit_order` DROP INDEX `idx_ext_request_id`;
  END IF;
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.statistics
    WHERE table_schema = DATABASE() AND table_name = 't_ledger_deposit_order' AND index_name = 'uk_ext_request_id'
  ) THEN
    ALTER TABLE `t_ledger_deposit_order` ADD UNIQUE KEY `uk_ext_request_id` (`ext_request_id`);
  END IF;

  -- 2.3 t_ledger_adjust_order.ext_request_id -> DEFAULT NULL + UNIQUE KEY
  ALTER TABLE `t_ledger_adjust_order`
    MODIFY COLUMN `ext_request_id` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '外部幂等请求唯一标识(如chat_id:message_id或幂等键)';
  UPDATE `t_ledger_adjust_order` SET `ext_request_id` = NULL WHERE `ext_request_id` = '';

  IF EXISTS (
    SELECT 1 FROM information_schema.statistics
    WHERE table_schema = DATABASE() AND table_name = 't_ledger_adjust_order' AND index_name = 'idx_ext_request_id'
  ) THEN
    ALTER TABLE `t_ledger_adjust_order` DROP INDEX `idx_ext_request_id`;
  END IF;
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.statistics
    WHERE table_schema = DATABASE() AND table_name = 't_ledger_adjust_order' AND index_name = 'uk_ext_request_id'
  ) THEN
    ALTER TABLE `t_ledger_adjust_order` ADD UNIQUE KEY `uk_ext_request_id` (`ext_request_id`);
  END IF;
END$$
DELIMITER ;
CALL `sp_migrate_ledger_p0_20261212`();
DROP PROCEDURE IF EXISTS `sp_migrate_ledger_p0_20261212`;
