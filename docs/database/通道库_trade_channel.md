# `trade_channel` 数据库设计文档

- **所属服务**：渠道网关与智能路由服务（Channel Service）
- **兼容版本**：MySQL 5.7+ / 8.0（`InnoDB` / `utf8mb4_unicode_ci`）
- **完整基线 DDL（22 张表，已汇总前期演进并含基础币种与支付方式种子数据）**：[sql/trade_channel.sql](../../sql/trade_channel.sql)
- **后续增量迁移目录**：`sql/migrations/`（基线定稿后的新增改表脚本统一放此处）

---

## 1. 职责边界

- **国际支付公共基础字典**：币种精度与 ISO 4217 数字码（`t_currency`）、平台标准支付方式（`t_payment_method`）、海外银行编码映射（`t_channel_bank`）、国际卡 BIN 字典（`t_card_bin`），通过 `channel-rpc` + Redis 缓存对外提供给 `payin`、`payout`、`ledger`、`risk`。
- **上游通道与 MID 分层治理**：区分「上游通道机构（`t_channel`）」与「具体收单账户/MID（`t_channel_account`）」，支持单通道多 MID、MCC 白名单防串码、日/月额度管控与密钥加密存储。
- **能力与成本矩阵 + 智能路由**：通过 `t_channel_product` 精确描述通道对「业务 × 支付方式 × 国家 × 币种」的支持范围与成本费率，结合 `t_route_rule` + `t_route_rule_target` 实现按商户/分组/MCC/BIN/金额的优先级、加权、低成本、高成功率路由与安全级联容灾。
- **错误码标准化与报文留痕**：通过 `t_channel_error_mapping` 明确区分「终态失败」与「状态未知需查单」，杜绝代付超时误退款；按代收/代付独立拆分为 `t_channel_payin_log` 与 `t_channel_payout_log`，保留脱敏后的上下游交互报文、回调 Header/来源 IP/验签状态与 T1~T4 耗时用于排错。

---

## 2. 表关系总览（ER 图）

```mermaid
erDiagram
    t_channel ||--o{ t_channel_account : "1:N 通道账户/MID"
    t_channel_account ||--o{ t_channel_product : "1:N 通道产品能力与成本"
    t_payment_method ||--o{ t_channel_product : "标准支付方式"
    t_currency ||--o{ t_channel_product : "交易币种"
    t_route_rule ||--o{ t_route_rule_target : "1:N 候选目标池"
    t_channel_product ||--o{ t_route_rule_target : "路由引用"
    t_channel ||--o{ t_channel_error_mapping : "错误码映射"
    t_channel ||--o{ t_channel_bank : "银行编码映射"
    t_channel ||--o{ t_channel_payin_log : "代收脱敏交互日志"
    t_channel ||--o{ t_channel_payout_log : "代付脱敏交互日志"
```

---

## 3. 表清单（共 22 张）

| 分类 | 表名 | 说明 | 核心唯一键 / 关键索引 |
| :--- | :--- | :--- | :--- |
| **基础字典** | `t_currency` | 币种元数据（ISO 4217 数字码、`minor_unit` 精度，含 18 种常用币种） | `UK(code)` |
| **基础字典** | `t_payment_method` | 平台标准支付方式字典（卡组 + 钱包 + 本地转账/QR，含 13 种种子） | `UK(method_code)` |
| **基础字典** | `t_channel_bank` | 平台标准银行字典（含银行缩写 `bank_short_name`）& 上游银行编码映射 | `UK(country_code, bank_code, channel_code)` |
| **基础字典** | `t_card_bin` | 国际卡 BIN 字典（6/8 位 BIN、卡组织、卡种、发卡国、商务卡标识） | `UK(bin)` |
| **通道档案** | `t_channel` | 上游通道定义（适配器名、异步回调/同步跳转/收银台域名、回调 IP 白名单、部分成功自动退回支持，默认关闭） | `UK(channel_code)` |
| **通道档案** | `t_channel_account` | 通道账户/MID 配置（加密凭据、MCC 白名单、独立出口代理、日/月额度与币种/时区、熔断状态） | `UK(account_code)` |
| **通道档案** | `t_channel_product` | 通道产品能力与限额表（支持同通道/MID 同支付方式配置多个不同限额档位与优先级，含固定面额、接入模式、3DS/预授权/退款能力） | `UK(product_code)`, `IDX(channel_account_id, biz_type, method_code, country_code, currency)` |
| **通道定价** | `t_channel_cost_rule` | 上游通道成本与返佣规则表（按费用场景/卡种/阶梯/生效时间独立配置，含成功/失败/退款/预拒付/拒付/3DS/返佣） | `UK(rule_code)`, `IDX(channel_product_id, fee_scene, status, priority)` |
| **通道运营** | `t_channel_balance` | 上游渠道余额监控表（可用/冻结/在途、预警阈值、查询失败保留旧余额） | `UK(channel_account_id, currency)` |
| **通道运营** | `t_channel_config_template` | 渠道配置模板表（含版本与引用保护，严禁含明文敏感凭证） | `UK(template_no)`, `UK(template_name)` |
| **通道运营** | `t_channel_domain_pool` | 通道域名池（回调/同步跳转/收银台/网关域名，按国家一键切换） | `UK(domain_name)`, `IDX(domain_type, country_code, status)` |
| **通道运营** | `t_channel_proxy_pool` | 通道网络出口代理池（HTTP/SOCKS5，认证加密，记录出口 IP） | `UK(proxy_name)` |
| **智能路由与切换** | `t_route_rule` | 路由匹配规则（商户/分组/App/支付方式/国家/币种/MCC/BIN/金额） | `UK(rule_code)`, `IDX(biz_type, status, target_type, target_id, priority)` |
| **智能路由与切换** | `t_route_rule_target` | 路由规则候选通道产品池（权重、级联顺序） | `UK(rule_id, channel_product_id)` |
| **智能路由与切换** | `t_channel_circuit_rule` | 自动熔断、降权切量与冷却半开恢复规则（成功率/连续失败/耗时） | `UK(rule_code)`, `IDX(biz_type, status, channel_code, channel_account_id)` |
| **智能路由与切换** | `t_merchant_channel_policy` | 多主体（商户/商户组/代理）专属通道产品策略表（支持精确绑定 `channel_product_id`、批量配置、按「商户 > 商户组 > 代理链」分级继承与覆盖） | `UK(target_type, target_id, app_id, biz_type, channel_product_id, channel_code, channel_account_id, method_code, currency)` |
| **智能路由与切换** | `t_channel_schedule` | 通道维护与分时段切量计划（每日/每周/一次性窗口、IANA 时区、停用/降权/仅窗口生效） | `UK(schedule_code)`, `IDX(scope_type, scope_id, status)` |
| **容错与监控** | `t_channel_error_mapping` | 上游错误码映射（区分明确终态失败 vs 未知需查单、是否可级联） | `UK(channel_code, biz_type, raw_code)` |
| **容错与监控** | `t_channel_payin_log` | 代收通道脱敏报文留痕 + 回调 IP/Header/验签状态 + 触发来源 + **T1~T4 耗时监控**（高频表，独立归档） | `IDX(order_no, created_at)`, `IDX(is_timeout, channel_code, created_at)` |
| **容错与监控** | `t_channel_payout_log` | 代付通道脱敏报文留痕 + 回调 IP/Header/验签状态 + 触发来源 + **T1~T4 耗时监控**（独立留存周期） | `IDX(order_no, created_at)`, `IDX(is_timeout, channel_code, created_at)` |
| **容错与监控** | `t_channel_audit_log` | 通道启停、限额变更、余额刷新、自动熔断与恢复审计日志表 | `IDX(channel_code, action, created_at)`, `IDX(target_type, target_id, created_at)` |
| **跨库事件** | `t_outbox_event` | 本地消息表（Outbox，保障熔断/回调与高敏审计零丢失） | `UK(event_id)`, `IDX(status, next_retry_at)` |

---

## 4. 关键设计要点

1. **为什么把 `t_channel` 与 `t_channel_account` 分离？**
   - 国际收单中，同一家收单行（如 Adyen/Checkout/Worldpay）常按不同行业 MCC、高低风险等级、不同结算币种或地区主体开立多个 MID；拆表后既能复用同一份 Go `adapter_code`，又能按 MID 独立控额度、独立轮换密钥、独立熔断。
2. **卡收单防串码与精准路由**
   - `t_channel_account.mcc_whitelist` + `t_route_rule.mcc` 保证高风险与普通行业严格路由到对应报备 MID，避免被卡组织罚款或封户。
   - `t_card_bin` 记录发卡行国家 `issuer_country` 与 `is_commercial`，用于 EU PSD2/3DS 决策、跨境费率估算及特定发卡国路由。
3. **代付防误退与级联安全**
   - `t_channel_error_mapping.is_final_fail` 明确标记哪些上游错误码属于**绝对失败**；网络超时、5xx 或未命中映射的错误一律按「状态未知」处理，交给查单与对账确认终态。
   - `enable_failover` + `allow_failover` 双重开关控制：代收遇到通道侧拒绝/系统异常时可自动切换备用通道提升成功率；代付仅在明确未受理类错误时才允许切换，杜绝重复打款。
4. **手动指定锁定通道最高优先级**
   - 当商户（或指定应用）在 `t_merchant_channel_policy` 配置了 `policy_type = 4`（手动指定锁定，`allow_failover = 0`）时，路由引擎直接锁定该通道/MID，跳过通用智能路由池并**严禁级联切换与自动切量**；若指定通道异常、超额或维护，直接返回失败，不静默切走流量。
5. **生命周期治理（`t_channel_payin_log` / `t_channel_payout_log`）**
   - 代收与代付独立分表，避免代收高频流量挤占代付查询索引，并可按业务配置不同归档周期（如代收热保留 30~90 天，代付保留 90~180 天）；严禁记录明文卡号（PAN）、CVV 与通道密钥，历史报文定期归档至对象存储或日志系统。

---

## 5. `go-zero` Model 生成示例

```bash
goctl model mysql ddl \
  --src ./sql/trade_channel.sql \
  --dir ./app/channel/model \
  --cache \
  --style go_zero
```
