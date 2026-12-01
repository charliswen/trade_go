# `trade_merchant` 数据库设计文档

- **所属服务**：商户服务（Merchant Service）
- **兼容版本**：MySQL 5.7+（当前本地验证版本 `5.7.44`）
- **字符集 / 排序规则**：`utf8mb4` / `utf8mb4_unicode_ci`
- **完整基线 DDL（19 张表，已汇总前期演进并含内置角色种子数据）**：[sql/trade_merchant.sql](../../sql/trade_merchant.sql)
- **后续增量迁移目录**：`sql/migrations/`（基线定稿后的新增改表脚本统一放此处）

---

## 1. 职责边界

### 纳入本库
- 商户/代理主体档案、国际化基础属性（国家、时区、语言、国际区号）、上级代理链
- 商户 KYB 企业合规资质、多应用/多独立站配置（含卡账单描述符 `billing_descriptor`）
- 商户开通币种与商户分组管理
- 商户后台多子账号、RBAC 角色权限与用户级扩展权限
- 商户后台登录安全（登录 IP 白名单、密码/资金密码/GA 失败计数与自动冻结）
- 商户登录日志、操作日志及状态/冻结变更审计日志

### 不纳入本库（归属独立业务库）
- 代收（Payin）API 鉴权凭证、API IP 白名单、通道/路由、费率、订单、回调 Webhook
- 代付（Payout）API 鉴权凭证、API IP 白名单、通道、收款账户、代付订单、回调 Webhook
- 账务分录、清结算、保证金与对账数据

---

## 2. 表关系总览（ER 图）

```mermaid
erDiagram
    t_merchant ||--o| t_merchant_kyb : "1:1 KYB资质"
    t_merchant ||--o{ t_merchant_app : "1:N 多站点/应用"
    t_merchant ||--o{ t_merchant_currency : "1:N 开通币种"
    t_merchant ||--o{ t_merchant_group_rel : "N:M 分组关联"
    t_merchant_group ||--o{ t_merchant_group_rel : "1:N"
    t_merchant ||--o{ t_merchant_user : "1:N 后台子账号"
    t_merchant ||--o{ t_role : "1:N 自定义角色(owner_id)"
    t_role ||--o{ t_merchant_user : "1:N 角色分配"
    t_role ||--o{ t_role_permission : "1:N 角色权限"
    t_merchant_user ||--o{ t_merchant_user_permission : "1:N 扩展权限"
    t_permission ||--o{ t_role_permission : "1:N"
    t_permission ||--o{ t_merchant_user_permission : "1:N"
    t_merchant ||--o{ t_log_merchant_login : "登录日志"
    t_merchant ||--o{ t_log_merchant_operate : "操作日志"
    t_merchant ||--o{ t_merchant_status_log : "状态/冻结审计"
```

---

## 3. 表清单（共 19 张）

| 分类 | 表名 | 说明 | 主键 / 核心唯一键 |
| :--- | :--- | :--- | :--- |
| **商户主体** | `t_merchant` | 商户/代理/介绍人主体表（含 `business_type`、代收/代付总开关） | `PK(id)`, `UK(merchant_no)` |
| **商户主体** | `t_merchant_referrer` | 商户与介绍人绑定关系表（支持同时拥有上级代理+介绍人及生效/失效期） | `PK(id)`, `UK(merchant_id, referrer_id, deleted_ts)` |
| **商户主体** | `t_merchant_kyb` | 企业主体与 KYB 合规资质（1:1） | `PK(id)`, `UK(merchant_id)` |
| **商户主体** | `t_merchant_app` | 商户应用/多站点表（1:N） | `PK(id)`, `UK(app_no)` |
| **商户配置** | `t_merchant_currency` | 商户开通币种表 | `PK(id)`, `UK(merchant_id, currency)` |
| **商户配置** | `t_merchant_group` | 商户分组定义表 | `PK(id)`, `UK(group_code)` |
| **商户配置** | `t_merchant_group_rel` | 商户-分组关联表 | `PK(id)`, `UK(merchant_id, group_id)` |
| **运营模板与批改** | `t_merchant_config_template` | 商户配置模板表（支持版本号、Excel 导入、被引用禁止删除） | `PK(id)`, `UK(template_no)`, `UK(template_name)` |
| **运营模板与批改** | `t_merchant_batch_task` | 商户批量修改任务主表（代收/代付严格分开、批次幂等） | `PK(id)`, `UK(batch_no)` |
| **运营模板与批改** | `t_merchant_batch_task_item` | 商户批量修改明细表（单商户前后快照、成功/失败/跳过原因） | `PK(id)`, `UK(batch_no, merchant_id)` |
| **账号权限** | `t_merchant_user` | 商户后台子账号表 | `PK(id)`, `UK(merchant_id, user_name)` |
| **账号权限** | `t_role` | 角色表（保留 `id=1000` `root`） | `PK(id)`, `UK(owner_id, name, deleted_ts)` |
| **账号权限** | `t_permission` | 商户端权限字典表（菜单/按钮/接口） | `PK(id)`, `UK(code)` |
| **账号权限** | `t_role_permission` | 角色-权限关联表 | `PK(id)`, `UK(role_id, permission_id)` |
| **账号权限** | `t_merchant_user_permission` | 商户用户扩展权限表 | `PK(id)`, `UK(merchant_user_id, permission_id)` |
| **审计与事件** | `t_log_merchant_login` | 商户后台登录日志 | `PK(id)`, `IDX(merchant_id, created_at)` |
| **审计与事件** | `t_log_merchant_operate` | 商户后台操作日志 | `PK(id)`, `IDX(merchant_id, created_at)` |
| **审计与事件** | `t_merchant_status_log` | 商户及账号状态/冻结变更审计 | `PK(id)`, `IDX(target_type, target_id, created_at)` |
| **审计与事件** | `t_outbox_event` | 本地消息表（Outbox，保障状态变更事件与高敏审计零丢失） | `PK(id)`, `UK(event_id)`, `IDX(status, next_retry_at)` |

---

## 4. 核心表设计要点

### 4.1 `t_merchant`（商户主体表）
- **国际化字段**：
  - `country_code`：`char(2)`，ISO 3166-1 alpha-2（如 `SG`、`US`）。
  - `timezone`：默认 `UTC`，按 IANA 规范维护商户后台展示时区。
  - `locale`：默认 `en-US`，支持多语言后台与通知模板匹配。
  - `phone_code` + `phone`：拆分国际区号与号码。
- **代理层级**：`agent_id` 记录直属上级（`0` 表示无上级），`agent_ids` 约定首尾带逗号（如 `,1,5,12,`）便于子树检索与层级判断。
- **登录 IP 白名单**：`enable_ip_whitelist` 与 `ip_whitelist` 仅用于**商户后台登录校验**，支持逗号/换行分隔及 CIDR；代收/代付 API 白名单由各自独立库维护。
- **索引策略**：`merchant_no` 唯一索引；`merchant_name` 使用普通索引（兼容跨国重名场景）；拆分原失效宽联合索引，新增 `idx_agent_id`、`idx_email`、`idx_phone`、`idx_status_created`、`idx_country_status`。

### 4.2 `t_merchant_user`（商户-用户表）
- **认证失败自动冻结流程（无自动解锁）**：
  - 维护三个独立失败计数：`pwd_failed`、`funds_pwd_failed`、`ga_failed`。
  - 任一项连续失败达到配置阈值时：将 `status` 置为 `3`（冻结），写入 `frozen_reason`（如 `pwd_failed_exceeded`），并向 `t_merchant_status_log` 写入一条 `trigger_type=1`（系统自动）的审计记录。
  - 人工核实解冻时：恢复 `status=1`、清空 `frozen_reason`、归零对应 `*_failed`，并写入 `trigger_type=2/3` 的解冻审计记录。
- **2FA 状态**：新增 `ga_enabled`（`0:未启用; 1:已启用`），`ga` 字段需加密存储。
- **主账号与个人属性**：通过 `is_master` 区分商户主账号（防子账号误删/越权）；通过 `email` 支持开户激活与安全告警；通过 `must_change_pwd` 支持首登/重置后强制改密；通过 `locale`/`timezone` 允许跨国团队成员覆盖商户默认语言与时区（为空时回退 `t_merchant` 配置）。
- **登录信息归属**：`login_at`、`login_ip` 放在子账号表而非商户主表，避免多子账号登录互相覆盖。

### 4.3 `t_role`、`t_permission` 与权限关联表
- **商户服务 RBAC 自治**：`t_permission` 归属 `trade_merchant`，与 `t_role`、`t_role_permission`、`t_merchant_user_permission` 形成同库闭环，商户后台鉴权与菜单渲染不依赖运营后台服务；运营后台配置商户权限时通过 `merchant-rpc` 调用。
- **国际化与主体区分**：`t_permission` 通过 `i18n_key`（如 `menu.payin.orders`）支持前端多语言翻译，`name` 作为兜底展示名；通过 `scope`（`1:通用; 2:仅代理; 3:仅商户`）区分代理商与普通商户可见权限；`code` 与 `t_log_merchant_operate.permission_code` 一一对应。
- **内置种子数据**：保留 `id = 1000, owner_id = 1000, name = 'root', status = 1, deleted_ts = 0`，表自增起点 `AUTO_INCREMENT = 1001`。
- **软删除**：使用 `deleted_ts`（0 为未删除，非 0 为删除秒级时间戳）配合 `uk_owner_name_del (owner_id, name, deleted_ts)`，解决软删除后无法重建同名角色的问题。
- **关联表主键**：`t_merchant_currency`、`t_role_permission`、`t_merchant_user_permission`、`t_merchant_group_rel` 全部具备独立自增 `id` 主键以适配 `goctl`。

### 4.4 `t_merchant_kyb` & `t_merchant_app`（国际收单扩展）
- `t_merchant_kyb`：与 `t_merchant` 保持 1:1，沉淀企业法定全称（`legal_name`）、DBA、注册国、营业执照号、税号/VAT、4 位行业码 `mcc`、UBO 信息、证照文件索引与 KYB 审核状态（`0:未提交; 1:审核中; 2:已通过; 3:已驳回; 4:待复审`）。
- `t_merchant_app`：支持单商户主体多独立站/App 运营，允许站点级覆盖 `mcc`，并提供国际卡收单必备的 `billing_descriptor`（卡账单描述符）。

### 4.5 审计日志表（`t_log_merchant_login` / `t_log_merchant_operate` / `t_merchant_status_log`）
- `t_log_merchant_login` 已移除危险的 `secret`（失败密码）字段，补充 `merchant_user_id`，并将 `user_name` 长度与 `t_merchant_user` 对齐为 `varchar(64)`，防止严格模式截断报错。
- 索引统一调整为 `(merchant_id, created_at)`、`(operator/user_name, created_at)`、`(ip, created_at)`，满足按商户/操作人倒序翻页查询。
- `t_merchant_status_log` 专门记录商户与子账号关键状态变更（冻结/解冻/风险等级/禁用等），满足金融合规溯源。

---

## 5. `go-zero` Model 生成示例

可通过 `goctl` 基于 DDL 文件直接生成带缓存的 Model 代码（路径按实际服务目录调整）：

```bash
goctl model mysql ddl \
  --src ./sql/trade_merchant.sql \
  --dir ./app/merchant/model \
  --cache \
  --style go_zero
```

---

## 6. 变更记录

| 基线阶段 | 变更摘要（均已合入 [sql/trade_merchant.sql](../../sql/trade_merchant.sql)） |
| :--- | :--- |
| `v1-基线整合` | 改造原有 8 张表（统一 `bigint unsigned` 与 UTC `datetime`、补齐自增主键、移除登录日志 `secret`、修复软删除唯一键与索引）；新增 `t_merchant_kyb`、`t_merchant_app`、`t_merchant_group`、`t_merchant_group_rel`、`t_merchant_status_log`、`t_permission`、`t_merchant_config_template`、`t_merchant_batch_task`、`t_merchant_batch_task_item`、`t_merchant_referrer` 与 `t_outbox_event` 共 19 张表 |
