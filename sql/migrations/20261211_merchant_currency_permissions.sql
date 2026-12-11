-- 在 trade_merchant 库中执行，完成后再启动使用分币种权限的服务。
-- NULL 标记尚未回填的旧行，重跑时不会覆盖已经配置的币种权限。
SET @merchant_currency_ddl = IF(EXISTS (
  SELECT 1 FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 't_merchant_currency' AND COLUMN_NAME = 'payin_enabled'
), 'DO 0', 'ALTER TABLE t_merchant_currency ADD COLUMN payin_enabled tinyint(1) DEFAULT NULL AFTER currency');
PREPARE merchant_currency_stmt FROM @merchant_currency_ddl;
EXECUTE merchant_currency_stmt;
DEALLOCATE PREPARE merchant_currency_stmt;

SET @merchant_currency_ddl = IF(EXISTS (
  SELECT 1 FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 't_merchant_currency' AND COLUMN_NAME = 'payout_enabled'
), 'DO 0', 'ALTER TABLE t_merchant_currency ADD COLUMN payout_enabled tinyint(1) DEFAULT NULL AFTER payin_enabled');
PREPARE merchant_currency_stmt FROM @merchant_currency_ddl;
EXECUTE merchant_currency_stmt;
DEALLOCATE PREPARE merchant_currency_stmt;

SET @merchant_currency_ddl = IF(EXISTS (
  SELECT 1 FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 't_merchant_currency' AND COLUMN_NAME = 'withdraw_enabled'
), 'DO 0', 'ALTER TABLE t_merchant_currency ADD COLUMN withdraw_enabled tinyint(1) DEFAULT NULL AFTER payout_enabled');
PREPARE merchant_currency_stmt FROM @merchant_currency_ddl;
EXECUTE merchant_currency_stmt;
DEALLOCATE PREPARE merchant_currency_stmt;

UPDATE t_merchant_currency mc
JOIN t_merchant m ON m.id = mc.merchant_id
SET mc.payin_enabled = COALESCE(mc.payin_enabled, m.payin_enabled),
    mc.payout_enabled = COALESCE(mc.payout_enabled, m.payout_enabled),
    mc.withdraw_enabled = COALESCE(mc.withdraw_enabled, m.withdraw)
WHERE mc.payin_enabled IS NULL OR mc.payout_enabled IS NULL OR mc.withdraw_enabled IS NULL;

-- 无主表记录的历史币种无法继承，使用基线默认值补齐。
UPDATE t_merchant_currency
SET payin_enabled = COALESCE(payin_enabled, 1),
    payout_enabled = COALESCE(payout_enabled, 1),
    withdraw_enabled = COALESCE(withdraw_enabled, 1)
WHERE payin_enabled IS NULL OR payout_enabled IS NULL OR withdraw_enabled IS NULL;

SET @merchant_currency_ddl = IF(EXISTS (
  SELECT 1 FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 't_merchant_currency'
     AND COLUMN_NAME IN ('payin_enabled', 'payout_enabled', 'withdraw_enabled') AND IS_NULLABLE = 'YES'
), 'ALTER TABLE t_merchant_currency
  MODIFY COLUMN payin_enabled tinyint(1) NOT NULL DEFAULT ''1'' COMMENT ''该币种是否开通代收(0:关闭; 1:开通)'',
  MODIFY COLUMN payout_enabled tinyint(1) NOT NULL DEFAULT ''1'' COMMENT ''该币种是否开通代付(0:关闭; 1:开通)'',
  MODIFY COLUMN withdraw_enabled tinyint(1) NOT NULL DEFAULT ''1'' COMMENT ''该币种是否开通提现(0:关闭; 1:开通)''', 'DO 0');
PREPARE merchant_currency_stmt FROM @merchant_currency_ddl;
EXECUTE merchant_currency_stmt;
DEALLOCATE PREPARE merchant_currency_stmt;
