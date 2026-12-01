# 商户服务端 OpenAPI 接入协议规范（`app/gateway`）

> 面向商户服务端对接代收（Payin）与代付（Payout）API。  
> **安全铁律**：代收与代付各自拥有**独立的商户公钥/密钥、独立的 API IP 白名单与独立的回调地址**，两者严禁混用；全链路强制 HTTPS（TLS 1.2+），金额字段一律使用**字符串**（严禁 JSON 浮点数）。

---

## 1. 通用请求头与签名防重放规范

### 必传请求头
| 请求头 | 说明 | 示例 |
| :--- | :--- | :--- |
| `Content-Type` | 固定 JSON UTF-8 | `application/json; charset=utf-8` |
| `X-Merchant-No` | 平台分配的商户号 | `M10000001` |
| `X-App-No` | 应用/独立站编号（可选，单站点可空） | `APP10001` |
| `X-Key-No` | 当前使用的公钥/密钥编号（支持轮换宽限期） | `PK_PI_001` |
| `X-Sign-Type` | 签名算法：`RSA2`（推荐）/ `Ed25519` / `HMAC_SHA256` | `RSA2` |
| `X-Timestamp` | UTC 秒级 Unix 时间戳（允许 ±300s 窗口） | `1764576000` |
| `X-Nonce` | 16~64 位随机串（同商户 5 分钟内不可重复，Redis 防重放） | `a9f4e2c1d8b74031` |
| `X-Signature` | Base64（RSA2/Ed25519）或 Hex（HMAC）签名值 | `MEUCIQ...` |

### 规范化签名原文（Canonical String）
```text
canonical = X-Timestamp + "\n"
          + X-Nonce + "\n"
          + HTTP_METHOD + "\n"
          + REQUEST_PATH + "\n"          # 如 /api/v1/payin/orders
          + LOWER_HEX(SHA256(RAW_BODY))  # GET 请求 body 为空串 ""
```

---

## 2. 核心接口契约

### 2.1 创建代收订单 — `POST /api/v1/payin/orders`
- **鉴权域**：校验 `trade_payin.t_payin_merchant_key` 与 `t_payin_merchant_ip`。
- **幂等性**：同一 `(merchant_id, merchant_order_no)` 重复提交返回原订单信息，不重复拉单。
- **请求示例**：
  ```json
  {
    "merchant_order_no": "MORD202612010001",
    "method_code": "CARD_VISA",
    "country_code": "US",
    "currency": "USD",
    "amount": "100.00",
    "return_url": "https://merchant.example.com/pay/return",
    "notify_url": "https://merchant.example.com/webhook/payin",
    "client_ip": "198.51.100.25",
    "customer": {
      "email": "buyer@example.com",
      "device_id": "fp_98a7c6..."
    }
  }
  ```
- **响应示例**：
  ```json
  {
    "code": "OK",
    "message": "success",
    "trace_id": "4bf92f3577b34da6a3ce929d0e0e4736",
    "data": {
      "order_no": "PI2612011234567800010001",
      "merchant_order_no": "MORD202612010001",
      "status": "PENDING",
      "currency": "USD",
      "amount": "100.000000",
      "pay_url": "https://checkout.platform.com/pay/PI2612011234567800010001"
    }
  }
  ```

### 2.2 查询代收订单 — `GET /api/v1/payin/orders/query?order_no=...&merchant_order_no=...`
- 至少提供 `order_no` 或 `merchant_order_no` 之一；返回当前订单状态、实付金额、手续费、支付完成时间（UTC RFC3339）。

### 2.3 创建代付订单 — `POST /api/v1/payout/orders`
- **鉴权域**：校验 `trade_payout.t_payout_merchant_key` 与 `t_payout_merchant_ip`（**与代收完全隔离**）。
- **请求示例**：
  ```json
  {
    "merchant_order_no": "MPO202612010001",
    "method_code": "BANK_TRANSFER",
    "country_code": "ID",
    "currency": "IDR",
    "apply_amount": "1500000.00",
    "bank_code": "BCA",
    "account_no": "1234567890",
    "account_name": "BUDI SANTOSO",
    "notify_url": "https://merchant.example.com/webhook/payout"
  }
  ```
- **部分成功说明**：若代付结果为 `PARTIAL_SUCCESS`，查询与回调响应同时返回 `apply_amount`（原始申请额，永不改写）、`success_amount`（已出款额）、`failed_amount`（失败待退/已退额）。

### 2.4 查询代付订单 — `GET /api/v1/payout/orders/query?order_no=...&merchant_order_no=...`

---

## 3. 平台异步回调通知规范（`app/notify` 推送）

1. **投递签名**：平台使用平台私钥对回调请求体按相同 Canonical 规则签名并写入 `X-Platform-Signature`、`X-Timestamp`、`X-Notify-No`、`X-Trace-Id`；若为授权测试模拟回调，额外携带 **`X-Mock-Callback: true`**（商户侧必须识别并严禁按模拟回调入真实账）。
2. **确认成功约定**：商户服务端验签并幂等处理完成后，需在 **5 秒内**返回 HTTP `200` 且响应体为纯文本 `SUCCESS`（或 JSON `{"code":"OK"}`）。
3. **阶梯重试策略**：未收到成功确认时，平台按 `15s → 30s → 1m → 5m → 15m → 30m → 1h → 2h` 最多自动重试 8 次；超出进入死信队列，支持商户门户或运营后台随时人工补发。
4. **重复回调幂等**：商户侧必须以 `(order_no, event_type)` 做幂等，防止网络抖动重复入账。

---

## 4. 通用错误码速查

| `code` | HTTP 状态码 | 含义与商户处理建议 |
| :--- | :-: | :--- |
| `OK` | `200` | 请求受理/查询成功 |
| `BAD_REQUEST` | `400` | 参数格式错误、精度超限或币种不支持（修正参数后重试） |
| `UNAUTHENTICATED` | `401` | 签名验证失败、时间戳超窗或 Nonce 重放 |
| `FORBIDDEN` | `403` | 来源 IP 不在对应代收/代付 API 白名单、或商户该业务总开关已关闭 |
| `NOT_FOUND` | `404` | 订单不存在 |
| `CONFLICT` | `409` | 商户订单号冲突（参数与原单不一致） |
| `INSUFFICIENT_BALANCE` | `422` | 商户对应币种可用余额不足以支付代付本金及手续费 |
| `RATE_LIMITED` | `429` | 触发频次限流，请退避重试 |
| `CHANNEL_TIMEOUT` | `504` | 上游通道响应超时（**代付场景切勿直接重发新单，请先查单核实**） |
| `INTERNAL_ERROR` | `500` | 平台内部异常，请携带 `trace_id` 联系技术支持 |
