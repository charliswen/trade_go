-- 在现有 trade_channel 库部署四维熔断 RPC 前执行一次。
ALTER TABLE `t_channel_circuit_rule`
  MODIFY COLUMN `biz_type` tinyint(4) NOT NULL COMMENT '业务类型(0:代收代付通用; 1:代收Payin; 2:代付Payout)',
  ADD COLUMN `timeout_threshold_ms` int(11) unsigned NOT NULL DEFAULT '0' COMMENT '单笔上游响应超时失败判定阈值ms(0不启用)' AFTER `max_avg_latency_ms`,
  ADD COLUMN `recover_rate` decimal(18,8) NOT NULL DEFAULT '0.00000000' COMMENT '半开探测自动恢复成功率下限(如0.80000000=80%, 0表示全部探测成功才恢复)' AFTER `timeout_threshold_ms`;
