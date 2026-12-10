# `trade_go` AWS 网络架构与分段隔离文档（PCI DSS v4.0.1）

> **标准依据**：PCI DSS v4.0.1（Service Provider Level 1）  
> **适用条款**：Requirement 1.2.3、Requirement 1.2.5、Requirement 1.2.7、Requirement 1.3、Requirement 1.4、Requirement 8.4、Requirement 10.6、Requirement 10.7.1 & 10.7.2、Requirement 11.3、Requirement 11.4.5 & 11.4.6、Requirement 11.5.1.1  
> **基础设施环境**：Amazon Web Services（AWS Multi-AZ 3 可用区生产 VPC + Amazon EKS）

---

## 1. 文档受控信息与评审记录（Requirement 1.2.3）

| 属性 | 内容 |
| :--- | :--- |
| **文档编号** | `PCI-DOC-NET-001` |
| **文档版本** | `v1.0` |
| **评估实体类型** | 第三方支付服务商（Third-Party Service Provider — Level 1） |
| **适用网络环境** | AWS 生产 Multi-AZ VPC（跨 3 个可用区 `AZ-a` / `AZ-b` / `AZ-c`，EKS 命名空间 `acquiring`；开发/测试/沙盒环境部署于独立 AWS 账户与独立 VPC，与生产完全隔离 — Req 6.5.3） |
| **无线网络声明（Req 1.2.3）** | **生产云环境不存在任何无线网络（No Wireless Networks）**。所有生产计算与数据节点均托管于 AWS 私有 VPC，无任何无线接入点（AP）与评估范围网络连接 |
| **文档责任部门** | 云基础架构与网络安全部 / 信息安全与合规部 |
| **复审周期** | 每 6 个月至少评审一次，或于 VPC 拓扑、安全组、Network Firewall、EKS NetworkPolicy 发生重大变更时同步更新 |
| **发布日期** | `2026-12-09` |

### 版本与评审记录表

| 版本 | 日期 | 评审责任人 | 变更摘要 | 状态 |
| :--- | :--- | :--- | :--- | :--- |
| `v1.0` | `2026-12-09` | 网络架构负责人 / CISO | 正式发布：明确 AWS Multi-AZ 分层网络拓扑、NSC-01~NSC-06 安全边界控制、自托管 Vault 密钥接入及 Level 1 安全运维控制 | 正式发布（Active） |

---

## 2. AWS 生产网络架构与分段隔离拓扑图（Requirement 1.2.3）

> **安全边界原则**：所有跨信任域流量均必须穿越对应编号的网络安全控制节点（**`NSC-01` ~ `NSC-06`**）；每一层安全控制末尾均执行 **`Implicit Deny All`（默认拒绝一切未显式放行的出入站连接）**。

![PCI DSS v4.0.1 Req 1.2.3 AWS 生产网络架构与分段隔离拓扑图](./diagrams/03_pci_network_segmentation_aws.svg)

<details>
<summary>展开查看网络拓扑 Mermaid 源码</summary>

```mermaid
flowchart TB
    subgraph UntrustedNet["不可信网络区 (Untrusted Networks / Public Internet)"]
        direction LR
        ExtOps["内部运营 & 运维终端
        固定办公出口 IP"]
        ExtMerch["接入商户系统 & 门户浏览器"]
        ExtUser["终端持卡人浏览器"]
        ExtPSP["第三方 PCI L1 PSP / 卡组织
        固定回调出口 IP 白名单"]
    end

    subgraph EdgeAWS["NSC-01: AWS 全球边缘安全层 (AWS Shield Advanced + AWS WAF + CloudFront)"]
        direction LR
        WAF["NSC-01A: AWS WAF + ACM TLS 1.3
        托管规则 + CC限流 + 地理/IP白名单"]
        CF["NSC-01B: Amazon CloudFront + S3 私有桶 (OAC)
        web/admin | web/portal | web/checkout
        强 CSP / HSTS / SRI (Req 6.4.3)"]
    end

    subgraph AWSVPC["AWS Production VPC (Multi-AZ: AZ-a / AZ-b / AZ-c，网段 10.20.0.0/16，零无线网络)"]
        direction TB

        subgraph PublicSub["DMZ 公有子网 (Public Subnets: 10.20.0.0/20，仅部署边缘 LB / NAT / Firewall)"]
            direction LR
            NSC02["NSC-02: AWS ALB + EKS Ingress / OpenResty
            仅允许 WAF/CloudFront 托管前缀列表回源
            admin.domain.com (403封禁 /internal/*)
            api / portal / cb / pay.domain.com"]
            NSC06["NSC-06: AWS Client VPN + MFA + SSM Session Manager
            硬件/TOTP MFA 强制认证 (Req 8.4)
            禁止 22/SSH 公网暴露，操作全程录屏入 S3/CloudWatch"]
            NSC04["NSC-04: AWS Network Firewall + 双路分离 NAT Gateway
            NAT-A (固定静态 EIP): 仅放行 channel -> PSP 域名/IP白名单
            NAT-B (独立 NAT): 仅放行 notify -> 商户回调 + SSRF 黑名单过滤"]
        end

        subgraph AppSub["应用私有子网 (Private App Subnets: 10.20.16.0/20，无公网 IP) — NSC-03: VPC Security Groups + EKS Calico/Cilium Default Deny-All NetworkPolicy"]
            direction TB

            subgraph AdminZone["运营双层认证隔离区 (Security-Impacting)"]
                direction LR
                PAdmin["platform_admin Pod x2+
                入站 :18087 | 内网 :18088
                TOTP MFA / 后台IP白名单 / 审批与会话"]
                AdminAPI["admin_api Pod x2+
                纯内网 ClusterIP :18090
                仅接收 platform_admin HMAC签名代理"]
            end

            subgraph EdgePods["无状态业务接入网关区 (EKS HPA)"]
                direction LR
                GW["gateway Pod x3+ :18091
                代收付独立公钥验签 / IP白名单 / 限流"]
                Portal["portal Pod x2+ :18092
                商户 JWT + GA MFA + RBAC"]
                Hook["webhook Pod x3+ :18093
                callback_token + 上游IP白名单"]
            end

            subgraph PureInner["纯内网核心微服务区 (NSC-04C: Egress Deny-All，彻底禁出公网)"]
                direction LR
                Merch["merchant-rpc x2 :19001"]
                Ledger["ledger-rpc x3 :19003
                graceful shutdown 60s"]
                Payin["payin-rpc x3+ :19004"]
                Payout["payout-rpc x2+ :19005"]
                Risk["risk-rpc x2+ :19006"]
                Analytics["analytics-rpc x2 :19009
                连 RDS 只读从库"]
            end

            subgraph EgressPods["受控外联服务区 (仅允许经对应 NSC-04 路由出网)"]
                direction LR
                Chan["channel-rpc x3+ :19002 & channel_job
                唯一上游通道外呼出口 (NAT-A)"]
                Notify["notify-rpc x2+ :19007
                商户回调 + SSRF 拦截器 (NAT-B)"]
            end
        end

        subgraph DataSub["私有数据子网 (Private Data Subnets: 10.20.48.0/20，严格无公网路由) — NSC-05: Subnet NACL + DB Security Group + 分库独立账号"]
            direction LR
            RDS[("Amazon RDS for MySQL 8.0 Multi-AZ :3306
            主库 + 跨AZ备库 + 只读从库
            传输 TLS 1.2+ | AES-256 静态加密
            trade_go 8业务库 + platform_admin 独立库 (9套最小权限账号)")]
            Redis[("Amazon ElastiCache Redis 7 Multi-AZ :6379
            In-Transit TLS + AUTH + AES-256 静态加密")]
            MSK[("Amazon MSK Kafka KRaft 3-AZ :9092
            TLS + SASL/IAM 认证 + 静态加密")]
            S3Arch[("Amazon S3 Gateway Endpoint
            加密备份快照 / Binlog 跨区复制 / 导出文件")]
        end

        subgraph SecSub["安全支撑与管理私有子网 (Private Mgmt Subnets: 10.20.32.0/20，纯内网访问，零公网暴露)"]
            direction LR
            Vault["自托管 HashiCorp Vault 集群 (:8200 mTLS)
            3 节点 Raft + Shamir 3-of-5 门限解封
            Vault Agent 内存卷注入密钥环与凭据"]
            SIEM["CloudTrail + CloudWatch + OpenSearch SIEM
            VPC Flow Logs + S3 Object Lock WORM >=12个月"]
            NTP["Amazon Time Sync Service
            169.254.169.123 冗余时钟同步 (Req 10.6)"]
            SecDetect["GuardDuty / Security Hub / AWS Config / Inspector
            EKS 运行时 FIM + 安全控制故障告警 (Req 10.7 / 11)"]
        end
    end

    ExtOps -- "HTTPS 443" --> WAF
    ExtOps -- "HTTPS 443" --> CF
    ExtOps -- "Client VPN + MFA" --> NSC06
    ExtMerch -- "HTTPS 443" --> WAF
    ExtMerch -- "HTTPS 443" --> CF
    ExtUser -- "HTTPS 443 支付页" --> CF
    ExtUser -- "HTTPS 443 3DS回跳" --> WAF
    ExtPSP -- "HTTPS 443 (上游白名单)" --> WAF

    WAF -- "HTTPS TLS 1.3 回源" --> NSC02

    NSC02 -- ":18087" --> PAdmin
    PAdmin -- "HMAC-SHA256 :18090" --> AdminAPI
    AdminAPI -. "内网审计 :18088" .-> PAdmin

    NSC02 -- ":18091" --> GW
    NSC02 -- ":18092" --> Portal
    NSC02 -- ":18093" --> Hook

    AdminAPI -- "gRPC mTLS :19001-19007/:19009" --> PureInner
    AdminAPI -- "gRPC mTLS :19002/:19007" --> EgressPods
    GW -- "gRPC mTLS :19001/:19004/:19005" --> PureInner
    Portal -- "gRPC mTLS" --> PureInner
    Portal -- "gRPC mTLS :19002/:19007" --> EgressPods
    Hook -- "gRPC mTLS :19004/:19005" --> PureInner
    Hook -- "gRPC mTLS :19002" --> EgressPods
    PureInner -- "gRPC mTLS :19002/:19007" --> EgressPods

    Chan -- "NAT-A 固定静态 EIP" --> NSC04
    Notify -- "NAT-B 独立 NAT" --> NSC04
    NSC04 -- "HTTPS 443 (Network Firewall 域名白名单)" --> ExtPSP
    NSC04 -- "HTTPS 443 (SSRF 拦截)" --> ExtMerch

    PureInner -- "TLS :3306/:6379/:9092" --> DataSub
    EgressPods -- "TLS :3306/:6379/:9092" --> DataSub
    EdgePods -- "TLS :6379" --> Redis

    NSC06 -. "SSM 无跳板 SSH/K8s 受控运维" .-> AppSub
    NSC06 -. "工单审批只读排障" .-> DataSub
    DataSub -. "Vault :8200 mTLS / 审计日志 / NTP" .-> SecSub
```

</details>

---

## 3. AWS Multi-AZ VPC 子网分段与路由设计（Requirement 1.4.4）

生产 VPC 跨越同一 AWS Region 内 3 个独立可用区（`AZ-a`、`AZ-b`、`AZ-c`），实现高可用与三层逻辑隔离（具体 AWS 资源 ID 与安全组清单见配套《生产资产与 NSC 规则台账》）：

| 子网层级 | 网段规划（跨 3 AZ 均分） | 路由表（Route Table）约束 | 公网 IP | 托管 AWS 资源 |
| :--- | :--- | :--- | :-: | :--- |
| **DMZ 公有子网（Public Subnets）** | `10.20.0.0/20`（`0.0/22`、`4.0/22`、`8.0/22`） | `0.0.0.0/0 -> Internet Gateway (IGW)` | 仅 ALB / NAT EIP | AWS ALB、AWS Network Firewall Endpoints、双路分离 NAT Gateway（NAT-A / NAT-B） |
| **应用私有子网（Private App Subnets）** | `10.20.16.0/20`（`16.0/22`、`20.0/22`、`24.0/22`） | 无直接 IGW 路由；仅受控外联节点组/Pod 经 AWS Network Firewall 路由至对应 NAT Gateway；访问 AWS 托管服务统一经 **VPC Endpoints (PrivateLink)** | **无** | Amazon EKS Worker Nodes（`platform_admin` 及 `trade_go` 13 个微服务与守护进程，按 Pod Security Group 分层隔离） |
| **私有数据子网（Private Data Subnets）** | `10.20.48.0/20`（`48.0/22`、`52.0/22`、`56.0/22`） | **无 IGW 且无 NAT 路由**（仅限 VPC 本地路由 `10.20.0.0/16` 与 S3 Gateway Endpoint） | **无** | Amazon RDS MySQL 8.0 Multi-AZ + 只读从库、ElastiCache Redis 7 Multi-AZ、Amazon MSK (3-AZ) |
| **安全支撑私有子网（Private Mgmt Subnets）** | `10.20.32.0/20`（`32.0/22`、`36.0/22`、`40.0/22`） | 纯私有路由 + AWS PrivateLink 终端节点（CloudWatch、SSM、STS、ECR） | **无** | **自托管 HashiCorp Vault 集群（3 节点 Raft，`:8200`）**、OpenSearch SIEM、内网扫描组件、AWS PrivateLink Interface Endpoints |

---

## 4. 网络安全控制（NSC）规则与端口业务合理性清单（Req 1.2.5 / 1.3.1 / 1.3.2）

> **默拒与复核机制**：全部 NSC 层级（AWS WAF、VPC NACL、Security Groups、AWS Network Firewall、EKS NetworkPolicy）均遵循 **`Default Deny-All`**，仅放行下表具备明确业务合理性的端口与协议，且每 6 个月执行一次完整规则审查与签字留档（Req 1.2.7）。

| NSC 编号 | 控制实体（AWS / K8s） | 方向 | 源（Source） | 目标（Destination） | 端口 / 协议 | 业务合理性与安全校验（Req 1.2.5） |
| :--- | :--- | :-: | :--- | :--- | :---: | :--- |
| **NSC-01A** | AWS WAF（Block 拦截模式）& Shield Advanced | 入站 | `0.0.0.0/0`（公网） | CloudFront / ALB（`api`、`portal`、`cb`、`pay`） | `TCP 443 (HTTPS TLS 1.3)` | 商户 OpenAPI、门户、上游回调与支付跳转页唯一公网加密入口；禁用 TLS 1.0/1.1 与弱套件，启用主动拦截模式防 Web 攻击（Req 6.4.2） |
| **NSC-01A** | AWS WAF IP Set | 入站 | 企业固定办公出口 IP / VPN | ALB (`admin.domain.com`) | `TCP 443 (HTTPS TLS 1.3)` | 仅允许授权企业出口访问运营后台，收敛公网暴露面 |
| **NSC-01B** | CloudFront OAC + S3 Bucket Policy | 入站 | CloudFront Origin Access Control | Amazon S3 私有静态桶（`web/admin`、`web/portal`、`web/checkout`） | `HTTPS 443 (私有 OAC)` | S3 全面开启 Block Public Access，禁止公网直访；强制下发 `CSP`、`HSTS` 与 `SRI` 安全策略 |
| **NSC-02** | ALB Security Group + EKS Ingress | 入站 | AWS WAF / CloudFront 托管前缀列表 | DMZ ALB → `platform_admin :18087`、`gateway :18091`、`portal :18092`、`webhook :18093` | `TCP 18087, 18091-18093` | 仅放行 WAF/CloudFront 合法回源；Ingress 显式 `403` 拦截 `/internal/*`；严禁路由直达 `admin_api :18090` |
| **NSC-03** | EKS Calico/Cilium NetworkPolicy + Pod SG | 东西 | `platform_admin` Pod | `admin_api` Pod | `TCP 18090 (HTTP/mTLS)` | 内部运营统一网关反向代理；叠加 HMAC-SHA256 双向签名（±60s 防重放）与 `acquiring.*` 权限码校验 |
| **NSC-03** | EKS NetworkPolicy + Pod SG | 东西 | `admin_api` Pod | `platform_admin` Pod | `TCP 18088 (HTTP/mTLS)` | 内部高敏操作审计上报（`/internal/v1/operation-audits`）与运营账号展示名批量查询 |
| **NSC-03** | EKS NetworkPolicy + Pod SG | 东西 | 接入网关 Pod & 交易编排 Pod | 8 个业务 RPC Pod（按最小调用矩阵逐一放行） | `TCP 19001-19007, 19009 (gRPC mTLS)` | 严控东西向访问权限（如 `gateway` 仅允许访问 `19001`/`19004`/`19005`，禁止直连 `19002 channel` 或 `19003 ledger`） |
| **NSC-03** | VPC Security Group + PrivateLink | 东西 | EKS 工作负载 Pod | 自托管 HashiCorp Vault (`:8200`)、AWS VPC Endpoints（CloudWatch / S3）、NTP `169.254.169.123` | `TCP 8200 (mTLS)`, `TCP 443`, `UDP 123` | 经内网 mTLS 从 Vault 拉取版本化密钥环与凭据至内存卷（`tmpfs`），并完成审计日志外送与时间同步 |
| **NSC-04A** | AWS Network Firewall + NAT-A（固定静态 EIP） | 出站 | `channel-rpc` & `channel_job` Pod | 上游 PCI L1 PSP 域名/IP 白名单 | `TCP 443 (HTTPS TLS 1.3)` | 系统唯一上游通道外联出口；固定静态 EIP 报备上游加白；Network Firewall 审计 SNI/DNS 阻断非授权外联（Req 11.5.1.1） |
| **NSC-04B** | AWS Network Firewall + NAT-B | 出站 | `notify-rpc` Pod | 商户合法公网回调地址 | `TCP 443 (HTTPS TLS 1.2+/1.3)` | 异步投递商户交易结果通知；应用层 `pkg/httpx` 与出站防火墙双重阻断私有网段及 `169.254.169.254`（强制 IMDSv2）防 SSRF |
| **NSC-04C** | EKS Egress NetworkPolicy + Pod SG | 出站 | `merchant` / `ledger` / `payin` / `payout` / `analytics` Pod | `0.0.0.0/0`（公网） | **DENY ALL** | 金融核心与账务服务彻底禁止访问公网（`risk` 启用三方风控时仅按单一白名单域名受控放行；非交易辅助数据通过内部安全通道离线同步） |
| **NSC-05** | Data Subnet NACL + RDS/ElastiCache/MSK SG | 数据 | 8 个业务 RPC Pod + `platform_admin` Pod（按域最小绑定） | `RDS :3306`、`ElastiCache :6379`、`MSK :9092` | `TCP 3306, 6379, 9092 (TLS)` | 叠加 9 套独立 MySQL 最小权限账号（`trade_go` 8 个业务库 + `platform_admin` 独立公共运营库，单账号仅授权本域数据库），从网络层与库权限层双重防跨库 |
| **NSC-06** | AWS Client VPN + IAM Identity Center + SSM Session Manager | 管理 | 授权运维终端（公司 IP + 硬件/TOTP MFA） | EKS 控制面私有终端 / Vault 管理端点 / 运维管理通道 | `TCP 443 (TLS + MFA)` | 满足 Req 8.4 所有非控制台管理强制 MFA；关闭公网 22/SSH；全部运维会话录像自动归档至 S3 Object Lock |
| **DEFAULT** | 全链路所有 NSC 层级 | 双向 | `ANY` | `ANY` | `ANY` | **Implicit Deny All — 丢弃未显式放行流量并将拒绝日志汇聚至 SIEM** |

---

## 5. Service Provider Level 1 专属安全与网络运行控制（Req 8 / 10 / 11 / 12）

针对 PCI DSS v4.0.1 Service Provider Level 1 专项要求，本 AWS 生产架构实施以下持续性安全控制：

| PCI DSS v4.0.1 条款 | 标准要求概述 | AWS + `trade_go` 实施控制 |
| :--- | :--- | :--- |
| **Req 8.4.2 & 8.6** | 所有访问评估范围及非控制台管理接入强制 MFA；严格管控系统/应用账号凭据 | AWS 控制台与 Client VPN 强制硬件/TOTP MFA；`platform_admin` 与 `portal` 强制 GA 2FA；EKS Pod 全面采用 K8s Auth / IRSA（零静态 AK/SK），EC2 节点强制开启 **IMDSv2** |
| **Req 10.5.1 & 10.6** | 审计日志防篡改留存 ≥ 12 个月（在线即时可查 ≥ 3 个月）；全环境统一权威时钟源 | CloudTrail（多区域完整性校验）、VPC Flow Logs、WAF/Network Firewall 日志、Vault 审计日志及 EKS/RDS 审计日志汇聚至 OpenSearch SIEM（热存 ≥ 90 天）并同步写入 **Amazon S3 Object Lock（Compliance Mode，保留 ≥ 365 天）**；所有节点同步 **Amazon Time Sync Service (`169.254.169.123`)** 统一 UTC |
| **Req 10.7.1 & 10.7.2** | **Service Provider 专属**：关键安全控制系统故障必须实时检测、告警并及时响应恢复 | 通过 AWS Security Hub + AWS Config + CloudWatch Alarms + EventBridge 对 WAF、AWS Network Firewall、GuardDuty、CloudTrail、Vault 健康状态、日志采集器、FIM 及分段策略实施持续心跳与状态监控，异常发生后 5 分钟内触发 P0 安全告警并启动事件响应流程 |
| **Req 11.3.1 & 11.3.2** | 每季度内网漏洞扫描、每季度经认证 ASV 外网漏洞扫描（Passing）及重大变更后重扫 | 内网依托 **Amazon Inspector** 持续扫描 ECR 镜像与 EKS/EC2 节点；公网暴露域名（`admin`/`api`/`portal`/`cb`/`pay`）及静态出口 EIP 每季度由 PCI 认证 ASV 完成扫描并留存 Passing 报告 |
| **Req 11.4.5 & 11.4.6** | **Service Provider 专属**：每 6 个月执行一次网络分段有效性验证渗透测试 | 由具备资质的独立安全评估方每 6 个月执行一次外网、内网渗透测试及网络分段隔离验证测试，验证 DMZ、应用私有子网、私有数据子网与外部网络边界的有效性并留存报告 |
| **Req 5.2 & 5.3 / Req 6.4.2** | 反恶意软件保护与公网 Web 应用自动化防护 | 开启 **Amazon GuardDuty Malware Protection** 与 **Amazon ECR Enhanced Scanning** 容器镜像漏洞门禁；**AWS WAF 强制运行于主动拦截（Block）模式**，自动化阻断 SQLi / XSS / 异常爬虫与已知 Web 漏洞利用 |
| **Req 11.5.1.1** | **Service Provider 专属**：检测、告警并阻断隐蔽恶意软件通信通道 | 开启 **Amazon GuardDuty（含 EKS Runtime Monitoring）** 与 **AWS Network Firewall 出站域名白名单及 DNS 威胁情报过滤**，结合核心微服务默认 Egress Deny-All 策略阻断异常外联 |
| **Req 12.4.1 / 12.4.2 / 12.5.2.1** | **Service Provider 专属**：高管治理、每季度合规运维复核与**每 6 个月 PCI 范围确认** | 管理层正式任命 PCI 合规负责人，每季度完成日志审查、NSC 变更核对、漏洞修复与安全控制运行状态复核；每 6 个月完成一次书面 PCI 评估范围确认（Scope Confirmation）并签字归档 |
