# `trade_notify` 数据库设计文档

- **所属服务**：商户异步通知服务（Notify Service — 正式 Webhook 与授权测试模拟回调）
- **兼容版本**：MySQL 5.7+ / 8.0（`InnoDB` / `utf8mb4_unicode_ci`）
- **完整基线 DDL（4 张表，IM 群机器人已独立拆出至 `trade_im`）**：[sql/trade_notify.sql](../../sql/trade_notify.sql)
- **后续增量迁移目录**：`sql/migrations/`（基线定稿后的新增改表脚本统一放此处）

---

## 1. 职责边界

### 纳入本库
- **商户正式 Webhook 通知引擎**：接收来自 `payin` / `payout` / `ledger` 的终态事件，执行标准化加签、HTTP 投递、指数退避重试、死信归集与运营/商户人工补发。
- **授权测试模拟回调**：支持运营或商户沙箱向已报备回调地址发送带 `X-Mock-Callback: true` 标识的模拟通知用于联调，独立落审计表，**与真实订单和账务完全物理/逻辑隔离**。

### 不纳入本库（架构红线）
- ❌ **不承接 Telegram / Lark 群机器人、群告警与群指令**（已独立至 `im` 服务 / `trade_im` 库，避免 IM 限流与代理影响商户回调吞吐）。
- ❌ **严禁反向写业务态**：任何 Webhook 投递、重试、人工补发或模拟回调，都**绝不允许**修改交易订单状态或操作账务余额。

---

## 2. 表清单（共 4 张）

| 分类 | 表名 | 说明 | 核心唯一键 / 关键索引 |
| :--- | :--- | :--- | :--- |
| **商户回调** | `t_notify_webhook_task` | 商户正式 Webhook 任务主表（幂等键防重复、阶梯重试、死信队列、人工补发计数） | `UK(notify_no)`, `UK(biz_type, order_no, event_type)`, `IDX(status, next_retry_at)` |
| **商户回调** | `t_notify_webhook_log` | 商户 Webhook 每次投递与补发明细日志（状态码、脱敏响应、耗时，高频表按月归档） | `IDX(task_id, attempt_no)`, `IDX(order_no, created_at)` |
| **模拟回调** | `t_notify_mock_log` | 授权测试模拟回调审计记录（仅允许命中商户已配/白名单 URL，严禁影响真实订单与资金） | `UK(mock_no)`, `IDX(merchant_id, created_at)` |
| **跨库事件** | `t_outbox_event` | 本地消息表（Outbox，保障高敏配置/模拟回调审计与死信告警推送至 `im` 服务） | `UK(event_id)`, `IDX(status, next_retry_at)` |

---

## 3. 关键设计要点

1. **正式回调幂等与指数退避**：`t_notify_webhook_task` 通过 `uk_biz_order_event (biz_type, order_no, event_type)` 保证同一订单同一事件只生成一条主任务；配合 Asynq 实现阶梯重试（如 `15s → 30s → 1m → 5m → 15m → 30m → 1h → 2h`），超过 `max_retry_count` 转入死信状态 `5` 并通过 Outbox 通知 `im` 服务发群告警。
2. **模拟回调防 SSRF 与防串单**：`t_notify_mock_log` 发起请求前必须校验 `target_url` 合法性（禁止访问内网 IP/元数据地址防 SSRF，且必须命中目标商户已配回调地址或测试白名单），并强制附加 `X-Mock-Callback: true` 响应头。
3. **公网出口隔离**：与 `channel`、`im` 一样，`notify` 具备独立公网出站能力，推送商户 Webhook 时强制走 SSRF 校验器，严禁泄露内网地址。
