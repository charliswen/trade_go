-- 升级时先暂停旧版 payout 实例接单和补派发，再部署新版。
-- 历史排队单保持 dispatch_ready=0，恢复时只查原通道，不重新出款。
USE trade_payout;
ALTER TABLE t_payout_order
  ADD COLUMN dispatch_ready TINYINT(1) NOT NULL DEFAULT 0 COMMENT '1:已冻结且确定未尝试派发; 0:其他或历史未知',
  ADD KEY idx_payout_recovery (status, dispatch_ready, updated_at),
  MODIFY COLUMN status TINYINT(4) NOT NULL DEFAULT 2 COMMENT '订单状态(1:待确认; 2:排队; 3:处理中; 4:成功; 5:部分成功; 6:失败; 7:已取消; 8:待领取; 9:待确认账务冻结)';
ALTER TABLE t_payout_confirm
  ADD COLUMN risk_score INT NOT NULL DEFAULT 0 COMMENT '触发复核时的风控评分',
  ADD COLUMN risk_eval_no VARCHAR(64) NOT NULL DEFAULT '' COMMENT '触发复核时的风控评估编号',
  MODIFY COLUMN status TINYINT(4) NOT NULL DEFAULT 1 COMMENT '状态(0:待资金冻结; 1:待确认; 2:已通过; 3:已拒绝; 4:已超时)';

USE trade_notify;
ALTER TABLE t_notify_payin_task
  ADD COLUMN synced_delivery_status TINYINT(4) NOT NULL DEFAULT 0 COMMENT '已回写到原订单的通知任务终态',
  ADD COLUMN next_status_sync_at DATETIME DEFAULT NULL COMMENT '下次状态回写时间',
  ADD KEY idx_delivery_status_sync (status, synced_delivery_status, id);
ALTER TABLE t_notify_payout_task
  ADD COLUMN synced_delivery_status TINYINT(4) NOT NULL DEFAULT 0 COMMENT '已回写到原订单的通知任务终态',
  ADD COLUMN next_status_sync_at DATETIME DEFAULT NULL COMMENT '下次状态回写时间',
  ADD KEY idx_delivery_status_sync (status, synced_delivery_status, id);
