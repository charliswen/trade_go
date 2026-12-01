# `trade_payout` 数据库设计文档

- **所属服务**：代付服务（Payout Service）
- **兼容版本**：MySQL 5.7+ / 8.0（`InnoDB` / `utf8mb4_unicode_ci`）
- **完整基线 DDL（13 张表，已汇总前期演进）**：[sql/trade_payout.sql](../../sql/trade_payout.sql)
- **后续增量迁移目录**：`sql/migrations/`（基线定稿后的新增改表脚本统一放此处）

---

## 1. 职责边界

- **独立代付接入安全**：独立维护商户**代付公钥/鉴权凭证**、**代付 API IP 白名单**与**代付回调地址**，与代收和后台登录彻底隔离。
- **实战防盗刷与业务策略（`t_payout_merchant_policy` + `t_payout_confirm`）**：
  - 支持**外扣 / 内扣**两种扣款模式（`deduct_mode`）。
  - 支持**单笔超额 + 短时突发（Burst，如 5 秒超 N 笔自动持续挂起）二次确认**，配套首次/二次催办与超时自动取消，防止商户密钥泄露瞬间被清空余额。
  - 支持同收款账户防重间隔（`dup_check_interval_sec`）、可用余额使用比例上限（`balance_ratio_limit`）、以及**待领取链接代付模式（`unclaimed` + `draw_token`）**。
- **能力与收费解耦**：`t_payout_merchant_product` 管开通与单笔/日限额；`t_payout_fee_rule` 独立管代付成功/失败/部分成功退回收费，支持按行业/商户/渠道/阶梯/生效时间配置。
- **代付部分成功全链路**：`t_payout_order` 严禁改写原始申请金额 `apply_amount`，独立维护 `success_amount`、`failed_amount`、`refunded_amount`、`pending_refund_amount`；`t_payout_partial_refund` 按渠道 `support_partial_auto_refund` 决定「确认上游退回后自动退」或「生成待人工退款任务」，严格幂等防重复退款。
- **创建失败独立留痕**：`t_payout_create_fail` 按失败阶段与幂等键去重记录，不混入出款失败订单。

---

## 2. 表关系总览（ER 图）

```mermaid
erDiagram
    t_payout_batch ||--o{ t_payout_order : "1:N 批量代付订单"
    t_payout_order ||--o| t_payout_confirm : "1:1 大额/突发二次确认"
    t_payout_order ||--o{ t_payout_partial_refund : "1:N 部分成功退回任务"
```

---

## 3. 表清单（共 13 张）

| 分类 | 表名 | 说明 | 核心唯一键 / 关键索引 |
| :--- | :--- | :--- | :--- |
| **接入安全** | `t_payout_merchant_key` | 代付独立商户公钥/鉴权凭证（替换宽限期与历史留痕） | `UK(key_no)`, `IDX(merchant_id, app_id, env, status)` |
| **接入安全** | `t_payout_merchant_ip` | 代付独立 API IP 白名单（IPv4/IPv6/CIDR 去重） | `UK(merchant_id, app_id, ip_addr)` |
| **接入安全** | `t_payout_merchant_webhook` | 代付独立回调地址（启停、修改重置测试状态） | `UK(merchant_id, app_id)` |
| **策略与定价** | `t_payout_merchant_policy` | 商户代付策略（外扣/内扣、防重间隔、大额+突发二次确认、待领取开关） | `UK(merchant_id, app_id, currency)` |
| **策略与定价** | `t_payout_merchant_product` | 商户代付产品开通与单笔/日限额 | `UK(merchant_id, app_id, method_code, country_code, currency)` |
| **策略与定价** | `t_payout_fee_rule` | 独立代付收费规则（成功/失败/部分退回、支持阶梯与生效时间） | `UK(rule_code)`, `IDX(fee_scene, status, target_type, target_value, priority)` |
| **核心交易** | `t_payout_order` | 代付主订单表（支持部分成功、外扣/内扣、待领取链接、全利润链快照） | `UK(order_no)`, `UK(merchant_id, merchant_order_no)` |
| **核心交易** | `t_payout_order_log` | 代付订单状态变更轨迹表（下单/二次确认/出款/上游回调/定时或手动同步/部分退回/商户回调回写） | `IDX(order_no, created_at)`, `IDX(merchant_id, created_at)` |
| **核心交易** | `t_payout_confirm` | 大额与短时突发二次确认审批单（催办与超时自动取消） | `UK(confirm_no)`, `UK(order_no)` |
| **核心交易** | `t_payout_partial_refund` | 代付部分成功退回任务与记录（自动/人工、上游退回核实、幂等防重） | `UK(refund_no)`, `UK(idempotent_key)` |
| **核心交易** | `t_payout_batch` | 商户批量代付批次表 | `UK(batch_no)`, `IDX(merchant_id, status, created_at)` |
| **失败监控** | `t_payout_create_fail` | 代付订单创建失败记录（按失败阶段与幂等键去重） | `UK(fail_no)`, `UK(idempotent_key)` |
| **一致性支撑** | `t_outbox_event` | 本地消息表（Outbox） | `UK(event_id)`, `IDX(status, next_retry_at)` |

---

## 4. `go-zero` Model 生成示例

```bash
goctl model mysql ddl \
  --src ./sql/trade_payout.sql \
  --dir ./app/payout/model \
  --cache \
  --style go_zero
```
