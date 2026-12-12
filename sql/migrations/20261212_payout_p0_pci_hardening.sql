-- ============================================================================
-- 增量迁移脚本：trade_payout P0 PCI DSS 卡出款零明文落库与账号摘要防重索引
-- 说明：幂等脚本，可重复安全执行。
--   1. t_payout_order 新增 payee_account_hash 列与组合防重索引 idx_merchant_payee_hash；
--   2. 回填历史记录的 payee_account_hash（对卡号先去除空格与连字符再计算 SHA-256）；
--   3. 将历史银行卡代付订单（尚未脱敏的 13~19 位数字）收敛为 PCI 6+4 掩码格式。
-- ============================================================================

USE `trade_payout`;
SET NAMES utf8mb4;

-- 1. 新增 payee_account_hash 列（若不存在）
SET @col_exists := (
  SELECT COUNT(1)
    FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE()
     AND TABLE_NAME = 't_payout_order'
     AND COLUMN_NAME = 'payee_account_hash'
);
SET @sql_add_col := IF(
  @col_exists = 0,
  "ALTER TABLE `t_payout_order` ADD COLUMN `payee_account_hash` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '收款账号SHA-256摘要(防重与风控索引, 替代明文卡号索引)' AFTER `payee_account`",
  'SELECT 1'
);
PREPARE stmt FROM @sql_add_col;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- 2. 更新 payee_account 列注释，明确银行卡出款严格存 6+4 脱敏号
ALTER TABLE `t_payout_order`
  MODIFY COLUMN `payee_account` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT ''
  COMMENT '收款账号/IBAN/钱包号/PIX Key(银行卡出款严格存6+4脱敏号, 严禁明文PAN)';

-- 3. 新增组合防重索引 idx_merchant_payee_hash（若不存在）
SET @idx_exists := (
  SELECT COUNT(1)
    FROM information_schema.STATISTICS
   WHERE TABLE_SCHEMA = DATABASE()
     AND TABLE_NAME = 't_payout_order'
     AND INDEX_NAME = 'idx_merchant_payee_hash'
);
SET @sql_add_idx := IF(
  @idx_exists = 0,
  'ALTER TABLE `t_payout_order` ADD KEY `idx_merchant_payee_hash` (`merchant_id`,`payee_account_hash`,`currency`,`created_at`)',
  'SELECT 1'
);
PREPARE stmt FROM @sql_add_idx;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- 4. 回填历史记录的 payee_account_hash（仅针对非空且尚未回填的记录）
UPDATE `t_payout_order`
   SET `payee_account_hash` = SHA2(
         IF(
           `method_code` IN ('BANK_CARD','CARD','OCT','VISA_DIRECT','MASTERCARD_SEND')
             OR `payee_type` IN ('CARD','BANK_CARD'),
           REPLACE(REPLACE(TRIM(`payee_account`), ' ', ''), '-', ''),
           LOWER(TRIM(`payee_account`))
         ),
         256
       )
 WHERE `payee_account` <> ''
   AND `payee_account_hash` = '';

-- 5. 对历史银行卡代付明文 PAN 强制收敛为 PCI 6+4 截断格式
UPDATE `t_payout_order`
   SET `payee_account` = CONCAT(
         LEFT(REPLACE(REPLACE(TRIM(`payee_account`), ' ', ''), '-', ''), 6),
         REPEAT('*', GREATEST(CHAR_LENGTH(REPLACE(REPLACE(TRIM(`payee_account`), ' ', ''), '-', '')) - 10, 4)),
         RIGHT(REPLACE(REPLACE(TRIM(`payee_account`), ' ', ''), '-', ''), 4)
       )
 WHERE (`method_code` IN ('BANK_CARD','CARD','OCT','VISA_DIRECT','MASTERCARD_SEND')
        OR `payee_type` IN ('CARD','BANK_CARD'))
   AND `payee_account` NOT LIKE '%*%'
   AND CHAR_LENGTH(REPLACE(REPLACE(TRIM(`payee_account`), ' ', ''), '-', '')) BETWEEN 13 AND 19
   AND REPLACE(REPLACE(TRIM(`payee_account`), ' ', ''), '-', '') REGEXP '^[0-9]+$';
