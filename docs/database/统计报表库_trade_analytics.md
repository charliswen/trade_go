# `trade_analytics` 数据库设计文档

- **所属模块**：统计聚合与报表导出层（Analytics / Reporting Layer）
- **兼容版本**：MySQL 5.7+ / 8.0（`InnoDB` / `utf8mb4_unicode_ci`）
- **完整 DDL**：[sql/trade_analytics.sql](../../sql/trade_analytics.sql)

---

## 1. 职责边界与核心原则

### 纳入本库
- **运营 5 维趋势看板数据**：小时级与日级多维预聚合（总趋势 / 上游渠道 / 付款方式 / 商户 / 商户×付款方式，支撑昨日 / 本月 / 近半年 / 近一年毫秒级对比）。
- **财务营收与全链路利润汇总**：固化 `final_profit = merchant_income - channel_cost - agent_comm + channel_rebate` 口径，严格**按原币种核算**并附日切汇率折算 USD 参考值。
- **代理商分润汇总**：按代理 × 下级商户 × 币种汇总跑量与应付分润。
- **商户 6 大资金池日终快照与试算平衡**：每日 UTC 切点落库期初余额、当日各项资金流入流出、期末 6 大资金池快照及 `is_balanced` / `diff_amount` 自动核验标记。
- **国际卡月度拒付率与退款转争议合规报表**：监控 Visa/MC `0.65% / 0.90% / 1.00%` 红线与未追回争议费。
- **事前风控评分分布与拦截效果日报** + **运营/商户异步大报表导出任务表**。

### 不纳入本库（边界红线）
- ❌ **绝不作为资金与交易真源**：任何账务变动与订单终态均以 `trade_ledger` / `trade_payin` / `trade_payout` 为准；本库所有统计表均按维度唯一键支持幂等重算与隔天补单回补。
- ❌ **不承接三方资金对账差错单**：`t_ledger_reconcile_batch` / `t_ledger_reconcile_diff` 属于财务真源，保留在 `trade_ledger`。
- ❌ **不在本库冗余全量原始订单**：导出逐笔原始明细时，本库仅存 `t_report_export_task` 任务记录，由导出 Worker 从对应业务只读从库（或后期 ClickHouse）流式拉取生成脱敏文件。

---

## 2. 表清单（共 7 张）

| 分类 | 表名 | 粒度 | 说明 | 核心唯一键 |
| :--- | :--- | :---: | :--- | :--- |
| **交易与趋势** | `t_stats_trade_hourly` | 小时 | 实时/昨日 5 维趋势、通道成功率、创建失败率、T1~T4 平均与 P95 耗时、熔断次数 | `UK(stat_hour, biz_type, merchant_id, channel_code, channel_account_id, method_code, country_code, currency)` |
| **交易与利润** | `t_stats_trade_daily` | 日 | 5 维长期趋势、平台/商户/通道/付款方式经营与利润宽表（含 USD 折算参考与重算版本） | `UK(stat_date, biz_type, merchant_id, channel_code, channel_account_id, method_code, country_code, currency)` |
| **代理分润** | `t_stats_agent_daily` | 日 | 代理商 × 下级商户 × 币种业绩与分润日报 | `UK(stat_date, agent_id, merchant_id, biz_type, currency)` |
| **资金快照** | `t_stats_merchant_balance_daily` | 日 | 商户/代理 6 大资金池日终余额快照、提现/内充/换汇汇总与日终试算平衡核验 | `UK(stat_date, merchant_id, owner_type, currency)` |
| **拒付合规** | `t_stats_dispute_monthly` | 月 | 商户 × MID × 卡组织月度拒付率、预拒付拦截率、退款转争议与红线标记 | `UK(stat_month, merchant_id, channel_account_id, card_brand, currency)` |
| **风控效果** | `t_stats_risk_daily` | 日 | 0–99 分 4 档分布、放行/3DS/复核/拦截数、第三方降级与影子规则命中统计 | `UK(stat_date, biz_type, merchant_id, country_code)` |
| **异步导出** | `t_report_export_task` | 任务 | 运营与商户大报表异步导出任务（过滤快照、脱敏状态、对象存储 Key、7 天过期清理） | `UK(export_no)` |

---

## 3. 关键工程与演进要点

1. **严格隔离商户可见字段**：商户 Portal 查询 `t_stats_trade_daily` 时，接口层**严禁返回** `channel_cost`、`channel_rebate`、`agent_comm`、`final_profit` 等平台内部利润字段。
2. **日终试算平衡告警**：每日凌晨切点任务生成 `t_stats_merchant_balance_daily` 后，自动校验 `期初总余额 + 当日净流入 - 当日净流出 == 期末总余额`；若 `is_balanced = 0` 或 `diff_amount != 0`，立即发告警至财务运营群排查。
3. **平滑演进 ClickHouse / Doris**：当单日订单进入百万级、需要任意自定义维度实时钻取时，可将明细流经 Binlog CDC 同步至 ClickHouse/Doris 并生成物化视图，上层 `admin_api` / `portal` 报表查询接口保持不变。
