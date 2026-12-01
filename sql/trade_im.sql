-- ============================================================================
-- trade_im 基线建表脚本（6 张表）
-- 说明：IM 群机器人域数据库（Telegram/Lark/Slack 机器人、群配置、模板、投递任务、双向指令与 Outbox）
-- 说明：已汇总所有历史增量迁移脚本，新环境直接导入本文件即可完成初始化。
-- ============================================================================

CREATE DATABASE IF NOT EXISTS `trade_im` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `trade_im`;
SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `t_im_bot` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '机器人ID',
  `bot_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '机器人唯一编码(如 TG_OPS_BOT / LARK_ALERT_BOT)',
  `bot_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '机器人名称',
  `im_platform` tinyint(4) NOT NULL COMMENT 'IM平台(1:Telegram; 2:Lark/飞书; 3:Slack; 4:自定义Webhook)',
  `bot_username` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '机器人用户名/AppID',
  `webhook_url` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '自定义群机器人Webhook地址(若有)',
  `secret_ciphertext` text COLLATE utf8mb4_unicode_ci COMMENT 'Bot Token / App Secret / 签名密钥密文(KMS/AES-GCM加密)',
  `proxy_url` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '可选出口代理地址(如Telegram专用代理)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:停用)',
  `remark` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `created_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '创建人(运营ID)',
  `updated_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '修改人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_bot_code` (`bot_code`),
  KEY `idx_platform_status` (`im_platform`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='IM机器人应用凭证表(Telegram/Lark)';

CREATE TABLE IF NOT EXISTS `t_im_command_log` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '记录ID',
  `cmd_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '指令流水号(如 IC+yyMMdd+序列)',
  `im_platform` tinyint(4) NOT NULL COMMENT 'IM平台(1:Telegram; 2:Lark; 3:Slack)',
  `group_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '关联t_im_group.id(未匹配群为0)',
  `external_chat_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'IM平台群ChatID',
  `external_msg_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'IM平台消息/事件唯一ID(幂等防重入)',
  `sender_user_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '发送人IM平台UserID',
  `sender_username` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '发送人IM用户名/昵称',
  `command_type` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '指令类型(BALANCE_QUERY/ORDER_QUERY/PAYOUT_APPROVE/PAYOUT_REJECT/DEPOSIT_REQ/ADVANCE_REQ/UNKNOWN)',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '关联商户ID',
  `biz_ref_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '关联业务单号(如PO.../DP.../AD...)',
  `raw_text` varchar(1024) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '指令脱敏原文',
  `exec_status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '执行结果(1:成功; 2:鉴权/开关拒绝; 3:参数错误; 4:下游执行失败; 5:重复忽略)',
  `reply_summary` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '回复摘要或失败原因',
  `trace_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '全链路TraceID',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '接收时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_cmd_no` (`cmd_no`),
  UNIQUE KEY `uk_platform_chat_msg` (`im_platform`,`external_chat_id`,`external_msg_id`),
  KEY `idx_group_created` (`group_id`,`created_at`),
  KEY `idx_merchant_cmd_created` (`merchant_id`,`command_type`,`created_at`),
  KEY `idx_biz_ref_no` (`biz_ref_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='IM群双向指令与审批回调审计日志表';

CREATE TABLE IF NOT EXISTS `t_im_group` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '群配置ID',
  `group_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '群分组编码(如 OPS_TECH_ALERT / OPS_RISK_ALERT / MCH_10001_TG)',
  `group_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '群名称',
  `group_type` tinyint(4) NOT NULL COMMENT '群类型(1:内部运营告警群; 2:商户专属服务群; 3:通道对接群)',
  `im_platform` tinyint(4) NOT NULL COMMENT 'IM平台(1:Telegram; 2:Lark/飞书; 3:Slack)',
  `bot_id` bigint(20) unsigned NOT NULL COMMENT '关联t_im_bot.id',
  `external_chat_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'IM平台群ChatID/OpenChatID',
  `merchant_id` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '绑定商户ID(内部运营群为0)',
  `channel_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '绑定通道编码(非通道群为空)',
  `locale` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'zh-CN' COMMENT '群消息默认语言(BCP 47, 如zh-CN/en-US)',
  `subscribed_scenes` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '订阅的告警/通知场景列表(逗号分隔, 如CREATE_FAIL,LATENCY,DISPUTE_RATE,BALANCE_LOW)',
  `enable_balance_query` tinyint(1) NOT NULL DEFAULT '0' COMMENT '商户群指令:允许查余额(0:关; 1:开)',
  `enable_order_query` tinyint(1) NOT NULL DEFAULT '0' COMMENT '商户群指令:允许查单(0:关; 1:开)',
  `enable_success_rate` tinyint(1) NOT NULL DEFAULT '0' COMMENT '商户群推送:成功率播报(0:关; 1:开)',
  `enable_fail_reason` tinyint(1) NOT NULL DEFAULT '0' COMMENT '商户群推送:失败原因播报(0:关; 1:开)',
  `enable_payout_confirm` tinyint(1) NOT NULL DEFAULT '0' COMMENT '允许群内审批代付二次确认(0:关; 1:开)',
  `enable_deposit_cmd` tinyint(1) NOT NULL DEFAULT '0' COMMENT '允许群内发起内充/预支指令(0:关; 1:开)',
  `authorized_users` text COLLATE utf8mb4_unicode_ci COMMENT '群内授权审批/指令白名单成员ID列表(JSON数组)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:停用)',
  `remark` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '备注',
  `updated_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '修改人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_group_code` (`group_code`),
  UNIQUE KEY `uk_platform_chat_bot` (`im_platform`,`external_chat_id`,`bot_id`),
  KEY `idx_merchant_type_status` (`merchant_id`,`group_type`,`status`),
  KEY `idx_type_status` (`group_type`,`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='运营告警群与商户专属IM群配置表';

CREATE TABLE IF NOT EXISTS `t_im_message_task` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '投递ID',
  `msg_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '消息唯一编号(如 IM+yyMMdd+序列)',
  `idempotency_key` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '幂等去重键(防止同一告警重复刷屏)',
  `scene_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '通知场景编码',
  `severity` tinyint(4) NOT NULL DEFAULT '1' COMMENT '级别(1:INFO; 2:WARN; 3:CRITICAL)',
  `group_id` bigint(20) unsigned NOT NULL COMMENT '目标群ID(t_im_group.id)',
  `im_platform` tinyint(4) NOT NULL COMMENT 'IM平台(1:Telegram; 2:Lark; 3:Slack)',
  `external_chat_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '目标群ChatID快照',
  `biz_ref_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '关联业务单号/告警单号(如AL.../PO.../CB...)',
  `title` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '渲染后标题',
  `content` text COLLATE utf8mb4_unicode_ci COMMENT '渲染后消息内容(脱敏)',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:待发送; 2:已发送; 3:等待重试; 4:发送失败; 5:被静默抑制)',
  `retry_count` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '已重试次数',
  `next_retry_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '下次重试时间(UTC)',
  `external_msg_id` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT 'IM平台返回的消息ID(便于审批后原地更新卡片)',
  `last_error` varchar(512) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '最近一次发送错误',
  `sent_at` datetime DEFAULT NULL COMMENT '发送成功时间(UTC)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_msg_no` (`msg_no`),
  UNIQUE KEY `uk_idempotency_key` (`idempotency_key`),
  KEY `idx_status_retry` (`status`,`next_retry_at`),
  KEY `idx_group_created` (`group_id`,`created_at`),
  KEY `idx_biz_ref_no` (`biz_ref_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='IM告警与交互消息投递记录表';

CREATE TABLE IF NOT EXISTS `t_im_template` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '模板ID',
  `scene_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '通知场景编码(如 ALERT_CREATE_FAIL/ALERT_REFUND_TO_DISPUTE/PAYOUT_DOUBLE_CONFIRM)',
  `im_platform` tinyint(4) NOT NULL DEFAULT '0' COMMENT '适用平台(0:通用文本; 1:Telegram Markdown; 2:Lark卡片JSON; 3:Slack Block)',
  `locale` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'zh-CN' COMMENT '语言区域(BCP 47)',
  `title_tpl` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '标题模板(Go text/template语法)',
  `body_tpl` text COLLATE utf8mb4_unicode_ci COMMENT '正文/卡片模板(Go text/template语法)',
  `version` int(11) unsigned NOT NULL DEFAULT '1' COMMENT '模板版本号',
  `status` tinyint(4) NOT NULL DEFAULT '1' COMMENT '状态(1:启用; 2:停用)',
  `updated_by` bigint(20) unsigned NOT NULL DEFAULT '0' COMMENT '修改人(运营ID)',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间(UTC)',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间(UTC)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_scene_platform_locale` (`scene_code`,`im_platform`,`locale`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='多语言IM消息与卡片模板表';

CREATE TABLE IF NOT EXISTS `t_outbox_event` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
  `event_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '全局唯一事件ID',
  `topic` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT 'Kafka Topic',
  `event_key` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '' COMMENT '分区路由Key(如msg_no/cmd_no)',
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

-- ============================================================================
-- 初始化基线种子数据（幂等 INSERT IGNORE）
-- ============================================================================

-- ----------------------------------------------------------------------------
-- 基础 IM 通知模板种子数据（核心告警与审批模板）
-- ----------------------------------------------------------------------------
INSERT IGNORE INTO `t_im_template`
  (`scene_code`, `im_platform`, `locale`, `title_tpl`, `body_tpl`, `version`, `status`)
VALUES
  ('ALERT_CREATE_FAIL',        0, 'zh-CN', '[严重] 通道连续创建失败预警 - {{.ChannelCode}}',  '业务:{{.BizType}} | 通道:{{.ChannelCode}} | 窗口:{{.WindowMinutes}}分钟 | 失败:{{.FailCount}}/{{.TotalCount}} | 告警单号:{{.AlertNo}}', 1, 1),
  ('ALERT_CHANNEL_LATENCY',    0, 'zh-CN', '[警告] 通道拉单T1-T4超时预警 - {{.ChannelCode}}', '通道:{{.ChannelCode}} | 超时阈值:{{.ThresholdMs}}ms | P95耗时:{{.P95Ms}}ms | 告警单号:{{.AlertNo}}', 1, 1),
  ('ALERT_REFUND_TO_DISPUTE',  0, 'zh-CN', '[严重] 退款后转正式争议提醒 - {{.OrderNo}}',      '商户:{{.MerchantNo}} | 订单:{{.OrderNo}} | 拒付单:{{.DisputeNo}} | 金额:{{.Amount}} {{.Currency}} | 请核查原退款并追扣争议费', 1, 1),
  ('ALERT_BALANCE_LOW',        0, 'zh-CN', '[警告] 账户余额低于预警阈值 - {{.TargetName}}',   '对象:{{.TargetName}} | 币种:{{.Currency}} | 当前可用:{{.Available}} | 预警阈值:{{.WarnThreshold}}', 1, 1),
  ('PAYOUT_DOUBLE_CONFIRM',    0, 'zh-CN', '[待确认] 大额/突发代付二次确认 - {{.OrderNo}}',   '商户:{{.MerchantNo}} | 代付单:{{.OrderNo}} | 金额:{{.Amount}} {{.Currency}} | 触发原因:{{.TriggerReason}} | 请在超时前审批', 1, 1);
