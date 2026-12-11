import type { LucideIcon } from 'lucide-react';
import {
  ArrowDownLeft,
  ArrowUpRight,
  BarChart3,
  Bot,
  Building2,
  FileSpreadsheet,
  FlaskConical,
  GitBranch,
  KeyRound,
  Landmark,
  Layers,
  LayoutDashboard,
  Plug,
  RotateCcw,
  Scale,
  ServerCog,
  ShieldAlert,
  UserCheck,
  Wallet,
  Webhook,
} from 'lucide-react';

export interface ModuleCapability {
  title: string;
  desc: string;
  endpoints?: string[];
  permCode?: string;
}

export interface NavModuleMeta {
  domainCode: string;
  subtitle: string;
  capabilities: ModuleCapability[];
  quickLinks?: { label: string; to: string }[];
}

export interface NavItemConfig {
  to: string;
  label: string;
  end?: boolean;
  permissions?: string[];
  icon: LucideIcon;
  implemented?: boolean;
  moduleMeta?: NavModuleMeta;
}

export interface NavGroupConfig {
  id: string;
  label: string;
  items: NavItemConfig[];
}

export const NAV_GROUPS: NavGroupConfig[] = [
  {
    id: 'overview',
    label: '概览与报表',
    items: [
      {
        to: '/',
        label: '运营总览',
        end: true,
        icon: LayoutDashboard,
        implemented: true,
      },
      {
        to: '/analytics',
        label: '数据看板与报表',
        permissions: ['acquiring.dashboard.view'],
        icon: BarChart3,
        moduleMeta: {
          domainCode: 'trade_analytics',
          subtitle: '5 维运营趋势看板、分币种财务利润日报与异步大报表导出',
          capabilities: [
            {
              title: '5 维运营趋势看板',
              desc: '按总趋势、上游渠道、付款方式、商户、商户×付款方式聚合小时/日预聚合指标，支持同比分析。',
              endpoints: ['GET /v1/dashboard/trends'],
              permCode: 'acquiring.dashboard.view',
            },
            {
              title: '财务利润与代理分润日报',
              desc: '固化 income - cost - comm + rebate = final_profit（分币种 + 日切 USD 折算），覆盖资金池日终平衡校验。',
              endpoints: ['GET /v1/dashboard/daily-profit'],
              permCode: 'acquiring.dashboard.view',
            },
            {
              title: '异步大报表导出',
              desc: '生成脱敏交易、清结算与合规月报 Excel/CSV 导出任务（对象存储 7 天自动清理）。',
              endpoints: ['POST /v1/dashboard/exports'],
              permCode: 'acquiring.dashboard.export',
            },
          ],
          quickLinks: [
            { label: '返回运营总览', to: '/' },
            { label: '查看托管账户与流水', to: '/finance/accounts' },
          ],
        },
      },
    ],
  },
  {
    id: 'merchant',
    label: '商户与接入',
    items: [
      {
        to: '/merchants',
        label: '商户列表',
        permissions: ['acquiring.merchant.view', 'acquiring.finance.view'],
        icon: Building2,
        moduleMeta: {
          domainCode: 'trade_merchant',
          subtitle: '统一管理下游商户与代理的档案、资金、业务能力和 KYB 状态',
          capabilities: [
            {
              title: '商户与代理概览',
              desc: '按主体、分组、币种和代理线筛选档案，查看多币种余额、业务能力及全局运营指标。',
              endpoints: ['GET /v1/merchants/overview'],
              permCode: 'acquiring.merchant.view',
            },
          ],
        },
        implemented: true,
      },
      {
        to: '/merchants/referrers',
        label: '介绍人管理',
        permissions: ['acquiring.merchant.view', 'acquiring.finance.commission_manage'],
        icon: UserCheck,
        implemented: true,
      },
      {
        to: '/merchants/templates',
        label: '模板与批量修改',
        permissions: [
          'acquiring.merchant.kyb_review',
          'acquiring.merchant.template_manage',
          'acquiring.merchant.batch_edit',
          'acquiring.merchant.view',
        ],
        icon: FileSpreadsheet,
        implemented: true,
        moduleMeta: {
          domainCode: 'trade_merchant',
          subtitle: 'KYB 企业资质审核、商户参数模板库、代收与代付分离的批量变更任务',
          capabilities: [
            {
              title: 'KYB 合规审核与多站管理',
              desc: '审核企业资质附件、独立站 app_no 与国际卡账单描述符（billing_descriptor）。',
              permCode: 'acquiring.merchant.kyb_review',
            },
            {
              title: '商户配置模板库',
              desc: '沉淀开户费率、结算周期、限额参数模板，支持版本管理与引用保护（被引用禁止删除）。',
              permCode: 'acquiring.merchant.template_manage',
            },
            {
              title: '代收 / 代付分离批量修改',
              desc: '多商户勾选批量变更任务（代收与代付严禁混改），逐户留存变更前后快照与失败跳过明细。',
              permCode: 'acquiring.merchant.batch_edit',
            },
          ],
          quickLinks: [{ label: '管理下游商户档案', to: '/merchants' }],
        },
      },
      {
        to: '/access',
        label: '接入安全与收费',
        permissions: ['acquiring.access.view'],
        icon: KeyRound,
        implemented: true,
        moduleMeta: {
          domainCode: 'acquiring_access',
          subtitle: '代收 / 代付独立公钥轮换、API 与门户 IP 白名单、商户级收费规则配置',
          capabilities: [
            {
              title: '代收安全接入与收费',
              desc: '维护代收 RSA 公钥（含轮换宽限期）、API IP 白名单、回调地址与代收/3DS/拒付收费规则。',
              permCode: 'acquiring.access.payin_manage',
            },
            {
              title: '代付安全接入与防盗刷策略',
              desc: '维护代付独立公钥、IP 白名单、同收款人间隔防重与代付收费规则。',
              permCode: 'acquiring.access.payout_manage',
            },
            {
              title: '商户门户登录安全',
              desc: '管理商户 Web 门户登录 IP 白名单与子账号登录/GA 连续失败冻结审核解冻。',
              permCode: 'acquiring.access.portal_ip_manage',
            },
          ],
          quickLinks: [{ label: '查看下游商户档案', to: '/merchants' }],
        },
      },
    ],
  },
  {
    id: 'trade',
    label: '交易与售后',
    items: [
      {
        to: '/trades/payin',
        label: '代收订单 (PayIn)',
        permissions: ['acquiring.trade.payin_view'],
        icon: ArrowDownLeft,
        moduleMeta: {
          domainCode: 'trade_payin',
          subtitle: '本地支付与国际卡收单订单、拉单前失败日志、主动查单与补单关单',
          capabilities: [
            {
              title: '代收订单流水与状态轨迹',
              desc: '查询 SALE / AUTH_ONLY / CAPTURE / VOID 订单明细、利润链快照与 t_payin_order_log 变更日志。',
              endpoints: ['GET /v1/payin/orders'],
              permCode: 'acquiring.trade.payin_view',
            },
            {
              title: '创建 / 拉单失败独立台账',
              desc: '检索发往上游前或拉单瞬时失败记录（t_payin_create_fail）与延迟拉单 defer_pay 状态。',
              permCode: 'acquiring.trade.payin_view',
            },
            {
              title: '主动查单 / 补单 / 人工关单',
              desc: '向 PSP 发起实况查单、异步同步终态或人工关单核销。',
              permCode: 'acquiring.trade.payin_sync',
            },
          ],
          quickLinks: [
            { label: '查看退款与拒付', to: '/disputes' },
            { label: '管理上游通道与 MID', to: '/channels' },
          ],
        },
      },
      {
        to: '/trades/payout',
        label: '代付订单 (PayOut)',
        permissions: ['acquiring.trade.payout_view'],
        icon: ArrowUpRight,
        moduleMeta: {
          domainCode: 'trade_payout',
          subtitle: '单笔与批量代付、大额/短时突发二次确认、待领取链接与部分成功退回',
          capabilities: [
            {
              title: '代付订单与批量出款批次',
              desc: '追踪资金先冻后扣状态轨迹（t_payout_order_log）、draw_url 待领取链接及创建失败记录。',
              endpoints: ['GET /v1/payout/orders'],
              permCode: 'acquiring.trade.payout_view',
            },
            {
              title: '大额与突发二次确认审批',
              desc: '高风险或短时突发代付挂起审核，支持后台人工或 IM 群指令确认放行/超时自动撤单。',
              permCode: 'acquiring.trade.payout_confirm',
            },
            {
              title: '部分成功人工核实与退回',
              desc: '保留原 apply_amount 不改写，幂等处理部分打款失败后的余款核实退回。',
              permCode: 'acquiring.trade.payout_partial_refund',
            },
          ],
          quickLinks: [{ label: '查看托管账户与流水', to: '/finance/accounts' }],
        },
      },
      {
        to: '/disputes',
        label: '退款与拒付',
        permissions: ['acquiring.dispute.view'],
        icon: RotateCcw,
        moduleMeta: {
          domainCode: 'trade_dispute',
          subtitle: '全额/部分退款、RDR/Ethoca 预拒付拦截、正式拒付 Chargeback 与举证时间轴',
          capabilities: [
            {
              title: '代收全额 / 部分退款审核',
              desc: '校验累计可退金额与 3 类必选退款原因，追踪上游退款异步回执。',
              permCode: 'acquiring.dispute.refund_operate',
            },
            {
              title: '预拒付 (RDR / Ethoca) 自动拦截',
              desc: '在转为正式 Chargeback 前自动退款阻断，不计入国际卡月度拒付率红线。',
              permCode: 'acquiring.dispute.case_operate',
            },
            {
              title: '正式拒付举证与争议追扣',
              desc: '分离案件状态与扣款状态，处理退款后转争议（is_after_refund=1）即时提醒及本金/争议费追扣。',
              permCode: 'acquiring.dispute.case_operate',
            },
          ],
          quickLinks: [{ label: '查看代收订单', to: '/trades/payin' }],
        },
      },
    ],
  },
  {
    id: 'finance',
    label: '财务与清结算',
    items: [
      {
        to: '/finance/accounts',
        label: '托管账户与流水',
        permissions: ['acquiring.finance.view'],
        icon: Wallet,
        implemented: true,
        moduleMeta: {
          domainCode: 'trade_ledger',
          subtitle: '商户 6 大资金池隔离余额、复式记账分录明细与余额不足待补扣队列',
          capabilities: [
            {
              title: '6 大资金池实时账户',
              desc: '可用余额、待结算、业务冻结、滚动保证金（含上限）、定额保证金与预支账户分币种视图。',
              endpoints: ['GET /v1/finance/accounts'],
              permCode: 'acquiring.finance.view',
            },
            {
              title: '复式分录账务流水',
              desc: '可审计每一笔交易入账、手续费扣除、保证金计提与退回的完整借贷分录轨迹。',
              endpoints: ['GET /v1/finance/entries'],
              permCode: 'acquiring.finance.view',
            },
          ],
          quickLinks: [
            { label: '提现、内充与调账', to: '/finance/operations' },
            { label: '清结算、返佣与对账', to: '/finance/settlement' },
          ],
        },
      },
      {
        to: '/finance/operations',
        label: '提现、内充与调账',
        permissions: [
          'acquiring.finance.view',
          'acquiring.finance.withdraw_approve',
          'acquiring.finance.deposit_approve',
          'acquiring.finance.adjust_create',
        ],
        icon: Landmark,
        implemented: true,
        moduleMeta: {
          domainCode: 'trade_ledger_ops',
          subtitle: '商户提现审批打款、内充双凭证核验、保证金划转预支与 Maker-Checker 调账',
          capabilities: [
            {
              title: '商户提现审批与凭证',
              desc: '基准汇率+加点核价、首提测试标记、财务打款凭证上传与出款状态确认。',
              permCode: 'acquiring.finance.withdraw_approve',
            },
            {
              title: '内充单与 USDT 跨币种充值',
              desc: '管理商户付款凭证与平台收款凭证双核对，防止重复入账。',
              permCode: 'acquiring.finance.deposit_approve',
            },
            {
              title: '双人复核调账与保证金管理',
              desc: '强制 Maker-Checker 隔离（发起与审批禁止同账号），支持定额保证金释放与 FIFO 自动冲抵预支。',
              permCode: 'acquiring.finance.adjust_approve',
            },
          ],
          quickLinks: [{ label: '返回托管账户与流水', to: '/finance/accounts' }],
        },
      },
      {
        to: '/finance/settlement',
        label: '清结算、返佣与对账',
        permissions: [
          'acquiring.finance.view',
          'acquiring.finance.commission_manage',
          'acquiring.finance.reconcile_handle',
        ],
        icon: Scale,
        implemented: true,
        moduleMeta: {
          domainCode: 'trade_settlement',
          subtitle: 'T+N/D+N 结算与节假日日历、代理/介绍人双模式定时返佣、日终三方对账差错',
          capabilities: [
            {
              title: '代理 / 介绍人双模式周期返佣',
              desc: '支持「底价差价」与「交易额抽佣」两种模型，内置宽限期、起付滚存、退款/拒付倒扣与周期结算单。',
              endpoints: ['GET /v1/finance/commission-statements'],
              permCode: 'acquiring.finance.commission_manage',
            },
            {
              title: '结算策略与节假日配置',
              desc: '按商户配置 T+0/D+N/T+N 结算窗口、IANA 时区及多国法定节假日顺延规则。',
              permCode: 'acquiring.finance.policy_edit',
            },
            {
              title: '日终三方对账差错闭环',
              desc: '比对上游账单、本地订单与账务流水，识别掉单、金额差与状态差并生成差错处置单。',
              permCode: 'acquiring.finance.reconcile_handle',
            },
          ],
          quickLinks: [{ label: '查看数据看板与利润日报', to: '/analytics' }],
        },
      },
    ],
  },
  {
    id: 'channel',
    label: '渠道与路由',
    items: [
      {
        to: '/channels',
        label: '通道列表',
        permissions: ['acquiring.channel.view'],
        icon: Layers,
        implemented: true,
      },
      {
        to: '/channels/adapters',
        label: '适配器列表',
        permissions: ['acquiring.channel.view'],
        icon: Plug,
        implemented: true,
      },
      {
        to: '/channels/test',
        label: '通道测试',
        permissions: ['acquiring.channel.view', 'acquiring.channel.manage'],
        icon: FlaskConical,
        implemented: true,
      },
      {
        to: '/channels/routing',
        label: '通道路由策略',
        permissions: ['acquiring.channel.view', 'acquiring.channel.route_manage'],
        icon: GitBranch,
        implemented: true,
        moduleMeta: {
          domainCode: 'trade_channel_routing',
          subtitle: '全局/商户组/单商户多路权重路由、Failover 容灾规则与定时维护切量窗口',
          capabilities: [
            {
              title: '多主体路由策略规则',
              desc: '按业务方向、支付方式、国家、币种、金额与卡 BIN 配置优先级容灾、加权分流、最低成本或成功率优先路由。',
              endpoints: [
                'GET /v1/channels/route-rules',
                'POST /v1/channels/route-rules',
              ],
              permCode: 'acquiring.channel.route_manage',
            },
            {
              title: '分时段维护切量计划',
              desc: '配置每日/每周/一次性上游维护时段（支持跨午夜），按计划平滑摘流、降权或限时开放。',
              endpoints: [
                'GET /v1/channels/schedules',
                'POST /v1/channels/schedules',
              ],
              permCode: 'acquiring.channel.route_manage',
            },
          ],
          quickLinks: [
            { label: '通道熔断监控', to: '/channels/circuit' },
            { label: '管理上游通道与 MID', to: '/channels' },
          ],
        },
      },
      {
        to: '/channels/circuit',
        label: '通道熔断监控',
        permissions: ['acquiring.channel.view', 'acquiring.channel.manage', 'acquiring.channel.route_manage'],
        icon: ShieldAlert,
        implemented: true,
        moduleMeta: {
          domainCode: 'trade_channel_circuit',
          subtitle: '按方向、MID、支付方式和币种监控滑窗健康度，支持应急切换、阈值配置与审计追踪',
          capabilities: [
            {
              title: '四维实时监控与审计',
              desc: '查看熔断状态、滑窗成功率、连败、延迟和限额，按条件查询及导出最近的熔断与切换日志。',
              endpoints: ['GET /v1/channels/circuit-states', 'GET /v1/channels/audit-logs'],
              permCode: 'acquiring.channel.view',
            },
            {
              title: '熔断应急操控',
              desc: '对指定维度手动熔断、开启半开探测或恢复闭合，可同步恢复降级 MID。',
              endpoints: ['POST /v1/channels/circuit-states/transition'],
              permCode: 'acquiring.channel.manage',
            },
            {
              title: '读取全局阈值与自定义规则',
              desc: '查看代收代付通用的默认阈值和分方向、通道、MID 覆写规则。',
              endpoints: ['GET /v1/channels/circuit-config/global', 'GET /v1/channels/circuit-rules'],
              permCode: 'acquiring.channel.view',
            },
            {
              title: '配置全局阈值与自定义规则',
              desc: '设置滑窗、成功率、连败、单笔超时、冷却及半开探测与恢复阈值。',
              endpoints: ['POST /v1/channels/circuit-config/global', 'POST /v1/channels/circuit-rules'],
              permCode: 'acquiring.channel.manage',
            },
          ],
          quickLinks: [
            { label: '通道路由策略', to: '/channels/routing' },
            { label: '管理上游通道与 MID', to: '/channels' },
          ],
        },
      },
      {
        to: '/channels/cost-audit',
        label: '通道产品成本变更记录',
        permissions: ['acquiring.channel.view'],
        icon: FileSpreadsheet,
        implemented: true,
      },
      {
        to: '/channels/ops',
        label: '余额、成本与治理',
        permissions: [
          'acquiring.channel.view',
          'acquiring.channel.manage',
          'acquiring.channel.pool_manage',
          'acquiring.channel.balance_refresh',
        ],
        icon: ServerCog,
        implemented: true,
        moduleMeta: {
          domainCode: 'trade_channel_ops',
          subtitle: '上游成本规则试算、渠道余额水位、出口代理/域名池、银行/错误码与请求耗时留痕',
          capabilities: [
            {
              title: '通道成本规则与试算',
              desc: '配置成功费、失败费、3DS/拒付费、阶梯与返佣模型，实时估算任意笔交易通道成本。',
              endpoints: [
                'GET /v1/channels/cost-rules',
                'POST /v1/channels/cost-rules/estimate',
              ],
              permCode: 'acquiring.channel.manage',
            },
            {
              title: '上游余额水位与告警阈值',
              desc: '实时查询/手动刷新上游渠道余额，支持低水位告警（查单失败保留旧值不置零）。',
              endpoints: [
                'GET /v1/channels/balances',
                'POST /v1/channels/balances/refresh',
              ],
              permCode: 'acquiring.channel.balance_refresh',
            },
            {
              title: '域名池、出口代理、银行与错误码映射',
              desc: '一键切换上游网关域名与网络出口代理，标准化银行缩写及终态错误码，并查看 T1~T4 报文耗时。',
              endpoints: [
                'GET /v1/channels/domains',
                'GET /v1/channels/proxies',
                'GET /v1/channels/banks',
                'GET /v1/channels/error-mappings',
                'GET /v1/channels/trade-logs',
              ],
              permCode: 'acquiring.channel.pool_manage',
            },
          ],
          quickLinks: [{ label: '上游商户配置（MID 与费率）', to: '/channels/setup' }],
        },
      },
    ],
  },
  {
    id: 'governance',
    label: '风控与运营治理',
    items: [
      {
        to: '/risk',
        label: '风控与监控预警',
        permissions: ['acquiring.risk.view'],
        icon: ShieldAlert,
        moduleMeta: {
          domainCode: 'trade_risk',
          subtitle: '0–99 分事前风控、三方降级策略、统一黑白灰名单与运行监控预警',
          capabilities: [
            {
              title: '统一风控黑白灰名单',
              desc: '管控 IP/CIDR、设备指纹、邮箱、卡指纹、BIN、代付收款户与国家，支持批量启停。',
              endpoints: ['GET /v1/risk/name-list'],
              permCode: 'acquiring.risk.list_manage',
            },
            {
              title: '0–99 分规则引擎与三方降级',
              desc: '多维评分决定放行 / 强 3DS / 人工复核 / 拦截，支持影子模式灰度与 800ms 超时降级策略。',
              permCode: 'acquiring.risk.rule_manage',
            },
            {
              title: '运营监控预警事件闭环',
              desc: '监测连续失败、T1~T4 慢响应、月度拒付率红线（0.65%/0.9%/1%）及退款转争议实时处警。',
              endpoints: ['GET /v1/risk/alerts'],
              permCode: 'acquiring.risk.alert_manage',
            },
          ],
          quickLinks: [{ label: '管理 IM 告警群与机器人', to: '/im' }],
        },
      },
      {
        to: '/notify',
        label: '回调通知与模拟',
        permissions: ['acquiring.notify.view'],
        icon: Webhook,
        moduleMeta: {
          domainCode: 'trade_notify',
          subtitle: '商户正式 Webhook 投递任务与退避重试、死信队列补发、授权测试模拟回调',
          capabilities: [
            {
              title: '正式 Webhook 任务与投递日志',
              desc: '监控指数退避重试任务与响应日志，支持人工补发通知（严禁反改订单资金状态）。',
              endpoints: [
                'GET /v1/notify/tasks',
                'GET /v1/notify/logs',
                'POST /v1/notify/resend',
              ],
              permCode: 'acquiring.notify.resend',
            },
            {
              title: '授权测试模拟回调',
              desc: '仅向白名单测试 URL 发送携带 X-Mock-Callback 标识的模拟报文，防 SSRF 校验且独立留痕。',
              endpoints: ['POST /v1/notify/mock'],
              permCode: 'acquiring.notify.mock_callback',
            },
          ],
          quickLinks: [{ label: '返回下游商户档案', to: '/merchants' }],
        },
      },
      {
        to: '/im',
        label: 'IM 机器人与告警群',
        permissions: ['acquiring.im.view'],
        icon: Bot,
        implemented: true,
        moduleMeta: {
          domainCode: 'trade_im',
          subtitle: 'Telegram / 飞书 / Slack 多平台机器人隔离、群治理权限、交互卡片模板与指令日志',
          capabilities: [
            {
              title: '运营告警群 / 商户群 / 通道群管理',
              desc: '按群类型配置细粒度推送与指令开关（查单、查余额、代付二次确认审批、内充/预支指令）。',
              endpoints: ['GET /v1/im/groups'],
              permCode: 'acquiring.im.group_manage',
            },
            {
              title: '多平台机器人与代理池',
              desc: '隔离管理 Bot 密钥与独立网络出口代理，所有卡片原地更新与指令操作均幂等落库审计。',
              permCode: 'acquiring.im.bot_manage',
            },
            {
              title: '多语言交互卡片模板',
              desc: '维护交易告警、拒付预警与审批卡片模板变量配置。',
              permCode: 'acquiring.im.template_manage',
            },
          ],
          quickLinks: [{ label: '查看风控监控预警', to: '/risk' }],
        },
      },
    ],
  },
];

const ITEM_BY_PATH = new Map<string, { group: NavGroupConfig; item: NavItemConfig }>();
for (const group of NAV_GROUPS) {
  for (const item of group.items) {
    ITEM_BY_PATH.set(item.to, { group, item });
  }
}

export function findNavItemByPath(pathname: string) {
  return ITEM_BY_PATH.get(pathname);
}
