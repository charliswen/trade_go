# 管理后台商户列表概览

`GET /v1/merchants/overview` 一次返回当前页商户档案及其资金、产品和通道信息，以及不受筛选条件影响的全库统计。权限与 `GET /v1/merchants` 相同，由现有路由鉴权按 `MerchantView`、`FinanceView` 权限集处理。

## 查询参数

| 参数 | 含义与默认值 |
| --- | --- |
| `page`、`page_size` | 从第 1 页开始，默认每页 20 条，上限 200 条。 |
| `merchant_type` | 0 或省略时查商户和代理。1 为代理，2 为商户，3 为介绍人。 |
| `business_type`、`country_code` | 按行业、国家筛选。 |
| `status` | 0 或省略时不限。1 正常、2 禁用、3 冻结、4 注销、5 观察、6 限流。 |
| `agent_id`、`agent_path_id` | 按直属代理 ID、代理线子树筛选。可以叠加。 |
| `group_id` | 按所属商户组筛选。 |
| `direct_only` | `true` 或 `1` 表示仅查直属平台主体（`agent_id=0`）。与代理筛选叠加。 |
| `currency` | 按已开通的币种筛选列表，不裁剪单户的其他币种余额或能力。 |
| `keyword` | 模糊匹配商户号、名称或邮箱。 |
| `sort_field`、`sort_order` | 支持 `id`、`created_at`、`updated_at`、`risk_level`、`merchant_no` 和升序 `asc`、降序 `desc`。默认按 ID 降序。 |

旧端点 `GET /v1/merchants` 继续返回原列表结构，`direct_only` 和 `exclude_referrer` 均默认关闭。对旧端点传入 `exclude_referrer=true` 或 `1` 时，仅在 `merchant_type=0` 时排除介绍人。概览端点固定在 `merchant_type=0` 时排除介绍人。排除发生在数据库查询中，同时影响分页和 `total`。

## 响应契约

- `total` 是筛选后的总数，`items` 按分页顺序返回。每条记录的 `merchant` 沿用列表端点的 `MerchantInfo` JSON 字段，见下方 RPC 契约。概览中 `kyb_status` 固定输出，`currencies`、`currency_permissions` 和 `groups` 缺省时输出空数组。
- `merchant.currency_permissions` 返回开通币种的 `currency`、`payin_enabled`、`payout_enabled`、`withdraw_enabled`。概览显式输出三个布尔字段，包括 `false`。
- `balances` 按账务账户返回。普通商户使用账务主体类型 1，代理使用类型 2。`available`、`advance`、`rolling_reserve`、`fixed_reserve`、`pending`、`frozen` 分别为可用、已预支、滚动保证金、定额保证金、待结算、冻结余额。`reserve_total` 等于两种保证金之和。`status` 为账务账户状态。
- `currency_capabilities` 按档案开通币种的顺序去重，再追加余额中新出现的币种。有对应 `currency_permissions` 条目时，直接使用该条目的三个开关，不受总开关、启用产品或产品服务降级影响。
- 币种缺少权限条目时（例如仅出现在余额中，或商户服务未返回权限），沿用旧规则。提现取总开关。代收、代付各自要求总开关开启，有启用产品时还要求该币种有对应产品，无启用产品或服务降级时仅取总开关。
- `settle_cycle` 为 `D0`、`D1` 等自然日周期，或 `T+1`、`T+2` 等工作日周期，实时结算为 `T+0`。无策略时返回空字符串。策略还提供滚动保证金开关、比例、天数、上限及定额保证金目标。`rolling_reserve_rate` 是十进制比例，例如 `"0.05"` 表示 5%。
- `payin_product_count`、`payout_product_count` 仅统计启用产品。`exclusive_channel_count` 统计该主体 ID 下启用的指定商户策略（`target_type=1`），仅包含白名单指定池与锁定专属通道（`policy_type` 为 1 或 4）。
- `summary` 含全库商户和代理 KPI，以及同两类账务主体的 USD 可用、已预支及保证金汇总。不受当前页或币种筛选影响，也不做汇率折算。金额和比例使用十进制字符串，汇总至少保留两位小数且不舍入超出两位的有效精度。
- 概览聚合的数组为空时为 `[]`，计数和 ID 为 0 时仍输出数字。

### 降级行为

只有商户分页 RPC 失败会返回 HTTP 错误，错误映射与旧列表端点一致。其他来源失败时仍返回 HTTP 200。`degraded_sources` 为去重后按名称排序的字符串数组，正常时为空。

| 来源 | 降级响应 |
| --- | --- |
| `merchant_summary` | 全库商户指标、首个待审 ID 均返回 0，不用当前页数据冒充全库统计。 |
| `ledger` | USD 汇总失败时三项金额都是 `"0.00"`，且 `usd_pool_ready=false`。单户账户加载失败时该户余额为 `[]`。单个策略加载失败只清空该策略，不影响余额或已成功的 USD 汇总。 |
| `payin`、`payout` | 受影响记录的产品数为 0。未配置分币种权限的币种，其代收或代付能力回退到对应总开关。 |
| `channel` | 受影响记录的专属通道数为 0。 |

商户统计、USD 汇总和当前页扩展分别有 2 秒预算，可选 RPC 并发上限为 8。USD 以每类主体每页 200 条、最多 10 页扫描，单户按每页 50 条、最多 10 页扫描。未完整读取时标记降级，不返回部分分页汇总。`usd_pool_ready=true` 表示两个主体类型均完整读取，支持无账户时以零金额表示成功。

### JSON 示例

```json
{
  "total": 1,
  "items": [
    {
      "merchant": {
        "id": 1104,
        "merchant_no": "M1104",
        "merchant_name": "示例商户",
        "merchant_type": 2,
        "status": 1,
        "payin_enabled": true,
        "payout_enabled": true,
        "withdraw_enabled": true,
        "currencies": ["USD"],
        "currency_permissions": [
          {"currency": "USD", "payin_enabled": true, "payout_enabled": true, "withdraw_enabled": true}
        ],
        "groups": [],
        "kyb_status": 1
      },
      "balances": [
        {
          "currency": "USD",
          "available": "184250.800000",
          "advance": "15000.000000",
          "rolling_reserve": "10000.000000",
          "fixed_reserve": "4500.000000",
          "reserve_total": "14500.00",
          "pending": "12400.000000",
          "frozen": "3200.000000",
          "status": 1
        }
      ],
      "currency_capabilities": [
        {
          "currency": "USD",
          "payin_enabled": true,
          "payout_enabled": true,
          "withdraw_enabled": true,
          "settle_cycle": "T+2",
          "rolling_reserve_enabled": true,
          "rolling_reserve_rate": "0.05",
          "rolling_reserve_days": 90,
          "rolling_reserve_cap": "50000.00",
          "fixed_reserve_target": "4500.00"
        }
      ],
      "payin_product_count": 3,
      "payout_product_count": 1,
      "exclusive_channel_count": 2
    }
  ],
  "summary": {
    "total_count": 5,
    "merchant_count": 4,
    "agent_count": 1,
    "active_count": 3,
    "risk_count": 2,
    "observe_count": 1,
    "throttle_count": 0,
    "frozen_count": 1,
    "kyb_pending_count": 1,
    "kyb_rejected_count": 1,
    "first_pending_kyb_merchant_id": 1104,
    "usd_available_total": "256330.95",
    "usd_advance_total": "27000.00",
    "usd_reserve_total": "44200.00",
    "usd_pool_ready": true
  },
  "degraded_sources": []
}
```

## Merchant RPC 契约

`Merchant.ListMerchants` 保留原分页请求和响应，新增 `bool direct_only = 14` 和 `bool exclude_referrer = 15`。`MerchantInfo` 新增 `int32 kyb_status = 29`，批量从 KYB 表回填。0 表示未提交（含无记录），1 审核中，2 已通过，3 已驳回，4 待复审。完整档案字段和 Protobuf 类型见 [merchant.proto](../../app/merchant/rpc/merchant.proto)。

`MerchantInfo.currency_permissions`（字段 31）和 `GetMerchantResp.currency_permissions` 只返回启用币种，顺序与 `currencies` 一致。`MerchantInfo.currency_configs`（冻结字段 29）返回相同的真实业务开关并附带状态（1 启用，2 停用），包含已停用的币种。`MerchantInfo.kyb_status` 使用字段 30。`VerifyMerchantAccess` 指定 `currency` 时按该币种的实际开关判断，未指定时沿用商户总开关。

已有库需先在暂停商户配置写入时执行[增量迁移](../../sql/migrations/20261211_merchant_currency_permissions.sql)，让存量币种继承迁移时的商户总开关。

`POST /v1/merchants` 和 `PUT /v1/merchants/:id` 都接受可选的 `currency_permissions` 数组，字段同概览响应。币种编码去掉两端空白后转为大写，重复编码保留第一条。缺省开关视为关闭。

- 创建时，非空 `currency_permissions` 优先于 `currencies` 和请求中的总开关。仅传 `currencies` 时，新币种继承总开关。
- 编辑时，仅在 `update_currencies=true` 时同步币种。非空 `currency_permissions` 作为全量目标列表，未包含的已开通币种会被停用。未传或传空数组时，仍按 `currencies` 同步，只给新币种继承请求中的总开关，已有币种（含重新启用的币种）保留原权限。
- 使用非空 `currency_permissions` 同步时，对每项业务独立汇总，总开关在任一已开通币种开启对应业务时为真。仅更新总开关时不改写币种权限。

`Merchant.GetMerchantSummary` 接受空的 `GetMerchantSummaryReq`，返回 `GetMerchantSummaryResp`。仅统计 `merchant_type IN (1, 2)`，不接受筛选条件。

| 响应字段 | 类型 | 统计口径 |
| --- | --- | --- |
| `total_count` | int64 | 全部商户和代理 |
| `merchant_count` | int64 | 类型 2 |
| `agent_count` | int64 | 类型 1 |
| `active_count` | int64 | 状态 1 |
| `risk_count` | int64 | 状态 3、5、6 |
| `observe_count` | int64 | 状态 5 |
| `throttle_count` | int64 | 状态 6 |
| `frozen_count` | int64 | 状态 3 |
| `kyb_pending_count` | int64 | KYB 状态 1 |
| `kyb_rejected_count` | int64 | KYB 状态 3 |
| `first_pending_kyb_merchant_id` | uint64 | KYB 审核中最小的主体 ID，无记录为 0 |
