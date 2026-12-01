# `trade_ledger` 数据库设计文档

- **所属服务**：账务与清结算服务（Ledger Service）
- **兼容版本**：MySQL 5.7+ / 8.0（`InnoDB` / `utf8mb4_unicode_ci`）
- **金额规范**：金额与余额统一 `DECIMAL(20, 6)`，汇率与比例统一 `DECIMAL(18, 8)`，时间统一 UTC `datetime`
- **完整基线 DDL（21 张表，已汇总前期演进）**：[sql/trade_ledger.sql](../../sql/trade_ledger.sql)
- **后续增量迁移目录**：`sql/migrations/`（基线定稿后的新增改表脚本统一放此处）

---

## 1. 职责边界

- **多币种托管账户管理**：商户、代理商及平台自有科目按币种分户，细分为 **6 大资金池**（可用、待结算、业务冻结、滚动保证金、人工定额保证金、已预支）。
- **强一致账务记账内核**：任何动账必须同事务生成「凭证（`t_ledger_journal`）+ 资金池分录（`t_ledger_entry`）+ 账户余额变更」，以 `(biz_type, biz_no, sub_seq)` 保证全局幂等。
- **专项台账驱动生命周期**：待结算 T+N 到期入账、代付/拒付冻结释放与扣减、滚动保证金到期释放（含上限控制）、人工定额保证金管理、预支发放与 FIFO 自动抵扣归还。
- **扩展清结算能力**：多币种换汇（FX）、多级代理商分润、双人复核人工调账、日终三方通道对账与差错跟踪、Outbox 本地消息可靠投递。

---

## 2. 表关系总览（ER 图）

```mermaid
erDiagram
    t_account ||--o| t_account_policy : "1:1 结算/保证金/预支策略"
    t_account ||--o{ t_ledger_entry : "1:N 资金池分录"
    t_ledger_journal ||--|{ t_ledger_entry : "1:N 记账凭证"
    t_account ||--o{ t_ledger_pending_item : "1:N 待结算台账"
    t_account ||--o{ t_ledger_freeze_record : "1:N 业务冻结台账"
    t_account ||--o{ t_ledger_reserve_record : "1:N 保证金台账(滚动+定额)"
    t_account ||--o{ t_ledger_advance_record : "1:N 预支台账"
    t_account ||--o{ t_ledger_fx_order : "换汇单"
    t_account ||--o{ t_ledger_adjust_order : "人工调账审批单"
    t_ledger_reconcile_batch ||--o{ t_ledger_reconcile_diff : "1:N 对账差错明细"
```

---

## 3. 表清单（共 21 张）

| 分类 | 表名 | 说明 | 核心唯一键 / 关键索引 |
| :--- | :--- | :--- | :--- |
| **账户与策略** | `t_account` | 多币种资金账户表（6 大资金池） | `UK(account_no)`, `UK(owner_type, owner_id, account_sub_type, currency)` |
| **账户与策略** | `t_account_policy` | 结算周期/时间/时区、滚动/定额保证金、预支额度策略（1:1） | `UK(account_id)` |
| **账户与策略** | `t_holiday_calendar` | 结算节假日日历表（支撑 T+N 工作日跳过周末及节假日） | `UK(country_code, calendar_date)` |
| **账务内核** | `t_ledger_journal` | 账务记账凭证主表（幂等核心） | `UK(journal_no)`, `UK(biz_type, biz_no, sub_seq)` |
| **账务内核** | `t_ledger_entry` | 资金池明细流水/分录表（含变动前后余额） | `UK(entry_no)`, `IDX(account_id, created_at)` |
| **专项台账** | `t_ledger_pending_item` | T+N / D+N 待结算在途台账 | `UK(biz_type, biz_no)`, `IDX(status, settle_at)` |
| **专项台账** | `t_ledger_freeze_record` | 代付/拒付/退款/风控冻结台账 | `UK(freeze_no)`, `IDX(freeze_type, biz_no)` |
| **专项台账** | `t_ledger_reserve_record` | 滚动保证金批次 + 人工定额保证金台账 | `UK(reserve_no)`, `IDX(reserve_type, status, release_at)` |
| **专项台账** | `t_ledger_advance_record` | 预支发放/透支与归还台账 | `UK(advance_no)`, `IDX(account_id, status, created_at)` |
| **专项台账** | `t_ledger_pending_deduct` | 余额不足待补扣队列（拒付本金/处理费/退款转争议补扣） | `UK(source_type, biz_no)`, `IDX(account_id, status, created_at)` |
| **财务申请单** | `t_ledger_withdraw_order` | 商户提现单（审核、汇率、钱包地址、转账凭证、首提测试） | `UK(withdraw_no)`, `IDX(merchant_id, status, created_at)` |
| **财务申请单** | `t_ledger_deposit_order` | 商户内充单（跨币种汇率、商户付款与平台到账双凭证、防重入） | `UK(deposit_no)`, `IDX(merchant_id, status, created_at)` |
| **清结算扩展** | `t_ledger_fx_order` | 多币种换汇单（含基准汇率/加点/点差收益） | `UK(fx_no)`, `IDX(merchant_id, created_at)` |
| **代理与介绍人返佣** | `t_ledger_commission_plan` | 定时返佣结算方案（周结/月结/日结、结算日/时区、宽限期、起付门槛、倒扣开关、入余额或财务打款） | `UK(plan_code)`, `UK(beneficiary_type, beneficiary_id, currency)` |
| **代理与介绍人返佣** | `t_ledger_commission_rule` | 按交易方式返佣费率规则（模式 1 底价差价 / 模式 2 交易额固定比例+固定金额） | `UK(rule_code)`, `IDX(beneficiary_type, beneficiary_id, merchant_id, biz_type, method_code, currency, status, priority)` |
| **代理与介绍人返佣** | `t_ledger_commission` | 逐笔返佣计提与退款/拒付倒扣台账（锁定归属 `statement_no`） | `UK(commission_no)`, `UK(beneficiary_type, agent_id, biz_type, biz_no, entry_type)` |
| **代理与介绍人返佣** | `t_ledger_commission_statement` | 周期返佣结算单（周/月幂等出单、上期滚存、起付门槛滚存、财务复核、入账/打款凭证） | `UK(statement_no)`, `UK(beneficiary_type, beneficiary_id, period_key, currency)` |
| **清结算扩展** | `t_ledger_adjust_order` | 人工调账审批单（差错调账/定额保证金/预支审批，双人复核） | `UK(adjust_no)`, `IDX(status, created_at)` |
| **三方对账** | `t_ledger_reconcile_batch` | 日终三方对账批次表 | `UK(channel_code, reconcile_date, biz_type, currency)` |
| **三方对账** | `t_ledger_reconcile_diff` | 对账差错明细表 | `UK(diff_no)`, `IDX(batch_no, handle_status)` |
| **一致性支撑** | `t_outbox_event` | 本地消息表（Outbox） | `UK(event_id)`, `IDX(status, next_retry_at)` |

---

## 4. 核心资金流转与账务规则

### 4.1 代收入账与资金分配优先级（建议顺序）
当一笔代收成功入账（或 T+N 待结算到期转可用）产生净入账金额 $M_{\text{net}} = A_{\text{order}} - F_{\text{merchant}}$ 时，建议在**单事务单凭证**内按如下顺序拆分入池：

1. **滚动保证金计提**（仅在开启 `rolling_reserve_enabled=1` 且为交易入账时执行）：
   - 无上限（`rolling_reserve_cap = 0`）：计提 $R = A_{\text{order}} \times r$。
   - 有上限（`rolling_reserve_cap > 0`）：计提 $R = \min(A_{\text{order}} \times r,\ \max(0,\ C_{\text{roll}} - B_{\text{roll}}))$。
   - 计提额入 `rolling_reserve_balance`，并写 `t_ledger_reserve_record`（`reserve_type=1`，设置 `release_at = UTC_NOW + rolling_reserve_days`）。
2. **人工定额保证金缺口补足**（仅在 `fixed_reserve_auto_fill=1` 且 `fixed_reserve_balance < fixed_reserve_target` 时执行）：
   - 补足额 $D = \min(\text{剩余净额},\ \text{fixed\_reserve\_target} - B_{\text{fixed}})$，入 `fixed_reserve_balance` 并写 `t_ledger_reserve_record`（`reserve_type=2, source_type=4`）。
3. **待结算 vs 直接可用**：
   - 若为 T+N / D+N 结算：剩余资金先进 `pending_balance`，写 `t_ledger_pending_item`（记录 `settle_at`）；到期结算转可用时执行第 4 步。
   - 若为 T+0 实时结算：直接进入第 4 步。
4. **预支自动冲抵归还**（若 `advance_auto_repay=1` 且 `advance_balance > 0`）：
   - 按 `t_ledger_advance_record` 创建时间 FIFO 优先冲抵未结清的 `advance_balance`，冲抵后余款最终计入 `available_balance`。

### 4.2 预支金额（Advance）的两种动用模式（本表结构均兼容）
- **模式一（人工预支发放，`advance_type=1`）**：运营审批通过调账单后，平台预支户向商户发放预支——同时增加商户 `available_balance` 与 `advance_balance`（校验 `advance_balance + amount <= advance_limit`），并生成 `t_ledger_advance_record`。
- **模式二（代付自动透支，`advance_type=2`）**：商户发起代付时若 `available_balance` 不足，但 `available_balance + (advance_limit - advance_balance) >= payout_total`，先扣尽 `available_balance`，差额计入 `advance_balance` 并生成 `t_ledger_advance_record`（冻结总额同步记入 `frozen_balance`）。

### 4.3 并发与防超扣规范
- 同账户动账在事务内对 `t_account` 行按 `id` 升序加 `SELECT ... FOR UPDATE` 锁（涉及双账户如换汇/转入平台户时按 `account_id` 从小到大加锁，彻底杜绝死锁）。
- 任何扣减操作附加条件校验（`available_balance >= ?` / `advance_balance + ? <= advance_limit`）并递增 `version`。

---

## 5. `go-zero` Model 生成示例

```bash
goctl model mysql ddl \
  --src ./sql/trade_ledger.sql \
  --dir ./app/ledger/model \
  --cache \
  --style go_zero
```
