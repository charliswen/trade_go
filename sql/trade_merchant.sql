-- ============================================================================
-- trade_merchant 基线建表脚本（19 张表）
-- 说明：商户域数据库（商户档案、子账号 RBAC、接入密钥、介绍人、模板与 Outbox）
-- 说明：已汇总所有历史增量迁移脚本，新环境直接导入本文件即可完成初始化。
-- ============================================================================

CREATE DATABASE IF NOT EXISTS `trade_merchant` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `trade_merchant`;
SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `t_log_merchant_login` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '记录ID',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '商户ID',
  `merchant_user_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '商户用户ID(用户不存在时为0)',
  `user_name` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '用户名',
  `auth_type` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '认证类型(password/ga等)',
  `domain` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '登录域名',
  `ip` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '登录IP',
  `location` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '登录地点',
  `headers` text COLLATE utf8mb4_unicode_ci COMMENT '设备与请求头信息(脱敏)',
  `code` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '登录结果码(如200:成功)',
  `response` text COLLATE utf8mb4_unicode_ci COMMENT '登录消息(脱敏)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_merchant_created` (`merchant_id`,`created_at`),
  KEY `idx_user_created` (`user_name`,`created_at`),
  KEY `idx_ip_created` (`ip`,`created_at`),
  KEY `idx_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='记录表-商户登录';

CREATE TABLE IF NOT EXISTS `t_log_merchant_operate` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '记录ID',
  `permission_code` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '权限编码',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '商户ID',
  `operator` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '操作者用户ID',
  `method` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '请求方法',
  `route` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '请求路由',
  `consume` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '耗时(ms)',
  `code` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '操作结果码',
  `message` text COLLATE utf8mb4_unicode_ci COMMENT '操作结果信息',
  `ip` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '操作IP',
  `headers` text COLLATE utf8mb4_unicode_ci COMMENT '请求Headers(脱敏)',
  `arguments` text COLLATE utf8mb4_unicode_ci COMMENT '请求参数(脱敏)',
  `response` text COLLATE utf8mb4_unicode_ci COMMENT '响应数据(脱敏)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_merchant_created` (`merchant_id`,`created_at`),
  KEY `idx_operator_created` (`operator`,`created_at`),
  KEY `idx_ip_created` (`ip`,`created_at`),
  KEY `idx_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='记录表-商户操作记录';

CREATE TABLE IF NOT EXISTS `t_merchant` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '商户号(如 M+8位数字)',
  `merchant_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '商户名称',
  `merchant_type` tinyint(4) NOT NULL DEFAULT '2' COMMENT '主体类型(1:代理; 2:商户; 3:介绍人)',
  `business_type` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '商户行业/业务类型(GAME/LOAN/LIVE/VIDEO/ECOMMERCE/TEST, 用于编号前缀与费用规则)',
  `country_code` char(2) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '所属国家/地区码(ISO 3166-1 alpha-2, 如 SG/US)',
  `timezone` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'UTC' COMMENT '商户展示时区(IANA, 如 UTC/Asia/Singapore)',
  `locale` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'en-US' COMMENT '默认语言(BCP 47, 如 en-US/zh-CN)',
  `email` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '联系邮箱',
  `phone_code` varchar(8) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '国际电话区号(如 +1/+65)',
  `phone` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '手机号',
  `agent_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '上级代理ID(0表示无上级)',
  `agent_ids` varchar(1024) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '代理链(首尾逗号分隔上级ID, 如 ,1,5,12,)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:正常; 2:禁用/关闭; 3:冻结; 4:已注销; 5:风险观察; 6:限制交易)',
  `payin_enabled` tinyint(1) NOT NULL DEFAULT '1' COMMENT '代收功能总开关(0:关闭; 1:开启)',
  `payout_enabled` tinyint(1) NOT NULL DEFAULT '1' COMMENT '代付功能总开关(0:关闭; 1:开启)',
  `withdraw` tinyint(1) NOT NULL DEFAULT '1' COMMENT '是否允许提现(0:否; 1:是)',
  `risk_level` tinyint(4) unsigned NOT NULL DEFAULT '0' COMMENT '风险等级(0-99)',
  `enable_ip_whitelist` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否启用后台登录IP白名单(0:否; 1:是)',
  `ip_whitelist` text COLLATE utf8mb4_unicode_ci COMMENT '后台登录IP白名单(逗号或换行分隔, 支持CIDR)',
  `remark` varchar(1024) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `create_ip` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '创建IP',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_merchant_no` (`merchant_no`),
  KEY `idx_merchant_name` (`merchant_name`),
  KEY `idx_agent_id` (`agent_id`),
  KEY `idx_email` (`email`),
  KEY `idx_phone` (`phone`),
  KEY `idx_status_created` (`status`,`created_at`),
  KEY `idx_country_status` (`country_code`,`status`),
  KEY `idx_business_type` (`business_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户主体表';

CREATE TABLE IF NOT EXISTS `t_merchant_app` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID',
  `app_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '应用/站点编号(如 APP+随机串)',
  `app_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '应用/站点名称',
  `app_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '类型(1:Web独立站; 2:iOS; 3:Android; 4:API直连)',
  `domain` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '站点域名或包名',
  `mcc` char(4) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '站点行业MCC(为空时回退商户KYB的MCC)',
  `billing_descriptor` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '卡账单描述符(国际卡收单常用, 如 ACME*SHOP)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:正常; 2:禁用; 3:审核中)',
  `remark` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_app_no` (`app_no`),
  KEY `idx_merchant_status` (`merchant_id`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户应用/多站点表';

CREATE TABLE IF NOT EXISTS `t_merchant_batch_task` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '任务ID',
  `batch_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '批次唯一编号(幂等键, 防重复提交)',
  `biz_type` tinyint(4) NOT NULL COMMENT '业务类型(1:代收; 2:代付, 严禁混改)',
  `change_fields` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '本次勾选的修改字段(逗号分隔, 如rate,payment_method,settle_time)',
  `method_op_type` tinyint(4) NOT NULL DEFAULT '0' COMMENT '支付方式操作类型(0:不改; 1:增加; 2:移除; 3:替换)',
  `new_config_payload` text COLLATE utf8mb4_unicode_ci COMMENT '统一设置的新配置值(JSON)',
  `total_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '选中商户总数',
  `success_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '修改成功数',
  `failed_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '修改失败数',
  `skipped_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '跳过/排除数(如未开通所选业务)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:待审批; 2:执行中; 3:全部成功; 4:部分成功; 5:全部失败; 6:已驳回)',
  `reason` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '修改原因',
  `operator_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '操作人(运营ID)',
  `reviewer_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '审批人(运营ID)',
  `reviewed_at` datetime DEFAULT NULL COMMENT '审批时间(UTC)',
  `finished_at` datetime DEFAULT NULL COMMENT '执行完成时间(UTC)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_batch_no` (`batch_no`),
  KEY `idx_biz_status_created` (`biz_type`,`status`,`created_at`),
  KEY `idx_operator_created` (`operator_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户批量修改任务主表';

CREATE TABLE IF NOT EXISTS `t_merchant_batch_task_item` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `batch_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '所属批次编号',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID',
  `merchant_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '商户号(快照)',
  `merchant_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '商户名称(快照)',
  `before_config` text COLLATE utf8mb4_unicode_ci COMMENT '修改前原配置快照(JSON)',
  `after_config` text COLLATE utf8mb4_unicode_ci COMMENT '修改后配置快照(JSON)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '执行状态(1:待执行; 2:成功; 3:失败; 4:跳过)',
  `fail_reason` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '失败或跳过原因',
  `executed_at` datetime DEFAULT NULL COMMENT '执行时间(UTC)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_batch_merchant` (`batch_no`,`merchant_id`),
  KEY `idx_batch_status` (`batch_no`,`status`),
  KEY `idx_merchant_created` (`merchant_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户批量修改任务明细表';

CREATE TABLE IF NOT EXISTS `t_merchant_config_template` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '模板ID',
  `template_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '模板唯一编号',
  `template_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '模板名称',
  `description` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '模板用途说明',
  `version` int(11) unsigned NOT NULL DEFAULT '1' COMMENT '模板版本号(每次修改递增)',
  `config_payload` text COLLATE utf8mb4_unicode_ci COMMENT '商户模板配置内容(JSON: 商户类型/代收代付开关/默认费率/支付方式/结算周期时间时区/保证金规则/代理组别)',
  `used_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '已被引用次数(>0不允许物理删除)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:停用)',
  `created_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '创建人(运营ID)',
  `updated_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '最后修改人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_template_no` (`template_no`),
  UNIQUE KEY `uk_template_name` (`template_name`),
  KEY `idx_status_created` (`status`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户配置模板表';

CREATE TABLE IF NOT EXISTS `t_merchant_currency` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID',
  `currency` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '币种编码(ISO 4217如USD/EUR, 或扩展资产码)',
  `payin_enabled` tinyint(1) NOT NULL DEFAULT '1' COMMENT '该币种是否开通代收(0:关闭; 1:开通)',
  `payout_enabled` tinyint(1) NOT NULL DEFAULT '1' COMMENT '该币种是否开通代付(0:关闭; 1:开通)',
  `withdraw_enabled` tinyint(1) NOT NULL DEFAULT '1' COMMENT '该币种是否开通提现(0:关闭; 1:开通)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:禁用)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_merchant_currency` (`merchant_id`,`currency`),
  KEY `idx_currency` (`currency`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户-币种表';

CREATE TABLE IF NOT EXISTS `t_merchant_group` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '分组ID',
  `group_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '分组编码',
  `group_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '分组名称',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:禁用)',
  `remark` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_group_code` (`group_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户分组表';

CREATE TABLE IF NOT EXISTS `t_merchant_group_rel` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID',
  `group_id` bigint(20) unsigned NOT NULL COMMENT '分组ID',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_merchant_group` (`merchant_id`,`group_id`),
  KEY `idx_group_id` (`group_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户-分组关联表';

CREATE TABLE IF NOT EXISTS `t_merchant_kyb` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID',
  `legal_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '企业法定全称(Legal Entity Name)',
  `dba_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '对外经营简称(DBA / Trading Name)',
  `entity_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '主体类型(1:公司; 2:个体/独资; 3:合伙)',
  `reg_country` char(2) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '注册国家/地区(ISO 3166-1 alpha-2)',
  `reg_no` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '企业注册号/营业执照号',
  `tax_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '税号/VAT/EIN',
  `mcc` char(4) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '商户行业代码(4位MCC)',
  `website_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '主官网或App商店链接',
  `reg_address` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '注册地址',
  `contact_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '法人/主联系人姓名',
  `contact_email` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '合规联系邮箱',
  `ubo_info` text COLLATE utf8mb4_unicode_ci COMMENT '受益所有人UBO信息(JSON, 脱敏/加密存储)',
  `documents` text COLLATE utf8mb4_unicode_ci COMMENT '资质证照文件索引(JSON, 存对象存储Key)',
  `kyb_status` tinyint(4) NOT NULL DEFAULT '0' COMMENT 'KYB状态(0:未提交; 1:审核中; 2:已通过; 3:已驳回; 4:待复审)',
  `reject_reason` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '驳回原因',
  `reviewed_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '审核人(运营后台ID)',
  `reviewed_at` datetime DEFAULT NULL COMMENT '审核时间(UTC)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_merchant_id` (`merchant_id`),
  KEY `idx_kyb_status` (`kyb_status`),
  KEY `idx_reg_country_mcc` (`reg_country`,`mcc`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户KYB资质信息表';

CREATE TABLE IF NOT EXISTS `t_merchant_referrer` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '被介绍商户ID(t_merchant.id)',
  `referrer_id` bigint(20) unsigned NOT NULL COMMENT '介绍人主体ID(t_merchant.id, merchant_type=3或1)',
  `coop_mode` tinyint(4) NOT NULL DEFAULT '2' COMMENT '默认合作模式参考(1:底价差价; 2:交易额固定比例+固定金额; 实际计佣以trade_ledger规则为准)',
  `effective_at` datetime DEFAULT NULL COMMENT '绑定生效时间(UTC, NULL立即生效)',
  `expire_at` datetime DEFAULT NULL COMMENT '绑定失效时间(UTC, NULL永久有效, 到期后新订单不再计佣)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:生效; 2:停用)',
  `deleted_ts` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '软删除时间戳(0未删, 支持解绑后重绑)',
  `remark` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '合作说明/备注',
  `operator_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '绑定/修改运营ID',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_merchant_referrer_del` (`merchant_id`,`referrer_id`,`deleted_ts`),
  KEY `idx_referrer_status` (`referrer_id`,`status`),
  KEY `idx_merchant_status` (`merchant_id`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户与介绍人绑定关系表';

CREATE TABLE IF NOT EXISTS `t_merchant_status_log` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '记录ID',
  `target_type` tinyint(4) NOT NULL COMMENT '目标类型(1:商户 t_merchant; 2:商户用户 t_merchant_user)',
  `target_id` bigint(20) unsigned NOT NULL COMMENT '目标ID',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '所属商户ID',
  `field_name` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '变更字段(status/risk_level/withdraw等)',
  `before_value` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '变更前值',
  `after_value` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '变更后值',
  `trigger_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '触发来源(1:系统自动; 2:运营后台; 3:商户后台)',
  `operator_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '操作人ID(系统自动为0)',
  `reason` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '变更/冻结/解冻原因',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  PRIMARY KEY (`id`),
  KEY `idx_merchant_created` (`merchant_id`,`created_at`),
  KEY `idx_target` (`target_type`,`target_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户及账号状态变更审计表';

CREATE TABLE IF NOT EXISTS `t_merchant_user` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID',
  `user_name` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '用户名',
  `email` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '子账号邮箱',
  `role_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '角色ID',
  `is_master` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否商户主账号(0:否; 1:是)',
  `password` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '登录密码哈希',
  `funds_password` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '资金/交易密码哈希',
  `must_change_pwd` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否强制修改密码(0:否; 1:是)',
  `ga_enabled` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否启用谷歌验证器(0:未启用; 1:已启用)',
  `ga` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '谷歌验证器密钥(加密存储)',
  `pwd_failed` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '密码连续失败次数(达阈值自动冻结)',
  `funds_pwd_failed` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '资金密码连续失败次数(达阈值自动冻结)',
  `ga_failed` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '谷歌验证器连续失败次数(达阈值自动冻结)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:正常; 2:禁用; 3:冻结)',
  `frozen_reason` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '冻结原因(密码/资金密码/GA超限或人工冻结)',
  `remark` varchar(1024) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `locale` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '个人语言偏好(BCP 47, 为空时回退商户默认)',
  `timezone` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '个人时区偏好(IANA, 为空时回退商户默认)',
  `login_at` datetime DEFAULT NULL COMMENT '最后登录时间(UTC)',
  `login_ip` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '最后登录IP',
  `create_ip` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '创建IP',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_merchant_user` (`merchant_id`,`user_name`),
  KEY `idx_role_id` (`role_id`),
  KEY `idx_status` (`status`),
  KEY `idx_email` (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户-用户表';

CREATE TABLE IF NOT EXISTS `t_merchant_user_permission` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_user_id` bigint(20) unsigned NOT NULL COMMENT '商户用户ID',
  `permission_id` bigint(20) unsigned NOT NULL COMMENT '权限ID',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_permission` (`merchant_user_id`,`permission_id`),
  KEY `idx_permission_id` (`permission_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户-用户扩展权限表';

CREATE TABLE IF NOT EXISTS `t_outbox_event` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `event_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '全局唯一事件ID',
  `topic` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Kafka Topic',
  `event_key` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '分区路由Key(如merchant_id/batch_no)',
  `payload` text COLLATE utf8mb4_unicode_ci COMMENT '事件消息体(JSON)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:待投递; 2:已投递; 3:死信)',
  `retry_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '已重试次数',
  `next_retry_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '下次重试时间(UTC)',
  `last_error` text COLLATE utf8mb4_unicode_ci COMMENT '最近一次投递错误信息',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_event_id` (`event_id`),
  KEY `idx_status_retry` (`status`,`next_retry_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='本地消息表(Outbox)';

CREATE TABLE IF NOT EXISTS `t_permission` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '权限ID',
  `parent_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '父级权限ID(0表示顶级)',
  `code` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '权限唯一编码(如 payin:order:list, 与操作日志permission_code对应)',
  `name` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '默认名称(兜底展示)',
  `i18n_key` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '国际化翻译Key(如 menu.payin.orders)',
  `type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '类型(1:目录; 2:菜单; 3:按钮/操作; 4:接口)',
  `scope` tinyint(4) NOT NULL DEFAULT '1' COMMENT '适用主体范围(1:通用; 2:仅代理; 3:仅商户)',
  `method` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT 'HTTP请求方法(GET/POST/PUT/DELETE, 接口鉴权用)',
  `route` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '后端API路由(如 /api/v1/merchant/orders)',
  `path` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '前端路由路径(菜单用)',
  `icon` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '菜单图标',
  `sort` int(11) NOT NULL DEFAULT '0' COMMENT '排序值(越小越靠前)',
  `visible` tinyint(1) NOT NULL DEFAULT '1' COMMENT '前端是否可见(0:隐藏; 1:显示)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:禁用)',
  `remark` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_code` (`code`),
  KEY `idx_parent_sort` (`parent_id`,`sort`),
  KEY `idx_route_method` (`route`,`method`),
  KEY `idx_scope_status` (`scope`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户端权限字典表';

CREATE TABLE IF NOT EXISTS `t_role` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '角色ID(1000为系统内置root)',
  `owner_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '所属主体ID(商户ID或系统内置归属ID)',
  `name` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '角色名称',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:禁用)',
  `remark` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  `deleted_ts` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '软删除时间戳(秒, 0表示未删除)',
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE KEY `uk_owner_name_del` (`owner_id`,`name`,`deleted_ts`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='角色表';

CREATE TABLE IF NOT EXISTS `t_role_permission` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `role_id` bigint(20) unsigned NOT NULL COMMENT '角色ID',
  `permission_id` bigint(20) unsigned NOT NULL COMMENT '权限/菜单ID',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_role_permission` (`role_id`,`permission_id`),
  KEY `idx_permission_id` (`permission_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='角色-权限表';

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

-- ============================================================================
-- 初始化基线种子数据（幂等 INSERT IGNORE）
-- ============================================================================

-- 系统内置角色种子数据
INSERT IGNORE INTO `t_role` (`id`, `owner_id`, `name`, `status`, `remark`, `deleted_ts`)
VALUES (1000, 1000, 'root', 1, '系统内置最高权限', 0);
