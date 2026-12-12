-- ============================================================================
-- 迁移脚本：20261212_payin_p0_card_bin_6digit.sql
-- 目标库：trade_payin
-- 目的：满足 PCI DSS v4.0.1 / PCI SSC Req 3.4 要求，将历史 8/12 位卡 BIN
--       统一截断至前 6 位，并将 t_payin_card_ext.card_bin 收窄为 varchar(6)。
-- 幂等性：可重复执行。
-- ============================================================================

USE `trade_payin`;
SET NAMES utf8mb4;

-- 1. 截断历史可能超过 6 位的 card_bin 记录
UPDATE `t_payin_card_ext`
SET `card_bin` = LEFT(`card_bin`, 6)
WHERE CHAR_LENGTH(`card_bin`) > 6;

-- 2. 将 card_bin 列宽收窄为 varchar(6)
ALTER TABLE `t_payin_card_ext`
  MODIFY COLUMN `card_bin` varchar(6) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '卡BIN(前6位, PCI SSC 强制截断)';
