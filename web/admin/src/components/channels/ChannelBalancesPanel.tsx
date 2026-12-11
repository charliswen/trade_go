import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { formatAmount, formatDateTime } from '@trade/shared';
import {
  AlertTriangle,
  BellRing,
  CheckCircle2,
  RefreshCw,
  SlidersHorizontal,
  Wallet,
} from 'lucide-react';
import {
  adminApi,
  type ChannelAccountInfo,
  type ChannelBalanceInfo,
  type ChannelInfo,
  type CurrencyInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Label,
  Modal,
  PaginationBar,
  Select,
  StatCard,
  useClientPagination,
} from '@/components/ui';
import { BALANCE_QUERY_STATUS_META } from '@/components/channels/opsConstants';

export function ChannelBalancesPanel({
  channels,
  accounts,
  currencies,
}: {
  channels: ChannelInfo[];
  accounts: ChannelAccountInfo[];
  currencies: CurrencyInfo[];
}) {
  const [items, setItems] = useState<ChannelBalanceInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 筛选条件
  const [channelCode, setChannelCode] = useState('');
  const [accountCode, setAccountCode] = useState('');
  const [currency, setCurrency] = useState('');
  const [onlyLowBalance, setOnlyLowBalance] = useState(false);

  // 行级刷新状态
  const [refreshingKey, setRefreshingKey] = useState<string | null>(null);

  // 主动查单 Modal（针对尚未生成快照或指定 MID+币种立即查询）
  const [queryModalOpen, setQueryModalOpen] = useState(false);
  const [queryForm, setQueryForm] = useState({
    channel_code: '',
    account_code: '',
    currency: 'USD',
  });
  const [querySaving, setQuerySaving] = useState(false);
  const [queryModalError, setQueryModalError] = useState('');

  // 低水位阈值配置 Modal
  const [alertModalOpen, setAlertModalOpen] = useState(false);
  const [alertTargetLocked, setAlertTargetLocked] = useState(false);
  const [alertForm, setAlertForm] = useState({
    account_code: '',
    currency: 'USD',
    alert_threshold: '0',
    reason: '',
  });
  const [alertSaving, setAlertSaving] = useState(false);
  const [alertModalError, setAlertModalError] = useState('');

  const loadBalances = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listChannelBalances({
        channel_code: channelCode || undefined,
        account_code: accountCode.trim() || undefined,
        currency: currency || undefined,
        only_low_balance: onlyLowBalance || undefined,
      });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载通道余额快照失败');
    } finally {
      setLoading(false);
    }
  }, [channelCode, accountCode, currency, onlyLowBalance]);

  useEffect(() => {
    void loadBalances();
  }, [loadBalances]);

  const {
    page,
    pageSize,
    total,
    pageItems,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(items, 20);

  useEffect(() => {
    resetPage();
  }, [channelCode, accountCode, currency, onlyLowBalance, resetPage]);

  const stats = useMemo(() => {
    let lowCount = 0;
    let failCount = 0;
    let autoCount = 0;
    for (const row of items) {
      if (row.low_balance_alert) lowCount += 1;
      if (row.last_query_status === 2) failCount += 1;
      if (row.auto_query_supported) autoCount += 1;
    }
    return { total: items.length, lowCount, failCount, autoCount };
  }, [items]);

  const currencyCodes = useMemo(() => {
    const set = new Set<string>();
    for (const c of currencies) {
      if (c.code) set.add(c.code);
    }
    for (const row of items) {
      if (row.currency) set.add(row.currency);
    }
    if (set.size === 0) {
      ['USD', 'EUR', 'GBP', 'BRL', 'THB', 'IDR', 'PHP', 'MYR', 'VND', 'JPY'].forEach((c) => set.add(c));
    }
    return Array.from(set).sort();
  }, [currencies, items]);

  const handleRowRefresh = async (row: ChannelBalanceInfo) => {
    if (!row.account_code) return;
    const key = `${row.account_code}:${row.currency ?? ''}`;
    setRefreshingKey(key);
    setError('');
    setNotice('');
    try {
      const res = await adminApi.refreshChannelBalance({
        channel_code: row.channel_code,
        account_code: row.account_code,
        currency: row.currency,
      });
      setNotice(
        `已刷新 ${row.account_code} (${res.currency ?? row.currency ?? '-'}) 余额：可用 ${formatAmount(res.available ?? '0')}，总计 ${formatAmount(res.total ?? '0')}`,
      );
      await loadBalances();
    } catch (err) {
      setError(err instanceof Error ? err.message : '刷新上游余额失败（已保留原有快照）');
      await loadBalances();
    } finally {
      setRefreshingKey(null);
    }
  };

  const openQueryModal = () => {
    const firstAcc = accounts.find((a) => !channelCode || a.channel_code === channelCode);
    setQueryForm({
      channel_code: firstAcc?.channel_code ?? channelCode ?? '',
      account_code: firstAcc?.account_code ?? '',
      currency: currency || firstAcc?.settlement_currency || 'USD',
    });
    setQueryModalError('');
    setQueryModalOpen(true);
  };

  const handleQuerySubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!queryForm.account_code.trim()) {
      setQueryModalError('请选择或填写通道 MID 账号编码');
      return;
    }
    setQuerySaving(true);
    setQueryModalError('');
    setNotice('');
    try {
      const res = await adminApi.refreshChannelBalance({
        channel_code: queryForm.channel_code.trim() || undefined,
        account_code: queryForm.account_code.trim(),
        currency: queryForm.currency.trim().toUpperCase() || undefined,
      });
      setQueryModalOpen(false);
      setNotice(
        `主动查询成功：${queryForm.account_code} (${res.currency ?? queryForm.currency}) 可用 ${formatAmount(res.available ?? '0')}`,
      );
      await loadBalances();
    } catch (err) {
      setQueryModalError(err instanceof Error ? err.message : '查询上游余额失败');
    } finally {
      setQuerySaving(false);
    }
  };

  const openAlertModal = (row?: ChannelBalanceInfo) => {
    if (row) {
      setAlertTargetLocked(true);
      setAlertForm({
        account_code: row.account_code ?? '',
        currency: row.currency ?? 'USD',
        alert_threshold: row.alert_threshold ?? '0',
        reason: '',
      });
    } else {
      const firstAcc = accounts[0];
      setAlertTargetLocked(false);
      setAlertForm({
        account_code: firstAcc?.account_code ?? '',
        currency: currency || firstAcc?.settlement_currency || 'USD',
        alert_threshold: '1000',
        reason: '',
      });
    }
    setAlertModalError('');
    setAlertModalOpen(true);
  };

  const handleAlertSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!alertForm.account_code.trim() || !alertForm.currency.trim()) {
      setAlertModalError('MID 账号编码与币种不能为空');
      return;
    }
    setAlertSaving(true);
    setAlertModalError('');
    setNotice('');
    try {
      await adminApi.updateChannelBalanceAlert({
        account_code: alertForm.account_code.trim(),
        currency: alertForm.currency.trim().toUpperCase(),
        alert_threshold: alertForm.alert_threshold.trim() || '0',
        reason: alertForm.reason.trim() || undefined,
      });
      setAlertModalOpen(false);
      setNotice(
        `已更新 ${alertForm.account_code} (${alertForm.currency.toUpperCase()}) 低水位预警阈值为 ${alertForm.alert_threshold || '0'}`,
      );
      await loadBalances();
    } catch (err) {
      setAlertModalError(err instanceof Error ? err.message : '更新余额预警阈值失败');
    } finally {
      setAlertSaving(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
        <StatCard
          label="余额快照账户数"
          value={stats.total}
          icon={<Wallet className="h-4 w-4" />}
          footer={<span className="text-slate-500">按 MID × 币种独立记录</span>}
        />
        <StatCard
          label="低水位预警中"
          value={stats.lowCount}
          icon={<BellRing className="h-4 w-4 text-rose-600" />}
          badge={stats.lowCount > 0 ? <Badge tone="red">需补款</Badge> : <Badge tone="green">正常</Badge>}
          footer={<span className="text-slate-500">可用余额低于设定预警阈值</span>}
        />
        <StatCard
          label="最近查询失败"
          value={stats.failCount}
          icon={<AlertTriangle className="h-4 w-4 text-amber-600" />}
          footer={<span className="text-slate-500">失败时保留旧快照不置零</span>}
        />
        <StatCard
          label="支持自动查余"
          value={stats.autoCount}
          icon={<CheckCircle2 className="h-4 w-4 text-emerald-600" />}
          footer={<span className="text-slate-500">定时同步任务可自动拉取</span>}
        />
      </div>

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      <Card className="p-4">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-wrap items-end gap-3">
            <div className="w-44">
              <Label>上游通道</Label>
              <Select value={channelCode} onChange={(e) => setChannelCode(e.target.value)}>
                <option value="">全部通道</option>
                {channels.map((ch) => (
                  <option key={ch.channel_code} value={ch.channel_code}>
                    {ch.channel_name} ({ch.channel_code})
                  </option>
                ))}
              </Select>
            </div>
            <div className="w-48">
              <Label>MID 账号</Label>
              <Select value={accountCode} onChange={(e) => setAccountCode(e.target.value)}>
                <option value="">全部 MID</option>
                {accounts
                  .filter((a) => !channelCode || a.channel_code === channelCode)
                  .map((a) => (
                    <option key={a.account_code} value={a.account_code}>
                      {a.account_name} ({a.account_code})
                    </option>
                  ))}
              </Select>
            </div>
            <div className="w-32">
              <Label>币种</Label>
              <Select value={currency} onChange={(e) => setCurrency(e.target.value)}>
                <option value="">全部</option>
                {currencyCodes.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>
            <label className="inline-flex items-center gap-2 h-10 px-3 rounded-lg border border-slate-200 bg-slate-50 text-xs font-medium text-slate-700 cursor-pointer select-none">
              <input
                type="checkbox"
                checked={onlyLowBalance}
                onChange={(e) => setOnlyLowBalance(e.target.checked)}
                className="rounded border-slate-300 text-slate-900"
              />
              仅看低水位预警
            </label>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => void loadBalances()} disabled={loading}>
              <RefreshCw className={`h-3.5 w-3.5${loading ? ' animate-spin' : ''}`} />
              刷新列表
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={() => openAlertModal()}>
              <SlidersHorizontal className="h-3.5 w-3.5" />
              设置预警阈值
            </Button>
            <Button type="button" size="sm" onClick={openQueryModal}>
              <Wallet className="h-3.5 w-3.5" />
              主动查询上游余额
            </Button>
          </div>
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                <th className="py-3 px-4 font-medium">通道 / MID</th>
                <th className="py-3 px-4 font-medium">币种</th>
                <th className="py-3 px-4 font-medium text-right">总余额</th>
                <th className="py-3 px-4 font-medium text-right">可用余额</th>
                <th className="py-3 px-4 font-medium text-right">冻结 / 在途</th>
                <th className="py-3 px-4 font-medium text-right">低水位阈值</th>
                <th className="py-3 px-4 font-medium">查询状态</th>
                <th className="py-3 px-4 font-medium">最近成功 / 查询时间</th>
                <th className="py-3 px-4 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {pageItems.length === 0 ? (
                <tr>
                  <td colSpan={9} className="py-10 text-center text-slate-400">
                    {loading ? '正在加载通道余额快照...' : '暂无余额快照记录，可点击右上角「主动查询上游余额」触发拉取'}
                  </td>
                </tr>
              ) : (
                pageItems.map((row) => {
                  const statusMeta = BALANCE_QUERY_STATUS_META[row.last_query_status ?? 0] ?? {
                    label: `状态 ${row.last_query_status ?? 0}`,
                    tone: 'slate' as const,
                  };
                  const key = `${row.account_code ?? ''}:${row.currency ?? ''}`;
                  const isRowRefreshing = refreshingKey === key;
                  return (
                    <tr key={row.id ?? key} className="hover:bg-slate-50/70 transition-colors">
                      <td className="py-3 px-4">
                        <div className="font-medium text-slate-900 font-mono">{row.account_code}</div>
                        <div className="text-[11px] text-slate-500">{row.channel_code}</div>
                      </td>
                      <td className="py-3 px-4">
                        <Badge tone="slate">{row.currency}</Badge>
                      </td>
                      <td className="py-3 px-4 text-right font-mono font-medium text-slate-900 tabular-nums">
                        {formatAmount(row.total_balance ?? '0')}
                      </td>
                      <td className="py-3 px-4 text-right font-mono font-semibold tabular-nums">
                        <span className={row.low_balance_alert ? 'text-rose-600' : 'text-emerald-700'}>
                          {formatAmount(row.available_balance ?? '0')}
                        </span>
                      </td>
                      <td className="py-3 px-4 text-right font-mono text-slate-600 tabular-nums">
                        <div>冻 {formatAmount(row.frozen_balance ?? '0')}</div>
                        <div className="text-[11px] text-slate-400">途 {formatAmount(row.pending_balance ?? '0')}</div>
                      </td>
                      <td className="py-3 px-4 text-right">
                        <div className="font-mono text-slate-700 tabular-nums">
                          {Number(row.alert_threshold ?? '0') > 0 ? formatAmount(row.alert_threshold ?? '0') : '未开启'}
                        </div>
                        {row.low_balance_alert && (
                          <div className="mt-0.5">
                            <Badge tone="red">低于阈值</Badge>
                          </div>
                        )}
                      </td>
                      <td className="py-3 px-4">
                        <div className="flex flex-col gap-1 items-start">
                          <Badge tone={statusMeta.tone}>{statusMeta.label}</Badge>
                          {row.last_query_error && (
                            <span
                              className="text-[11px] text-rose-600 max-w-[200px] truncate"
                              title={row.last_query_error}
                            >
                              {row.last_query_error}
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="py-3 px-4 text-slate-600">
                        <div>成 {row.last_success_at ? formatDateTime(row.last_success_at) : '-'}</div>
                        <div className="text-[11px] text-slate-400">
                          查 {row.last_query_at ? formatDateTime(row.last_query_at) : '-'}
                        </div>
                      </td>
                      <td className="py-3 px-4 text-right">
                        <div className="inline-flex items-center gap-1.5">
                          <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            disabled={isRowRefreshing}
                            onClick={() => void handleRowRefresh(row)}
                          >
                            <RefreshCw className={`h-3 w-3${isRowRefreshing ? ' animate-spin' : ''}`} />
                            刷新
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => openAlertModal(row)}
                          >
                            阈值
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
        <PaginationBar
          total={total}
          page={page}
          pageSize={pageSize}
          loading={loading}
          unit="条余额快照"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      <Modal
        open={queryModalOpen}
        onClose={() => setQueryModalOpen(false)}
        title="主动查询上游渠道余额"
        subtitle="实时调用通道适配器查询余额并刷新本地快照；失败时保留历史余额不置零"
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setQueryModalOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="channel-balance-query-form" size="sm" disabled={querySaving}>
              {querySaving ? '查询中...' : '立即查询'}
            </Button>
          </>
        }
      >
        <form id="channel-balance-query-form" onSubmit={handleQuerySubmit} className="space-y-4">
          {queryModalError && <Alert tone="red">{queryModalError}</Alert>}
          <div>
            <Label>上游通道（可选）</Label>
            <Select
              value={queryForm.channel_code}
              onChange={(e) => setQueryForm((prev) => ({ ...prev, channel_code: e.target.value }))}
            >
              <option value="">自动根据 MID 识别</option>
              {channels.map((c) => (
                <option key={c.channel_code} value={c.channel_code}>
                  {c.channel_name} ({c.channel_code})
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label required>通道 MID 账号</Label>
            <Select
              value={queryForm.account_code}
              onChange={(e) => {
                const selected = accounts.find((a) => a.account_code === e.target.value);
                setQueryForm((prev) => ({
                  ...prev,
                  account_code: e.target.value,
                  channel_code: selected?.channel_code || prev.channel_code,
                  currency: selected?.settlement_currency || prev.currency,
                }));
              }}
              required
            >
              <option value="">请选择 MID</option>
              {accounts
                .filter((a) => !queryForm.channel_code || a.channel_code === queryForm.channel_code)
                .map((a) => (
                  <option key={a.account_code} value={a.account_code}>
                    {a.account_name} ({a.account_code})
                  </option>
                ))}
            </Select>
          </div>
          <div>
            <Label>查询币种</Label>
            <Select
              value={queryForm.currency}
              onChange={(e) => setQueryForm((prev) => ({ ...prev, currency: e.target.value }))}
            >
              {currencyCodes.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>
          </div>
        </form>
      </Modal>

      <Modal
        open={alertModalOpen}
        onClose={() => setAlertModalOpen(false)}
        title="配置低水位余额预警阈值"
        subtitle="当可用余额低于阈值且大于 0 时触发低水位预警（填 0 表示关闭预警）"
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setAlertModalOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="channel-balance-alert-form" size="sm" disabled={alertSaving}>
              {alertSaving ? '保存中...' : '保存阈值'}
            </Button>
          </>
        }
      >
        <form id="channel-balance-alert-form" onSubmit={handleAlertSubmit} className="space-y-4">
          {alertModalError && <Alert tone="red">{alertModalError}</Alert>}
          <div>
            <Label required>通道 MID 账号</Label>
            <Select
              value={alertForm.account_code}
              disabled={alertTargetLocked}
              onChange={(e) => setAlertForm((prev) => ({ ...prev, account_code: e.target.value }))}
              required
            >
              <option value="">请选择 MID</option>
              {accounts.map((a) => (
                <option key={a.account_code} value={a.account_code}>
                  {a.account_name} ({a.account_code})
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label required>币种</Label>
            <Select
              value={alertForm.currency}
              disabled={alertTargetLocked}
              onChange={(e) => setAlertForm((prev) => ({ ...prev, currency: e.target.value }))}
              required
            >
              {currencyCodes.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label required>预警阈值（可用余额下限）</Label>
            <Input
              type="text"
              value={alertForm.alert_threshold}
              onChange={(e) => setAlertForm((prev) => ({ ...prev, alert_threshold: e.target.value }))}
              placeholder="例如 5000.00，填 0 表示关闭预警"
              required
            />
          </div>
          <div>
            <Label>变更原因（审计留痕）</Label>
            <Input
              type="text"
              value={alertForm.reason}
              onChange={(e) => setAlertForm((prev) => ({ ...prev, reason: e.target.value }))}
              placeholder="例如 备付金低水位补款预警调整"
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
