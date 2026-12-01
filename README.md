# trade_go

国际化收单系统后端项目，基于 **go-zero** 微服务框架，采用 **多库隔离** 架构设计。

## 架构概览

- **技术栈**：Go、`go-zero` 微服务框架、MySQL 5.7+（生产推荐 8.0，`InnoDB` / `utf8mb4_unicode_ci`）、Redis 7.x、Kafka + Asynq
- **多库隔离策略**：按核心业务域拆分 8 个独立业务数据库 + 1 个统计聚合库（共 9 库 118 表），各业务域鉴权凭据与核心配置彼此隔离；收单全量后端（4 接入网关含 `admin_api` + 8 核心微服务 + 统计聚合层）统一在 `trade_go` 单仓开发，运营端通过独立公共仓 `platform_admin` 统一入口网关接入：

| 数据库 | 所属领域 | 核心职责 | 状态 |
| :--- | :--- | :--- | :--- |
| `trade_merchant` | 商户服务（`merchant`） | 商户/代理/介绍人主体与绑定关系（含业务类型/代收付总开关）、国际化属性、KYB、多站点、分组、配置模板与批改任务、RBAC（含权限字典）、审计与 Outbox | 已设计并建表（19 张表） |
| `trade_channel` | 渠道网关与路由（`channel`） | 币种/支付方式/银行/卡 BIN 字典、通道/MID（水位轮循/延迟拉单）、域名池与代理池、余额监控、模板、能力与独立成本规则、路由/熔断/分时段/手动锁通道、代收/代付分表报文留痕、审计、T1~T4 耗时与 Outbox | 已设计并建表（23 张表） |
| `trade_ledger` | 账务与清结算（`ledger`） | 多币种托管余额（6 大资金池）、复式分录、T+N 结算与节假日、提现/内充单、余额预警与待补扣、代理/介绍人定时返佣（底价差价+交易额比例固定额/周月结）、对账与 Outbox | 已设计并建表（21 张表） |
| `trade_payin` | 代收服务（`payin`） | 代收独立公钥/API IP 白名单/回调、产品限额与独立收费规则、本地支付/信用卡收单（含延迟拉单与利润快照）、订单状态轨迹、3DS/预授权、退款/预拒付/正式拒付、创建失败与 Outbox | 已设计并建表（14 张表） |
| `trade_payout` | 代付服务（`payout`） | 代付独立公钥/API IP 白名单/回调、外扣/内扣与大额/突发二次确认、待领取链接、独立收费规则、代付订单（支持部分成功及自动/人工退回）、订单状态轨迹、批量代付、创建失败与 Outbox | 已设计并建表（13 张表） |
| `trade_risk` | 风控服务（`risk`） | 事前风控评分（0–99 分/规则版本/影子模式/第三方降级）、统一黑白灰名单（IP/设备/邮箱/卡指纹/代付收款人/商户会员）、PCI 合规卡画像、频次限流与 3DS 策略、连续失败/拉单超时/拒付率预警与 Outbox | 已设计并建表（11 张表） |
| `trade_notify` | 异步通知（`notify`） | 商户正式 Webhook 投递/阶梯重试/死信与人工补发、授权测试模拟回调与 Outbox | 已设计并建表（4 张表） |
| `trade_im` | 独立 IM 服务（`im`） | Telegram/Lark/Slack 机器人加密凭证与代理、运营告警群与商户专属群开关、多语言模板、去重推送、双向群指令审批审计与 Outbox | 已设计并建表（6 张表） |
| `trade_analytics` | 统计报表聚合层（`analytics`） | 5 维趋势小时/日聚合、财务全链路利润宽表、代理分润日报、6 大资金池日终快照与试算平衡、月度拒付率红线、风控日报与异步导出任务 | 已设计并建表（7 张表） |

> 注：公共运营后台底座与统一入口网关由独立仓库 `platform_admin` 提供；所有运营端收单请求经 `platform_admin` 统一鉴权并携带签名可信身份头反向代理至 `trade_go/app/admin_api`，两端互不直连对方数据库。

## 目录结构

```text
trade_go/
├── docs/
│   ├── prd/
│   │   └── 产品需求规格总纲.md            # 整合版产品需求规格总纲（PRD，9 大业务域验收口径）
│   ├── architecture/
│   │   ├── 整体架构与职责边界.md       # 整体系统架构、仓库分工与各服务职责边界（单一事实来源）
│   │   ├── 总体技术开发方案.md        # 总体技术开发方案（资金链路、中间件选型、金额精度与单仓规划）
│   │   └── 收单运营权限码清单.md       # 收单运营端 acquiring.* 权限码清单与审计分级
│   ├── design/
│   │   ├── 核心业务状态机设计.md          # 全业务订单/售后/资金单据状态机与 CAS 流转规范
│   │   ├── 账务复式分录与返佣设计.md       # 6 大资金池复式分录矩阵、入账瀑布与代理/介绍人返佣结算设计
│   │   ├── 智能路由与风控预警设计.md        # 智能路由/锁通道/熔断/水位轮循 + 0–99 事前风控与监控预警设计
│   │   └── Kafka事件与Outbox规范.md       # 全仓 Kafka Topic、Outbox 事件信封与幂等消费规范
│   ├── api/
│   │   └── 商户OpenAPI接入规范.md        # 商户服务端 OpenAPI 协议规范（代收/代付独立加验签与回调）
│   ├── dev/
│   │   └── 工程开发与通道接入指南.md       # 工程开发、本地联调、通道 Adapter 接入与 PR Review 指南
│   ├── deploy/
│   │   └── 部署与运维方案.md             # 三层网络与公网出站隔离、OpenResty/K8s 部署、密钥轮换与容灾备份
│   └── database/
│       ├── 数据库设计规范.md        # 通用数据库设计规范（go-zero / 国际化 / 安全合规）
│       ├── 商户库_trade_merchant.md          # trade_merchant 商户库详细设计文档
│       ├── 通道库_trade_channel.md           # trade_channel 通道与智能路由库详细设计文档
│       ├── 账务库_trade_ledger.md            # trade_ledger 账务与清结算库详细设计文档
│       ├── 代收库_trade_payin.md             # trade_payin 代收与国际卡收单库详细设计文档
│       ├── 代付库_trade_payout.md            # trade_payout 代付库详细设计文档
│       ├── 风控库_trade_risk.md              # trade_risk 风控与运营监控预警库详细设计文档
│       ├── 通知库_trade_notify.md            # trade_notify 商户正式Webhook与授权模拟回调库详细设计文档
│       ├── IM库_trade_im.md                # trade_im 独立IM群机器人、告警推送与群指令审计库详细设计文档
│       └── 统计报表库_trade_analytics.md         # trade_analytics 统计预聚合与报表导出库详细设计文档
├── sql/
│   ├── trade_merchant.sql             # trade_merchant 完整建表脚本（19张表 + 种子数据）
│   ├── trade_channel.sql              # trade_channel 完整建表脚本（23张表 + 种子数据）
│   ├── trade_ledger.sql               # trade_ledger 完整建表脚本（21张表）
│   ├── trade_payin.sql                # trade_payin 完整建表脚本（14张表）
│   ├── trade_payout.sql               # trade_payout 完整建表脚本（13张表）
│   ├── trade_risk.sql                 # trade_risk 完整建表脚本（11张表 + 基线预警规则）
│   ├── trade_notify.sql               # trade_notify 完整建表脚本（4张表）
│   ├── trade_im.sql                   # trade_im 完整建表脚本（6张表 + 基础IM模板）
│   ├── trade_analytics.sql            # trade_analytics 完整建表脚本（7张表）
│   └── migrations/
│       ├── 001_optimize_trade_merchant.sql                # merchant: 现有8张表改造迁移
│       ├── 002_add_trade_merchant_ext_tables.sql          # merchant: 新增5张商户域扩展表
│       ├── 003_refine_merchant_user_and_drop_groups.sql   # merchant: 移除groups并完善子账号
│       ├── 004_add_permission_table.sql                   # merchant: 新增商户端权限字典表
│       ├── 005_align_ops_prd_merchant.sql                 # merchant: 对齐运营PRD(模板/批改/业务类型)
│       ├── 006_add_merchant_outbox.sql                    # merchant: 新增本地消息表(Outbox)
│       ├── 007_add_merchant_referrer.sql                  # merchant: 支持介绍人主体与商户-介绍人绑定表
│       ├── 001_align_ops_prd_channel.sql                  # channel: 对齐运营PRD(余额/模板/T1-T4耗时)
│       ├── 002_add_channel_return_domain.sql              # channel: t_channel新增同步跳转域名return_domain
│       ├── 003_add_channel_product_dispute_costs.sql      # channel: 补充退款/预拒付上游单笔成本费
│       ├── 004_split_channel_cost_rule.sql                # channel: 能力与定价分离，新增独立t_channel_cost_rule
│       ├── 005_add_circuit_and_merchant_channel_policy.sql # channel: 新增自动熔断规则与商户专属通道策略
│       ├── 006_add_channel_schedule.sql                   # channel: 新增通道维护与分时段切量计划表
│       ├── 007_support_merchant_channel_pin.sql           # channel: 支持手动指定锁定商户通道(禁止自动切换)
│       ├── 008_polish_channel_audit_and_limits.sql        # channel: 补齐限额币种时区、银行缩写与变更熔断审计日志
│       ├── 009_integrate_legacy_channel.sql               # channel: 整合原系统(水位轮循/延迟拉单/域名与代理池)
│       ├── 010_add_channel_outbox.sql                     # channel: 新增本地消息表(Outbox)
│       ├── 011_split_channel_tx_log.sql                   # channel: 按代收/代付拆分交互日志并补齐回调排错字段
│       ├── 001_align_ops_prd_ledger.sql                   # ledger: 对齐运营PRD(提现/内充/待补扣/节假日)
│       ├── 002_integrate_legacy_ledger.sql                # ledger: 整合原系统(余额预警/提现基准汇率/群指令幂等)
│       ├── 003_add_commission_settlement.sql              # ledger: 代理/介绍人定时返佣(底价差价+交易额比例固定额/周月结)
│       ├── 001_integrate_legacy_payin.sql                 # payin: 整合原系统(延迟拉单/利润快照/协议版本)
│       ├── 002_add_payin_order_log.sql                    # payin: 新增代收订单状态变更轨迹表
│       ├── 001_add_payout_order_log.sql                   # payout: 新增代付订单状态变更轨迹表
│       └── 001_split_im_from_notify.sql                   # notify: 剥离IM相关表至独立库trade_im
└── README.md
```

## 文档导航

### 产品需求与工程开发
- [产品需求规格总纲（PRD）](docs/prd/产品需求规格总纲.md) — 整合运营/风控/老系统能力与 9 大业务域完整功能验收基线
- [商户 OpenAPI 接入协议规范](docs/api/商户OpenAPI接入规范.md) — 代收/代付独立加验签、防重放、下单查单与平台 Webhook 回调重试规范
- [工程开发与通道接入指南](docs/dev/工程开发与通道接入指南.md) — 本地一键启动、`sqlx + squirrel + decimal + outbox` 编码范式、新通道 Adapter 接入与 PR 清单
- [部署与运维方案](docs/deploy/部署与运维方案.md) — 三层网络与公网出站隔离、OpenResty/K8s 部署基线、多阶段镜像、最小权限 DB 账号、密钥轮换与容灾备份

### 架构与核心领域详细设计
- [整体架构与职责边界](docs/architecture/整体架构与职责边界.md) — 仓库分工、4 接入网关（含 `admin_api`）+ 8 核心服务（含独立 `im`）「管什么/不管什么」、通道 RPC 与公网出口隔离、调用依赖矩阵与 7 条架构铁律
- [技术开发方案](docs/architecture/总体技术开发方案.md) — 微服务与多库边界、中间件选型、代收/代付/账务资金链路、金额精度与单仓规划
- [收单运营权限码清单](docs/architecture/收单运营权限码清单.md) — `acquiring.*` 权限码单一真源与高敏操作 Outbox 审计分级
- [全链路业务状态机设计](docs/design/核心业务状态机设计.md) — 代收/退款/预拒付/拒付/代付/部分退回/提现/内充/返佣单 CAS 状态流转矩阵
- [账务复式分录与返佣设计](docs/design/账务复式分录与返佣设计.md) — 6 大资金池记账分录矩阵、入账抵扣瀑布、代理/介绍人双模式定时周月返佣与试算平衡
- [智能路由与风控预警设计](docs/design/智能路由与风控预警设计.md) — 手动锁通道/熔断/水位轮循 6 步路由漏斗、0–99 事前风控与三方降级、防告警风暴机制
- [Kafka Topic 与 Outbox 事件规范](docs/design/Kafka事件与Outbox规范.md) — 标准事件信封、15 个核心 Topic 清单与消费幂等铁律

### 数据库设计（9 库共 118 张表）
- [数据库设计规范](docs/database/数据库设计规范.md) — 多库边界、`goctl` 适配、UTC/国际化、索引与安全合规基线
- [商户库 `trade_merchant` 设计文档](docs/database/商户库_trade_merchant.md) — ER 图、19 张表说明、代理/介绍人绑定、自动冻结策略、模板/批改、Outbox 与变更记录
- [通道库 `trade_channel` 设计文档](docs/database/通道库_trade_channel.md) — 币种/支付方式/卡 BIN 字典、多 MID、余额监控、模板、T1~T4 耗时、智能路由与 Outbox
- [账务库 `trade_ledger` 设计文档](docs/database/账务库_trade_ledger.md) — 6 大资金池、滚动/定额保证金与预支台账、提现/内充、待补扣、T+N 结算与对账
- [代收库 `trade_payin` 设计文档](docs/database/代收库_trade_payin.md) — 代收独立公钥/白名单/回调、独立收费规则、本地+卡收单、退款/预拒付/正式拒付与创建失败
- [代付库 `trade_payout` 设计文档](docs/database/代付库_trade_payout.md) — 代付独立公钥/白名单/回调、外扣/内扣、大额+突发二次确认、待领取链接、部分成功退回与创建失败
- [风控库 `trade_risk` 设计文档](docs/database/风控库_trade_risk.md) — 0–99 评分与影子模式、第三方降级、统一黑白灰名单、PCI 合规卡画像、连续失败与拉单超时预警
- [通知库 `trade_notify` 设计文档](docs/database/通知库_trade_notify.md) — 商户正式 Webhook 阶梯重试与补发、授权测试模拟回调
- [IM 库 `trade_im` 设计文档](docs/database/IM库_trade_im.md) — Telegram/Lark/Slack 机器人、运营告警群与商户专属群精细开关、多语言模板与双向指令审计
- [统计报表库 `trade_analytics` 设计文档](docs/database/统计报表库_trade_analytics.md) — 5 维趋势预聚合、财务全链路利润表、代理分润、日终余额快照试算平衡、月度拒付率与异步导出任务

## 快速开始（数据库初始化）

### 1. 全新初始化 `trade_merchant`

```bash
mysql --default-character-set=utf8mb4 -h 127.0.0.1 -u <user> -p < sql/trade_merchant.sql
```

### 2. 使用 `goctl` 生成 Model 代码

```bash
goctl model mysql ddl \
  --src ./sql/trade_merchant.sql \
  --dir ./app/merchant/model \
  --cache \
  --style go_zero
```
