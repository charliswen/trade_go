# 通道熔断接口

监控与状态控制按 `biz_type + channel_account_id + method_code + currency` 聚合。同维度的金额档位共享滑窗、连败数和探活名额。 `channel_code` 用于校验账号归属。编码筛选不区分大小写，返回的通道编码、方式和币种为规范化大写。

| HTTP | 权限 | Channel RPC |
| --- | --- | --- |
| `GET /v1/channels/circuit-states` | `perm.ChannelView` | `ListCircuitStates(ListCircuitStatesReq) → ListCircuitStatesResp` |
| `POST /v1/channels/circuit-states`（兼容 `/transition`） | `perm.ChannelManage` | `SetCircuitState(SetCircuitStateReq) → SetCircuitStateResp` |
| `GET /v1/channels/circuit-config`（兼容 `GET .../global`） | `perm.ChannelView` | `GetGlobalCircuitConfig(GetGlobalCircuitConfigReq) → GetGlobalCircuitConfigResp` |
| `PUT /v1/channels/circuit-config`（兼容 `POST .../global`） | `perm.ChannelManage` | `SaveGlobalCircuitConfig(SaveGlobalCircuitConfigReq) → SaveGlobalCircuitConfigResp` |

以下示例是 Admin HTTP JSON。ID、计数与毫秒数为 JSON 整数。成功率和限额比例为十进制字符串。时间为 UTC RFC 3339。监控行中数值为零、布尔值为 false 或空时间的字段可能省略。顶层汇总和全局配置会保留零值。

## 实时监控

`GET /v1/channels/circuit-states?biz_type=1&currency=USD&state=HALF_OPEN&keyword=card`

也可使用 `channel_code`、`method_code` 筛选。每个产品分组优先使用精确四维状态，无活跃四维状态时回退到旧 MID 或通道级人工状态。响应保留旧版字段，如 `cooldown_remaining_sec` 和 `half_open_target`，以及页面使用的 `cooldown_left_sec` 和 `half_open_total`。

四个筛选均可省略。 `biz_type` 为 0 不限制、1 代收、2 代付。 `state` 为 `CLOSED`、`HALF_OPEN` 或 `OPEN`。 `keyword` 匹配通道编码或名称、适配器、账号编码或名称、上游 MID、支付方式或币种。汇总对应过滤后的行。

```json
{
  "items": [{
    "biz_type": 1,
    "channel_code": "CH_CARD",
    "channel_name": "银行卡通道",
    "adapter_code": "CARD_ADAPTER",
    "channel_account_id": 42,
    "account_code": "CARD_42",
    "account_name": "银行卡 MID",
    "mid": "MID-001",
    "account_status": 1,
    "method_code": "CARD",
    "currency": "USD",
    "product_count": 2,
    "state": "HALF_OPEN",
    "success_rate": "0.72",
    "sample_count": 25,
    "consec_fails": 0,
    "avg_latency_ms": 1230,
    "cooldown_left_sec": 0,
    "half_open_done": 2,
    "half_open_total": 5,
    "last_event": "半开探测 2/5 笔，成功 2 笔",
    "updated_at": "2026-12-11T03:00:00Z",
    "matched_rule_code": "CB_GLOBAL_DEFAULT",
    "matched_rule_name": "全局默认熔断器",
    "daily_used_pct": "62.5",
    "has_daily_limit": true
  }],
  "total_count": 1,
  "closed_count": 0,
  "half_open_count": 1,
  "open_count": 0,
  "weighted_success_rate": "0.72",
  "global_config": {
    "window_minutes": 5, "min_samples": 20, "min_success_rate": "0.75",
    "max_consec_failures": 8, "timeout_threshold_ms": 8000, "cooldown_seconds": 180,
    "half_open_probes": 5, "recover_rate": "0.80", "updated_at": ""
  }
}
```

成功率取值 0–1。无样本时成功率为 `"1"`，渲染可用 `sample_count` 判断是否展示实测值。 `daily_used_pct` 是百分数，可能超过 100。优先汇总本维度所有有日限额的产品，只有没有此类产品时才回退账号限额。无日限额时返回 `"-1"`，`has_daily_limit` 为 false。列表以配置过的非禁用产品为准。滑窗样本保留在处理 RPC 的副本内。自动与人工熔断的活动状态保存到 Redis，人工切换也通过 Pub/Sub 通知在线副本。

## 人工切换

`POST /v1/channels/circuit-states`，旧页面也可继续使用 `/transition`。

```json
{
  "biz_type": 1,
  "channel_code": "CH_CARD",
  "channel_account_id": 42,
  "method_code": "CARD",
  "currency": "USD",
  "target_state": "CLOSED",
  "recover_account_status": true,
  "reason": "上游恢复，人工解除熔断"
}
```

```json
{"previous_state": "HALF_OPEN", "current_state": "CLOSED"}
```

四维操作要求同时提供 `method_code` 和 `currency`，并指定 MID。旧调用可省略两项，按 MID 或仅 `channel_code` 切换状态，也可传 `cooldown_seconds` 和 `half_open_probes` 覆盖阈值。仅在切换到 `CLOSED` 且 `recover_account_status=true` 时尝试将降级账号从状态 2 恢复到 1，其他状态不改。 `reason` 可省略。 HTTP 从认证上下文获取操作人。 RPC 客户端通过 `operator_id` 传递操作人。审计动作依次为 `CIRCUIT_OPEN`、`CIRCUIT_HALF_OPEN`、`CIRCUIT_RECOVER`，包含四维标识与状态变化。

## 全局默认阈值

GET 响应为 `{"config": {...}}`。未保存时返回以下默认值，且 `updated_at` 为空字符串。

PUT（旧入口为 POST）接收平铺八项阈值，成功也返回 `{"config": {...}}`，其中含服务端写入的 `updated_at`。 RPC 保存请求为 `{"config": {...}, "operator_id": 123}`。

```json
{
  "window_minutes": 5,
  "min_samples": 20,
  "min_success_rate": "0.75",
  "max_consec_failures": 8,
  "timeout_threshold_ms": 8000,
  "cooldown_seconds": 180,
  "half_open_probes": 5,
  "recover_rate": "0.80"
}
```

成功率为 0–1，最多八位有效小数。 `timeout_threshold_ms=0` 禁用单笔超时判定。 `recover_rate=0` 或 `1` 要求全部半开探测成功。规则按方向 MID、方向通道、方向全局、通用全局的次序匹配。全局默认固定编码为 `CB_GLOBAL_DEFAULT`，只通过全局配置接口更新。

## 旧接口与部署

- `GET/POST /v1/channels/circuit-rules` 继续使用 `ListCircuitRules` 和 `UpsertCircuitRule`，新增 `timeout_threshold_ms`（整数）和 `recover_rate`（字符串）。旧调用不传时为 0，保持原行为。
- `POST /v1/channels/circuit-rules/reset` 继续使用 `ResetCircuitState`。传 `"method_code":"CARD","currency":"USD"` 只复位该维度。两项均不传则复位该方向、通道、MID 的全部维度。
- 现有环境先在 `trade_channel` 库执行 [20261211_channel_circuit_thresholds.sql](../../sql/migrations/20261211_channel_circuit_thresholds.sql)，再部署 channel RPC 和 Admin API。新建环境使用更新后的基线 DDL，无需重复执行迁移。

## 验证记录

- `go test -race -count=1 ./test/...` 通过。 [通道单测](../../test/app/channel/)覆盖四维聚合、配额回退、阈值校验、选路半开和广播监听。
- `go test -race -tags integration -count=1 ./test/integration -run '^TestCircuitWithMySQLAndRedis$'` 通过。[集成测试](../../test/integration/channel_circuit_test.go)启动两个真实 RPC 进程，使用一次性 MySQL 8.0.43 与 Redis 7 验证默认阈值、规则更新、监控、跨副本切换和审计。运行前须准备已导入基线 DDL 的空测试库与独立 Redis，并设置 `CIRCUIT_TEST_MYSQL_DSN`、`CIRCUIT_TEST_REDIS_ADDR`。
- `find app pkg -name '*_test.go'` 与 `grep -rn "float64" app/*/model/` 均无输出，CI Markdown 链接检查、`go vet ./...` 与 `git diff --check` 通过。
- 本机通过已安装的 Go 1.25.8 执行 `go build -o /dev/null ./app/admin_api` 与 `go build -o /dev/null ./app/channel/rpc`，两项均通过。
- 在一次性 MySQL 中为旧版表应用迁移后，原规则保留，新增两列分别为 `0` 与 `0.00000000`。
