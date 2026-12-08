# `trade_go` 生产高可用（HA）多副本服务发现与容灾配置模板

本目录提供面向生产多副本部署的参考配置模板，解决本地开发静态单点 IP (`127.0.0.1:1900x`) 无法容忍单节点宕机的问题。

## 一、服务发现模式（二选一）

1. **Etcd 服务发现（go-zero 原生推荐）**：
   - 每个 RPC 服务端配置 `Etcd.Hosts` 与唯一 `Etcd.Key`（如 `payin.rpc`），多副本启动自动注册；
   - 上游调用方通过 `Etcd` + `NonBlock: true` 自动发现并经 P2C 算法动态负载均衡、自动剔除异常副本。
2. **Kubernetes Headless Service（零 Etcd 方案）**：
   - 使用 `Target: "k8s://trade/payin-rpc:19004"` 或 `Target: "dns:///payin-rpc.trade.svc.cluster.local:19004"`，由 K8s Endpoints 驱动多副本发现。

## 二、全链路超时预算对齐矩阵（杜绝上下游超时倒挂）

| 链路 | 上游总超时 | 下游分段超时 | 容灾语义 |
| :--- | :---: | :--- | :--- |
| `gateway -> payin_rpc` | `20s` (HTTP) / `15s` (RPC) | `MerchantRpc 2.5s` + `ChannelRpc 8s` + `LedgerRpc 4s` + `NotifyRpc 2s` | 商户凭据本地短缓存 `15s` + 断链容灾宽限 `60s` + 按商户限流 |
| `webhook -> payin/payout_rpc` | `20s` (HTTP) / `10s` (RPC) | `LedgerRpc 4s` + `NotifyRpc 2s` (异步入队即返回) | 账务失败返回 HTTP 5xx 触发上游 PSP 退避重推；慢商户绝不阻塞主链路 |
| `notify_rpc -> 商户站点` | 异步独立超时 `8s` | 并发信号量 `32` + 数据库 CAS 抢占 `SENDING` | 多副本绝不重复推送；旧副本宕机 60s 后自动接管恢复 |

## 三、Kubernetes 探针推荐配置

```yaml
livenessProbe:
  httpGet:
    path: /livez
    port: 18091
  initialDelaySeconds: 5
  periodSeconds: 10
readinessProbe:
  httpGet:
    path: /readyz
    port: 18091
  initialDelaySeconds: 5
  periodSeconds: 5
  failureThreshold: 2
```

- `gateway` / `portal` / `webhook` / `admin_api` 的 `/readyz` 已注册 Redis（`gateway`）及全部下游 gRPC 连接状态检查，依赖异常自动返回 `HTTP 503` 触发 K8s 摘流。
