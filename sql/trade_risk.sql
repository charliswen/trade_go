-- ============================================================================
-- trade_risk 基线建表脚本（11 张表）
-- 说明：风控与运营预警域数据库（事前评分策略、规则、黑白灰名单、卡指纹画像、告警与 Outbox）
-- 说明：已汇总所有历史增量迁移脚本，新环境直接导入本文件即可完成初始化。
-- ============================================================================

CREATE DATABASE IF NOT EXISTS `trade_risk` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `trade_risk`;
SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `t_outbox_event` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `event_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '全局唯一事件ID',
  `topic` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Kafka Topic',
  `event_key` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '分区路由Key(如alert_no/merchant_id)',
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

CREATE TABLE IF NOT EXISTS `t_risk_alert_event` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '事件ID',
  `alert_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '告警事件编号(如 AL+yyMMdd+序列)',
  `rule_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '命中的预警规则ID',
  `rule_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '命中的预警规则编码',
  `alert_scene` tinyint(4) NOT NULL COMMENT '预警场景(同t_risk_alert_rule.alert_scene)',
  `severity` tinyint(4) NOT NULL DEFAULT '2' COMMENT '告警级别(1:INFO; 2:WARN; 3:CRITICAL)',
  `biz_type` tinyint(4) NOT NULL DEFAULT '0' COMMENT '业务类型(0:全部; 1:代收; 2:代付)',
  `channel_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '涉及通道编码',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '涉及商户ID',
  `dedup_key` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '冷却期去重指纹(用于抑制重复告警)',
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '告警标题',
  `metric_snapshot` text COLLATE utf8mb4_unicode_ci COMMENT '触发时指标快照与样本单号(JSON)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '处警状态(1:触发中; 2:已确认处理中; 3:已解决/恢复; 4:已忽略)',
  `handler_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '处警人(运营ID)',
  `handle_remark` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '处警结论/备注',
  `handled_at` datetime DEFAULT NULL COMMENT '处警完成时间(UTC)',
  `triggered_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '触发时间(UTC)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_alert_no` (`alert_no`),
  KEY `idx_scene_status_triggered` (`alert_scene`,`status`,`triggered_at`),
  KEY `idx_dedup_triggered` (`dedup_key`,`triggered_at`),
  KEY `idx_merchant_triggered` (`merchant_id`,`triggered_at`),
  KEY `idx_channel_triggered` (`channel_code`,`triggered_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='运营预警事件与处警闭环表';

CREATE TABLE IF NOT EXISTS `t_risk_alert_rule` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '规则ID',
  `rule_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '预警规则唯一编码',
  `rule_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '预警规则名称',
  `alert_scene` tinyint(4) NOT NULL COMMENT '预警场景(1:连续创建失败; 2:上游拉单T1-T4超时; 3:订单卡单超时; 4:拒付率红线; 5:退款转争议; 6:通道自动熔断)',
  `biz_type` tinyint(4) NOT NULL DEFAULT '0' COMMENT '适用业务(0:全部; 1:代收; 2:代付)',
  `channel_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '限定通道编码(空表示全部通道)',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '限定商户ID(0表示全部商户)',
  `window_minutes` int(11) unsigned NOT NULL DEFAULT '5' COMMENT '统计时间窗口(分钟, 如5/10/30)',
  `min_requests` int(11) unsigned NOT NULL DEFAULT '10' COMMENT '最小样本请求量(防止低流量误报)',
  `threshold_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '触发次数/连续失败次数阈值(0不按次数)',
  `threshold_rate` decimal(18,8) NOT NULL DEFAULT '0.00000000' COMMENT '触发比率阈值(如失败率0.50 / 拒付率0.0090, 0不按比率)',
  `threshold_ms` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '耗时/卡单超时阈值(毫秒或由场景解释)',
  `severity` tinyint(4) NOT NULL DEFAULT '2' COMMENT '告警级别(1:INFO提示; 2:WARN警告; 3:CRITICAL严重)',
  `cooldown_seconds` int(11) unsigned NOT NULL DEFAULT '300' COMMENT '同维度静默冷却时长(秒, 防告警风暴)',
  `notify_group_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '目标通知群分组编码(对接trade_notify)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:停用)',
  `remark` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `created_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '创建人(运营ID)',
  `updated_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '修改人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_rule_code` (`rule_code`),
  KEY `idx_scene_biz_status` (`alert_scene`,`biz_type`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='运营监控预警规则表';

CREATE TABLE IF NOT EXISTS `t_risk_card_profile` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `card_fingerprint` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '合规卡唯一指纹(由上游Token或KMS密钥加盐HMAC生成, 不可逆)',
  `card_bin` varchar(8) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '卡BIN(前6或前8位)',
  `card_last4` char(4) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '卡号后4位',
  `card_brand` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '卡组织(VISA/MASTERCARD/AMEX/JCB等)',
  `issuer_country` char(2) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '发卡国ISO2',
  `total_tx_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '历史总尝试交易笔数',
  `success_tx_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '历史成功笔数',
  `fail_tx_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '历史失败笔数',
  `refund_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '历史退款笔数',
  `pre_dispute_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '历史预拒付(RDR/Ethoca)笔数',
  `dispute_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '历史正式拒付笔数',
  `refund_to_dispute_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '历史退款转争议笔数(高危指标)',
  `complaint_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '历史持卡人投诉笔数',
  `total_dispute_amount_usd` decimal(20,6) NOT NULL DEFAULT '0.000000' COMMENT '累计拒付折合USD金额',
  `risk_level` tinyint(4) NOT NULL DEFAULT '1' COMMENT '卡片风险等级(1:正常; 2:关注; 3:高危; 4:已拉黑)',
  `last_dispute_at` datetime DEFAULT NULL COMMENT '最近一次拒付时间(UTC)',
  `last_tx_at` datetime DEFAULT NULL COMMENT '最近一次交易时间(UTC)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_card_fingerprint` (`card_fingerprint`),
  KEY `idx_bin_last4` (`card_bin`,`card_last4`),
  KEY `idx_risk_level_updated` (`risk_level`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='PCI合规卡风险画像表(无明文PAN/CVV)';

CREATE TABLE IF NOT EXISTS `t_risk_eval_log` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '评估ID',
  `eval_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '风控评估流水号(如 RK+yyMMdd+序列)',
  `trace_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '全链路TraceID',
  `biz_type` tinyint(4) NOT NULL COMMENT '业务类型(1:代收; 2:代付)',
  `order_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '关联平台订单号',
  `merchant_order_no` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '商户订单号',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID',
  `method_code` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '支付方式',
  `country_code` char(2) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '交易国家码',
  `currency` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '交易币种',
  `amount` decimal(20,6) NOT NULL DEFAULT '0.000000' COMMENT '交易金额',
  `client_ip` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '终端IP',
  `device_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '设备指纹',
  `card_fingerprint` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '合规卡指纹(非卡为空)',
  `email_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '邮箱SHA256摘要(脱敏检索)',
  `internal_score` tinyint(4) unsigned NOT NULL DEFAULT '0' COMMENT '内部规则评分(0-99)',
  `third_party_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '调用的第三方风控服务商编码',
  `third_party_score` smallint(6) NOT NULL DEFAULT '-1' COMMENT '第三方返回评分(-1表示未调用或异常)',
  `is_degraded` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否触发第三方异常降级(0:否; 1:是)',
  `degrade_reason` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '降级原因(如timeout/http_5xx)',
  `final_score` tinyint(4) unsigned NOT NULL DEFAULT '0' COMMENT '最终综合评分(0-99)',
  `risk_level` tinyint(4) NOT NULL DEFAULT '1' COMMENT '风险等级(1:低0-40; 2:中41-60; 3:高61-80; 4:极高81-99)',
  `decision` tinyint(4) NOT NULL DEFAULT '1' COMMENT '最终决策(1:放行; 2:强制3DS; 3:人工复核; 4:拦截)',
  `hit_rules_json` text COLLATE utf8mb4_unicode_ci COMMENT '命中的规则与各因子明细(JSON, 含影子规则命中)',
  `cost_ms` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '风控评估总耗时(毫秒)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '评估时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_eval_no` (`eval_no`),
  KEY `idx_order_no` (`order_no`),
  KEY `idx_merchant_decision_created` (`merchant_id`,`decision`,`created_at`),
  KEY `idx_ip_created` (`client_ip`,`created_at`),
  KEY `idx_card_fp_created` (`card_fingerprint`,`created_at`),
  KEY `idx_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='事前风控评估流水表';

CREATE TABLE IF NOT EXISTS `t_risk_merchant_policy` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID(0表示平台全局默认策略)',
  `biz_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '业务类型(1:代收; 2:代付)',
  `risk_enabled` tinyint(1) NOT NULL DEFAULT '1' COMMENT '是否启用事前风控(0:关闭; 1:开启)',
  `third_party_enabled` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否启用第三方风控(0:否; 1:是)',
  `provider_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '指定第三方风控编码(空按全局默认)',
  `fallback_action_override` tinyint(4) NOT NULL DEFAULT '0' COMMENT '商户覆盖降级策略(0:沿用服务商默认; 1:放行; 2:拒绝; 3:人工复核; 4:仅内部评分)',
  `low_max_score` tinyint(4) unsigned NOT NULL DEFAULT '40' COMMENT '低风险上限分(默认0-40放行)',
  `medium_max_score` tinyint(4) unsigned NOT NULL DEFAULT '60' COMMENT '中风险上限分(默认41-60触发3DS/验证)',
  `high_max_score` tinyint(4) unsigned NOT NULL DEFAULT '80' COMMENT '高风险上限分(默认61-80强验证或人工复核, 81-99直接拦截)',
  `medium_action` tinyint(4) NOT NULL DEFAULT '2' COMMENT '中风险动作(1:放行; 2:强制3DS/Challenge; 3:人工复核; 4:拦截)',
  `high_action` tinyint(4) NOT NULL DEFAULT '3' COMMENT '高风险动作(1:放行; 2:强制3DS/Challenge; 3:人工复核; 4:拦截)',
  `critical_action` tinyint(4) NOT NULL DEFAULT '4' COMMENT '极高风险动作(默认4:直接拦截)',
  `auto_block_on_dispute` tinyint(1) NOT NULL DEFAULT '1' COMMENT '收到正式拒付是否自动拉黑卡指纹/设备/IP(0:否; 1:是)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:停用)',
  `remark` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `updated_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '最后修改人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_merchant_biz` (`merchant_id`,`biz_type`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商户级风控评分阈值与降级策略表';

CREATE TABLE IF NOT EXISTS `t_risk_name_list` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `list_type` tinyint(4) NOT NULL COMMENT '名单类型(1:黑名单拦截; 2:白名单放行; 3:灰名单观察加分)',
  `entity_type` tinyint(4) NOT NULL COMMENT '实体类型(1:IP/CIDR; 2:设备指纹; 3:邮箱/邮箱域; 4:卡指纹; 5:卡BIN; 6:代付收款账号; 7:代付收款人姓名; 8:代付证件/手机号; 9:商户终端会员ID; 10:国家/地区)',
  `entity_value` varchar(191) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '标准化后的实体值(如小写邮箱/卡指纹/去空格账号, 严禁存明文PAN)',
  `biz_type` tinyint(4) NOT NULL DEFAULT '0' COMMENT '适用业务(0:全部; 1:代收; 2:代付)',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '生效商户ID(0表示平台全局生效)',
  `score_delta` smallint(6) NOT NULL DEFAULT '0' COMMENT '灰名单命中加分值(黑/白名单一般为0)',
  `source_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '来源(1:运营人工; 2:拒付自动拉黑; 3:退款转争议拉黑; 4:风控规则自动; 5:第三方情报)',
  `source_ref_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '来源关联单号(如拒付单号/订单号)',
  `reason` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '入库原因',
  `expire_at` datetime DEFAULT NULL COMMENT '过期时间(UTC, NULL表示永久有效)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:生效; 2:已失效/移除)',
  `deleted_ts` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '软删除时间戳(0未删, 支持移除后重建)',
  `operator_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '操作人(运营ID, 系统为0)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_list_entity_scope_del` (`list_type`,`entity_type`,`entity_value`,`biz_type`,`merchant_id`,`deleted_ts`),
  KEY `idx_entity_lookup` (`entity_type`,`entity_value`,`status`),
  KEY `idx_merchant_status` (`merchant_id`,`status`,`expire_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='统一风控黑白灰名单表';

CREATE TABLE IF NOT EXISTS `t_risk_provider` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '服务商ID',
  `provider_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '服务商唯一编码(如 ipqs/maxmind/sift/forter)',
  `provider_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '服务商名称',
  `provider_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '服务类型(1:综合欺诈评分; 2:IP/代理情报; 3:设备指纹; 4:邮箱/身份核验)',
  `endpoint_url` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '接口地址',
  `config_ciphertext` text COLLATE utf8mb4_unicode_ci COMMENT '认证密钥与扩展配置密文(KMS/AES-GCM加密)',
  `timeout_ms` int(11) unsigned NOT NULL DEFAULT '800' COMMENT '单次调用超时时间(毫秒)',
  `retry_count` tinyint(4) unsigned NOT NULL DEFAULT '0' COMMENT '超时/网络错误重试次数(事前风控建议0~1)',
  `fallback_action` tinyint(4) NOT NULL DEFAULT '4' COMMENT '异常/超时降级策略(1:放行allow; 2:拒绝reject; 3:待人工复核pending; 4:仅依赖内部规则评分)',
  `score_weight` decimal(18,8) NOT NULL DEFAULT '0.50000000' COMMENT '综合评分中第三方分权重(0~1)',
  `priority` int(11) NOT NULL DEFAULT '100' COMMENT '优先级(越小越优先)',
  `status` tinyint(4) NOT NULL DEFAULT '2' COMMENT '状态(1:启用; 2:停用)',
  `remark` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `created_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '创建人(运营ID)',
  `updated_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '修改人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_provider_code` (`provider_code`),
  KEY `idx_status_priority` (`status`,`priority`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='第三方风控服务商配置与降级策略表';

CREATE TABLE IF NOT EXISTS `t_risk_rule` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '规则ID',
  `rule_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '规则唯一编码',
  `rule_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '规则名称',
  `biz_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '适用业务(0:通用; 1:代收; 2:代付)',
  `dimension` tinyint(4) NOT NULL COMMENT '风控维度(1:IP; 2:设备; 3:卡指纹/历史拒付; 4:邮箱/持卡人; 5:交易金额/地理; 6:代付收款人; 7:复合规则)',
  `scope_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '生效范围(1:全局; 2:商户分组; 3:指定商户)',
  `scope_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '范围目标ID(全局为0)',
  `method_code` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '适用支付方式(空表示全部)',
  `country_code` char(2) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '适用国家码(空表示全部)',
  `condition_expr` text COLLATE utf8mb4_unicode_ci COMMENT '规则条件表达式(JSON AST / DSL)',
  `score_delta` smallint(6) NOT NULL DEFAULT '0' COMMENT '命中加减分值(如+30/-10, 总分裁剪至0~99)',
  `action` tinyint(4) NOT NULL DEFAULT '0' COMMENT '直接决策动作(0:仅计分; 1:直接放行; 2:强制3DS; 3:人工复核; 4:直接拦截)',
  `shadow_mode` tinyint(1) NOT NULL DEFAULT '0' COMMENT '影子模式(0:正式生效; 1:仅打分留痕不拦单,用于灰度验证)',
  `priority` int(11) NOT NULL DEFAULT '100' COMMENT '执行优先级(越小越先执行)',
  `version` int(11) unsigned NOT NULL DEFAULT '1' COMMENT '当前规则版本号',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:停用)',
  `effective_at` datetime DEFAULT NULL COMMENT '生效时间(UTC, NULL立即生效)',
  `expire_at` datetime DEFAULT NULL COMMENT '失效时间(UTC, NULL永久)',
  `remark` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `created_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '创建人(运营ID)',
  `updated_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '最后修改人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_rule_code` (`rule_code`),
  KEY `idx_biz_status_scope` (`biz_type`,`status`,`scope_type`,`scope_id`,`priority`),
  KEY `idx_dimension_status` (`dimension`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='事前风控评分与决策规则表';

CREATE TABLE IF NOT EXISTS `t_risk_rule_version` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `rule_id` bigint(20) unsigned NOT NULL COMMENT '规则ID',
  `rule_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '规则编码',
  `version` int(11) unsigned NOT NULL COMMENT '版本号',
  `snapshot_json` text COLLATE utf8mb4_unicode_ci COMMENT '该版本完整规则配置快照(JSON)',
  `change_reason` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '变更原因',
  `operator_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '操作人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_rule_version` (`rule_id`,`version`),
  KEY `idx_rule_code_created` (`rule_code`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='风控规则历史版本快照表';

CREATE TABLE IF NOT EXISTS `t_risk_velocity_rule` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '规则ID',
  `rule_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '规则唯一编码',
  `rule_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '规则名称',
  `biz_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '业务类型(1:代收; 2:代付)',
  `rule_category` tinyint(4) NOT NULL DEFAULT '1' COMMENT '规则类别(1:频次/额度限流; 2:3DS/SCA触发与豁免策略)',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '适用商户ID(0表示全局)',
  `country_code` char(2) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '适用国家/发卡国(空表示全部, 如EU/GB)',
  `currency` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '适用币种(空表示全部)',
  `dimension_key` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '统计维度键(ip/device_id/card_fp/email/payout_account/merchant_member)',
  `window_seconds` int(11) unsigned NOT NULL DEFAULT '300' COMMENT '滑动窗口时长(秒)',
  `max_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '窗口内最大请求/交易笔数(0不限)',
  `max_fail_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '窗口内最大失败笔数(0不限)',
  `max_amount` decimal(20,6) NOT NULL DEFAULT '0.000000' COMMENT '窗口内累计最大金额(0不限)',
  `action` tinyint(4) NOT NULL DEFAULT '4' COMMENT '触发动作(1:加分继续; 2:强制3DS Challenge; 3:豁免3DS/TRA; 4:拦截; 5:人工复核)',
  `score_delta` smallint(6) NOT NULL DEFAULT '0' COMMENT '动作=1时的加分值',
  `priority` int(11) NOT NULL DEFAULT '100' COMMENT '优先级(越小越先)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:停用)',
  `remark` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `updated_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '修改人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_rule_code` (`rule_code`),
  KEY `idx_biz_cat_status` (`biz_type`,`rule_category`,`status`,`merchant_id`,`priority`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='频次限流与3DS/SCA策略规则表';

-- ============================================================================
-- 初始化基线种子数据（幂等 INSERT IGNORE）
-- ============================================================================

-- ----------------------------------------------------------------------------
-- 默认初始化基线数据（全局默认风控策略 + 核心运营预警基线规则）
-- ----------------------------------------------------------------------------
INSERT IGNORE INTO `t_risk_merchant_policy`
  (`merchant_id`, `biz_type`, `risk_enabled`, `third_party_enabled`, `low_max_score`, `medium_max_score`, `high_max_score`, `medium_action`, `high_action`, `critical_action`, `auto_block_on_dispute`, `status`, `remark`)
VALUES
  (0, 1, 1, 0, 40, 60, 80, 2, 3, 4, 1, 1, '平台代收默认事前风控策略(0-40放行/41-60强3DS/61-80复核/81-99拦截)'),
  (0, 2, 1, 0, 40, 60, 80, 1, 3, 4, 0, 1, '平台代付默认事前风控策略');

INSERT IGNORE INTO `t_risk_alert_rule`
  (`rule_code`, `rule_name`, `alert_scene`, `biz_type`, `window_minutes`, `min_requests`, `threshold_count`, `threshold_rate`, `threshold_ms`, `severity`, `cooldown_seconds`, `notify_group_code`, `status`, `remark`)
VALUES
  ('ALERT_PAYIN_CREATE_FAIL_5M',  '代收5分钟连续创建失败预警',     1, 1, 5,  10, 5, 0.50000000, 0,     3, 300, 'OPS_TECH_ALERT',    1, '5分钟内样本>=10且连续失败>=5或失败率>=50%'),
  ('ALERT_PAYOUT_CREATE_FAIL_5M', '代付5分钟连续创建失败预警',     1, 2, 5,  5,  3, 0.50000000, 0,     3, 300, 'OPS_TECH_ALERT',    1, '5分钟内样本>=5且连续失败>=3或失败率>=50%'),
  ('ALERT_CHANNEL_LATENCY_P95',   '上游通道拉单T1-T4超时预警',     2, 0, 5,  10, 5, 0.30000000, 5000,  2, 300, 'OPS_TECH_ALERT',    1, '单次拉单超5000ms达阈值触发预警'),
  ('ALERT_DISPUTE_RATE_WARN',     '商户月度拒付率红线预警(0.9%)',  4, 1, 60, 50, 0, 0.00900000, 0,     3, 3600,'OPS_RISK_ALERT',    1, '逼近卡组织1%高危红线立即预警'),
  ('ALERT_REFUND_TO_DISPUTE',     '退款后转正式争议即时提醒',      5, 1, 1,  1,  1, 0.00000000, 0,     3, 60,  'OPS_DISPUTE_ALERT', 1, '任意一笔退款转争议即时触发提醒并跟进追扣');
