# `trade_go` PCI DSS v4.0.1 Service Provider Level 1 系统设计补足与整改清单（内部文档）

> **机密等级**：内部机密 — **仅供内部研发、云运维（SRE）与安全合规团队使用，严禁发送给外部 QSA 或第三方审核人员**。  
> **配套对外文档**：`PCI-DOC-ARCH-001_系统架构与持卡人数据流文档.md`、`PCI-DOC-NET-001_AWS网络架构与分段隔离文档.md`。  
> **文档目的**：对照 PCI DSS v4.0.1 Service Provider Level 1（ROC）强制条款及上述两份对外文档中声明的目标控制状态，逐项排查 `trade_go` 当前代码仓与待落地 AWS 生产环境的真实差距，形成可分工、可验收的工程整改清单。

---

## 1. 优先级总览与整改路线图

| 优先级 | 分类说明 | 核心影响 | 建议完成节点 |
| :-: | :--- | :--- | :--- |
| **P0（阻断项）** | 破坏零 PAN/零出站边界、明文通信/密钥或违反 Level 1 刚性红线 | QSA 现场评估直接判定 **Not in Place**，无法通过 ROC | 生产上线与 QSA 预评估前必须全部闭环 |
| **P1（必选项）** | PCI DSS v4.0.1 强制技术控制项（支付页防篡改、安全控制故障告警、mTLS/SIEM/ASV 等） | 需在正式评估窗口前稳定运行并积累运行日志与告警证据 | QSA 现场评估前至少提前 1~3 个月上线运行 |
| **P2（治理与文档）** | 资产清单替换、第三方 AOC 收集、半年分段测试、季度复核台账 | QSA 抽样查验制度与周期性执行证据 | 正式评审前完成首轮留证并建立常态化日历 |

---

## 2. 后端代码与系统设计补足项（后端研发负责人）

### [P0-0] 生产 PCI 范围彻底移除 `im-rpc` 与公网 IM 群审批链路（方案 A 落地）
- **现状核查**：当前代码仓存在 `app/im/`（`im-rpc :19008` + `trade_im` 库，持有 `LedgerRpc`/`PayinRpc`/`PayoutRpc` 调用权），且 [app/webhook/internal/handler/routes.go](../../app/webhook/internal/handler/routes.go) 暴露了 `/webhook/im/:platform/:bot_code` 公网回调路由。
- **合规冲突**：Telegram / Lark / Slack 均无 PCI DSS Level 1 资质，无法满足 Req 8.3/8.4（强密码、15 分钟超时、强制 MFA、离职即时吊销）与 Req 12.8（第三方服务商合规），通过第三方聊天软件反向触发评估范围内核心交易/账务写操作会被 QSA 直接判定严重不符合项。
- **补足方案**：
  1. **不部署入 PCI 生产集群**：AWS PCI 生产 EKS 集群不部署 `im-rpc`，RDS 不创建 `trade_im` 库，不开放 `NAT-C` 出口；
  2. **关闭公网 IM 回调入口**：在 `app/webhook` 中移除或按 `Mode == "pro"` 强制关闭 `/webhook/im/:platform/:bot_code` 路由与 `ImRpc` 依赖；
  3. **审批链路全量收口后台**：将大额/短时突发代付二次确认审批、预支/内充审批全部收口至 `platform_admin` + `admin_api`（享受企业 IP 白名单 + 硬件/TOTP MFA + RBAC + 不可篡改审计）；
  4. **运维告警单向解耦**：纯技术监控告警（通道熔断、5xx 升高、安全控制失效等，**严禁含任何卡元数据/交易明细/PII**）由 AWS CloudWatch / Security Hub / Alertmanager 单向推送至企业告警通道。
- **验收标准**：生产环境无 `im-rpc` 实例与 `19008` 端口监听，`webhook` 请求 `/webhook/im/*` 返回 `404/403`，大额代付二次确认可在 `platform_admin` 完整闭环审批。

### [P0-1] 剥离 `ledger-rpc` 对外部 `date.nager.at` 的公网直连外呼
- **现状核查**：[app/ledger/rpc/etc/ledger.yaml](../../app/ledger/rpc/etc/ledger.yaml) 配置了 `HolidaySync.BaseURL: "https://date.nager.at"`，意味着 `ledger-rpc` 存在访问公网 HTTP 的路径。
- **合规冲突**：对外文档已声明 `ledger-rpc` 等核心资金服务位于纯内网 `NSC-04C` 区，执行严格 **Egress Deny-All**；若 `ledger-rpc` 开公网出口，将直接破坏核心账务零出站隔离红线。
- **补足方案**：
  1. 生产配置中关闭 `ledger-rpc` 的公网定时拉取开关；
  2. 改为**年度离线 JSON 导入接口**（通过 `admin_api` 运营后台导入或由安全支撑区独立一次性同步脚本写入 `trade_ledger` 节假日表），确保 `ledger-rpc` 进程 100% 无公网出站依赖。
- **验收标准**：在 K8s Egress Deny-All NetworkPolicy 生效状态下，`ledger-rpc` 启动与全量核心任务运行零网络报错。

### [P0-2] 补齐数据库连接、Redis、Kafka 及 gRPC 的生产级 TLS / mTLS 支持
- **现状核查**：当前 `app/*/rpc/etc/*.yaml` 及 `app/gateway/etc/gateway.yaml` 中的 MySQL DSN（`?charset=utf8mb4&parseTime=true&loc=UTC`）、Redis、Kafka 与 gRPC 默认均未显式开启 TLS。
- **合规冲突**：PCI DSS v4.0.1 Req 3.6.1.1 & Req 4.2.1 要求对外文档中声明的加密传输与生产实际配置完全一致。
- **补足方案**：
  1. **Amazon RDS MySQL**：生产 DSN 强制追加 `&tls=true`（校验 AWS RDS CA 证书），并在 RDS Parameter Group 开启 `require_secure_transport=ON`；
  2. **Amazon ElastiCache Redis**：在 `go-zero` Cache / `pkg/redisx` 配置中补齐 `Tls: true` 及 `Pass` 注入；
  3. **Amazon MSK Kafka**：`pkg/outbox` 与消费者客户端补齐 TLS + SASL/SCRAM 或 AWS MSK IAM 认证支持；
  4. **服务间 gRPC**：通过 AWS EKS Service Mesh（如 Istio / Cilium mTLS）实现全东西向透明 mTLS，无需侵入业务代码。
- **验收标准**：关闭 MySQL 非 TLS 端口与 Redis 非加密连接后，全链路下单/回调/入账压测通过。

### [P0-3] 生产环境鉴权开关强校验（Fail-Fast）与本地默认密钥防误用
- **现状核查**：
  - [app/gateway/etc/gateway.yaml](../../app/gateway/etc/gateway.yaml) 默认 `Auth.Enabled: false`；
  - [app/admin_api/etc/admin_api.yaml](../../app/admin_api/etc/admin_api.yaml) 默认 `PlatformInternal.Enabled: false`，且 `SigningKeys` / `JWTSecret` 含开发占位串；
  - [app/notify/rpc/etc/notify.yaml](../../app/notify/rpc/etc/notify.yaml) 含 `AllowPrivateNetwork: false`。
- **补足方案**：
  1. 在 `Mode == "pro"` 时增加**启动期强制 fail-fast 校验**：若 `gateway` 的 `Auth.Enabled == false`、`notify` 的 `AllowPrivateNetwork == true`、或任何密钥仍为开发占位值（如含 `dev-only` / `change_me` / 长度 < 32 字节），进程直接拒绝启动并报错退出；
  2. 彻底禁止生产镜像打包任何 `.local.yaml` / `.secret.yaml`，全量通过**自托管 HashiCorp Vault + Vault Agent 内存卷（`tmpfs`）**注入 Pod 内存，零磁盘明文落盘。
- **验收标准**：编写单元测试验证 `Mode=pro` 下错误安全配置必定 fail-fast 阻止启动。

### [P0-4] 严格审计与加固 `pkg/mask` 及全部入口日志防 PAN/SAD 意外泄漏
- **现状核查**：[pkg/mask/mask.go](../../pkg/mask/mask.go) 已支持基于键名的递归脱敏（`SanitizeMap`）和 `CardPAN` 掩码，但若上游 PSP 或错误接入商户将疑似 13~19 位 Luhn 合法卡号拼在非标准字段名（如 `extra`、`remark`、`raw_msg`）或纯文本错误栈中，仅靠键名匹配可能漏网。
- **补足方案**：
  1. 在 `pkg/mask` 中补充**基于正则 + Luhn 校验的纯文本 PAN 扫描脱敏器**（匹配连续 13~19 位卡号并自动掩码为前 6 后 4），应用于 `webhook` 原始报文错误日志、`channel-rpc` 异常响应落库及全局 HTTP/gRPC 日志中间件；
  2. 对上游通道 Adapter 建立 Code Review 红线与静态扫描规则，确保任何新通道绝不采集/透传明文 PAN/CVV。
- **验收标准**：构造含非标准键名 PAN/CVV 的异常报文单元测试，确认日志与 `t_channel_*_log` 中零明文残留。

### [P0-4B] 强制 16 位卡存储截断严限「前 6 位 BIN + 末 4 位」（Req 3.5.1）
- **现状核查**：[sql/trade_payin.sql](../../sql/trade_payin.sql)（`t_payin_card_ext`）与 [sql/trade_risk.sql](../../sql/trade_risk.sql)（`t_risk_card_profile`）的 `card_bin` 字段注释写为 `前6~8位`，同时同表存储 `card_last4`（后 4 位）。
- **合规冲突**：根据 PCI SSC 官方《8-Digit BIN Truncation Guidance》，对 16 位卡同时明文落库「前 8 位 + 末 4 位」仅缺 4 位（减去 Luhn 校验位仅 1,000 种可能），**不满足安全截断要求**，QSA 会直接开 Finding。
- **补足方案**：
  1. 在 `payin-rpc`、`risk-rpc` 写入 `t_payin_card_ext` 与 `t_risk_card_profile` 前，增加硬截断逻辑：只要同记录保存了 `card_last4`，`card_bin` 强制截断为最多 **6 位**；
  2. 更新两张表的 SQL 字段注释为 `卡BIN(前6位, 符合PCI截断规范)`；
  3. 同步核查 `t_payin_card_ext` 中的 `card_holder_name` 与 `card_exp_month`/`card_exp_year`：业务已确认保留，需严守**永不同表或跨表存储明文 PAN**底线。
- **验收标准**：构造上游返回 8 位 BIN + 末 4 位回调的单测，验证入库后 `card_bin` 长度 ≤ 6 位。

### [P0-5] `portal` 无状态 JWT 改造与账号安全基线对齐 PCI Req 8
- **现状核查**：
  - [app/portal/auth/jwt.go](../../app/portal/auth/jwt.go) 当前为纯无状态 HS256 JWT，默认有效期 `2 小时`，最小密钥仅校验 `16 字节`，缺少会话撤销与空闲超时能力；
  - [app/merchant/rpc/internal/logic/upsert_merchant_user_logic.go](../../app/merchant/rpc/internal/logic/upsert_merchant_user_logic.go)（第 62/126 行）当前密码最小长度仅校验 `8 位`（未校验字母+数字组合）；
  - [app/merchant/rpc/internal/logic/authenticate_merchant_user_logic.go](../../app/merchant/rpc/internal/logic/authenticate_merchant_user_logic.go)（第 97 行）当前仅在 `GaEnabled == 1` 时校验 TOTP，生产环境未强制开启 MFA；
  - 需核对 `portal` 与 `platform_admin` 参数是否满足 PCI DSS v4.0.1 Req 8 硬指标：
    - **Req 8.3.6（v4.0.1 强制）**：密码长度 **≥ 12 位**（含数字 + 字母）；
    - **Req 8.3.4**：连续登录失败 **≤ 10 次**自动锁定，锁定时长 **≥ 30 分钟**或须人工解锁；
    - **Req 8.2.8**：空闲会话超时 **≤ 15 分钟**自动注销；
    - **Req 8.2.6**：账号冻结、停用、离职或修改密码后，已有会话必须**立即吊销**；
    - **Req 8.4.2**：所有后台与商户高敏操作强制启用 MFA（不可绕过）。
- **补足方案**：
  1. 将 `NewJWTManager` 最小密钥校验提升至 **32 字节（256-bit）**；
  2. 在 Redis 维护 `portal:sess:<jti>` 活跃键（TTL = 15 分钟，每次有效请求滑动续期）与 `portal:user_ver:<uid>` 版本号，实现 15 分钟空闲自动登出及账号冻结/改密秒级失效；
  3. 密码哈希 [pkg/crypto/password.go](../../pkg/crypto/password.go) 已采用 `PBKDF2-HMAC-SHA256`（210,000 次迭代 + 16 字节随机盐），符合 Req 8.3.2，可直接保留作为合规亮点证据。

---

## 3. 前端与支付页合规补足项（前端研发负责人）

### [P0-UI] `ui-design` 原型设计稿 PCI 合规同步修正项（2026-12-10 已全部修正闭环）
- **整改结果**：对照 PCI DSS v4.0.1 红线复查并完成现有 `ui-design/` 原型全部同步修正：
  1. **[UI-1 已闭环] 支付页零卡号表单**：[ui-design/checkout.html](../../ui-design/checkout.html) 银行卡 Tab 已移除自建明文 PAN/有效期/CVC 输入表单，改为「订单摘要 + PCI L1 PSP Hosted Checkout 托管跳转（含 CSP/SRI Req 6.4.3 说明）」；
  2. **[UI-2 已闭环] 移除 IM 群双向审批**：已删除 `im-governance.html`，并从 `admin.html`、`ops-notify-im-data.js`、`notify-monitor.html`、`payout-orders.html`、`merchant-funds.html` 全量清除 Telegram/Lark 审批与群指令入口，同时在探活页补齐 7 类安全控制心跳（Req 10.7.1）；
  3. **[UI-3 已闭环] 节假日离线导入与环境隔离**：[ui-design/admin-pages/holiday-calendar.html](../../ui-design/admin-pages/holiday-calendar.html) 已补齐「导入年度离线 JSON」入口；`channel-setup.html` / `merchant-trade-config.html` / `notify-monitor.html` 已锁定生产隔离并统一为 `HashiCorp Vault / VersionedAEAD` 文案；
  4. **[UI-4 已闭环] 卡画像 6+4 截断与 Req 8 交互**：[ui-design/admin-pages/risk-data.js](../../ui-design/admin-pages/risk-data.js) 与 [ui-design/admin-pages/risk-lists.html](../../ui-design/admin-pages/risk-lists.html) 已强制截断为前 6 位 BIN + 末 4 位；`admin.html` / `merchant-create.html` / `merchant-detail.html` 已补齐 15 分钟空闲锁定倒计时、14 位强密码、强制 MFA 与会话即时吊销反馈。

### [P1-1] 完善 `web/checkout` 托管跳转页并落实 Req 6.4.3 & Req 11.6.1
- **现状核查**：当前 [web/checkout/src/App.tsx](../../web/checkout/src/App.tsx) 仅为静态占位页，尚未完成真实支付会话引导、CSP 策略及 SRI 构建流水线。
- **补足方案**：
  1. **严守零卡号表单底线**：`web/checkout` 仅展示订单摘要并执行向第三方 PCI L1 PSP Hosted Checkout 的安全跳转（或严格受限的 PSP 官方隔离 iframe），绝不自建输入 PAN/CVV 的 HTML 表单；
  2. **构建期生成 SRI 与脚本清单（Req 6.4.3）**：在 Vite 构建流程中自动输出 `script-inventory.json`（含所有 JS 文件名、SHA-384 哈希与业务用途说明），纳入每次发布的变更审批证据；
  3. **强安全响应头**：在 AWS CloudFront Response Headers Policy 配置严格 `CSP`（禁止 `unsafe-inline` / `unsafe-eval`，限定 `script-src 'self'` 及受托 PSP 域名）、`HSTS`、`X-Frame-Options`、`X-Content-Type-Options: nosniff`；
  4. **上线支付页篡改监测探针（Req 11.6.1）**：使用 AWS CloudWatch Synthetics Canary（每小时/每日）模拟浏览器访问 `pay.domain.com`，自动比对实际响应头与页面脚本哈希，漂移即触发 P0 告警。

---

## 4. AWS 云基础设施与网络隔离补足项（云运维 / SRE 负责人）

### [P0-6] 落地 AWS Multi-AZ 分层 VPC、双路分离 NAT 与 AWS Network Firewall
- **补足方案**：
  1. 按对外文档中 `NSC-01` ~ `NSC-06` 架构实际拉起 AWS Multi-AZ VPC（3 AZ），确保**私有数据子网完全无 IGW 和 NAT 路由**；
  2. 为 `channel-rpc` / `channel_job` 与 `notify-rpc` 配置**独立的 EKS NodeGroup / Pod Security Group**，并绑定两路隔离的 NAT Gateway（`NAT-A` 固定静态 EIP 供上游 PSP 加白、`NAT-B` 专供商户 Webhook）；
  3. 在出站路径部署 **AWS Network Firewall**，配置出站域名白名单与 DNS 威胁情报过滤（同时满足 **Req 1.3.2** 出站限制与 **Req 11.5.1.1** 隐蔽恶意软件通道检测）；
  4. 在 Amazon EKS 集群部署 **Calico / Cilium CNI**，默认启用 `Default Deny-All` NetworkPolicy，按服务调用依赖矩阵逐条白名单放行端口 `19001-19007, 19009` 与 `18087~18093`；
  5. 为全部 EC2/EKS 节点强制开启 **IMDSv2**（`HttpTokens=required`, `HttpPutResponseHopLimit=1`），彻底杜绝 SSRF 窃取节点 IAM 角色凭据。

### [P0-7] 自托管 HashiCorp Vault 密钥治理、8 库独立账号与原生存储加密落地
- **补足方案**：
  1. **自托管 HashiCorp Vault 集群（Req 3.6 / 3.7）**：在安全支撑私有子网（`10.20.32.0/20`）部署 3 节点 Raft 高可用 Vault 集群，初始化启用 **Shamir 3-of-5 门限解封**（5 位密钥保管人分别离线持有分片，满足分知识与双人控制），开启 Vault 审计日志接入 OpenSearch SIEM + S3 Object Lock；通过 K8s Auth + Vault Agent 内存卷（`tmpfs`）将 `VersionedAEAD` 密钥环（`v1`/`v2`）、8 库 DB 密码、HMAC 密钥与平台回调私钥注入业务 Pod，**零代码侵入且零磁盘落盘**；制定书面《密钥生命周期与门限解封 SOP》；
  2. **数据库 9 套独立最小权限账号**：在 Amazon RDS for MySQL 8.0 Multi-AZ 中为 `trade_go` 8 个业务库 + `platform_admin` 1 个独立公共运营库分别创建 9 套独立最小权限账号（如 `payin_svc` 仅授权 `trade_payin.*`，`platform_admin` 仅授权 `platform_admin_db.*`），并开启 RDS 审计日志送入 SIEM；
  3. **AWS 原生存储静态加密（零代码）**：Amazon RDS、ElastiCache、MSK、EBS 卷、S3 备份与日志桶全部勾选开启原生 **AES-256 静态加密（Encryption at Rest）**。

### [P1-2] 搭建 Service Provider 专属安全控制故障监控（Req 10.7.1 & 10.7.2）
- **补足方案**：PCI DSS Level 1 Service Provider 强制要求关键安全控制失效时**自动实时检测并告警**：
  - 使用 AWS Security Hub + AWS Config + CloudWatch Alarms + EventBridge 监控以下 7 类关键安全控制状态：
    1. AWS WAF & AWS Network Firewall 规则变更或日志断流；
    2. Amazon GuardDuty（含 EKS Runtime Monitoring）被禁用或探针离线；
    3. CloudTrail / VPC Flow Logs / OpenSearch SIEM 日志采集断流（超 5 分钟无日志即告警）；
    4. EKS 节点 FIM（文件完整性监控，如 Wazuh / Falco / OSSEC）心跳丢失；
    5. EKS NetworkPolicy / 安全组发生非授权漂移；
    6. `web/checkout` 支付页 Canary 篡改监测探针失败；
    7. Amazon Inspector 扫描计划异常。
  - 所有故障告警必须自动建单（Jira/ServiceNow）并留存故障响应与恢复记录。

### [P1-3] 防篡改集中日志留存（Req 10.5.1）与权威时钟（Req 10.6）
- **补足方案**：
  1. 创建专用的集中日志归档 S3 桶，开启 **S3 Object Lock（Compliance Mode，默认保留期 ≥ 365 天）**，接入 CloudTrail、VPC Flow Logs、WAF/Firewall 日志、EKS 应用脱敏日志、RDS 审计日志与 SSM 运维会话录像；
  2. OpenSearch SIEM 保持至少 **90 天在线热检索**；
  3. 确认所有 EKS 节点与基础组件均同步至 **Amazon Time Sync Service (`169.254.169.123`)**，统一 UTC 时区并配置时钟偏移超 1 秒告警。

### [P1-4] 运维零公网 SSH 与强制 MFA 接入（Req 8.4）
- **补足方案**：
  1. 彻底移除所有 EC2/EKS 节点的安全组 `22` 端口公网入站规则，不部署公网跳板机；
  2. 统一通过 **AWS Client VPN（对接 IdP 硬件/TOTP MFA） + AWS Systems Manager (SSM) Session Manager** 接入内网，开启会话日志全量自动写入加密 S3 桶；
  3. EKS 访问全面采用 IAM Identity Center 短期凭证 + RBAC 最小权限，禁止共享管理员账号。

### [P1-5] AWS WAF Block 拦截模式（Req 6.4.2）与容器反恶意软件（Req 5.2 / 5.3）
- **补足方案**：
  1. 确认所有公网入口的 AWS WAF 托管规则（OWASP Core / SQLi / Known Bad Inputs）处于 **Block 主动拦截模式**（非仅 Count 观察模式）；
  2. 开启 **Amazon GuardDuty Malware Protection**（对 EKS/EC2 卷与运行时进行恶意软件检测），并在 CI/CD 启用 **Amazon ECR Enhanced Scanning**，阻断含高危漏洞的镜像部署至生产。

### [P1-6] 生产与开发/测试/沙盒环境 AWS 账户级隔离（Req 6.5.3 & 6.5.4）
- **补足方案**：
  1. 使用 AWS Organizations 将生产环境（Prod Account）与开发/测试/沙盒环境（Non-Prod Account）拆分为完全独立的 AWS 账户与独立 VPC，禁止任何 VPC Peering / Transit Gateway 互通；
  2. 严禁将生产数据库快照或真实业务数据导入测试/沙盒环境。

---

## 5. 合规治理、外部扫描与文档定稿前替换项（安全合规负责人）

### [P2-1] 对外文档真实生产资产替换清单（正式提交 QSA 前核对）
在正式将 `PCI-DOC-ARCH-001` 与 `PCI-DOC-NET-001` 递交 QSA 现场审阅前，需将文档与配套表格中的逻辑规划信息替换为 AWS 生产实际落地值：
1. 生产 AWS VPC 实际 CIDR、各可用区 Subnet ID、VPC ID 与 Region 名称；
2. 实际生产域名（替换 `admin/api/portal/cb/pay.domain.com`）与 `NAT-A` 绑定的实际固定静态 EIP；
3. 配套整理《AWS 生产资产与 NSC 规则导出清单》（含 WAF WebACL ID、Security Group ID、Network Firewall RuleGroup ARN、EKS NetworkPolicy YAML 清单），作为 `PCI-DOC-NET-001` 的证据附件。

### [P2-2] 若未来希望缩小评估范围（将 `payout`/`analytics` 划出 Out-of-Scope）
- **当前策略**：对外文档中已将全部 13 个服务统一按 In-Scope 保守纳管，避免 QSA 质疑共享集群与共享 RDS 实例的分段有效性。
- **后续降维条件**：若未来决定将非卡业务（纯本地代付 `payout`、`analytics`）划为 Out-of-Scope，必须满足全部三个物理/逻辑强隔离前提：
  1. 拆分至独立的 AWS VPC 或独立子网 + 独立 EKS 节点组；
  2. 拆离至独立的 Amazon RDS / ElastiCache / MSK 实例；
  3. 每 **6 个月**（Service Provider 强制周期，Req 11.4.5）通过外部独立机构的分段穿透渗透测试并取得通过报告。

### [P2-3] 外部扫描、渗透测试与第三方 AOC 证据收集清单

| 证据项 | PCI DSS v4.0.1 条款 | 频次要求（Level 1 Service Provider） | 行动要求 |
| :--- | :--- | :--- | :--- |
| **PCI 认证 ASV 外部漏洞扫描** | Req 11.3.2 | 每季度一次（且重大变更后重扫） | 委托 PCI SSC 认证的 ASV 扫描全部公网域名与出口 EIP，取得 **Passing** 报告 |
| **内部漏洞扫描** | Req 11.3.1 | 每季度一次（且重大变更后重扫） | 通过 Amazon Inspector / 认证内网扫描器完成所有镜像与节点扫描并闭环高危漏洞 |
| **内外网渗透测试与分段验证** | Req 11.4.2 / 11.4.3 / 11.4.5 / 11.4.6 | **外/内网每年一次；分段测试每 6 个月一次** | 聘请独立具备资质的安全测试团队执行并出具整改复测通过报告 |
| **第三方服务商 AOC 与责任矩阵** | Req 12.8.4 & 12.8.5 | 每年一次 | 从 AWS Artifact 下载最新 **AWS PCI DSS Level 1 AOC**；收集所有上游 PSP 的年度 L1 AOC 及责任矩阵 |
| **面向接入商户的责任共担声明** | Req 12.9.1 & 12.9.2 | 签约及年度更新 | 起草《`trade_go` 商户 PCI DSS 责任共担矩阵与书面安全承诺模板》纳入商户入网协议 |
| **季度合规复核与 NSC/Scope 半年评审** | Req 1.2.7 / 12.4.2 / 12.5.2.1 | 合规运行每季度；NSC 与 **PCI 范围确认每 6 个月** | 建立固定日历与签字审批留档机制（Service Provider 专属：每 6 个月须书面重新确认并签字留档 PCI Scope） |
