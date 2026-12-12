-- ============================================================================
-- 迁移脚本：为代收订单表 t_payin_order 补齐跨商户按商户用户编号（member_id）与付款人 IP（client_ip）查询索引
-- 涉及库：trade_payin（幂等可重复执行）
-- ============================================================================

SET NAMES utf8mb4;
USE `trade_payin`;

DROP PROCEDURE IF EXISTS `sp_migrate_payin_user_ip_idx_20261212`;
DELIMITER $$
CREATE PROCEDURE `sp_migrate_payin_user_ip_idx_20261212`()
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM information_schema.statistics
    WHERE table_schema = DATABASE() AND table_name = 't_payin_order' AND index_name = 'idx_member_id'
  ) THEN
    ALTER TABLE `t_payin_order`
      ADD KEY `idx_member_id` (`member_id`);
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM information_schema.statistics
    WHERE table_schema = DATABASE() AND table_name = 't_payin_order' AND index_name = 'idx_client_ip_created'
  ) THEN
    ALTER TABLE `t_payin_order`
      ADD KEY `idx_client_ip_created` (`client_ip`,`created_at`);
  END IF;
END$$
DELIMITER ;
CALL `sp_migrate_payin_user_ip_idx_20261212`();
DROP PROCEDURE IF EXISTS `sp_migrate_payin_user_ip_idx_20261212`;
