import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { RotateCcw } from 'lucide-react';
import {
  Alert, Badge, Button, Card, Input, Label, Modal, PaginationBar, Select, StatCard,
  Textarea, useClientPagination, type BadgeTone,
} from '@/components/ui';
import { adminApi, type CircuitMonitorItem, type CircuitState, type GlobalCircuitConfig, type ListCircuitStatesResp } from '@/lib/api';
import { cn } from '@/lib/cn';
import { decimalToPercentInput } from '@/lib/percent';
import { cooldownRemaining, filterMonitorRows, LOCAL_TIME } from './circuitView';

const STATE_META: Record<CircuitState, { label: string; tone: BadgeTone }> = {
  CLOSED: { label: '闭合正常', tone: 'green' },
  HALF_OPEN: { label: '半开探测', tone: 'amber' },
  OPEN: { label: '熔断跳闸', tone: 'red' },
};

const STATE_FILTERS = ['all', 'CLOSED', 'HALF_OPEN', 'OPEN'] as const;
type StateFilter = (typeof STATE_FILTERS)[number];
type TransitionTarget = { item: CircuitMonitorItem; state: CircuitState; label: string };
const ACTIONS: Record<CircuitState, readonly { state: CircuitState; label: string }[]> = {
  CLOSED: [{ state: 'OPEN', label: '手动熔断' }],
  OPEN: [{ state: 'HALF_OPEN', label: '半开探测' }, { state: 'CLOSED', label: '强制恢复' }],
  HALF_OPEN: [{ state: 'CLOSED', label: '放量恢复' }, { state: 'OPEN', label: '重新熔断' }],
};

export interface CircuitSnapshot {
  data: ListCircuitStatesResp;
  receivedAt: number;
}

const monitorFilterDefaults = { keyword: '', currency: '', bizType: '' };
const cell = 'px-apple-sm py-apple-sm align-top';
const muted = 'text-apple-fine-print text-apple-ink-muted-48';
const directionLabel = (bizType: number) => bizType === 2 ? '代付' : '代收';

function CircuitCooldown({ seconds, receivedAt }: { seconds: number; receivedAt: number }) {
  const [now, setNow] = useState(Date.now);
  const remaining = cooldownRemaining(seconds, receivedAt, now);

  useEffect(() => {
    if (remaining <= 0) return;
    const delay = 1000 - Math.max(0, now - receivedAt) % 1000;
    const timer = window.setTimeout(() => setNow(Date.now()), delay);
    return () => window.clearTimeout(timer);
  }, [now, receivedAt, remaining]);

  return (
    <div className="font-mono tabular-nums text-rose-700">
      {remaining > 0 ? `冷却剩余 ${remaining}s` : '冷却已结束，待状态更新'}
    </div>
  );
}

function SuccessRate({ item, threshold }: { item: CircuitMonitorItem; threshold: number | undefined }) {
  const samples = item.sample_count ?? 0;
  const rate = Number(item.success_rate);
  if (samples === 0 || !item.success_rate || !Number.isFinite(rate)) {
    return <span className={muted}>暂无采样 ({samples} 笔)</span>;
  }
  const percentage = Math.min(100, Math.max(0, rate * 100));
  const color = rate >= 0.9 ? 'bg-emerald-600' : rate < (threshold ?? 0) ? 'bg-rose-600' : 'bg-amber-500';
  return (
    <div className="min-w-24 space-y-apple-xs">
      <div className="font-mono tabular-nums text-apple-ink">
        <strong>{percentage.toFixed(1)}%</strong> <span className={muted}>({samples} 笔)</span>
      </div>
      <div aria-hidden="true" className="h-apple-xxs overflow-hidden rounded-apple-pill bg-apple-canvas-parchment">
        <div className={cn('h-full rounded-apple-pill', color)} style={{ width: `${percentage}%` }} />
      </div>
    </div>
  );
}

function TransitionDialog({ target, onClose, onSuccess }: {
  target: TransitionTarget;
  onClose: () => void;
  onSuccess: (message: string) => Promise<void>;
}) {
  const { item, state, label } = target;
  const canRecoverAccount = state === 'CLOSED' && item.account_status === 2;
  const [recoverAccount, setRecoverAccount] = useState(false);
  const [reason, setReason] = useState('');
  const [error, setError] = useState('');
  const [working, setWorking] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (working) return;
    setError('');
    setWorking(true);
    try {
      const response = await adminApi.setCircuitState({
        biz_type: item.biz_type,
        channel_code: item.channel_code,
        channel_account_id: item.channel_account_id,
        method_code: item.method_code,
        currency: item.currency,
        target_state: state,
        recover_account_status: canRecoverAccount && recoverAccount ? true : undefined,
        reason: reason.trim() || undefined,
      });
      onClose();
      await onSuccess(`${item.account_code} · ${item.method_code} / ${item.currency} 已${label}（${response.previous_state} → ${response.current_state}）`);
    } catch (err) {
      setError(err instanceof Error ? err.message : '切换熔断状态失败');
    } finally {
      setWorking(false);
    }
  }

  return (
    <Modal
      open
      size="sm"
      onClose={() => { if (!working) onClose(); }}
      closeOnBackdrop={!working}
      title={`确认${label}`}
      subtitle={`${directionLabel(item.biz_type)} · ${item.channel_code} / ${item.account_code} · ${item.method_code} / ${item.currency}`}
      footer={<>
        <Button type="button" variant="secondary" size="sm" onClick={onClose} disabled={working}>取消</Button>
        <Button type="submit" form="circuit-transition" size="sm" disabled={working}>
          {working ? '提交中…' : `确认${label}`}
        </Button>
      </>}
    >
      <form id="circuit-transition" className="space-y-apple-sm" onSubmit={submit} aria-busy={working}>
        {error && <Alert tone="red">{error}</Alert>}
        <div className="text-apple-fine-print text-apple-ink-muted-80">
          {item.account_name || item.account_code}{item.mid ? ` · MID:${item.mid}` : ''}
        </div>
        <div className="flex flex-wrap items-center gap-apple-xs">
          <Badge tone={STATE_META[item.state].tone} dot>{item.state}</Badge>
          <span aria-label="切换至">→</span>
          <Badge tone={STATE_META[state].tone} dot>{state}</Badge>
        </div>
        <div>
          <Label htmlFor="circuit-transition-reason">操作原因</Label>
          <Textarea id="circuit-transition-reason" rows={2} value={reason} disabled={working}
            onChange={(event) => setReason(event.target.value)} placeholder="选填，记录本次操作依据" />
        </div>
        {canRecoverAccount && (
          <label className="flex items-center gap-apple-xs text-apple-fine-print text-apple-ink">
            <input type="checkbox" className="accent-apple-primary" checked={recoverAccount} disabled={working}
              onChange={(event) => setRecoverAccount(event.target.checked)} />
            同步将降级 MID 状态恢复为启用
          </label>
        )}
      </form>
    </Modal>
  );
}

export function CircuitMonitor({ snapshot, config, loading, active, onTransition }: {
  snapshot?: CircuitSnapshot;
  config?: GlobalCircuitConfig;
  loading: boolean;
  active: boolean;
  onTransition: (message: string) => Promise<void>;
}) {
  const [filters, setFilters] = useState(monitorFilterDefaults);
  const [stateFilter, setStateFilter] = useState<StateFilter>('all');
  const [target, setTarget] = useState<TransitionTarget>();
  const data = snapshot?.data;
  const { rows, counts } = useMemo(() => filterMonitorRows(data?.items ?? [], filters), [data, filters]);
  const currencies = useMemo(() => [...new Set((data?.items ?? []).map((item) => item.currency).filter(Boolean))].sort(), [data]);
  const filteredRows = useMemo(() => stateFilter === 'all' ? rows : rows.filter((row) => row.state === stateFilter), [rows, stateFilter]);
  const pagination = useClientPagination(filteredRows, 10);
  const hasSamples = (data?.items ?? []).some((item) => (item.sample_count ?? 0) > 0);
  const weightedRate = data?.weighted_success_rate && hasSamples ? `${(Number(data.weighted_success_rate) * 100).toFixed(1)}%` : data ? '暂无采样' : '—';
  const window = config?.window_minutes ?? '—';
  const threshold = config ? Number(config.min_success_rate) : undefined;

  function selectState(value: StateFilter) {
    setStateFilter(value);
    pagination.resetPage();
  }

  function updateFilter<K extends keyof typeof filters>(key: K, value: (typeof filters)[K]) {
    setFilters((current) => ({ ...current, [key]: value }));
    pagination.resetPage();
  }

  return (
    <div className="space-y-apple-lg" aria-busy={loading}>
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-apple-lg">
        <StatCard label="监控通道产品总数" value={data?.total_count ?? '—'}
          badge={data && <Badge tone="green" dot>{data.closed_count} 闭合正常</Badge>}
          footer={<span className={muted}>滑动窗口实时采样 · 近 {window} 分钟</span>} />
        <StatCard label="熔断跳闸 (OPEN)" value={data?.open_count ?? '—'}
          badge={<Badge tone="red" dot>自动切离</Badge>}
          footer={<Button type="button" variant="ghost" size="sm" onClick={() => selectState('OPEN')}>仅看熔断 →</Button>} />
        <StatCard label="半开探测 (HALF-OPEN)" value={data?.half_open_count ?? '—'}
          badge={<Badge tone="amber" dot>小流量试探</Badge>}
          footer={<Button type="button" variant="ghost" size="sm" onClick={() => selectState('HALF_OPEN')}>查看 →</Button>} />
        <StatCard label="全网加权成功率" value={weightedRate}
          badge={<Badge tone="green">实时健康度</Badge>}
          footer={<span className={muted}>
            全局熔断下限 &lt;{decimalToPercentInput(config?.min_success_rate, true) || '—'}% / 连败 {config?.max_consec_failures ?? '—'} 笔
          </span>} />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-apple-sm">
        <div className="flex flex-wrap gap-apple-xs" role="group" aria-label="熔断状态筛选">
          {STATE_FILTERS.map((state) => (
            <Button key={state} type="button" size="sm" variant={state === stateFilter ? 'primary' : 'secondary'}
              aria-pressed={state === stateFilter} onClick={() => selectState(state)}>
              {state === 'all' ? '全部监控通道' : STATE_META[state].label} ({state === 'all' ? rows.length : counts[state]})
            </Button>
          ))}
        </div>
        <div className="flex flex-wrap items-center gap-apple-xs">
          <Input type="search" aria-label="搜索监控通道" className="rounded-apple-pill sm:w-64"
            placeholder="通道名 / 编码 / MID / 方式 / 币种" value={filters.keyword}
            onChange={(event) => updateFilter('keyword', event.target.value)} />
          <Select aria-label="监控币种" className="w-auto" value={filters.currency}
            onChange={(event) => updateFilter('currency', event.target.value)}>
            <option value="">币种：全部</option>
            {filters.currency && !currencies.includes(filters.currency) && <option value={filters.currency}>{filters.currency}</option>}
            {currencies.map((currency) => <option key={currency}>{currency}</option>)}
          </Select>
          <Select aria-label="监控业务方向" className="w-auto" value={filters.bizType}
            onChange={(event) => updateFilter('bizType', event.target.value)}>
            <option value="">业务：全部</option>
            <option value="1">代收 PayIn</option>
            <option value="2">代付 PayOut</option>
          </Select>
          <Button type="button" variant="ghost" size="sm" onClick={() => { setFilters(monitorFilterDefaults); selectState('all'); }}>
            <RotateCcw className="size-4" aria-hidden="true" />重置
          </Button>
        </div>
      </div>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto" tabIndex={0} role="region" aria-label="实时熔断监控表">
          <table className="w-full text-left text-apple-fine-print">
            <thead className="border-b border-apple-divider-soft bg-apple-surface-pearl text-apple-ink-muted-80">
              <tr>
                <th scope="col" className={cell}>上游通道 / 交易产品</th>
                <th scope="col" className={cell}>熔断器状态</th>
                <th scope="col" className={cell}>近 {window} 分钟成功率 / 采样</th>
                <th scope="col" className={cell}>连续失败 / 延迟 / 日限额</th>
                <th scope="col" className={cell}>最近状态说明</th>
                <th scope="col" className={cn(cell, 'text-right')}>应急操控</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {pagination.pageItems.map((item) => {
                const dailyPct = Number(item.daily_used_pct);
                const updatedAt = Date.parse(item.updated_at ?? '');
                const productCount = item.product_count ?? 0;
                const meta = STATE_META[item.state];
                return (
                  <tr key={JSON.stringify([item.biz_type, item.channel_account_id, item.method_code, item.currency])}
                    className="hover:bg-apple-surface-pearl">
                    <td className={cn(cell, 'space-y-apple-xxs')}>
                      <div className="flex flex-wrap items-center gap-apple-xxs">
                        <Badge tone={item.biz_type === 2 ? 'indigo' : 'cyan'}>{directionLabel(item.biz_type)}</Badge>
                        <strong className="font-mono text-apple-ink">{item.method_code}</strong>
                        <Badge className="font-mono">{item.currency}</Badge>
                        {productCount > 1 && <span className={muted}>合并 {productCount} 个金额档</span>}
                      </div>
                      <div className="font-semibold text-apple-ink" title={`${item.channel_name || item.channel_code}（${item.channel_code}）`}>
                        {item.account_name || item.account_code}
                      </div>
                      <div className={cn(muted, 'font-mono')}>
                        {[item.account_code, item.adapter_code, item.mid && `MID:${item.mid}`].filter(Boolean).join(' · ')}
                      </div>
                    </td>
                    <td className={cn(cell, 'space-y-apple-xxs')}>
                      <Badge tone={meta.tone} dot>
                        {meta.label} {item.state === 'HALF_OPEN'
                          ? `(${item.half_open_done ?? 0}/${item.half_open_total ?? 0})` : item.state}
                      </Badge>
                      {active && item.state === 'OPEN' && snapshot && (
                        <CircuitCooldown key={snapshot.receivedAt} seconds={item.cooldown_left_sec ?? 0} receivedAt={snapshot.receivedAt} />
                      )}
                    </td>
                    <td className={cell}><SuccessRate item={item} threshold={threshold} /></td>
                    <td className={cn(cell, 'space-y-apple-xxs')}>
                      <div className="whitespace-nowrap tabular-nums">连败 {item.consec_fails ?? 0} 笔 · 耗时 {item.avg_latency_ms ?? 0}ms</div>
                      <div className={cn(muted, dailyPct >= 85 && 'text-amber-800')}>
                        {(item.has_daily_limit ?? false) ? `日限额已用 ${item.daily_used_pct ?? '0'}%` : '未设日限额'}
                      </div>
                    </td>
                    <td className={cn(cell, 'min-w-36 space-y-apple-xxs break-words')}>
                      <div>{item.last_event || '持续健康运行'}</div>
                      {(item.matched_rule_name || item.matched_rule_code) && (
                        <div className={muted} title={item.matched_rule_code}>规则：{item.matched_rule_name || item.matched_rule_code}</div>
                      )}
                      {Number.isFinite(updatedAt) && (
                        <time className={muted} dateTime={item.updated_at} title={item.updated_at}>更新 {LOCAL_TIME.format(updatedAt)}（本地）</time>
                      )}
                    </td>
                    <td className={cn(cell, 'text-right')}>
                      <div className="inline-flex flex-wrap justify-end gap-apple-xxs">
                        {ACTIONS[item.state].map((action) => (
                          <Button key={action.state} type="button" variant="secondary" size="sm"
                            onClick={() => setTarget({ item, ...action })}>{action.label}</Button>
                        ))}
                      </div>
                    </td>
                  </tr>
                );
              })}
              {pagination.total === 0 && (
                <tr><td colSpan={6} className="p-apple-xxl text-center text-apple-caption text-apple-ink-muted-48">
                  {loading ? '正在加载实时指标…' : !data ? '实时指标未加载，请刷新重试' : '暂无符合筛选条件的监控通道'}
                </td></tr>
              )}
            </tbody>
          </table>
        </div>
        <PaginationBar total={pagination.total} page={pagination.page} pageSize={pagination.pageSize} loading={loading}
          unit="条监控记录" onPageChange={pagination.setPage} onPageSizeChange={pagination.setPageSize} />
      </Card>

      {target && active && <TransitionDialog target={target} onClose={() => setTarget(undefined)} onSuccess={onTransition} />}
    </div>
  );
}
