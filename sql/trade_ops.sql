-- =============================================================================
-- 数据库：trade_ops（平台运维与全局配置域 - 3 张核心表）
-- 归属服务：app/ops/rpc（端口 19010）
-- 职责边界：
--   1. t_ops_domain    — 平台五类域名池（回调/同步跳转/收银台/网关/登录），支持主域切换、DNS/SSL 探活与自定义证书密文托管
--   2. t_ops_config    — 平台全局 KV 参数与功能开关（支持敏感值 AEAD 密文存储与跨服务热更新）
--   3. t_ops_audit_log — 平台域名与全局参数变更合规审计流水（PCI DSS Req 10）
-- 注意：通道出口代理池（t_channel_proxy_pool）仍归属 trade_channel。
-- =============================================================================

CREATE DATABASE IF NOT EXISTS `trade_ops` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `trade_ops`;

-- -----------------------------------------------------------------------------
-- 1. 平台域名池配置表（回调 / 同步跳转 / 收银台 / API 网关 / 登录域名）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `t_ops_domain` (
    `id`                 bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `domain_name`        varchar(64)         NOT NULL COMMENT '域名唯一标识名（如 cb-global / pay-latam）',
    `domain_type`        tinyint(4)          NOT NULL DEFAULT 1 COMMENT '1:回调域名(CALLBACK) 2:同步跳转域名(RETURN) 3:收银台域名(CHECKOUT) 4:网关域名(GATEWAY) 5:登录域名(LOGIN)',
    `domain_url`         varchar(256)        NOT NULL COMMENT '完整访问域名（https://...，末尾不带斜杠）',
    `country_code`       varchar(8)          NOT NULL DEFAULT '' COMMENT '适用国家码（空串表示全球通用）',
    `region`             varchar(64)         NOT NULL DEFAULT '' COMMENT '部署节点/加速区域说明（如 全球 CDN / 南美圣保罗节点）',
    `is_default`         tinyint(4)          NOT NULL DEFAULT 0 COMMENT '是否同类型同国家默认主域名：0否 1是（主域名禁止直接停用或删除）',
    `cname_target`       varchar(256)        NOT NULL DEFAULT '' COMMENT '期望 CNAME 指向目标（如 edge-cb.tradego.io）',
    `dns_verified`       tinyint(4)          NOT NULL DEFAULT 0 COMMENT 'DNS/CNAME 解析验证状态：0未验证 1已验证',
    `ssl_mode`           varchar(16)         NOT NULL DEFAULT 'AUTO' COMMENT 'SSL 证书模式：AUTO(自动签发) / CUSTOM(自定义证书)',
    `ssl_cert_pem`       text                         DEFAULT NULL COMMENT '自定义 SSL 证书链 PEM（仅 ssl_mode=CUSTOM 时生效）',
    `ssl_key_ciphertext` text                         DEFAULT NULL COMMENT '自定义 SSL 私钥 AEAD 密文（禁止明文落库与下发）',
    `ssl_issuer`         varchar(128)        NOT NULL DEFAULT '' COMMENT '最近一次探活识别的证书颁发者',
    `ssl_expires_at`     datetime                     DEFAULT NULL COMMENT '证书过期时间（UTC）',
    `ssl_days_left`      int(11)             NOT NULL DEFAULT 0 COMMENT '证书剩余有效天数（<=0 表示未检测或已过期）',
    `latency_ms`         int(11)             NOT NULL DEFAULT 0 COMMENT '最近一次 HTTPS 探活延迟（毫秒）',
    `last_check_status`  tinyint(4)          NOT NULL DEFAULT 0 COMMENT '最近探活状态：0未探测 1健康 2告警 3异常',
    `last_check_error`   varchar(512)        NOT NULL DEFAULT '' COMMENT '最近探活告警或错误详情',
    `last_check_at`      datetime                     DEFAULT NULL COMMENT '最近一次 DNS/SSL/HTTPS 探活时间（UTC）',
    `status`             tinyint(4)          NOT NULL DEFAULT 1 COMMENT '状态：1启用 2停用',
    `remark`             varchar(256)        NOT NULL DEFAULT '' COMMENT '备注说明',
    `created_at`         datetime            NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间（UTC）',
    `updated_at`         datetime            NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间（UTC）',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_domain_name` (`domain_name`),
    UNIQUE KEY `uk_domain_url` (`domain_url`),
    KEY `idx_type_country_default` (`domain_type`, `country_code`, `is_default`, `status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='平台五类域名池配置表';

-- -----------------------------------------------------------------------------
-- 2. 平台全局 KV 参数配置表
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `t_ops_config` (
    `id`           bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `config_group` varchar(64)         NOT NULL DEFAULT 'platform' COMMENT '配置分组（platform / gateway / security / settlement 等）',
    `config_key`   varchar(128)        NOT NULL COMMENT '全局唯一配置键',
    `config_value` text                         DEFAULT NULL COMMENT '配置值（is_secret=1 时存储 AEAD 密文）',
    `value_type`   varchar(16)         NOT NULL DEFAULT 'string' COMMENT '值类型：string / int / bool / json',
    `is_secret`    tinyint(4)          NOT NULL DEFAULT 0 COMMENT '是否敏感密文配置：0否 1是（查询接口自动脱敏）',
    `status`       tinyint(4)          NOT NULL DEFAULT 1 COMMENT '状态：1启用 2停用',
    `version`      int(11)             NOT NULL DEFAULT 1 COMMENT '变更版本号',
    `description`  varchar(256)        NOT NULL DEFAULT '' COMMENT '配置用途与生效范围说明',
    `updated_by`   varchar(64)         NOT NULL DEFAULT '' COMMENT '最后修改人',
    `created_at`   datetime            NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间（UTC）',
    `updated_at`   datetime            NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间（UTC）',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_config_key` (`config_key`),
    KEY `idx_group_status` (`config_group`, `status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='平台全局 KV 参数与开关配置表';

-- -----------------------------------------------------------------------------
-- 3. 平台运维配置审计日志表（只追加，不修改）
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `t_ops_audit_log` (
    `id`          bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `action`      varchar(64)         NOT NULL COMMENT '操作动作（domain.upsert / domain.set_default / domain.delete / domain.check / config.upsert）',
    `target_type` varchar(32)         NOT NULL COMMENT '目标类型（domain / config）',
    `target_id`   varchar(128)        NOT NULL COMMENT '目标标识（domain_name / id / config_key）',
    `operator`    varchar(64)         NOT NULL DEFAULT '' COMMENT '操作人',
    `reason`      varchar(256)        NOT NULL DEFAULT '' COMMENT '变更说明或原因',
    `before_json` text                         DEFAULT NULL COMMENT '变更前脱敏快照 JSON',
    `after_json`  text                         DEFAULT NULL COMMENT '变更后脱敏快照 JSON',
    `created_at`  datetime            NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '操作时间（UTC）',
    PRIMARY KEY (`id`),
    KEY `idx_target` (`target_type`, `target_id`, `created_at`),
    KEY `idx_action_created` (`action`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='平台运维配置变更审计日志表';
