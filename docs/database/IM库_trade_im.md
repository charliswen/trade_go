# `trade_im` 数据库设计文档

- **所属服务**：独立 IM 服务（IM Service — Telegram / Lark / Slack 机器人、告警推送与群交互指令）
- **兼容版本**：MySQL 5.7+ / 8.0（`InnoDB` / `utf8mb4_unicode_ci`）
- **完整 DDL（含 5 条基础核心告警/审批种子模板）**：[sql/trade_im.sql](../../sql/trade_im.sql)

---

## 1. 职责边界（从 `trade_notify` 独立拆出）

### 纳入本库
- **多平台 IM 机器人凭证与出口代理管理**：统一承载 Telegram、Lark（飞书）、Slack 及自定义 Webhook 机器人，Token/App Secret 经版本化 AES-256-GCM 加密存 `secret_ciphertext`，支持为 Telegram 配置独立出口代理，与商户 Webhook 流量彻底隔离。
- **运营告警群 & 商户专属服务群精细治理**：区分内部运营告警群（技术/风控/拒付/财务）、商户专属群、通道对接群；精细化控制群订阅场景与双向开关（查余额、查单、成功率播报、失败原因播报、代付二次确认审批、内充/预支指令）及群内授权白名单成员。
- **多语言模板与去重幂等推送**：按 `scene_code × im_platform × locale` 渲染消息或交互卡片，以 `idempotency_key` 防刷屏，并保存 `external_msg_id` 便于审批后原地更新卡片状态。
- **群内双向交互指令与审批回调审计**：`t_im_command_log` 按 `(im_platform, external_chat_id, external_msg_id)` 强幂等留痕每一条查单/查余额/代付审批/群内充指令。

### 不纳入本库（架构红线）
- ❌ **不承接商户 HTTP Webhook 通知与模拟回调**（归属 `trade_notify`）。
- ❌ **不直接修改账户余额或订单终态**：群内审批/内充/查单等业务指令必须校验白名单后通过内部 gRPC 委派给 `ledger` / `payout` / `payin` 执行。

---

## 2. 表清单（共 6 张）

| 分类 | 表名 | 说明 | 核心唯一键 / 关键索引 |
| :--- | :--- | :--- | :--- |
| **机器人与群** | `t_im_bot` | IM 机器人凭证表（Telegram/Lark/Slack，密钥加密存 `secret_ciphertext`，独立代理） | `UK(bot_code)`, `IDX(im_platform, status)` |
| **机器人与群** | `t_im_group` | 运营告警群与商户专属群配置表（订阅场景、查余额/查单/代付审批/内充开关、授权白名单） | `UK(group_code)`, `UK(im_platform, external_chat_id, bot_id)` |
| **模板与推送** | `t_im_template` | 多语言/多平台 IM 消息与卡片模板表（支持 `zh-CN`/`en-US`） | `UK(scene_code, im_platform, locale)` |
| **模板与推送** | `t_im_message_task` | IM 告警与交互消息投递记录（`idempotency_key` 防刷屏，`external_msg_id` 支持更新卡片） | `UK(msg_no)`, `UK(idempotency_key)`, `IDX(status, next_retry_at)` |
| **双向指令审计** | `t_im_command_log` | 群内双向指令与审批回调幂等审计日志（查余额/查单/代付确认/群内充） | `UK(cmd_no)`, `UK(im_platform, external_chat_id, external_msg_id)` |
| **跨库事件** | `t_outbox_event` | 本地消息表（Outbox，保障高敏配置变更审计与群审批事件可靠投递） | `UK(event_id)`, `IDX(status, next_retry_at)` |
