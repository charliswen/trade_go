# `trade_go` 生产高可用（HA）多副本服务发现与容灾配置模板

本目录提供 gateway、webhook、payin、payout、ledger、notify 的生产多副本参考配置模板，解决本地开发静态单点 IP (`127.0.0.1:1900x`) 无法容忍单节点宕机的问题。

## 一、服务发现模式（二选一）

1. **Etcd 服务发现（go-zero 原生推荐）**：
   - 每个 RPC 服务端配置 `Etcd.Hosts` 与唯一 `Etcd.Key`（如 `payin.rpc`），多副本启动自动注册；
   - 上游调用方通过 `Etcd` + `NonBlock: true` 自动发现并经 P2C 算法动态负载均衡、自动剔除异常副本。
2. **Kubernetes Headless Service（零 Etcd 方案）**：
   - 使用 `Target: "k8s://trade/payin-rpc:19004"` 或 `Target: "dns:///payin-rpc.trade.svc.cluster.local:19004"`，由 K8s Endpoints 驱动多副本发现。

## 二、超时配置参考

| 链路 | 上游总超时 | 下游分段超时 | 容灾语义 |
| :--- | :---: | :--- | :--- |
| `gateway -> payin_rpc` / `payout_rpc` | `20s` (HTTP) / `15s` (RPC) | `MerchantRpc 2.5s` + `ChannelRpc 8s` + `LedgerRpc 4s` + `NotifyRpc 2s` | 商户凭据本地短缓存 `15s` + 断链容灾宽限 `60s` + 按商户限流 |
| `webhook -> payin/payout_rpc` | `20s` (HTTP) / `10s` (RPC) | `LedgerRpc 4s` + `NotifyRpc 2s` (异步入队即返回) | 账务失败返回 HTTP 5xx 触发上游 PSP 退避重推；慢商户绝不阻塞主链路 |
| `notify_rpc -> 商户站点` | 异步独立超时 `8s` | 并发信号量 `32` + 数据库 CAS 抢占 `SENDING` | 自动任务由单个副本抢占，卡住 60s 后可接管。网络或落库故障可能重复投递，商户按通知编号去重。订单状态回写单独重试 |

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

- `gateway` 的 Redis 探测为必需项，代收与代付只要有一条就绪即可继续接流。商户凭据 RPC 的故障会出现在检查结果里，仍可按配置命中短期缓存。
- `webhook` 要求通道 RPC 就绪，代收和代付有一条就绪即可。管理端与商户端的独立路由保留服务能力，依赖错误仍会出现在探针结果里。

## 四、代付恢复与发布顺序

冻结回复超时的已受理订单显示为 `FREEZE_PENDING`（状态 9）。交易域持久化订单后用原单号重试冻结。派发尝试一旦写入，回包未知时保持冻结并查原通道，通道始终无法确认时交运营对账核实。

1. 暂停旧版代付接单、审批派发及后台补派发，等待在途请求结束。对存量排队单和账务侧无订单的历史冻结先保留原始资金状态，再按原通道订单、账务凭证和冻结记录核实。
2. 对现有库执行 `sql/migrations/20261212_trade_service_recovery.sql`。新环境由对应基线 SQL 建表。历史排队单没有可证明尚未派发的标记，新版只查原通道。
3. 为每个生产发号进程注入独立的 `TRADE_IDGEN_NODE_ID`（十进制 0–1023）。分配范围须覆盖所有可能并存的进程和滚动发布批次，包括共用同一业务库的 `channel-rpc` 和 `channel-job`。生产服务缺少节点号时会拒绝启动。`channel-job` 生产配置须设置 `Mode: pro`。
4. 用发布系统渲染模板里的 `${…}` 配置占位符。Redis 示例地址对应已启用自动故障转移的 Redis Cluster，实际部署需替换为集群地址并接入高可用 MySQL。开启代付维护任务和通知重试任务。
5. 在隔离环境中确认冻结回包丢失、派发回包丢失、双副本接管，以及通知回写失败四种场景。核对订单状态、实际出款笔数、账务余额和冻结凭证。生产 MySQL、Redis 和可用区切换需单独演练，记录实测恢复时间和数据损失量。
