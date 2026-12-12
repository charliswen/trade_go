-- ============================================================================
-- trade_notify 基线建表脚本（6 张表）
-- 说明：商户通知域数据库（代收域/代付域分离的正式 Webhook 任务与投递明细、授权模拟回调审计与 Outbox）
-- 说明：代收域表（t_notify_payin_task / t_notify_payin_log）承接 1:代收、3:退款、4:预拒付、5:正式拒付；
--       代付域表（t_notify_payout_task / t_notify_payout_log）专用于 2:代付（提现无需异步回调通知），实现存储与重试调度彻底隔离。
-- ============================================================================

CREATE DATABASE IF NOT EXISTS `trade_notify` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `trade_notify`;
SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `t_notify_mock_log` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '记录ID',
  `mock_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '模拟回调唯一编号(如 MK+yyMMdd+序列)',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '目标商户ID',
  `biz_type` tinyint(4) NOT NULL COMMENT '模拟业务类型(1:代收; 2:代付; 3:退款; 4:拒付)',
  `mock_order_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '模拟/测试单号(仅作测试展示, 非真实入账依据)',
  `mock_status` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '模拟通知状态(如 SUCCESS/FAILED/PARTIAL_SUCCESS)',
  `target_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '目标回调地址(必须命中商户已配地址或授权测试白名单)',
  `payload_json` text COLLATE utf8mb4_unicode_ci COMMENT '发送的模拟回调报文体(JSON, 自动携带X-Mock-Callback标识)',
  `http_status` smallint(6) NOT NULL DEFAULT '0' COMMENT '目标返回HTTP状态码',
  `response_body` text COLLATE utf8mb4_unicode_ci COMMENT '目标返回内容摘要(截断脱敏)',
  `is_success` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否收到目标确认(0:否; 1:是)',
  `error_msg` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '错误信息',
  `cost_ms` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '请求耗时(毫秒)',
  `operator_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '发起运营ID(或商户测试用户ID)',
  `operator_source` tinyint(4) NOT NULL DEFAULT '1' COMMENT '发起来源(1:运营后台; 2:商户沙箱门户)',
  `client_ip` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '发起人IP',
  `reason` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '联调测试说明',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '发起时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_mock_no` (`mock_no`),
  KEY `idx_merchant_created` (`merchant_id`,`created_at`),
  KEY `idx_operator_created` (`operator_id`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='授权测试模拟回调审计记录表(隔离真实订单与资金)';

CREATE TABLE IF NOT EXISTS `t_notify_payin_log` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '日志ID',
  `task_id` bigint(20) unsigned NOT NULL COMMENT '关联t_notify_payin_task.id',
  `notify_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '通知任务编号',
  `order_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '关联平台业务单号',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '商户ID',
  `attempt_no` int(11) unsigned NOT NULL DEFAULT '1' COMMENT '第几次投递尝试',
  `trigger_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '触发方式(1:首次自动; 2:阶梯重试; 3:运营人工补发; 4:商户后台自助补发)',
  `operator_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '人工补发操作人ID(自动为0)',
  `request_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '实际请求URL',
  `request_headers` text COLLATE utf8mb4_unicode_ci COMMENT '脱敏请求头(JSON)',
  `http_status` smallint(6) NOT NULL DEFAULT '0' COMMENT 'HTTP响应码(网络失败为0)',
  `response_body` text COLLATE utf8mb4_unicode_ci COMMENT '商户返回内容摘要(截断脱敏)',
  `is_success` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否判定成功(0:否; 1:是, 如HTTP 200且返回SUCCESS/ok)',
  `error_msg` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '网络超时/连接错误信息',
  `cost_ms` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '请求耗时(毫秒)',
  `trace_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '本次投递TraceID',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '投递时间(UTC)',
  PRIMARY KEY (`id`),
  KEY `idx_task_attempt` (`task_id`,`attempt_no`),
  KEY `idx_notify_no` (`notify_no`),
  KEY `idx_order_created` (`order_no`,`created_at`),
  KEY `idx_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='代收域(代收/退款/预拒付/拒付)商户Webhook投递明细日志表';

CREATE TABLE IF NOT EXISTS `t_notify_payin_task` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '任务ID',
  `notify_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '通知任务唯一编号(如 NI+yyMMdd+序列)',
  `trace_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '全链路TraceID',
  `biz_type` tinyint(4) NOT NULL COMMENT '业务类型(1:代收; 3:退款; 4:预拒付; 5:正式拒付)',
  `event_type` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '事件类型(如 PAYIN_SUCCESS/REFUND_SUCCESS/PRE_DISPUTE_OPENED/DISPUTE_OPENED)',
  `order_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '平台业务单号',
  `merchant_order_no` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '商户业务单号',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID',
  `app_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '应用ID',
  `notify_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '目标回调URL(下单快照或商户回调配置)',
  `sign_type` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'RSA2' COMMENT '签名算法(RSA2/Ed25519/HMAC_SHA256)',
  `payload_json` text COLLATE utf8mb4_unicode_ci COMMENT '标准化通知报文体(JSON, 不含敏感明文密钥)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:待发送; 2:发送中; 3:投递成功; 4:等待重试; 5:死信失败; 6:已人工关闭)',
  `synced_delivery_status` tinyint(4) NOT NULL DEFAULT 0 COMMENT '已回写到原订单的通知任务终态',
  `next_status_sync_at` datetime DEFAULT NULL COMMENT '下次状态回写时间',
  `retry_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '自动已尝试次数',
  `max_retry_count` int(11) unsigned NOT NULL DEFAULT '8' COMMENT '最大自动重试次数',
  `manual_resend_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '人工补发次数',
  `next_retry_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '下次计划投递时间(UTC)',
  `last_http_status` smallint(6) NOT NULL DEFAULT '0' COMMENT '最近一次HTTP响应状态码',
  `last_response_body` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '最近一次商户响应摘要(截断脱敏)',
  `last_error` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '最近一次网络/校验错误',
  `succeeded_at` datetime DEFAULT NULL COMMENT '投递确认成功时间(UTC)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_notify_no` (`notify_no`),
  UNIQUE KEY `uk_biz_order_event` (`biz_type`,`order_no`,`event_type`),
  KEY `idx_delivery_status_sync` (`status`,`synced_delivery_status`,`id`),
  KEY `idx_status_retry` (`status`,`next_retry_at`),
  KEY `idx_merchant_biz_created` (`merchant_id`,`biz_type`,`created_at`),
  KEY `idx_order_no` (`order_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='代收域(代收/退款/预拒付/拒付)商户正式Webhook通知任务主表';

CREATE TABLE IF NOT EXISTS `t_notify_payout_log` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '日志ID',
  `task_id` bigint(20) unsigned NOT NULL COMMENT '关联t_notify_payout_task.id',
  `notify_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '通知任务编号',
  `order_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '关联平台业务单号',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '商户ID',
  `attempt_no` int(11) unsigned NOT NULL DEFAULT '1' COMMENT '第几次投递尝试',
  `trigger_type` tinyint(4) NOT NULL DEFAULT '1' COMMENT '触发方式(1:首次自动; 2:阶梯重试; 3:运营人工补发; 4:商户后台自助补发)',
  `operator_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '人工补发操作人ID(自动为0)',
  `request_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '实际请求URL',
  `request_headers` text COLLATE utf8mb4_unicode_ci COMMENT '脱敏请求头(JSON)',
  `http_status` smallint(6) NOT NULL DEFAULT '0' COMMENT 'HTTP响应码(网络失败为0)',
  `response_body` text COLLATE utf8mb4_unicode_ci COMMENT '商户返回内容摘要(截断脱敏)',
  `is_success` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否判定成功(0:否; 1:是, 如HTTP 200且返回SUCCESS/ok)',
  `error_msg` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '网络超时/连接错误信息',
  `cost_ms` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '请求耗时(毫秒)',
  `trace_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '本次投递TraceID',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '投递时间(UTC)',
  PRIMARY KEY (`id`),
  KEY `idx_task_attempt` (`task_id`,`attempt_no`),
  KEY `idx_notify_no` (`notify_no`),
  KEY `idx_order_created` (`order_no`,`created_at`),
  KEY `idx_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='代付域(代付)商户Webhook投递明细日志表';

CREATE TABLE IF NOT EXISTS `t_notify_payout_task` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '任务ID',
  `notify_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '通知任务唯一编号(如 NO+yyMMdd+序列)',
  `trace_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '全链路TraceID',
  `biz_type` tinyint(4) NOT NULL COMMENT '业务类型(2:代付)',
  `event_type` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '事件类型(如 PAYOUT_SUCCESS/PAYOUT_PARTIAL/PAYOUT_FAIL)',
  `order_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '平台业务单号',
  `merchant_order_no` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '商户业务单号',
  `merchant_id` bigint(20) unsigned NOT NULL COMMENT '商户ID',
  `app_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '应用ID',
  `notify_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '目标回调URL(下单快照或商户回调配置)',
  `sign_type` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'RSA2' COMMENT '签名算法(RSA2/Ed25519/HMAC_SHA256)',
  `payload_json` text COLLATE utf8mb4_unicode_ci COMMENT '标准化通知报文体(JSON, 不含敏感明文密钥)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:待发送; 2:发送中; 3:投递成功; 4:等待重试; 5:死信失败; 6:已人工关闭)',
  `synced_delivery_status` tinyint(4) NOT NULL DEFAULT 0 COMMENT '已回写到原订单的通知任务终态',
  `next_status_sync_at` datetime DEFAULT NULL COMMENT '下次状态回写时间',
  `retry_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '自动已尝试次数',
  `max_retry_count` int(11) unsigned NOT NULL DEFAULT '8' COMMENT '最大自动重试次数',
  `manual_resend_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '人工补发次数',
  `next_retry_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '下次计划投递时间(UTC)',
  `last_http_status` smallint(6) NOT NULL DEFAULT '0' COMMENT '最近一次HTTP响应状态码',
  `last_response_body` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '最近一次商户响应摘要(截断脱敏)',
  `last_error` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '最近一次网络/校验错误',
  `succeeded_at` datetime DEFAULT NULL COMMENT '投递确认成功时间(UTC)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_notify_no` (`notify_no`),
  UNIQUE KEY `uk_biz_order_event` (`biz_type`,`order_no`,`event_type`),
  KEY `idx_delivery_status_sync` (`status`,`synced_delivery_status`,`id`),
  KEY `idx_status_retry` (`status`,`next_retry_at`),
  KEY `idx_merchant_biz_created` (`merchant_id`,`biz_type`,`created_at`),
  KEY `idx_order_no` (`order_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='代付域(代付)商户正式Webhook通知任务主表';

CREATE TABLE IF NOT EXISTS `t_outbox_event` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `event_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '全局唯一事件ID',
  `topic` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Kafka Topic',
  `event_key` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '分区路由Key(如notify_no/mock_no)',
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
