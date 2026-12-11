import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { formatAmount } from '@trade/shared';
import { KeyRound, Layers, Pencil, Plug, Plus, RefreshCw, Search, Settings2, Wallet } from 'lucide-react';
import { adminApi, type AdapterMetadata, type ChannelAccountInfo, type ChannelBalanceInfo, type ChannelInfo, type ChannelProductInfo, type CurrencyInfo } from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  type CurrencyOption,
  Input,
  PageHeader,
  PaginationBar,
  StatCard,
  useClientPagination,
} from '@/components/ui';
import { ChannelUpsertModal } from '@/components/channels/ChannelUpsertModal';
import { FALLBACK_CURRENCIES } from '@/components/merchants/constants';
import { cn } from '@/lib/cn';

type AccountQuickFilter = 'all' | 'active' | 'abnormal' | 'no_secret' | 'balance_issue';

function formatChannelScope(items?: string[], emptyText = '不限 (*)') {
  if (!items || items.length === 0) return emptyText;
  const cleaned = items.map((s) => s.trim()).filter(Boolean);
  if (cleaned.length === 0 || (cleaned.length === 1 && cleaned[0] === '*')) return emptyText;
  return cleaned.join(' / ');
}

export function ChannelsPage() {
  const navigate = useNavigate();
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [balances, setBalances] = useState<ChannelBalanceInfo[]>([]);
  const [products, setProducts] = useState<ChannelProductInfo[]>([]);
  const [refreshingAccount, setRefreshingAccount] = useState<string | null>(null);
  const [adapters, setAdapters] = useState<AdapterMetadata[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [selectedChannel, setSelectedChannel] = useState('');
  const [quickFilter, setQuickFilter] = useState<AccountQuickFilter>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [channelModalOpen, setChannelModalOpen] = useState(false);
  const [editingChannel, setEditingChannel] = useState<ChannelInfo | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    adminApi
      .listCurrencies({ status: 1 })
      .then((res) => setCurrencies(res.items ?? []))
      .catch(() => setCurrencies([]));
  }, []);

  const currencyOptions = useMemo<CurrencyOption[]>(() => {
    if (currencies.length > 0) {
      return currencies
        .filter((c) => Boolean(c.code))
        .map((c) => ({ code: c.code, name: c.name, symbol: c.symbol }));
    }
    return FALLBACK_CURRENCIES.map((code) => ({ code }));
  }, [currencies]);

  const load = () => {
    setError('');
    Promise.all([
      adminApi.listChannels({ page: 1, page_size: 100 }),
      adminApi.listChannelAccounts({ channel_code: selectedChannel || undefined }),
      adminApi.listAdapters(),
      adminApi
        .listChannelBalances({ channel_code: selectedChannel || undefined })
        .catch(() => ({ items: [] as ChannelBalanceInfo[] })),
      adminApi
        .listChannelProducts({ channel_code: selectedChannel || undefined, status: 1 })
        .catch(() => ({ items: [] as ChannelProductInfo[] })),
    ])
      .then(([cRes, aRes, adpRes, balRes, prodRes]) => {
        setChannels(cRes.items ?? []);
        setAccounts(aRes.items ?? []);
        setAdapters(adpRes.items ?? []);
        setBalances(balRes.items ?? []);
        setProducts(prodRes.items ?? []);
      })
      .catch((err) => setError(err instanceof Error ? err.message : '加载通道失败'));
  };

  useEffect(() => {
    load();
  }, [selectedChannel]);

  const balancesByAccount = useMemo(() => {
    const map = new Map<string, ChannelBalanceInfo[]>();
    for (const b of balances) {
      const key = (b.account_code || '').trim();
      if (!key) continue;
      const list = map.get(key) ?? [];
      list.push(b);
      map.set(key, list);
    }
    return map;
  }, [balances]);

  const productsByAccount = useMemo(() => {
    const map = new Map<string, { payin: ChannelProductInfo[]; payout: ChannelProductInfo[] }>();
    for (const p of products) {
      const key = (p.account_code || '').trim();
      if (!key) continue;
      const group = map.get(key) ?? { payin: [], payout: [] };
      if (p.biz_type === 2) {
        group.payout.push(p);
      } else {
        group.payin.push(p);
      }
      map.set(key, group);
    }
    return map;
  }, [products]);

  const formatProductTag = (p: ChannelProductInfo) =>
    `${p.method_code || p.product_code} · ${p.currency || '-'}/${p.country_code?.trim() || '*'}`;

  const formatProductTitle = (p: ChannelProductInfo) =>
    `${p.product_code}${p.min_amount || p.max_amount ? ` | 单笔 ${p.min_amount || '0'} ~ ${p.max_amount || '不限'} ${p.currency || ''}` : ''}`;

  const renderProductBadges = (items: ChannelProductInfo[], tone: 'sky' | 'emerald') => {
    if (items.length === 0) {
      return <span className="text-slate-400">未开通</span>;
    }
    const badgeClass =
      tone === 'sky'
        ? 'inline-flex items-center rounded-apple-pill border border-apple-primary/20 bg-apple-primary/6 px-2 py-0.5 font-mono text-[11px] font-medium text-apple-primary whitespace-nowrap'
        : 'inline-flex items-center rounded-md border border-emerald-200/80 bg-emerald-50 px-1.5 py-0.5 font-mono text-[11px] font-medium text-emerald-700 whitespace-nowrap';
    return (
      <div className="flex flex-wrap gap-1 max-w-[240px]">
        {items.map((p) => (
          <span key={p.id || p.product_code} title={formatProductTitle(p)} className={badgeClass}>
            {formatProductTag(p)}
          </span>
        ))}
      </div>
    );
  };

  const handleRefreshBalance = async (acc: ChannelAccountInfo) => {
    const existingList = balancesByAccount.get(acc.account_code) ?? [];
    const ch = channels.find((c) => c.channel_code === acc.channel_code);
    const fallbackCcy =
      ch?.supported_currencies?.find((c) => Boolean(c) && c !== '*') || 'USD';
    const targetCcy = (
      existingList[0]?.currency ||
      acc.settlement_currency ||
      acc.limit_currency ||
      fallbackCcy
    )
      .trim()
      .toUpperCase();

    setRefreshingAccount(acc.account_code);
    setError('');
    try {
      await adminApi.refreshChannelBalance({
        channel_code: acc.channel_code,
        account_code: acc.account_code,
        currency: targetCcy,
      });
      const balRes = await adminApi.listChannelBalances({
        channel_code: selectedChannel || undefined,
      });
      setBalances(balRes.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '刷新上游余额失败');
    } finally {
      setRefreshingAccount(null);
    }
  };

  const activeChannelObj = useMemo(
    () => channels.find((c) => c.channel_code === selectedChannel) ?? null,
    [channels, selectedChannel],
  );

  const activeAdapterObj = useMemo(() => {
    if (!activeChannelObj) return null;
    const code = (activeChannelObj.adapter_code || '').trim().toLowerCase();
    return adapters.find((a) => a.code.trim().toLowerCase() === code) ?? null;
  }, [activeChannelObj, adapters]);

  const summaryStats = useMemo(() => {
    let prodChannels = 0;
    let sbxChannels = 0;
    let inactiveChannels = 0;
    for (const c of channels) {
      if (c.env === 2) prodChannels++;
      else sbxChannels++;
      if (c.status !== 1) inactiveChannels++;
    }

    let activeAccounts = 0;
    let degradedAccounts = 0;
    let disabledAccounts = 0;
    let encryptedAccounts = 0;
    let balanceIssueAccounts = 0;
    for (const a of accounts) {
      if (a.status === 1) activeAccounts++;
      else if (a.status === 2) degradedAccounts++;
      else disabledAccounts++;
      if (a.has_credentials) encryptedAccounts++;

      const accBals = balancesByAccount.get(a.account_code) ?? [];
      if (accBals.some((b) => b.low_balance_alert || b.last_query_status === 2)) {
        balanceIssueAccounts++;
      }
    }

    let payinProductCount = 0;
    let payoutProductCount = 0;
    for (const p of products) {
      if (p.biz_type === 2) payoutProductCount++;
      else payinProductCount++;
    }

    const syncedAccounts = new Set<string>();
    let lowBalanceCount = 0;
    let failedBalanceCount = 0;
    for (const b of balances) {
      const code = (b.account_code || '').trim();
      if (code) syncedAccounts.add(code);
      if (b.low_balance_alert) lowBalanceCount++;
      if (b.last_query_status === 2) failedBalanceCount++;
    }

    return {
      prodChannels,
      sbxChannels,
      inactiveChannels,
      activeAccounts,
      degradedAccounts,
      disabledAccounts,
      encryptedAccounts,
      balanceIssueAccounts,
      payinProductCount,
      payoutProductCount,
      syncedBalanceAccounts: syncedAccounts.size,
      lowBalanceCount,
      failedBalanceCount,
    };
  }, [channels, accounts, products, balances, balancesByAccount]);

  const filteredAccounts = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return accounts.filter((a) => {
      if (quickFilter === 'active' && a.status !== 1) return false;
      if (quickFilter === 'abnormal' && a.status === 1) return false;
      if (quickFilter === 'no_secret' && a.has_credentials) return false;
      if (quickFilter === 'balance_issue') {
        const accBals = balancesByAccount.get(a.account_code) ?? [];
        if (!accBals.some((b) => b.low_balance_alert || b.last_query_status === 2)) {
          return false;
        }
      }
      if (!q) return true;
      return (
        a.account_code.toLowerCase().includes(q) ||
        a.account_name.toLowerCase().includes(q) ||
        (a.mid || '').toLowerCase().includes(q) ||
        a.channel_code.toLowerCase().includes(q)
      );
    });
  }, [accounts, quickFilter, searchQuery, balancesByAccount]);

  const {
    page,
    pageSize,
    total: accountTotal,
    pageItems: pagedAccounts,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(filteredAccounts, 20);

  useEffect(() => {
    resetPage();
  }, [selectedChannel, quickFilter, searchQuery, resetPage]);

  const openCreateChannel = () => {
    setEditingChannel(null);
    setChannelModalOpen(true);
  };

  const openEditChannel = (ch: ChannelInfo) => {
    setEditingChannel(ch);
    setChannelModalOpen(true);
  };

  return (
    <div className="space-y-6 py-6">
      <PageHeader
        eyebrow={<Badge tone="cyan" dot>PSP Channels &amp; MIDs</Badge>}
        title="通道列表"
        subtitle="管理上游通道主配置及其名下商户账号；点击任意行可查看详情，或进入基础配置 / 产品配置"
        actions={
          <>
            <Button variant="secondary" size="sm" onClick={load}>
              <RefreshCw className="h-3.5 w-3.5" />
              刷新
            </Button>
            <Button variant="secondary" size="sm" onClick={openCreateChannel}>
              <Plus className="h-3.5 w-3.5" />
              新建上游通道
            </Button>
            <Link to={selectedChannel ? `/channels/setup?channel_code=${encodeURIComponent(selectedChannel)}` : '/channels/setup'}>
              <Button size="sm">
                <Settings2 className="h-3.5 w-3.5" />
                新建上游商户
              </Button>
            </Link>
          </>
        }
      />

      {error && <Alert tone="red">{error}</Alert>}

      {/* 顶部关键指标概览 */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        <StatCard
          label="上游通道数"
          value={channels.length}
          icon={<Plug className="h-4 w-4" />}
          badge={<Badge tone="green" dot>PROD {summaryStats.prodChannels}</Badge>}
          footer={
            <div className="flex items-center justify-between gap-2 text-apple-ink-muted-48">
              <span>
                沙盒 SBX: {summaryStats.sbxChannels}
                {summaryStats.inactiveChannels > 0 ? ` · 非启用 ${summaryStats.inactiveChannels}` : ''}
              </span>
              <Link to="/channels/adapters" className="text-apple-primary hover:text-apple-primary-focus font-medium shrink-0">
                适配器目录 →
              </Link>
            </div>
          }
        />

        <StatCard
          label="上游商户（MID）"
          value={accounts.length}
          icon={<KeyRound className="h-4 w-4" />}
          badge={<Badge tone="green" dot>启用 {summaryStats.activeAccounts}</Badge>}
          footer={
            <div className="text-apple-ink-muted-48 truncate">
              已配密钥 {summaryStats.encryptedAccounts}/{accounts.length}
              {summaryStats.degradedAccounts > 0 ? ` · 熔断 ${summaryStats.degradedAccounts}` : ''}
              {summaryStats.disabledAccounts > 0 ? ` · 禁用 ${summaryStats.disabledAccounts}` : ''}
            </div>
          }
        />

        <StatCard
          label="已开通通道产品"
          value={products.length}
          icon={<Layers className="h-4 w-4" />}
          footer={
            <div className="flex items-center gap-3 text-apple-ink-muted-48">
              <span>代收 PayIn: {summaryStats.payinProductCount}</span>
              <span>·</span>
              <span>代付 PayOut: {summaryStats.payoutProductCount}</span>
            </div>
          }
        />

        <StatCard
          label="余额巡检与告警"
          value={summaryStats.syncedBalanceAccounts}
          icon={<Wallet className="h-4 w-4" />}
          badge={
            summaryStats.lowBalanceCount + summaryStats.failedBalanceCount > 0 ? (
              <Badge tone="amber" dot>
                异常 {summaryStats.lowBalanceCount + summaryStats.failedBalanceCount}
              </Badge>
            ) : (
              <Badge tone="green" dot>正常</Badge>
            )
          }
          footer={
            <div className="flex items-center justify-between gap-2 text-apple-ink-muted-48">
              <span>
                低水位 {summaryStats.lowBalanceCount} · 查询失败 {summaryStats.failedBalanceCount}
              </span>
              {summaryStats.balanceIssueAccounts > 0 && (
                <button
                  type="button"
                  onClick={() => setQuickFilter('balance_issue')}
                  className="text-apple-primary hover:text-apple-primary-focus font-medium cursor-pointer shrink-0"
                >
                  仅看异常 →
                </button>
              )}
            </div>
          }
        />
      </div>

      {/* 通道筛选条 */}
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          onClick={() => setSelectedChannel('')}
          className={cn(
            'px-3.5 py-1.5 rounded-apple-pill text-xs font-medium border transition-colors cursor-pointer',
            selectedChannel === ''
              ? 'bg-apple-ink text-apple-on-dark border-apple-ink'
              : 'bg-apple-canvas text-apple-ink-muted-80 border-apple-hairline hover:bg-apple-surface-pearl hover:text-apple-ink',
          )}
        >
          全部通道 ({channels.length})
        </button>
        {channels.map((ch) => (
          <div
            key={ch.channel_code}
            className={cn(
              'inline-flex items-center rounded-apple-pill text-xs font-medium border transition-colors',
              selectedChannel === ch.channel_code
                ? 'bg-apple-ink text-apple-on-dark border-apple-ink'
                : 'bg-apple-canvas text-apple-ink-muted-80 border-apple-hairline hover:bg-apple-surface-pearl hover:text-apple-ink',
            )}
          >
            <button
              type="button"
              onClick={() => setSelectedChannel(ch.channel_code)}
              className="px-3 py-1.5 flex items-center gap-2 cursor-pointer"
            >
              <span>{ch.channel_name}</span>
              <span className="opacity-75 font-mono">{ch.adapter_code}</span>
              <span
                className={cn(
                  'rounded px-1.5 py-0.5 text-[10px] font-mono',
                  selectedChannel === ch.channel_code
                    ? 'bg-white/15 text-white'
                    : ch.env === 2
                      ? 'bg-emerald-50 text-emerald-700'
                      : 'bg-indigo-50 text-indigo-700',
                )}
              >
                {ch.env === 2 ? 'PROD' : 'SBX'}
              </span>
            </button>
            <button
              type="button"
              onClick={() => openEditChannel(ch)}
              title="编辑通道（支持币种等）"
              aria-label={`编辑通道 ${ch.channel_name}`}
              className={cn(
                'pr-2.5 pl-1.5 py-1.5 border-l cursor-pointer transition-colors',
                selectedChannel === ch.channel_code
                  ? 'border-white/20 text-white/80 hover:text-white'
                  : 'border-slate-200 text-slate-400 hover:text-slate-700',
              )}
            >
              <Pencil className="h-3 w-3" />
            </button>
          </div>
        ))}
      </div>

      {/* 选中单个通道时展示当前通道信息条 */}
      {activeChannelObj && (
        <Card className="px-5 py-4 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="space-y-1.5 flex-1 min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-sm font-semibold text-apple-ink">{activeChannelObj.channel_name}</span>
              <span className="font-mono text-xs text-apple-ink-muted-48">{activeChannelObj.channel_code}</span>
              <Badge tone={activeChannelObj.env === 2 ? 'green' : 'indigo'}>
                {activeChannelObj.env === 2 ? 'PROD' : 'SANDBOX'}
              </Badge>
              <Badge tone={activeChannelObj.status === 1 ? 'green' : activeChannelObj.status === 2 ? 'amber' : 'slate'} dot>
                {activeChannelObj.status === 1 ? '启用' : activeChannelObj.status === 2 ? '维护中' : '禁用'}
              </Badge>
              <Badge tone="cyan">
                适配器: {activeAdapterObj ? `${activeAdapterObj.name} (${activeAdapterObj.code})` : activeChannelObj.adapter_code}
              </Badge>
              <span className="text-xs font-mono text-apple-ink-muted-48">
                超时: {activeChannelObj.timeout_ms || 15000}ms
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-xs text-apple-ink-muted-48">
              <span>
                API 网关:{' '}
                <span className="font-mono text-apple-ink-muted-80">{activeChannelObj.api_base_url || '-'}</span>
              </span>
              <span>
                回调域名:{' '}
                <span className="font-mono text-apple-ink-muted-80">{activeChannelObj.callback_domain || '-'}</span>
              </span>
              <span>
                支持国家:{' '}
                <span className="font-mono text-apple-ink-muted-80">
                  {formatChannelScope(activeChannelObj.supported_countries)}
                </span>
              </span>
              <span>
                支持币种:{' '}
                <span className="font-mono text-apple-ink-muted-80">
                  {formatChannelScope(activeChannelObj.supported_currencies)}
                </span>
              </span>
            </div>
          </div>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => openEditChannel(activeChannelObj)}
            className="shrink-0 self-end sm:self-center"
          >
            <Pencil className="h-3.5 w-3.5" />
            编辑通道
          </Button>
        </Card>
      )}

      {/* MID 状态快捷筛选 + 搜索框 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-1.5">
          {[
            { key: 'all' as const, label: `全部商户 (${accounts.length})` },
            { key: 'active' as const, label: `启用 (${summaryStats.activeAccounts})` },
            {
              key: 'abnormal' as const,
              label: `熔断 / 禁用 (${summaryStats.degradedAccounts + summaryStats.disabledAccounts})`,
            },
            {
              key: 'no_secret' as const,
              label: `未配密钥 (${accounts.length - summaryStats.encryptedAccounts})`,
            },
            {
              key: 'balance_issue' as const,
              label: `余额异常 (${summaryStats.balanceIssueAccounts})`,
            },
          ].map((item) => (
            <button
              key={item.key}
              type="button"
              onClick={() => setQuickFilter(item.key)}
              className={cn(
                'px-3 py-1.5 rounded-apple-pill text-xs font-medium border transition-colors cursor-pointer',
                quickFilter === item.key
                  ? 'bg-apple-primary text-apple-on-primary border-apple-primary'
                  : 'bg-apple-surface-pearl text-apple-ink-muted-80 border-apple-hairline hover:bg-apple-canvas hover:text-apple-ink',
              )}
            >
              {item.label}
            </button>
          ))}
        </div>

        <div className="relative w-full sm:w-64">
          <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
          <Input
            placeholder="搜索账号编码 / 名称 / MID..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="h-9 pl-8 rounded-apple-pill"
          />
        </div>
      </div>

      {/* 上游商户账号表格 */}
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">商户账号编码</th>
                <th className="px-4 py-3">所属通道</th>
                <th className="px-4 py-3">名称 / MID</th>
                <th className="px-4 py-3">API 凭据</th>
                <th className="px-4 py-3">日 / 月限额</th>
                <th className="px-4 py-3">上游余额</th>
                <th className="px-4 py-3">代收产品</th>
                <th className="px-4 py-3">代付产品</th>
                <th className="px-4 py-3">状态</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filteredAccounts.length === 0 ? (
                <tr>
                  <td colSpan={10} className="px-4 py-12 text-center text-slate-500 text-sm">
                    {accounts.length === 0
                      ? '暂无上游商户账号，点击右上角「新建上游商户」开始配置'
                      : '没有匹配筛选条件的商户账号'}
                  </td>
                </tr>
              ) : (
                pagedAccounts.map((acc) => (
                  <tr
                    key={acc.account_code}
                    onClick={() => navigate(`/channels/detail?account_code=${encodeURIComponent(acc.account_code)}`)}
                    className="hover:bg-slate-50/80 transition-colors cursor-pointer"
                  >
                    <td className="px-4 py-3.5 font-mono text-xs font-medium text-sky-700">{acc.account_code}</td>
                    <td className="px-4 py-3.5">
                      <Badge tone="indigo">{acc.channel_code}</Badge>
                    </td>
                    <td className="px-4 py-3.5">
                      <div className="font-medium text-slate-900">{acc.account_name}</div>
                      {acc.mid && <div className="text-xs text-slate-500 font-mono">MID: {acc.mid}</div>}
                    </td>
                    <td className="px-4 py-3.5">
                      <Badge tone={acc.has_credentials ? 'green' : 'amber'} dot>
                        {acc.has_credentials ? '已加密存储' : '未配置'}
                      </Badge>
                    </td>
                    <td className="px-4 py-3.5 text-xs font-mono tabular-nums text-slate-700">
                      <div>日: {formatAmount(acc.daily_limit, acc.limit_currency)}</div>
                      <div className="text-slate-500">月: {formatAmount(acc.monthly_limit, acc.limit_currency)}</div>
                    </td>
                    <td className="px-4 py-3.5 text-xs">
                      {(() => {
                        const accBalances = balancesByAccount.get(acc.account_code) ?? [];
                        const isRefreshing = refreshingAccount === acc.account_code;
                        return (
                          <div className="flex items-start gap-2">
                            <div className="space-y-1 min-w-[110px]">
                              {accBalances.length === 0 ? (
                                <span className="text-slate-400">未查询</span>
                              ) : (
                                accBalances.map((b) => {
                                  const frozenNum = Number(b.frozen_balance || 0);
                                  return (
                                    <div key={b.currency || String(b.id)} className="space-y-0.5">
                                      <div className="flex items-center gap-1.5 font-mono tabular-nums font-medium text-slate-900">
                                        <span>
                                          {formatAmount(b.available_balance || '0', b.currency)}
                                        </span>
                                        {b.low_balance_alert && <Badge tone="red">低水位</Badge>}
                                        {b.last_query_status === 2 && <Badge tone="amber">查询失败</Badge>}
                                      </div>
                                      {frozenNum > 0 && (
                                        <div className="text-[11px] font-mono text-slate-500">
                                          冻结: {formatAmount(b.frozen_balance || '0', b.currency)}
                                        </div>
                                      )}
                                    </div>
                                  );
                                })
                              )}
                            </div>
                            <button
                              type="button"
                              title="实时刷新上游余额"
                              disabled={isRefreshing}
                              onClick={(e) => {
                                e.stopPropagation();
                                void handleRefreshBalance(acc);
                              }}
                              className="mt-0.5 rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-50 cursor-pointer"
                            >
                              <RefreshCw className={cn('h-3.5 w-3.5', isRefreshing && 'animate-spin')} />
                            </button>
                          </div>
                        );
                      })()}
                    </td>
                    <td className="px-4 py-3.5 text-xs">
                      {renderProductBadges(productsByAccount.get(acc.account_code)?.payin ?? [], 'sky')}
                    </td>
                    <td className="px-4 py-3.5 text-xs">
                      {renderProductBadges(productsByAccount.get(acc.account_code)?.payout ?? [], 'emerald')}
                    </td>
                    <td className="px-4 py-3.5">
                      <Badge tone={acc.status === 1 ? 'green' : acc.status === 2 ? 'amber' : 'slate'} dot>
                        {acc.status === 1 ? '启用' : acc.status === 2 ? '熔断降级' : '禁用'}
                      </Badge>
                    </td>
                    <td className="px-4 py-3.5 text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
                        <Link to={`/channels/setup?account_code=${encodeURIComponent(acc.account_code)}&tab=basic`}>
                          <Button variant="secondary" size="sm">
                            <Settings2 className="h-3.5 w-3.5" />
                            基础配置
                          </Button>
                        </Link>
                        <Link to={`/channels/setup?account_code=${encodeURIComponent(acc.account_code)}&tab=products`}>
                          <Button variant="secondary" size="sm">
                            <Layers className="h-3.5 w-3.5" />
                            产品配置
                          </Button>
                        </Link>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <PaginationBar
          total={accountTotal}
          page={page}
          pageSize={pageSize}
          unit="个上游商户"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>
      {/* 新建 / 编辑上游通道弹窗 */}
      <ChannelUpsertModal
        open={channelModalOpen}
        editingChannel={editingChannel}
        adapters={adapters}
        currencyOptions={currencyOptions}
        onClose={() => {
          setChannelModalOpen(false);
          setEditingChannel(null);
        }}
        onSaved={() => {
          setChannelModalOpen(false);
          setEditingChannel(null);
          load();
        }}
      />
    </div>
  );
}
