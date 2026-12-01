# `trade_payin` 数据库设计文档

- **所属服务**：代收服务（Payin Service）
- **兼容版本**：MySQL 5.7+ / 8.0（`InnoDB` / `utf8mb4_unicode_ci`）
- **完整基线 DDL（14 张表，已汇总前期演进）**：[sql/trade_payin.sql](../../sql/trade_payin.sql)
- **后续增量迁移目录**：`sql/migrations/`（基线定稿后的新增改表脚本统一放此处）

---

## 1. 职责边界

- **独立代收接入安全**：独立维护商户**代收公钥/鉴权凭证**（支持多版本替换与历史留痕）、**代收 API IP 白名单**、**代收回调地址**（启停与连通性测试状态），与商户后台登录及代付接入彻底隔离。
- **能力与收费解耦**：`t_payin_merchant_product` 专注商户支付方式开通与单笔/日限额；`t_payin_fee_rule` 独立管理代收交易手续费、失败费、退款处理费、预拒付处理费、正式拒付处理费与 3DS 费，支持按「全局 / 商户行业类型 `business_type` / 商户分组 / 指定商户 / 指定应用 × 生效时间」精准匹配。
- **统一收单 + PCI 合规卡扩展**：`t_payin_order` 统一承载海外本地支付与国际信用卡交易；`t_payin_card_ext` 1:1 承载卡组织、合规卡片指纹、3DS 2.x 与预授权请款，**严禁落库明文 PAN/CVV**。
- **完整售后与拒付闭环**：严格拆分为「退款管理 (`t_payin_refund`)」「预拒付管理 (`t_payin_pre_dispute`)」「正式拒付管理 (`t_payin_dispute`)」三大模块，内置**退款转争议提醒**（`is_after_refund`）、**案件状态与商户扣款状态分离**、**防重复扣本金/重复计数**及统一操作时间轴（`t_payin_case_timeline`）。
- **创建失败独立留痕**：`t_payin_create_fail` 独立记录创建流程失败，按失败阶段归类、按幂等键去重，不与支付失败混表。

---

## 2. 表关系总览（ER 图）

```mermaid
erDiagram
    t_payin_order ||--o| t_payin_card_ext : "1:1 信用卡/3DS/预授权扩展"
    t_payin_order ||--o{ t_payin_refund : "1:N 退款单"
    t_payin_order ||--o{ t_payin_pre_dispute : "1:N 预拒付单"
    t_payin_order ||--o{ t_payin_dispute : "1:N 正式拒付单"
    t_payin_pre_dispute ||--o| t_payin_refund : "联动自动退款"
    t_payin_pre_dispute ||--o| t_payin_dispute : "转正式拒付关联"
    t_payin_refund ||--o{ t_payin_case_timeline : "操作时间轴"
    t_payin_pre_dispute ||--o{ t_payin_case_timeline : "操作时间轴"
    t_payin_dispute ||--o{ t_payin_case_timeline : "操作时间轴"
```

---

## 3. 表清单（共 14 张）

| 分类 | 表名 | 说明 | 核心唯一键 / 关键索引 |
| :--- | :--- | :--- | :--- |
| **接入安全** | `t_payin_merchant_key` | 代收独立商户公钥/鉴权凭证（支持替换宽限期与历史留痕） | `UK(key_no)`, `IDX(merchant_id, app_id, env, status)` |
| **接入安全** | `t_payin_merchant_ip` | 代收独立 API IP 白名单（IPv4/IPv6/CIDR 去重） | `UK(merchant_id, app_id, ip_addr)` |
| **接入安全** | `t_payin_merchant_webhook` | 代收独立回调地址（启停、改地址重置测试状态） | `UK(merchant_id, app_id)` |
| **能力与定价** | `t_payin_merchant_product` | 商户代收产品开通与单笔/日限额 | `UK(merchant_id, app_id, method_code, country_code, currency)` |
| **能力与定价** | `t_payin_fee_rule` | 独立代收及争议收费规则（支持按行业类型/商户/渠道/生效时间配置） | `UK(rule_code)`, `IDX(fee_scene, status, target_type, target_value, priority)` |
| **核心交易** | `t_payin_order` | 代收主订单表（本地支付 + 信用卡，含费率与成本快照） | `UK(order_no)`, `UK(merchant_id, merchant_order_no)` |
| **核心交易** | `t_payin_card_ext` | 国际信用卡扩展表（合规指纹/BIN+后4位/ARN/3DS 2.x/预授权请款） | `UK(order_no)`, `IDX(card_fingerprint)`, `IDX(arn)` |
| **核心交易** | `t_payin_order_log` | 代收订单状态变更轨迹表（下单/上游回调/定时或手动同步/关单/商户回调回写，同事务写入） | `IDX(order_no, created_at)`, `IDX(merchant_id, created_at)` |
| **失败监控** | `t_payin_create_fail` | 代收订单创建失败记录（按失败阶段归类，按幂等键去重） | `UK(fail_no)`, `UK(idempotent_key)` |
| **售后与拒付** | `t_payin_refund` | 退款管理表（3 类必选原因、累计可退校验、本金/处理费分列） | `UK(refund_no)`, `UK(idempotent_key)` |
| **售后与拒付** | `t_payin_pre_dispute` | 预拒付管理表（自动退款/人工处理，解决不计拒付率，转正式拒付关联） | `UK(pre_dispute_no)`, `UK(channel_code, upstream_event_id)` |
| **售后与拒付** | `t_payin_dispute` | 正式拒付管理表（Chargeback、举证截止、**退款转争议标识**、扣款状态分离） | `UK(dispute_no)`, `UK(channel_code, upstream_event_id)` |
| **售后与拒付** | `t_payin_case_timeline` | 退款/预拒付/正式拒付统一操作时间轴与审计记录 | `IDX(case_type, case_no, created_at)` |
| **一致性支撑** | `t_outbox_event` | 本地消息表（Outbox） | `UK(event_id)`, `IDX(status, next_retry_at)` |

---

## 4. 关键业务规则落地说明

1. **收费规则匹配优先级（`t_payin_fee_rule`）**：
   - 同 `fee_scene` 且在 `effective_at ~ expired_at` 有效期内，按维度从细到粗匹配：**指定应用 (`5`) > 指定商户 (`4`) > 商户分组 (`3`) > 商户业务类型 `business_type` (`2`) > 全局默认 (`1`)**，同级按 `priority` 升序命中；订单/拒付单落库必须写入 `fee_rule_snapshot`，后续调价不影响历史记录。
2. **退款转争议（`t_payin_dispute.is_after_refund = 1`）**：
   - 收到上游正式拒付通知后，按 `(channel_code, upstream_event_id)` 幂等去重；匹配原 `t_payin_order`（无法唯一匹配时 `match_status=2` 待人工匹配，严禁自动扣费）。
   - 若原单存在成功退款记录（`refunded_amount > 0`），自动标记 `is_after_refund = 1`、记录 `related_refund_no` 与 `refunded_amount_snapshot`，默认只补扣**拒付处理费**（`dispute_principal_deduct = 0` 避免重复扣本金），余额不足时通过 `trade_ledger.t_ledger_pending_deduct` 挂起待扣，并触发 `notify` 向后台及 Lark/Telegram 群告警。
3. **预拒付转正式拒付防重**：
   - 预拒付成功解决且未转正式拒付的案件（`t_payin_pre_dispute.status = 4`），不计入正式拒付率；若后续升级为正式拒付，双向关联 `converted_dispute_no` ↔ `source_pre_dispute_no`，按合同判断是否抵扣已收预拒付处理费。

---

## 5. `go-zero` Model 生成示例

```bash
goctl model mysql ddl \
  --src ./sql/trade_payin.sql \
  --dir ./app/payin/model \
  --cache \
  --style go_zero
```
