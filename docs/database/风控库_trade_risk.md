# `trade_risk` 数据库设计文档

- **所属服务**：风控引擎与运营监控预警服务（Risk Service）
- **兼容版本**：MySQL 5.7+ / 8.0（`InnoDB` / `utf8mb4_unicode_ci`）
- **完整 DDL（含默认策略与核心预警基线种子）**：[sql/trade_risk.sql](../../sql/trade_risk.sql)

---

## 1. 职责边界

### 纳入本库
- **代收/代付事前风控评分体系**：支持 0–99 分 4 档风险等级区间（默认 `0–40` 低、`41–60` 中、`61–80` 高、`81–99` 极高）、规则版本化与一键回滚、**影子模式（`shadow_mode`）灰度验证**。
- **第三方风控服务商接入与异常降级**：凭据密文存储、超时/重试控制、4 种降级动作（放行 / 拒绝 / 人工复核 / 仅依赖内部规则评分），支持商户级覆盖。
- **频次限流与 3DS/SCA 策略**：配合 Redis 滑动窗口实现 IP/设备/卡指纹/邮箱/代付收款人维度的笔数、失败次数、累计金额限流，及 EU PSD2 3DS Challenge / TRA 豁免决策。
- **统一黑白灰名单**：整合代收（IP/CIDR、设备指纹、邮箱/域、卡指纹、BIN、国家）与代付（收款账号、收款人姓名、证件/手机号、商户终端会员），支持有效期自动失效与软删除重建。
- **PCI 合规卡风险画像**：基于不可逆 `card_fingerprint` + `card_bin` + `card_last4` 聚合历史交易、退款、预拒付、正式拒付与**退款转争议**指标，**严禁存储明文 PAN / CVV**。
- **运营监控预警闭环**：覆盖连续创建失败、上游拉单 T1~T4 超时、订单卡单超时、拒付率红线、退款转争议即时提醒、通道自动熔断，支持最小样本量过滤与冷却期去重防风暴。

### 不纳入本库
- ❌ 不直接对外发 Lark / Telegram / 邮件通知（告警事件经 `t_outbox_event` → Kafka 交 `notify` 服务投递）。
- ❌ 不直接修改交易订单状态或账户余额。

---

## 2. 表清单（共 11 张）

| 分类 | 表名 | 说明 | 核心唯一键 / 关键索引 |
| :--- | :--- | :--- | :--- |
| **策略与三方** | `t_risk_provider` | 第三方风控服务商配置（加密凭据、超时、权重与异常降级动作） | `UK(provider_code)` |
| **策略与三方** | `t_risk_merchant_policy` | 商户级风控开关、0–99 分 4 档阈值区间、各档动作与降级覆盖 | `UK(merchant_id, biz_type)` |
| **规则引擎** | `t_risk_rule` | 事前风控评分与决策规则（维度、范围、加减分、动作、版本、影子模式） | `UK(rule_code)`, `IDX(biz_type, status, scope_type, scope_id, priority)` |
| **规则引擎** | `t_risk_rule_version` | 风控规则历史版本快照表（审计追溯与一键回滚） | `UK(rule_id, version)` |
| **规则引擎** | `t_risk_velocity_rule` | 频次/额度滑动窗口限流与 3DS/SCA 决策规则 | `UK(rule_code)`, `IDX(biz_type, rule_category, status, merchant_id, priority)` |
| **名单与画像** | `t_risk_name_list` | 统一黑白灰名单（覆盖 IP/设备/邮箱/卡指纹/代付收款人/商户会员，支持过期与软删重建） | `UK(list_type, entity_type, entity_value, biz_type, merchant_id, deleted_ts)` |
| **名单与画像** | `t_risk_card_profile` | PCI 合规卡风险画像（无明文 PAN/CVV，追踪历史拒付与退款转争议） | `UK(card_fingerprint)`, `IDX(card_bin, card_last4)` |
| **评估流水** | `t_risk_eval_log` | 事前风控评估流水（内部/三方/综合评分、降级标记、命中规则与影子命中，高频表按月归档） | `UK(eval_no)`, `IDX(order_no)`, `IDX(merchant_id, decision, created_at)` |
| **监控预警** | `t_risk_alert_rule` | 运营监控预警规则（连续失败/T1-T4 超时/卡单/拒付率红线/退款转争议，含最小样本与冷却期） | `UK(rule_code)`, `IDX(alert_scene, biz_type, status)` |
| **监控预警** | `t_risk_alert_event` | 告警事件与处警闭环表（触发快照、冷却去重指纹、确认/恢复/忽略流转） | `UK(alert_no)`, `IDX(alert_scene, status, triggered_at)` |
| **跨库事件** | `t_outbox_event` | 本地消息表（Outbox，推送告警至 `notify` 及高敏规则变更审计至 `platform_admin`） | `UK(event_id)`, `IDX(status, next_retry_at)` |

---

## 3. 关键设计要点

1. **第三方风控严控超时与降级**：事前风控位于同步下单主链路，第三方服务商默认超时 `800ms`、重试 `0` 次；若超时或 HTTP 5xx，按「商户覆盖降级策略 → 服务商默认降级策略」立即兜底（默认降级为仅依赖内部规则评分），绝不阻塞交易雪崩。
2. **拒付闭环反哺风控**：`payin` 收到正式拒付或退款转争议后通过 Kafka 通知 `risk`：自动累加 `t_risk_card_profile` 计数、更新卡片风险等级；若商户策略开启 `auto_block_on_dispute=1`，自动将卡指纹/设备/IP 写入 `t_risk_name_list` 黑名单并触发运营预警。
3. **防告警风暴机制**：`t_risk_alert_rule` 同时要求 `min_requests`（最小样本量，避免低流量偶发 1 笔失败误报）与 `cooldown_seconds`（冷却期，配合 `t_risk_alert_event.dedup_key` 在窗口内抑制重复推送）。
4. **高频表生命周期**：`t_risk_eval_log` 在线表建议保留近 90 天，历史按月归档或同步至 ClickHouse 供风控模型回溯分析。
