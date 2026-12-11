import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { formatAmount, formatDateTime, trimDecimal } from '@trade/shared';
import {
  Activity,
  ArrowLeft,
  FlaskConical,
  KeyRound,
  Layers,
  RefreshCw,
  Settings2,
  ShieldCheck,
  Wallet,
} from 'lucide-react';
import {
  adminApi,
  type AccountSetupProductItem,
  type ChannelAccountSetupResp,
  type ChannelBalanceInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, StatCard } from '@/components/ui';
import { COST_FEE_SCENE_META } from '@/components/channels/opsConstants';
import { cn } from '@/lib/cn';

function formatSyncPolicy(enabled?: boolean, intervalSec?: number) {
  if (!enabled) return '已关闭';
  if (intervalSec && intervalSec > 0) return `开启（每 ${intervalSec} 秒）`;
  return '开启（按系统默认）';
}

function formatSettleDays(days?: number, bizType?: number) {
  const n = days ?? (bizType === 1 ? 1 : 0);
  if (n <= 0) return 'D0（当日）';
  return `T+${n}`;
}

function formatProductStatus(status?: number) {
  if (status === 1) return { label: '启用', tone: 'green' as const };
  if (status === 2) return { label: '暂停', tone: 'amber' as const };
  return { label: '禁用', tone: 'slate' as const };
}

function formatPercentRate(raw?: string) {
  const s = trimDecimal(raw);
  if (!s || Number(s) === 0) return '';
  const pct = Number((Number(s) * 100).toFixed(4));
  return `${pct}%`;
}

function formatSingleCostFormula(
  rateDec?: string,
  fixedRaw?: string,
  minRaw?: string,
  maxRaw?: string,
  ccy?: string,
) {
  const rate = formatPercentRate(rateDec);
  const fixed = trimDecimal(fixedRaw);
  const hasFixed = Boolean(fixed && Number(fixed) > 0);
  const parts: string[] = [];
  if (rate) parts.push(rate);
  if (hasFixed) parts.push(`+${fixed} ${ccy || ''}`.trim());
  const base = parts.length > 0 ? parts.join(' ') : `0 ${ccy || ''}`.trim();
  const minStr = trimDecimal(minRaw);
  const maxStr = trimDecimal(maxRaw);
  const bounds: string[] = [];
  if (minStr && Number(minStr) > 0) bounds.push(`保底 ${minStr}`);
  if (maxStr && Number(maxStr) > 0) bounds.push(`封顶 ${maxStr}`);
  return bounds.length > 0 ? `${base} (${bounds.join(' / ')})` : base;
}

function formatCostCell(p: AccountSetupProductItem) {
  const defaultCcy = p.cost_fee_currency || p.currency || '';
  if (Array.isArray(p.cost_rules) && p.cost_rules.length > 0) {
    const sorted = [...p.cost_rules].sort((a, b) => (a.fee_scene || 0) - (b.fee_scene || 0));
    const primaryRule = sorted.find((r) => r.fee_scene === 1);
    const primary = primaryRule
      ? formatSingleCostFormula(
          primaryRule.rate,
          primaryRule.fixed_fee,
          primaryRule.min_fee,
          primaryRule.max_fee,
          primaryRule.fee_currency || defaultCcy,
        )
      : '未配成功交易成本';
    const extras = sorted
      .filter((r) => r.fee_scene !== 1)
      .map((r) => {
        const sceneLabel = COST_FEE_SCENE_META[r.fee_scene]?.label || `场景 ${r.fee_scene}`;
        const formula = formatSingleCostFormula(
          r.rate,
          r.fixed_fee,
          r.min_fee,
          r.max_fee,
          r.fee_currency || defaultCcy,
        );
        return `${sceneLabel}: ${formula}`;
      });
    return { primary, extras };
  }

  const rate = formatPercentRate(p.cost_rate);
  const fixed = trimDecimal(p.cost_fixed_fee);
  const hasFixed = Boolean(fixed && Number(fixed) > 0);
  const primaryParts: string[] = [];
  if (rate) primaryParts.push(rate);
  if (hasFixed) primaryParts.push(`+${fixed} ${defaultCcy}`.trim());

  const extras: string[] = [];
  const failFee = trimDecimal(p.fail_fixed_fee);
  if (failFee && Number(failFee) > 0) {
    extras.push(`失败: ${failFee} ${defaultCcy}`.trim());
  }
  const rebateRate = formatPercentRate(p.rebate_rate);
  const rebateFixed = trimDecimal(p.rebate_fixed_fee);
  if (rebateRate || (rebateFixed && Number(rebateFixed) > 0)) {
    const rParts: string[] = [];
    if (rebateRate) rParts.push(rebateRate);
    if (rebateFixed && Number(rebateFixed) > 0) rParts.push(`+${rebateFixed}`);
    extras.push(`返佣: ${rParts.join(' ')}`);
  }

  return {
    primary: primaryParts.length > 0 ? primaryParts.join(' ') : '未配置 / 0',
    extras,
  };
}

export function ChannelAccountDetailPage() {
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const accountCode = (searchParams.get('account_code') || '').trim();

  const [setup, setSetup] = useState<ChannelAccountSetupResp | null>(null);
  const [balances, setBalances] = useState<ChannelBalanceInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [refreshingBalance, setRefreshingBalance] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    if (!accountCode) return;
    setLoading(true);
    setError('');
    try {
      const [setupRes, balRes] = await Promise.all([
        adminApi.getChannelAccountSetup({ account_code: accountCode }),
        adminApi
          .listChannelBalances({ account_code: accountCode })
          .catch(() => ({ items: [] as ChannelBalanceInfo[] })),
      ]);
      setSetup(setupRes);
      setBalances(balRes.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载上游商户详情失败');
    } finally {
      setLoading(false);
    }
  }, [accountCode]);

  useEffect(() => {
    void load();
  }, [load]);

  const account = setup?.account;
  const channel = setup?.channel;
  const adapter = setup?.adapter;
  const configuredSecrets = setup?.configured_secret_keys ?? [];
  const products = setup?.products ?? [];

  const { payinProducts, payoutProducts } = useMemo(() => {
    const payin: AccountSetupProductItem[] = [];
    const payout: AccountSetupProductItem[] = [];
    for (const p of products) {
      if (p.biz_type === 2) payout.push(p);
      else payin.push(p);
    }
    return { payinProducts: payin, payoutProducts: payout };
  }, [products]);

  const handleRefreshBalance = async () => {
    if (!account) return;
    const fallbackCcy =
      channel?.supported_currencies?.find((c) => Boolean(c) && c !== '*') || 'USD';
    const targetCcy = (
      balances[0]?.currency ||
      account.settlement_currency ||
      account.limit_currency ||
      fallbackCcy
    )
      .trim()
      .toUpperCase();

    setRefreshingBalance(true);
    setError('');
    try {
      await adminApi.refreshChannelBalance({
        channel_code: account.channel_code,
        account_code: account.account_code,
        currency: targetCcy,
      });
      const balRes = await adminApi.listChannelBalances({ account_code: account.account_code });
      setBalances(balRes.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '刷新上游余额失败');
    } finally {
      setRefreshingBalance(false);
    }
  };

  if (!accountCode) {
    return (
      <div className="space-y-6 pb-10">
        <Card className="p-8 text-center space-y-3">
          <div className="text-base font-semibold text-apple-ink">未指定上游商户编码</div>
          <p className="text-xs text-apple-ink-muted-48">
            请从上游商户列表中选择一个商户账号查看详情。
          </p>
          <div>
            <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels')}>
              <ArrowLeft className="h-3.5 w-3.5" />
              返回通道列表
            </Button>
          </div>
        </Card>
      </div>
    );
  }

  const orderSyncOn = Boolean(account?.sync_order_enabled);
  const balanceSyncOn = Boolean(account?.sync_balance_enabled);

  return (
    <div className="space-y-6 pt-2 pb-12">
      {/* 吸顶磨砂顶栏 */}
      <div className="sticky top-14 z-10 -mx-5 sm:-mx-8 px-5 sm:px-8 py-3.5 border-b border-apple-hairline bg-apple-canvas-parchment/80 backdrop-blur-xl flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3 min-w-0">
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels')}>
            <ArrowLeft className="h-3.5 w-3.5" />
            返回
          </Button>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-base sm:text-lg font-semibold text-apple-ink font-mono truncate">
                {account?.account_code || accountCode}
              </h1>
              {account && (
                <Badge tone={account.status === 1 ? 'green' : account.status === 2 ? 'amber' : 'slate'} dot>
                  {account.status === 1 ? '启用' : account.status === 2 ? '熔断降级' : '禁用'}
                </Badge>
              )}
              {channel && (
                <Badge tone={channel.env === 2 ? 'green' : 'indigo'}>
                  {channel.env === 2 ? 'PROD' : 'SANDBOX'}
                </Badge>
              )}
            </div>
            <p className="text-xs text-apple-ink-muted-48 truncate mt-0.5">
              {account ? `${account.account_name}${channel ? ` · ${channel.channel_name}` : ''}` : '正在加载上游商户详情…'}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2 shrink-0">
          <Button type="button" variant="secondary" size="sm" disabled={loading} onClick={() => void load()}>
            <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
            刷新
          </Button>
          {account && (
            <>
              <Link
                to={`/channels/test?channel_code=${encodeURIComponent(account.channel_code)}&account_code=${encodeURIComponent(account.account_code)}`}
              >
                <Button variant="secondary" size="sm">
                  <FlaskConical className="h-3.5 w-3.5" />
                  通道测试
                </Button>
              </Link>
              <Link to={`/channels/setup?account_code=${encodeURIComponent(account.account_code)}&tab=basic`}>
                <Button variant="secondary" size="sm">
                  <Settings2 className="h-3.5 w-3.5" />
                  基础配置
                </Button>
              </Link>
              <Link to={`/channels/setup?account_code=${encodeURIComponent(account.account_code)}&tab=products`}>
                <Button size="sm">
                  <Layers className="h-3.5 w-3.5" />
                  产品配置
                </Button>
              </Link>
            </>
          )}
        </div>
      </div>

      {error && <Alert tone="red">{error}</Alert>}

      {!loading && !account && !error && (
        <Alert tone="amber">未找到编码为 {accountCode} 的上游商户记录。</Alert>
      )}

      {account && (
        <>
          {/* 关键指标概览 */}
          <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
            <StatCard
              label="API 凭据安全状态"
              value={account.has_credentials ? 'AES-256 已加密' : '未配置密钥'}
              icon={<ShieldCheck className="h-4 w-4" />}
              badge={
                <Badge tone={account.has_credentials ? 'green' : 'amber'} dot>
                  {account.has_credentials ? '已加密' : '待配置'}
                </Badge>
              }
              footer={
                <span className="text-apple-ink-muted-48">
                  已配置 {configuredSecrets.length} 项加密字段
                </span>
              }
            />

            <StatCard
              label="已开通通道产品"
              value={products.length}
              icon={<Layers className="h-4 w-4" />}
              footer={
                <div className="flex items-center gap-3 text-apple-ink-muted-48">
                  <span>代收 {payinProducts.length}</span>
                  <span>·</span>
                  <span>代付 {payoutProducts.length}</span>
                </div>
              }
            />

            <StatCard
              label="单日累计限额"
              value={formatAmount(account.daily_limit, account.limit_currency)}
              icon={<Wallet className="h-4 w-4" />}
              footer={
                <span className="text-apple-ink-muted-48 font-mono tabular-nums">
                  月限额: {formatAmount(account.monthly_limit, account.limit_currency)}
                </span>
              }
            />

            <StatCard
              label="自动同步策略"
              value={
                orderSyncOn && balanceSyncOn
                  ? '双项开启'
                  : orderSyncOn || balanceSyncOn
                    ? '部分开启'
                    : '已关闭'
              }
              icon={<Activity className="h-4 w-4" />}
              footer={
                <div className="flex flex-wrap items-center gap-x-2 text-apple-ink-muted-48">
                  <span>订单: {orderSyncOn ? '开' : '关'}</span>
                  <span>·</span>
                  <span>余额: {balanceSyncOn ? '开' : '关'}</span>
                </div>
              }
            />
          </div>

          {/* 基础信息 + 上游账户余额 */}
          <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
            <Card className="xl:col-span-7 p-5 sm:p-6 space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-apple-divider-soft pb-3.5">
                <div>
                  <h2 className="text-sm font-semibold text-apple-ink">商户基础信息与运行配置</h2>
                  <p className="text-xs text-apple-ink-muted-48 mt-0.5">
                    上游账户参数、限额维度、代理出口与定时同步策略
                  </p>
                </div>
                <Link to={`/channels/setup?account_code=${encodeURIComponent(account.account_code)}&tab=basic`}>
                  <Button variant="secondary" size="sm">
                    <Settings2 className="h-3.5 w-3.5" />
                    编辑基础配置
                  </Button>
                </Link>
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-x-6 divide-y divide-apple-divider-soft md:divide-y-0 md:gap-y-2.5 text-xs">
                {[
                  ['所属通道', `${account.channel_code}${channel?.channel_name ? ` (${channel.channel_name})` : ''}`],
                  ['绑定适配器', adapter ? `${adapter.name} (${adapter.code})` : channel?.adapter_code || '-'],
                  ['上游 MID', account.mid || '-'],
                  ['默认路由权重', String(account.weight ?? 100)],
                  ['日累计限额', formatAmount(account.daily_limit, account.limit_currency)],
                  ['月累计限额', formatAmount(account.monthly_limit, account.limit_currency)],
                  ['结算 / 统计币种', account.settlement_currency || account.limit_currency || '-'],
                  ['出口固定代理', account.egress_proxy || '直连（默认）'],
                  ['定时同步订单状态', formatSyncPolicy(account.sync_order_enabled, account.sync_order_interval_sec)],
                  ['定时同步通道余额', formatSyncPolicy(account.sync_balance_enabled, account.sync_balance_interval_sec)],
                  ['创建时间', formatDateTime(account.created_at)],
                ].map(([label, val]) => (
                  <div
                    key={label}
                    className="py-2 md:py-1.5 md:border-b md:border-apple-divider-soft flex items-center justify-between gap-4"
                  >
                    <span className="text-apple-ink-muted-48 shrink-0">{label}</span>
                    <span className="font-mono text-apple-ink text-right break-all">{val}</span>
                  </div>
                ))}
              </div>

              {configuredSecrets.length > 0 && (
                <div className="pt-2 space-y-2">
                  <div className="text-xs font-semibold text-apple-ink-muted-80 flex items-center gap-1.5">
                    <KeyRound className="h-3.5 w-3.5 text-apple-primary" />
                    已加密存储的密钥字段（仅显示键名）
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {configuredSecrets.map((key) => (
                      <span
                        key={key}
                        className="inline-flex items-center rounded-apple-xs border border-apple-hairline bg-apple-surface-pearl px-2 py-0.5 font-mono text-[11px] text-apple-ink-muted-80"
                      >
                        {key}
                      </span>
                    ))}
                  </div>
                </div>
              )}

              {account.remark && (
                <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-3.5 space-y-1">
                  <div className="text-xs font-semibold text-apple-ink-muted-48">运营备注</div>
                  <p className="text-xs text-apple-ink-muted-80 leading-relaxed whitespace-pre-wrap">
                    {account.remark}
                  </p>
                </div>
              )}
            </Card>

            <Card className="xl:col-span-5 p-5 sm:p-6 space-y-4">
              <div className="flex items-center justify-between gap-2 border-b border-apple-divider-soft pb-3.5">
                <div>
                  <h2 className="text-sm font-semibold text-apple-ink">上游账户余额</h2>
                  <p className="text-xs text-apple-ink-muted-48 mt-0.5">
                    实时拉取或最近一次同步缓存的上游可用 / 冻结 / 在途余额
                  </p>
                </div>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  disabled={refreshingBalance}
                  onClick={() => void handleRefreshBalance()}
                >
                  <RefreshCw className={cn('h-3.5 w-3.5', refreshingBalance && 'animate-spin')} />
                  实时刷新
                </Button>
              </div>

              {balances.length === 0 ? (
                <div className="rounded-apple-md border border-dashed border-apple-hairline bg-apple-surface-pearl py-10 px-4 text-center text-xs text-apple-ink-muted-48">
                  暂无余额快照，点击右上角「实时刷新」向上游通道发起查询。
                </div>
              ) : (
                <div className="space-y-3">
                  {balances.map((b) => (
                    <div
                      key={b.currency || String(b.id)}
                      className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-4 space-y-3"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <span className="font-mono text-sm font-semibold text-apple-ink">
                            {b.currency || '-'}
                          </span>
                          {b.low_balance_alert && <Badge tone="red">低水位</Badge>}
                          {b.last_query_status === 2 && <Badge tone="amber">查询失败</Badge>}
                        </div>
                        {b.last_query_at && (
                          <span className="text-[11px] text-apple-ink-muted-48 font-mono">
                            {formatDateTime(b.last_query_at)}
                          </span>
                        )}
                      </div>

                      <div className="flex items-baseline justify-between gap-2 border-b border-apple-divider-soft pb-2.5">
                        <span className="text-xs text-apple-ink-muted-48">可用余额</span>
                        <span className="text-lg font-semibold font-mono tabular-nums text-apple-ink">
                          {formatAmount(b.available_balance || '0', b.currency)}
                        </span>
                      </div>

                      <div className="grid grid-cols-3 gap-3 text-xs font-mono tabular-nums">
                        <div>
                          <div className="text-[11px] text-apple-ink-muted-48">冻结</div>
                          <div className="mt-0.5 text-apple-ink-muted-80">
                            {formatAmount(b.frozen_balance || '0', b.currency)}
                          </div>
                        </div>
                        <div>
                          <div className="text-[11px] text-apple-ink-muted-48">在途</div>
                          <div className="mt-0.5 text-apple-ink-muted-80">
                            {formatAmount(b.pending_balance || '0', b.currency)}
                          </div>
                        </div>
                        <div>
                          <div className="text-[11px] text-apple-ink-muted-48">总计</div>
                          <div className="mt-0.5 font-medium text-apple-ink">
                            {formatAmount(b.total_balance || '0', b.currency)}
                          </div>
                        </div>
                      </div>

                      {b.last_query_error && (
                        <div className="text-[11px] text-rose-600 break-all">
                          错误: {b.last_query_error}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>

          {/* 已开通产品明细 */}
          <Card className="p-5 sm:p-6 space-y-5">
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-apple-divider-soft pb-3.5">
              <div>
                <h2 className="text-sm font-semibold text-apple-ink">已开通产品明细</h2>
                <p className="text-xs text-apple-ink-muted-48 mt-0.5">
                  当前 MID 下配置的所有代收（PayIn）与代付（PayOut）通道产品、限额、成本及启用时段
                </p>
              </div>
              <Link to={`/channels/setup?account_code=${encodeURIComponent(account.account_code)}&tab=products`}>
                <Button variant="secondary" size="sm">
                  <Layers className="h-3.5 w-3.5" />
                  前往产品配置
                </Button>
              </Link>
            </div>

            {[
              { title: '代收产品（PayIn）', items: payinProducts, badgeTone: 'cyan' as const },
              { title: '代付产品（PayOut）', items: payoutProducts, badgeTone: 'green' as const },
            ].map((sec) => (
              <div key={sec.title} className="space-y-2.5">
                <div className="flex items-center gap-2">
                  <span className="text-xs font-semibold text-apple-ink">{sec.title}</span>
                  <Badge tone={sec.badgeTone}>{sec.items.length}</Badge>
                </div>

                {sec.items.length === 0 ? (
                  <div className="rounded-apple-md border border-dashed border-apple-hairline bg-apple-surface-pearl py-6 text-center text-xs text-apple-ink-muted-48">
                    暂未开通{sec.title}
                  </div>
                ) : (
                  <div className="overflow-x-auto rounded-apple-md border border-apple-divider-soft">
                    <table className="w-full text-left border-collapse">
                      <thead>
                        <tr className="border-b border-apple-divider-soft bg-apple-surface-pearl text-[11px] font-semibold text-apple-ink-muted-48">
                          <th className="px-3.5 py-2.5">支付方式 / 产品编码</th>
                          <th className="px-3.5 py-2.5">币种 / 国家</th>
                          <th className="px-3.5 py-2.5">单笔限额</th>
                          <th className="px-3.5 py-2.5">日限额 / 固定档位</th>
                          <th className="px-3.5 py-2.5">费率与成本</th>
                          <th className="px-3.5 py-2.5">结算 / 优先级</th>
                          <th className="px-3.5 py-2.5">每日启用时间</th>
                          <th className="px-3.5 py-2.5">状态</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-apple-divider-soft text-xs">
                        {sec.items.map((p) => {
                          const cost = formatCostCell(p);
                          const st = formatProductStatus(p.status);
                          const minStr = trimDecimal(p.min_amount) || '0';
                          const maxRaw = trimDecimal(p.max_amount);
                          const maxStr = !maxRaw || Number(maxRaw) === 0 ? '不限' : maxRaw;
                          const dailyRaw = trimDecimal(p.daily_limit);
                          const hasDaily = Boolean(dailyRaw && Number(dailyRaw) > 0);
                          return (
                            <tr key={p.product_code || `${p.method_code}_${p.currency}_${p.country_code}`} className="hover:bg-apple-surface-pearl/70">
                              <td className="px-3.5 py-3">
                                <div className="font-mono font-semibold text-apple-ink">
                                  {p.method_code || '-'}
                                </div>
                                <div className="font-mono text-[11px] text-apple-ink-muted-48 break-all mt-0.5">
                                  {p.product_code || '-'}
                                </div>
                              </td>
                              <td className="px-3.5 py-3 font-mono text-apple-ink-muted-80 whitespace-nowrap">
                                {p.currency || '-'} · {p.country_code?.trim() || '不限'}
                              </td>
                              <td className="px-3.5 py-3 font-mono tabular-nums text-apple-ink whitespace-nowrap">
                                {minStr} ~ {maxStr} {p.currency || ''}
                              </td>
                              <td className="px-3.5 py-3 font-mono tabular-nums text-apple-ink-muted-80">
                                <div>{hasDaily ? `${dailyRaw} ${p.currency || ''}` : '日限额: 不限'}</div>
                                {p.fixed_amounts && (
                                  <div className="text-[11px] text-apple-ink-muted-48 mt-0.5">
                                    固定: [{p.fixed_amounts}]
                                  </div>
                                )}
                              </td>
                              <td className="px-3.5 py-3 font-mono tabular-nums text-apple-ink">
                                <div>{cost.primary}</div>
                                {cost.extras.length > 0 && (
                                  <div className="text-[11px] text-apple-ink-muted-48 mt-0.5 space-y-0.5">
                                    {cost.extras.map((ex) => (
                                      <div key={ex}>{ex}</div>
                                    ))}
                                  </div>
                                )}
                              </td>
                              <td className="px-3.5 py-3 font-mono whitespace-nowrap text-apple-ink-muted-80">
                                {formatSettleDays(p.settle_days, p.biz_type)} · P{p.priority ?? 100}
                              </td>
                              <td className="px-3.5 py-3 font-mono text-apple-ink-muted-80 whitespace-nowrap">
                                {p.schedule_start_time &&
                                p.schedule_end_time &&
                                !(p.schedule_start_time === '00:00' && p.schedule_end_time === '23:59')
                                  ? `${p.schedule_start_time} ~ ${p.schedule_end_time}（服务器时间）`
                                  : '00:00 ~ 23:59（全天）'}
                              </td>
                              <td className="px-3.5 py-3 whitespace-nowrap">
                                <Badge tone={st.tone} dot>
                                  {st.label}
                                </Badge>
                              </td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            ))}
          </Card>
        </>
      )}
    </div>
  );
}
