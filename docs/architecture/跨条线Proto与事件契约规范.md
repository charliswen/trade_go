# trade_go 跨条线 Proto 与异步事件契约规范（v1 冻结版）

> **适用范围**：开发 A（交易履约与资金清算线：`gateway` / `payin` / `payout` / `ledger` / `webhook` / `notify`）与开发 B（商户生态、渠道路由与运营治理线：`merchant` / `portal` / `channel` / `ops` / `risk` / `analytics` / `im`）之间的 **4 组唯一交界面**。  
> **变更红线**：跨条线严禁直连对方数据库，严禁修改/复用已占用的 Proto Tag 与枚举值；所有扩展必须严格向后兼容（只增不删、新增字段允许零值降级）。

---

## 一、交界面 1：接入鉴权、商户档案与费率（`A → merchant_rpc`）

### 1.1 职责归属冻结（禁止重复建模）
| 能力域 | 权威 Owner | 说明 |
|---|---|---|
| 商户/代理/分组档案、KYB、开通币种、分币种业务开关、API 应用档案、`agent_chain`、介绍人绑定 | `merchant_rpc`（开发 B） | 通过 `VerifyMerchantAccess` / `ListReferrers` 暴露给 A 侧 |
| 分币种结算周期、滚动/定额保证金、提现费率与预支策略 | `ledger_rpc`（开发 A） | 统一由 `trade_ledger.t_account_policy` 托管 |
| 代收/代付独立 RSA/HMAC 密钥、IP 白名单、回调 URL | `payin_rpc` / `payout_rpc`（开发 A） | 统一由 `ResolvePayinAPIAuth` / `ResolvePayoutAPIAuth` 托管 |

### 1.2 核心冻结契约：`VerifyMerchantAccess`（`app/merchant/rpc/merchant.proto`）
- **请求字段**：
  - `merchant_id` / `merchant_no`（二选一必填）
  - `app_id` / `app_no`（二选一可选，非空时校验归属且启用）
  - `biz_type`：`0:仅主体状态` / `1:代收` / `2:代付` / `3:提现（新增，供 ledger_rpc 提现前校验）`
  - `currency`（可选，非空时校验 `t_merchant_currency` 启用态及分币种权限）
- **响应字段**：
  - `allowed`, `deny_reason`, `merchant`
  - `group_ids`（权威分组列表；调用方须直接覆盖本地缓存值，不可因空列表而保留旧值）
  - `agent_chain`（由近及远的上级代理 ID 链）
  - `mcc`（优先应用 MCC，空则回退取 KYB MCC，供路由与风控使用）
  - `billing_descriptor`（应用账单描述）
  - `resolved_app_id`, `kyb_status`, `currency_config`

---

## 二、交界面 2：智能路由、上游发单与回调解析（`A → channel_rpc`）

### 2.1 回调 URL 铁律（P0 安全红线）
- `payin_rpc` 与 `payout_rpc` 调用 `ChannelRpc.CreatePayin` / `ChannelRpc.CreatePayout` 时，**`notify_url` 必须留空 `""`**！
- 严禁把商户侧 `notify_url` 透传给上游通道；留空后由 `channel_rpc` 自动拼装平台匿名回调地址 `https://{callback_domain}/webhook/{callback_token}`（域名来自 `ops_rpc` 热更池）。

### 2.2 冻结字段约定（`app/channel/rpc/channel.proto`）
1. **`SelectRouteReq / RouteCandidate`**：
   - 调用方须完整传入 `app_id`、`mcc`、`card_bin`、`group_ids`、`agent_chain`（包括 `payout` 二次确认审批通过后的重新选路）。
   - `RouteCandidate` 返回 `channel_account_id`（字段 18）与 `checkout_domain`（字段 17）；`payin`/`payout` 调用 `EstimateChannelCost` 时必须传入 `channel_account_id` + `product_id`。
2. **`CreatePayinReq / CreatePayoutReq`**：
   - `CreatePayinReq` 新增 `force_3ds`、`exempt_3ds` 与付款人/账单描述扩展字段。
   - `CreatePayoutResp` 新增 `success_amount` / `failed_amount`（同步返回 `PARTIAL_SUCCESS` 时必填，用于精确拆账）。
3. **`QueryPayinResp` / `CreateRefundReq` / `CancelPayoutReq`**：
   - `QueryPayinResp` 新增 `paid_amount` / `currency`（用于查单识别少付/超付）。
   - `CreateRefundReq.minor_unit` 传 `0` 时由 `channel_rpc` 按 `t_currency` 自动解析（禁止写死 `2`，防止 JPY=0 / KWD=3 退款差 100 倍）。
   - `CancelPayoutReq` 必须传入 `currency`。
4. **`ParseCallbackResp` 与 `webhook` 分发**：
   - `ParseCallbackResp` 必须透传 `raw_code`、`std_code`、`fail_reason`、`error_category`、`is_final_fail`、`claim_url`、`unclaimed`。
   - `webhook` 按 `effectiveBiz` 严格路由：`1→PayinRpc`、`2→PayoutRpc`、`3→PayinRpc.HandleRefundCallback`、`4→Dispute（独立分支，严禁落入 Payin 回调）`。

---

## 三、交界面 3：事前风控与运行期预警（`A → risk_rpc`）

### 3.1 全仓统一枚举（已消除 `risk.proto` 与 `trade_payin.sql` 撞号）
- **`RiskDecision`（风控决策）**：
  - `0` = 未检 / 降级放行
  - `1` = `ALLOW`（放行）
  - `2` = `CHALLENGE_3DS`（强 3DS，透传 `CreatePayinReq.force_3ds=true`）
  - `3` = `MANUAL_REVIEW`（人工复核；代付自动进入 `t_payout_confirm`，`confirm_reason=3`）
  - `4` = `REJECT`（拦截拒单）
- **`AlertScene`（运行期预警场景，与 `trade_risk.t_alert_rule` 严格对齐）**：
  - `1`: 连续创建失败 · `2`: 上游拉单超时 · `3`: 订单卡单超时 · `4`: 拒付率红线 · `5`: 退款转争议 · `6`: 通道自动熔断 · `7`: 余额低水位 · `8`: 商户回调死信

### 3.2 调用顺序、PCI 脱敏与超时降级契约
- **SLA 预算**：`risk_rpc` 内部评估 ≤ 1000ms（三方服务 ≤ 800ms、0 重试）；调用端 gRPC 超时固定 `1500ms`（`NonBlock: true`）。
- **PCI / 隐私脱敏**：严禁跨服务传递明文银行卡号、收款账号、手机号或邮箱；统一使用小写去空格后的 `SHA-256` 十六进制哈希（`bank_account_hash` / `payee_name_hash` / `email_hash` / `phone_hash`）以及前 6~8 位 `card_bin`、`card_fingerprint`。
- **代收（`payin_rpc`）**：商户与产品校验通过后调用风控 → `REJECT(4)` 直接拒单并写 `trade.payin.risk_rejected`；`risk_rpc` 不可用默认 `RiskDegradeMode=fail_open`（可配置 `fail_closed`）。
- **代付（`payout_rpc`）**：**必须在 `LedgerRpc.FreezeForPayout` 之前调用风控** → `REJECT(4)` 不冻资直接拒单；`MANUAL_REVIEW(3)` 置 `requireConfirm=true, confirm_reason=3` 后再冻资建审批单；`risk_rpc` 不可用默认 `RiskDegradeMode=manual_confirm`（降级转人工二次确认，兼顾资金安全与可用性）。

---

## 四、交界面 4：Outbox / Redis Stream 异步事件总线（`A → analytics / im / risk`）

### 4.1 统一传输信封与命名规范（`pkg/outbox`）
- **统一 Stream 前缀**：全仓强制 **`trade:outbox:`**（`channel_job` 已同步从 `outbox:` 对齐为 `trade:outbox:`）。
- **统一 Redis Stream 信封字段**（由 `outbox.BuildStreamValues` 统一写入）：
  - `event_id`：**必填消费幂等键**（源自 `t_outbox_event.event_id`，消费端通过 `outbox.ConsumeIdempotent` 去重）
  - `topic`：标准事件主题（见下表及 `pkg/outbox/topics.go`）
  - `event_key`：同单保序键（`order_no` / `refund_no` / `withdraw_no` / `notify_no` / `account_no`）
  - `schema_version`：固定 `"v1"`
  - `source_service`：来源服务名（如 `payin_rpc` / `payout_rpc` / `ledger_rpc` / `notify_rpc` / `channel_job`）
  - `occurred_at`：事件发生时间（UTC RFC3339Nano）
  - `published_at`：中继投递时间（UTC RFC3339Nano）
  - `payload`：标准 JSON 业务载荷
- **标准消费组（Redis Stream `XGROUP`）**：
  - `cg:analytics`（报表聚合与运营总览）
  - `cg:im`（Telegram / Lark 运营告警与交互确认卡片）
  - `cg:risk`（滑窗预警统计、卡片画像与拒付自动拉黑）

### 4.2 冻结核心 Topic 与消费矩阵

| Stream Key (`trade:outbox:<topic>`) | 生产方 | 消费组 | 核心必填 Payload 字段 |
|---|---|---|---|
| `trade:outbox:trade.payin.succeeded`<br>`trade:outbox:trade.payin.failed` | `payin_rpc` | `cg:analytics`, `cg:risk` | `order_no, merchant_id, merchant_no, app_id, merchant_order_no, channel_code, account_code, channel_product_id, method_code, country_code, currency, amount, actual_paid_amount, merchant_fee, channel_cost_fee, agent_commission, channel_rebate, platform_profit, settle_amount, status, std_error_code, trace_id, occurred_at` |
| `trade:outbox:trade.payin.create_failed`<br>`trade:outbox:trade.payin.risk_rejected` | `payin_rpc` | `cg:analytics`, `cg:risk` | `fail_no/order_no, biz_type, merchant_id, merchant_no, merchant_order_no, channel_code, method_code, currency, amount, fail_stage, std_error_code, fail_reason, occurred_at` |
| `trade:outbox:trade.payin.refund_succeeded` | `payin_rpc` | `cg:analytics`, `cg:risk` | `refund_no, order_no, merchant_id, merchant_no, channel_code, account_code, method_code, country_code, currency, refund_amount, refund_fee, ledger_journal_no, pending_deduct_no, trace_id, occurred_at` |
| `trade:outbox:trade.payout.succeeded`<br>`trade:outbox:trade.payout.partial`<br>`trade:outbox:trade.payout.failed` | `payout_rpc` | `cg:analytics`, `cg:risk` | `order_no, merchant_id, merchant_no, app_id, merchant_order_no, channel_code, account_code, channel_product_id, method_code, country_code, currency, apply_amount, success_amount, failed_amount, merchant_fee, channel_cost_fee, agent_commission, channel_rebate, platform_profit, status, std_error_code, ledger_journal_no, pending_refund_amount, trace_id, occurred_at` |
| `trade:outbox:trade.payout.confirm_required` | `payout_rpc` | `cg:im` | `confirm_no, order_no, merchant_id, merchant_no, currency, apply_amount, confirm_reason, allowed_approvers, expire_at, payee_name, payee_account_masked, risk_score, risk_eval_no, trace_id, occurred_at` |
| `trade:outbox:trade.payout.create_failed`<br>`trade:outbox:trade.payout.risk_rejected` | `payout_rpc` | `cg:analytics`, `cg:risk` | `fail_no/order_no, biz_type, merchant_id, merchant_no, merchant_order_no, channel_code, method_code, currency, amount/apply_amount, std_error_code, fail_reason, occurred_at` |
| `trade:outbox:trade.ledger.balance_low`<br>`trade:outbox:trade.channel.balance_low`<br>`trade:outbox:trade.channel.circuit_changed` | `ledger_rpc`<br>`channel_job` | `cg:im`, `cg:risk` | 账号/通道编码、币种、可用余额与预警阈值 / 熔断状态变更明细 |
| `trade:outbox:trade.notify.webhook_dead_letter` | `notify_rpc` | `cg:im`, `cg:risk` | `notify_no, order_no, merchant_id, event_type, notify_url, last_http_status, last_error, retry_count, trace_id, occurred_at` |
| `trade:outbox:trade.ledger.*`（其余 15 个资金事件） | `ledger_rpc` | `cg:analytics` | `journal_no, merchant_id/owner_id, currency, amount` 及对应业务单号 |

---

## 五、开发 B 待对接清单（可零阻塞并行推进）
1. **`merchant_rpc`**：后续按原型为 `t_merchant_currency` 补齐分币种独立开关列，为 `t_merchant_app` 补齐 `allowed_currencies` 落库，填充 `MerchantInfo.currency_configs` 与 `MerchantGroupInfo` 扩展字段（Proto 已冻结）。
2. **`channel_rpc`**：补齐多 MID 独立回调 Token 或按 `order_no` 反查子商户凭据验签，并将 `CreatePayinReq.force_3ds` / `exempt_3ds` 下沉至卡通道适配器。
3. **`risk_rpc`**：按冻结的 `risk.proto` 实现 `EvaluateTransaction`（含名单/规则/频次/三方降级）、`ReportAlertSignal` 与 `cg:risk` Stream 消费者。
4. **`analytics_rpc` & `im_rpc`**：接入 `trade:outbox:*` 的 `cg:analytics` 与 `cg:im` Redis Stream 消费者，按 `event_id` 调用 `outbox.ConsumeIdempotent` 幂等落库与推送告警卡片。
