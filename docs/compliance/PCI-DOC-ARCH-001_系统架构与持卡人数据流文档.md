# `trade_go` 系统架构与持卡人数据流文档（PCI DSS v4.0.1）

> **标准依据**：PCI DSS v4.0.1（Service Provider Level 1）  
> **适用条款**：Requirement 1.2.4、Requirement 3（含 3.6.1.1）、Requirement 4、Requirement 6.4.3、Requirement 11.6.1、Requirement 12.8 & 12.9  
> **基础设施环境**：Amazon Web Services（AWS Multi-AZ 生产云环境）

---

## 1. 文档受控信息与评审记录（Requirement 1.2.4）

| 属性 | 内容 |
| :--- | :--- |
| **文档编号** | `PCI-DOC-ARCH-001` |
| **文档版本** | `v1.0` |
| **评估实体类型** | 第三方支付服务商（Third-Party Service Provider — Level 1） |
| **覆盖系统** | `trade_go` 国际化收单系统（13 个后端服务/守护进程、3 个前端 Web 应用、8 个独立业务数据库）及统一运营认证网关 `platform_admin`（含 1 个独立公共运营数据库） |
| **卡数据处理模式** | **Hosted Checkout（上游 PCI DSS Level 1 认证 PSP 托管收银台）与前端令牌化（Tokenization）** — 平台后端及 AWS VPC 内部不接收、不处理、不存储明文主账号（PAN）及敏感验证数据（SAD） |
| **文档责任部门** | 系统架构组 / 信息安全与合规部 |
| **复审周期** | 每 6 个月至少评审一次，或于系统架构、支付渠道模式、数据流向发生重大变更时同步更新 |
| **发布日期** | `2026-12-09` |

### 版本与评审记录表

| 版本 | 日期 | 评审责任人 | 变更摘要 | 状态 |
| :--- | :--- | :--- | :--- | :--- |
| `v1.0` | `2026-12-09` | 系统架构负责人 / CISO | 正式发布：明确 PCI DSS v4.0.1 评估范围、AWS 系统逻辑架构、持卡人数据流向（DFD）、自托管 Vault 加密架构及数据留存矩阵 | 正式发布（Active） |

---

## 2. 评估范围与数据边界声明（Scope & Data Boundary）

### 2.1 零明文 PAN / 零 SAD 架构原则

1. **明文持卡人数据（CHD）与敏感验证数据（SAD）完全隔离于外部受托 CDE**：
   - 国际信用卡交易全部通过持有有效 **PCI DSS Level 1 AOC** 的上游收单行/卡组织 PSP 所提供的 **Hosted Checkout** 或前端直连 Tokenization 能力完成。
   - 持卡人输入的**明文 PAN、有效期、CVV/CVC 及 3DS 2.x 挑战凭据**仅在「持卡人浏览器 ↔ 第三方 PCI DSS L1 认证 PSP / 发卡行 3DS ACS」之间经 TLS 1.3 直连传输，**不流经 `trade_go` 的 AWS CloudFront、ALB、EKS、RDS、ElastiCache、MSK 或任何日志系统**。
2. **平台内部仅存储合规截断与令牌化交易元数据**：
   - 交易库（`trade_payin.t_payin_card_ext`）与风控画像库（`trade_risk.t_risk_card_profile`）严格遵守 PCI SSC 截断规范（16 位卡最多保留前 6 位 + 末 4 位，杜绝 8+4 截断风险），仅保存：**发卡行前 6 位 BIN（`card_bin`）**、**卡号末 4 位（`card_last4`）**、**上游生成的不可逆卡片指纹（`card_fingerprint`）**、**卡组织网络令牌（`network_token`）**、**无 PAN 关联的持卡人姓名与卡片有效期**、**3DS 认证证据（`eci`、`cavv`、`ds_trans_id`、`acs_trans_id`）**、**授权码（`auth_code`）** 及 **ARN / RRN**。
   - 系统数据库 Schema、缓存及消息队列均无任何字段存储 CVV/CVC、全磁道数据或 PIN 密文块（SAD 零存储）。
3. **统一应用层脱敏防泄漏机制**：
   - 全系统通过统一脱敏组件 `pkg/mask`（`SanitizeMap`、`CardPAN`、`Secret`）在通道报文留痕（`t_channel_payin_log` / `t_channel_payout_log`）、请求头记录及应用日志输出前执行递归清洗，强制将命中 `pan`、`card_number`、`card_no`、`cvv`、`cvc`、`password`、`secret`、`token`、`private_key`、`totp`、`ga`、`api_key`、`authorization`、`cookie` 的键替换为 `[REDACTED]`。

### 2.2 PCI DSS 评估范围域划分

依据 PCI DSS v4.0.1 对 Connected-to Systems、Security-Impacting Systems 及 Payment Page Scope 的范围界定原则，本系统整体按以下四个逻辑区域实施边界管理：

| 逻辑域 | 包含系统与 AWS 资源 | 范围定位与职责边界 |
| :--- | :--- | :--- |
| **Zone 0：第三方 PCI L1 CDE（外部委托方）** | 上游收单行 / 卡组织 PSP（Hosted Checkout、Token Vault、3DS Server & ACS） | 唯一接收、处理、传输及存储明文 PAN/CVV 的受托实体；每年核验其有效 **PCI DSS Level 1 AOC** 并签署责任共担矩阵（Req 12.8.4 & 12.8.5） |
| **Zone 1：支付页分发域（In-Scope — Payment Page Scope）** | Amazon CloudFront + Amazon S3 私有桶（OAC）托管的 `web/checkout` 及响应头安全策略 | 承载托管收银台安全跳转页；严格落实 **Req 6.4.3**（授权脚本清单与 CSP/SRI 完整性校验）与 **Req 11.6.1**（HTTP 响应头与脚本篡改监测） |
| **Zone 2：核心收单业务域（In-Scope — Connected-to Systems）** | Amazon EKS 集群（`gateway`、`webhook`、`portal`、`channel-rpc`、`channel_job`、`payin-rpc`、`payout-rpc`、`risk-rpc`、`ledger-rpc`、`merchant-rpc`、`notify-rpc`、`analytics-rpc`）、Amazon RDS MySQL 8.0 Multi-AZ（8 个独立库，共 112 张表）、ElastiCache Redis 7、Amazon MSK (Kafka) | 承载收单订单编排、智能路由、通道凭据内存加解密、上游回调验签、事前风控与 3DS 策略、退款/拒付管理、六大资金池复式清结算及商户异步通知 |
| **Zone 3：运营认证与安全支撑域（In-Scope — Security-Impacting Systems）** | `platform_admin`（含独立公共运营库 `platform_admin_db`）、`admin_api`、自托管 **HashiCorp Vault 集群**（3 节点 Raft + Shamir 3-of-5 门限解封）、AWS WAF（Block 模式）& Shield Advanced、AWS Network Firewall、CloudTrail + OpenSearch SIEM + S3 Object Lock、GuardDuty（含 Malware Protection）、Security Hub、AWS Config、Inspector、Amazon Time Sync Service、AWS Client VPN + SSM Session Manager | 提供运营与运维 MFA 身份认证（含全部业务与资金审批收口）、密钥分知识与双人控制托管轮换、防篡改审计日志留存、入侵与隐蔽通道检测、反恶意软件与 FIM 监控、安全控制故障告警及统一权威时钟 |

### 2.3 生产与非生产环境隔离声明（Requirement 6.5.3 & 6.5.4）

- **环境彻底分离**：开发（Dev）、测试（Staging）与商户联调沙盒（Sandbox）环境全部部署于**完全独立的 AWS 账户与独立 VPC**，与生产环境无任何网络互联或共享存储/数据库；
- **测试数据禁令**：非生产环境严禁使用任何真实持卡人数据、真实生产业务数据或生产密钥凭据，沙盒联调均使用通道测试卡号与隔离测试凭据；
- **职责分离**：研发人员无生产环境直接变更与写入权限，所有发布须经受控 CI/CD 流水线、安全扫描门禁及变更审批流程执行。

---

## 3. PCI DSS Level 1 系统逻辑架构图（AWS）

![PCI DSS v4.0.1 Level 1 系统逻辑架构图 (AWS)](./diagrams/01_pci_system_architecture_aws.svg)

<details>
<summary>展开查看架构 Mermaid 源码</summary>

```mermaid
flowchart TB
    subgraph ExternalParty["外部交互方与第三方 PCI DSS Level 1 CDE"]
        direction LR
        Cardholder["终端持卡人浏览器
        Cardholder Browser"]
        MerchantSys["接入商户服务端 & 商户门户
        Merchant API / Web"]
        OpsAdmin["内部运营与运维人员
        公司 VPN + 硬件/TOTP MFA"]
        PSP_CDE["第三方 PCI DSS L1 认证 PSP CDE
        Hosted Checkout / Token Vault / 3DS ACS
        唯一接触明文 PAN 与 CVV 区域"]
    end

    subgraph Zone1_PayPage["Zone 1: 支付页分发层 (AWS CloudFront + S3 — Req 6.4.3 & 11.6.1)"]
        CheckoutSPA["web/checkout 静态页 (S3私有桶 + CloudFront OAC)
        严格 CSP / HSTS / SRI 脚本完整性保护
        仅跳转或加载 PSP 认证托管收银台"]
    end

    subgraph Zone2_Edge["Zone 2A: AWS 边缘与接入网关层 (AWS WAF + ALB + EKS 无状态网关)"]
        direction LR
        PAdmin["platform_admin :18087/:18088
        独立公共运营网关
        登录 / TOTP MFA / IP白名单 / 审批与会话"]
        AdminAPI["admin_api :18090
        收单运营薄 BFF
        HMAC-SHA256 双向验签 + 权限码"]
        Gateway["gateway :18091
        商户 OpenAPI 网关
        代收付独立公钥验签 / 防重放 / 限流"]
        Portal["portal :18092
        商户门户 BFF
        JWT + GA MFA + RBAC"]
        Webhook["webhook :18093
        上游回调入口
        Token + 上游IP白名单校验"]
    end

    subgraph Zone2_Core["Zone 2B: 核心收单微服务层 (AWS EKS gRPC，零明文 PAN/CVV)"]
        direction LR
        Payin["payin-rpc :19004
        代收状态机 / 退款 / 拒付
        仅存 BIN+后4位/指纹/3DS元数据"]
        Payout["payout-rpc :19005
        代付状态机 / 先冻后扣 / 后台二次确认"]
        Channel["channel-rpc :19002 & channel_job
        智能路由 / 熔断 / AEAD 内存解密 MID
        唯一上游外呼 + pkg/mask 强制脱敏"]
        Risk["risk-rpc :19006
        0-99分风控 / 3DS决策
        基于 card_fingerprint 画像"]
        Ledger["ledger-rpc :19003
        6大资金池复式记账
        清结算 / 保证金 / 三方对账"]
        Merchant["merchant-rpc :19001
        商户主体 / KYB / 子账号 RBAC"]
        Notify["notify-rpc :19007
        商户 Webhook 引擎
        指数退避 + SSRF 拦截"]
        Analytics["analytics-rpc :19009
        5维趋势看板 / 利润宽表 / 只读导出"]
    end

    subgraph Zone2_Data["Zone 2C: AWS 私有持久化与事件总线层 (一库一主写 + AES-256 静态加密)"]
        direction LR
        MySQL[("Amazon RDS for MySQL 8.0 Multi-AZ
        trade_go 8业务库 (112表) + platform_admin 独立运营库
        分设 9 套独立最小权限账号，物理防跨库
        传输 TLS 1.2+ / AES-256 静态加密 / 只读从库承接导出")]
        Redis[("Amazon ElastiCache for Redis 7 Multi-AZ
        TLS + AUTH + AES-256 静态加密
        缓存 / 幂等锁 / 限流 / HotCache PubSub")]
        Kafka[("Amazon MSK (Kafka KRaft 3-AZ)
        TLS + SASL/IAM 认证 + 静态加密
        Outbox 事件总线")]
    end

    subgraph Zone3_Sec["Zone 3: 安全支撑与 Level 1 合规审计基座 (Security-Impacting)"]
        direction LR
        Vault["自托管 HashiCorp Vault 集群 (:8200 mTLS)
        3 节点 Raft + Shamir 3-of-5 门限解封 (Req 3.6.1.1)
        Vault Agent 内存卷注入，零磁盘明文落盘"]
        SIEM["集中日志与不可篡改审计 (Req 10)
        CloudTrail + CloudWatch + OpenSearch SIEM
        S3 Object Lock WORM 留存 >= 12个月"]
        SecOps["安全检测与故障监控 (Req 10.7 / 11)
        GuardDuty / Security Hub / Config / Inspector
        FIM + AWS Network Firewall + Time Sync NTP"]
    end

    Cardholder -- "HTTPS TLS 1.3: 访问收银台跳转页" --> CheckoutSPA
    Cardholder == "HTTPS TLS 1.3: 明文 PAN / CVV / 3DS 挑战直传 PSP" ==> PSP_CDE

    MerchantSys -- "HTTPS TLS 1.3: 下单请求 (无PAN)" --> Gateway
    MerchantSys -- "HTTPS TLS 1.3: 商户后台" --> Portal
    OpsAdmin -- "HTTPS TLS 1.3 + MFA: 运营后台" --> PAdmin
    PAdmin -- "内网 HMAC 签名代理" --> AdminAPI
    PSP_CDE -- "HTTPS TLS 1.3: 异步支付结果 Webhook (脱敏卡元数据)" --> Webhook

    Gateway --> Payin
    Gateway --> Payout
    Gateway --> Merchant
    Portal --> Merchant
    Portal --> Payin
    Portal --> Payout
    Portal --> Ledger
    Portal --> Notify
    AdminAPI --> Zone2_Core
    Webhook --> Channel
    Webhook --> Payin
    Webhook --> Payout

    Payin --> Risk
    Payin --> Channel
    Payin --> Ledger
    Payin --> Notify
    Payout --> Risk
    Payout --> Ledger
    Payout --> Channel
    Payout --> Notify
    Channel -- "HTTPS TLS 1.3 (固定EIP NAT): 托管会话/请款/退款 (无PAN)" --> PSP_CDE
    Notify -- "HTTPS TLS 1.3 (SSRF拦截): 签名回调 (脱敏)" --> MerchantSys

    Zone2_Core --> Zone2_Data
    Zone2_Core -. "mTLS 内存卷注入密钥环" .-> Vault
    Zone2_Edge -. "脱敏日志与审计事件" .-> SIEM
    Zone2_Core -. "脱敏日志与审计事件" .-> SIEM
    Zone3_Sec -. "时钟/扫描/FIM/安全控制健康告警" .-> Zone2_Core
```

</details>

---

## 4. 持卡人数据流图（Cardholder Data Flow Diagram — Req 1.2.4）

![PCI DSS v4.0.1 Req 1.2.4 持卡人数据流图](./diagrams/02_pci_cardholder_data_flow.svg)

<details>
<summary>展开查看数据流 Mermaid 源码</summary>

```mermaid
flowchart LR
    CH["终端持卡人浏览器
    Cardholder"]
    M["接入商户系统
    Merchant"]
    CK["CloudFront + S3
    web/checkout 跳转页"]
    GW["gateway
    :18091"]
    PI["payin-rpc
    :19004"]
    RK["risk-rpc
    :19006"]
    CN["channel-rpc
    :19002"]
    WH["webhook
    :18093"]
    LG["ledger-rpc
    :19003"]
    NF["notify-rpc
    :19007"]
    DB[("Amazon RDS MySQL 8.0
    trade_payin / trade_risk
    trade_channel / trade_ledger")]
    PSP["第三方 PCI L1 PSP CDE
    Hosted Checkout + Token Vault + 3DS ACS"]

    M -- "1. 下单请求 TLS 1.3 (金额/币种/商户单号，无PAN)" --> GW
    GW -- "2. 验签/IP白名单后 gRPC 转发 (无PAN)" --> PI
    PI -- "3. 事前风控评估 gRPC (IP/设备/邮箱/历史指纹，无PAN)" --> RK
    PI -- "4. 请求创建托管支付会话 gRPC (无PAN)" --> CN
    CN -- "5. 经固定 EIP NAT 请求 PSP 创建 Hosted Session TLS 1.3 (无PAN)" --> PSP
    PSP -- "6. 返回一次性 Hosted Checkout URL" --> CN
    CN -- "7. pkg/mask 清洗脱敏落库并返回跳转 URL" --> PI
    PI -- "8. 返回安全收银台 URL" --> M
    M -- "9. 引导浏览器跳转" --> CH
    CH -- "10. 访问跳转页/执行 CSP+SRI 校验 (无PAN输入)" --> CK
    CH == "11. 直接向 PSP 提交明文 PAN / 有效期 / CVV (TLS 1.3)" ==> PSP
    CH == "12. 触发 3DS 2.x 时直接与发卡行 ACS 完成 Challenge" ==> PSP

    PSP -- "13. 异步回调 Webhook TLS 1.3 (脱敏BIN+后4位/Fingerprint/Token/3DS ECI+CAVV/ARN)" --> WH
    WH -- "14. Token+上游IP校验后交 channel-rpc 解包验签" --> CN
    CN -- "15. pkg/mask 清洗留痕并回传标准化结果" --> PI
    PI -. "16. 状态机 CAS 更新 + 写 t_payin_card_ext (零PAN/零SAD)" .-> DB
    PI -. "17. Outbox + MSK Kafka: 幂等入账 (仅金额/单号)" .-> LG
    PI -. "18. Outbox + MSK Kafka: 异步回调入队 (脱敏摘要)" .-> NF
    NF -- "19. 签名 Webhook 通知商户 TLS 1.3 (SSRF拦截)" --> M

    M -- "20. 退款/请款/撤销请求 (仅凭平台单号/ARN，无PAN)" --> GW
    CN -- "21. 凭上游交易引用号/Token 调 PSP 执行退款/请款 TLS 1.3" --> PSP
```

</details>

### 4.1 全链路数据流与加密控制清单（Req 1.2.4 & Req 4.2）

| 阶段 | 数据流路径 | 传输加密与协议 | 载荷数据内容 | 含明文 PAN/SAD | 安全控制措施 |
| :-: | :--- | :--- | :--- | :-: | :--- |
| **1~4** | `商户` → `WAF/ALB` → `gateway` → `payin` → `risk` / `channel` | 公网 `TLS 1.3`（ECDHE + AES-256-GCM）；内网 `gRPC (mTLS)` | 商户单号、金额、币种、IP/邮箱/设备指纹 | **否** | 代收独立公钥验签、API IP 白名单、±300s + Nonce 防重放、按商户令牌桶限流 |
| **5~8** | `channel-rpc` ↔ `第三方 PCI L1 PSP` | 公网 `TLS 1.3`（禁用 TLS 1.0/1.1 与弱套件） | 内存解密后的通道 MID、订单金额、回跳/回调地址 | **否** | 固定静态 EIP NAT 出站；请求/响应落库前经 `pkg/mask.SanitizeMap` 强制脱敏 |
| **9~10** | `持卡人浏览器` → `CloudFront + S3 (web/checkout)` | 公网 `HTTPS TLS 1.3` + `HSTS` | 一次性会话标识（`session_token`）、订单摘要 | **否** | CloudFront 强 `CSP`、`SRI`、零第三方非授权脚本及篡改检测（Req 6.4.3 & 11.6.1） |
| **11~12** | `持卡人浏览器` ↔ `第三方 PCI L1 PSP CDE / 3DS ACS` | 公网 `HTTPS TLS 1.3`（端到端直连第三方 CDE） | **明文 PAN、有效期、CVV/CVC、3DS 挑战凭据** | **是（外部 L1 CDE）** | 流量**完全绕过** `trade_go` AWS VPC；受托方持有有效年度 PCI DSS Level 1 AOC |
| **13~15** | `PSP` → `WAF/ALB` → `webhook` → `channel-rpc` → `payin-rpc` | 公网 `TLS 1.3`；内网 `gRPC (mTLS)` | 终态结果、`card_bin`、`card_last4`、`card_fingerprint`、`network_token`、`eci`/`cavv`/`arn` | **否**（截断/令牌化） | 校验 `callback_token` + 上游 IP 白名单 + 通道签名；单包限长 2MB；日志强制脱敏 |
| **16~19** | `payin-rpc` → `RDS` / `MSK` → `ledger` / `notify` → `商户` | `RDS TLS + AES-256 TDE`；`MSK TLS + SASL`；商户回调 `HTTPS TLS 1.3` | 脱敏卡摘要、复式记账凭证、签名回调体 | **否** | 零 PAN/SAD 落库；`notify-rpc` 内置 SSRF 防护阻断内网段与 `169.254.169.254` |
| **20~21** | `商户/运营` → `payin` → `channel-rpc` → `PSP` | 公网 `TLS 1.3` | 平台单号、上游交易号、`arn`、`network_token`、退款/请款额 | **否** | 退款、请款（Capture）与撤销（Void）均基于交易引用号完成，全程不涉及 PAN |
| **22** | `运营/商户后台` → `admin_api`/`portal` → `analytics-rpc` → `RDS 只读从库` | 公网 `TLS 1.3 + MFA`；内网 `gRPC mTLS` + `RDS TLS` | 订单列表、前 6 位 BIN + 末 4 位展示、对账与统计报表导出 | **否** | RBAC 权限码控制；只读从库承接导出隔离主库；导出文件强制脱敏且不含 PAN/SAD |
| **23** | `EKS 归档任务` → `RDS` → `Amazon S3 (Gateway Endpoint)` | AWS 私有内网 `TLS` + `AES-256` 加密 | 超期订单/日志加密冷归档与到期安全清理（Purge） | **否** | 按留存周期自动执行冷归档与过期数据安全擦除，避免超期数据滞留（Req 3.2.1） |

---

## 5. 加密架构与账户数据存储矩阵（Req 3.1 / 3.2 / 3.5 / 3.6.1.1）

### 5.1 加密架构与自托管 Vault 密钥治理规范（Service Provider 专属 — Req 3.6.1.1）

| 加密范围 | 密码算法与安全协议 | 密钥强度 | 密钥托管与生命周期管理 |
| :--- | :--- | :--- | :--- |
| **开放公网传输加密（南北向）** | `TLS 1.3`（最低兼容 `TLS 1.2` AEAD 套件，禁用 SSLv3/TLS 1.0/1.1/CBC/RC4） | RSA ≥ 2048-bit / ECDSA P-256+ | AWS Certificate Manager（ACM）统一托管公网证书并自动续期 |
| **VPC 内网服务间与数据层传输** | `gRPC mTLS` / `RDS TLS` / `ElastiCache TLS` / `MSK TLS` / `Vault mTLS` | TLS 1.2+ / 256-bit 会话密钥 | EKS Service Mesh / 私有 CA 自动签发与短周期轮换 |
| **应用层敏感凭据列加密**（上游 MID 密钥、代理密码、2FA 密钥） | `pkg/crypto.VersionedAEAD`（`AES-256-GCM`） | 256-bit DEK + 随机 96-bit Nonce | 版本化密钥环由**自托管 HashiCorp Vault 集群（3 节点 Raft + Shamir 3-of-5 门限解封，满足分知识与双人控制）**统一托管；经 Vault Agent 内存卷（`tmpfs`）注入 Pod 内存，零磁盘明文落盘；支持多版本（`v1`/`v2`）在线重加密与年度强制轮换 |
| **内部运营网关双向签名**（`platform_admin` ↔ `admin_api`） | `HMAC-SHA256` + ±60s 防重放窗口 | ≥ 256-bit（≥ 32 字节） | 自托管 HashiCorp Vault 托管并注入内存，支持双版本平滑轮换 |
| **商户 OpenAPI / Webhook 签名** | `RSA2 (SHA256withRSA)` / `Ed25519` / `HMAC-SHA256` | RSA ≥ 2048-bit / Ed25519 256-bit | 平台签名私钥由自托管 HashiCorp Vault 托管与注入，严禁明文落盘或入日志 |
| **持久化静态数据加密** | AWS 原生透明静态加密（`AES-256 Encryption at Rest`） | 256-bit | Amazon RDS、ElastiCache、MSK、EBS 卷、S3 快照与防篡改审计桶全部开启原生 AES-256 静态加密 |

### 5.2 账户数据分类与留存销毁矩阵（Req 3.1 / 3.2 / 3.3 / 3.4）

| 数据元素 | PCI 数据分类 | 平台是否存储 | 物理存储位置 | 保护机制 | 留存周期与销毁策略 |
| :--- | :--- | :-: | :--- | :--- | :--- |
| **主账号（明文 PAN）** | CHD | **否（严禁存储）** | 无 | 不进入 AWS VPC；应用层 `pkg/mask` 兜底脱敏拦截 | 0 秒（不接收、不留存） |
| **安全码（CVV / CVC / CID）** | SAD | **否（严禁存储）** | 无 | 数据库无字段定义，日志强制脱敏拦截 | 0 秒（绝对禁止授权后保留） |
| **全磁道数据 / PIN 密文块** | SAD | **否（不适用）** | 无 | 线上无卡（CNP）架构，完全不涉及 | 不适用 |
| **截断卡号（前 6 位 BIN + 末 4 位）** | 允许留存的截断元数据 | **是** | `trade_payin.t_payin_card_ext`、`trade_risk.t_risk_card_profile` | 严格遵循 PCI SSC 截断规范（16 位卡最多保留前 6 + 末 4，杜绝 8+4 还原风险）+ RDS AES-256 静态加密 | 按订单及争议取证法规周期留存，到期加密归档 S3 后安全销毁 |
| **持卡人姓名与卡片有效期（`card_holder_name`、`card_exp_month`/`year`）** | 无 PAN 关联的交易辅助元数据 | **是** | `trade_payin.t_payin_card_ext` | 依据 PCI DSS v4.0.1 规范，在不存储 PAN 的前提下单独留存不构成受保护主账号组合；仅用于拒付申诉与交易核验 + RDS AES-256 静态加密 | 随订单及拒付举证周期留存，到期加密归档并安全销毁 |
| **卡片指纹（`card_fingerprint`）** | 不可逆单向标识 | **是** | `t_payin_card_ext`、`t_risk_card_profile` | 上游 PSP 生成的不可逆标识，无法还原 PAN | 按风控画像生命周期定期清理 |
| **网络令牌（`network_token`）** | 令牌化数据 | **是（按通道）** | `t_payin_card_ext.network_token` | 受上游商户上下文约束 + RDS AES-256 静态加密 | 随交易生命周期管理与清理 |
| **3DS 认证证据（`eci`/`cavv`/`ds_trans_id`）** | 认证举证数据 | **是** | `t_payin_card_ext` | 无明文 PAN 关联 + RDS AES-256 静态加密 | 按卡组织拒付申诉窗口（180~540 天）留存 |
| **通道报文与审计日志** | 运维与合规审计日志 | **是（强制脱敏）** | `t_channel_*_log`、OpenSearch SIEM、S3 Object Lock | 写前经 `pkg/mask.SanitizeMap` 清洗；S3 WORM 防篡改 | 在线热存 ≥ 3 个月；S3 Object Lock 不可篡改留存 ≥ 12 个月（Req 10.5.1） |

---

## 6. 支付页脚本完整性与篡改监测（Req 6.4.3 & Req 11.6.1）

针对承载托管收银台跳转页的 `web/checkout`（Amazon S3 私有桶 + CloudFront OAC）：

1. **授权脚本管理与完整性校验（Req 6.4.3）**：
   - `web/checkout` 实施零第三方营销/统计脚本策略，维护经正式变更审批的《支付页授权脚本清单（Script Inventory）》，逐项记录脚本来源与业务必要性；
   - 通过 Amazon CloudFront Response Headers Policy 强制下发严格 `Content-Security-Policy (CSP)`（`default-src 'none'; script-src 'self' <受托PSP白名单域名>; frame-ancestors 'none'; base-uri 'self'`）、`Strict-Transport-Security` 与 `X-Content-Type-Options: nosniff`；
   - 所有外部引入脚本（如有）均配置 `integrity="sha384-..."`（SRI）哈希校验。
2. **变更与篡改自动化监测机制（Req 11.6.1）**：
   - 部署独立于发布流水线的自动化合成探针（AWS CloudWatch Synthetics Canary / 专用合规监测任务），按固定周期校验终端接收到的 HTTP 安全响应头与页面 JS/HTML 完整性指纹；
   - 检测到任何非变更窗口内的响应头缺失或内容篡改时，实时向 AWS Security Hub 与安全响应值班通道发送高优先级告警并自动立案处置。

---

## 7. 三方合规责任共担矩阵（Req 12.8 & Req 12.9）

| 合规控制域 | AWS（底层云基础设施 — AWS PCI L1 AOC） | `trade_go`（Level 1 Service Provider） | 下游接入商户（Merchant） |
| :--- | :--- | :--- | :--- |
| **物理安全与数据中心门禁（Req 9）** | 全面负责 AWS 数据中心物理与环境安全 | 继承 AWS PCI L1 AOC 并每年通过 AWS Artifact 核验 | 负责商户自身办公及终端物理安全 |
| **AWS VPC / EKS / RDS / 自托管 Vault / 审计** | 负责托管云服务底层及虚拟化隔离 | 全面负责 VPC 分段、NSC 规则、HashiCorp Vault 密钥治理与轮换、SIEM 12 个月留存、漏洞扫描及每 6 个月分段渗透测试 | 不涉及 |
| **明文 PAN / CVV 采集、传输与存储** | 不涉及 | 采用第三方 PCI L1 PSP Hosted Checkout，不接触明文 PAN/CVV；每年核验上游 PSP AOC 与责任矩阵 | 严禁商户侧私自采集或向 `trade_go` 透传明文 PAN/CVV |
| **API 接入鉴权与商户门户安全** | 不涉及 | 提供代收/代付独立公钥验签、IP 白名单、防重放、GA 2FA 与 RBAC 机制 | 妥善保管商户私钥、维护 API 白名单并定期轮换密钥 |
| **面向客户的合规书面承诺（Req 12.9.1 / 12.9.2）** | 向 `trade_go` 提供年度 AOC 及责任共担文档 | 书面承诺保护其所控制及影响范围内的账户数据安全，按要求向接入商户提供年度 **PCI DSS L1 AOC**、责任矩阵及合规状态支持 | 依据自身接入形态完成对应等级的 PCI 评估 |
