# 全仓 Kafka Topic、Outbox 事件信封与幂等消费规范

> 所有跨数据库的状态流转与异步动作均遵循 **Transactional Outbox 模式**：生产者在本库业务事务内调用 `pkg/outbox.InsertSessionTx` 写入本库 `t_outbox_event`，由 Relay Worker 投递至 Kafka；消费者强制基于 `event_id` 或业务单号实现幂等处理。

---

## 1. 标准事件信封（Event Envelope）

所有写入 `t_outbox_event.payload` 并发送至 Kafka 的消息均采用统一 JSON 信封，并通过 Kafka Header 透传 `X-Trace-Id`：

```json
{
  "event_id": "EV2612011234567800010001",
  "event_type": "PAYIN_SUCCEEDED",
  "schema_version": "v1",
  "producer": "payin-rpc",
  "trace_id": "4bf92f3577b34da6a3ce929d0e0e4736",
  "occurred_at": "2026-12-01T12:34:56.789Z",
  "data": {
    "order_no": "PI261201000001",
    "merchant_id": 10001,
    "currency": "USD",
    "amount": "100.000000",
    "merchant_fee": "3.500000"
  }
}
```

---

## 2. 全仓 Kafka Topic 清单

| Topic 名称 | 生产者 | Partition Key | 消费者 | 业务用途与消费幂等键 |
| :--- | :--- | :--- | :--- | :--- |
| **`trade.payin.succeeded`** | `payin` | `order_no` | `ledger`、`notify`、`analytics` | 代收成功 → 账务入账（幂等 `PAYIN_CREDIT:order_no:1`）+ 推商户回调（`1:order_no:PAYIN_SUCCESS`）+ 统计增量 |
| **`trade.payin.failed`** | `payin` | `order_no` | `notify`、`risk`、`analytics` | 代收终态失败 → 商户回调 + 失败统计/卡画像更新 |
| **`trade.payin.create_failed`** | `payin` | `channel_code` | `risk`、`analytics` | 代收创建失败 → 驱动 `risk` 连续创建失败预警窗口 |
| **`trade.payin.refund_succeeded`** | `payin` | `refund_no` | `ledger`、`notify`、`risk`、`analytics` | 退款成功 → 扣减退款冻结与手续费 + 返佣倒扣（若开启）+ 商户回调 + 卡画像更新 |
| **`trade.payin.dispute_changed`** | `payin` | `dispute_no` | `ledger`、`notify`、`risk`、`im`、`analytics` | 拒付立项/举证/胜败诉 → 冻结/追扣/待补扣 + 返佣倒扣 + 退款转争议即时群提醒 + 卡画像拉黑 |
| **`trade.payout.settled`** | `payout` | `order_no` | `notify`、`risk`、`analytics` | 代付终态（成功/部分成功/失败）→ 商户回调 + 统计增量（注：账务结算由 `payout` 同步或可靠调 `ledger` 完成） |
| **`trade.payout.confirm_required`** | `payout` | `order_no` | `im` | 大额/短时突发代付挂起 → 推送待审批卡片至运营/商户授权群 |
| **`trade.payout.create_failed`** | `payout` | `channel_code` | `risk`、`analytics` | 代付创建失败 → 驱动 `risk` 连续创建失败预警窗口 |
| **`trade.channel.callback_parsed`** | `channel` | `order_no` | `payin`、`payout` | 标准化上游回调事件（解耦通道协议与交易状态机） |
| **`trade.channel.telemetry`** | `channel` | `channel_code` | `risk`、`im`、`analytics` | T1~T4 耗时超时事件、自动熔断/恢复事件、渠道低余额事件 |
| **`trade.ledger.alert`** | `ledger` | `account_id` | `im`、`notify` | 商户余额低于 `warn_balance` 预警、提现审核状态通知、日终试算不平严重告警 |
| **`trade.risk.alert_triggered`** | `risk` | `alert_no` | `im` | 运营监控预警事件 → `im` 按 `notify_group_code` 渲染多语言模板推送群告警（幂等键 `alert_no`） |
| **`trade.notify.dead_letter`** | `notify` | `notify_no` | `im` | 商户 Webhook 超过最大重试次数进入死信 → 通知运营群介入 |
| **`trade.merchant.changed`** | `merchant` | `merchant_no` | `gateway`、`portal` | 商户状态冻结/解冻、总开关变更 → 刷新网关缓存与踢出冻结商户会话 |
| **`trade.platform.audit_outbox`** | 全部 8 服务 | `event_id` | 统一审计 Relay Worker | **高敏写操作零丢失审计通道**：调用 `platform_admin` `POST /internal/v1/operation-audits`（携带 `X-Idempotency-Key = event_id`） |

---

## 3. Outbox Relay 与消费重试铁律

1. **Outbox 捞取与防重投**：Relay Worker 按 `WHERE status = 1 AND next_retry_at <= NOW() ORDER BY id ASC LIMIT 100` 批量捞取；投递成功更新 `status = 2`；失败指数退避递增 `retry_count`（`5s → 15s → 1m → 5m → 15m`），超过 10 次置 `status = 3`（死信）并触发运维告警。
2. **消费端必须可重放**：Kafka 提供 At-Least-Once 语义，**所有消费者严禁假设一条消息只到达一次**；必须依靠目标表业务唯一键（如 `t_ledger_journal.uk_biz_seq`、`t_notify_webhook_task.uk_biz_order_event`、`t_im_message_task.uk_idempotency_key`）天然幂等。
3. **Outbox 定期清理**：已成功投递（`status = 2`）且超过 14 天的 `t_outbox_event` 记录由定期归档任务清理，保持表体积小巧。
