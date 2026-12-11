import { useMemo, useState } from 'react';
import { Download, RotateCcw } from 'lucide-react';
import {
  Alert, Badge, Button, Card, Input, Label, PaginationBar, Select, StatCard,
  useClientPagination, type BadgeTone,
} from '@/components/ui';
import type { ChannelAuditLogInfo } from '@/lib/api';
import {
  formatCircuitCsv, LOCAL_TIME, matchesCircuitAuditEvent, parseCircuitAuditEvent,
  type CircuitAuditEvent, type CircuitAuditFilters, type CircuitEventKind,
} from './circuitView';

const EMPTY_FILTERS: CircuitAuditFilters = { keyword: '', currency: '', kind: '', source: '', from: '', to: '' };
const QUICK_RANGES = [
  { key: 'all', label: '全部' },
  { key: 'hour', label: '近 1 小时' },
  { key: 'today', label: '今天' },
  { key: 'week', label: '近 7 天' },
] as const;
type QuickRange = (typeof QUICK_RANGES)[number]['key'];

const EVENT_TYPES: Record<CircuitEventKind, { label: string; tone: BadgeTone }> = {
  TRIP: { label: '熔断跳闸', tone: 'red' },
  HALF: { label: '半开探测', tone: 'amber' },
  RECOVER: { label: '恢复闭合', tone: 'green' },
  POLICY: { label: '策略与阈值变更', tone: 'indigo' },
  OTHER: { label: '其他事件', tone: 'slate' },
};

const HEADERS = ['发生时间（本地）', '通道 / 策略对象', '币种', '事件动作', '触发依据 / 详情说明', '执行方'];
const cell = 'px-apple-sm py-apple-sm align-top';

function localInput(date: Date) {
  const offset = date.getTimezoneOffset() * 60_000;
  return new Date(date.getTime() - offset).toISOString().slice(0, 16);
}

function exportLogs(events: CircuitAuditEvent[]) {
  const csv = formatCircuitCsv([HEADERS, ...events.map((event) => [
    Number.isFinite(event.timestamp) ? LOCAL_TIME.format(event.timestamp) : event.log.created_at || '',
    [event.target, event.channel !== event.target && event.channel].filter(Boolean).join(' · '),
    event.currency, event.label, event.detail,
    event.source === 'MANUAL' && event.log.operator_id
      ? `${event.sourceLabel} #${event.log.operator_id}` : event.sourceLabel,
  ])]);
  const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = `circuit-events-${new Date().toISOString().slice(0, 10)}.csv`;
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function CircuitLogs({ logs, total, loading }: {
  logs: readonly ChannelAuditLogInfo[];
  total?: number;
  loading: boolean;
}) {
  const [filters, setFilters] = useState(EMPTY_FILTERS);
  const [quickRange, setQuickRange] = useState<QuickRange | null>('all');
  const events = useMemo(() => logs.map(parseCircuitAuditEvent), [logs]);
  const { currencies, counts, systems, operators } = useMemo(() => {
    const counts = { TRIP: 0, HALF: 0, RECOVER: 0, POLICY: 0, OTHER: 0 };
    const currencies = new Set<string>();
    let systems = 0;
    let operators = 0;
    for (const event of events) {
      counts[event.kind] += 1;
      if (event.currency) currencies.add(event.currency);
      if (event.source === 'SYSTEM') systems += 1;
      if (event.source === 'MANUAL') operators += 1;
    }
    return { currencies: [...currencies].sort(), counts, systems, operators };
  }, [events]);
  const invalidRange = Boolean(filters.from && filters.to && Date.parse(filters.from) > Date.parse(filters.to));
  const filtered = useMemo(() => invalidRange ? [] : events.filter((event) => matchesCircuitAuditEvent(event, filters)),
    [events, filters, invalidRange]);
  const pagination = useClientPagination(filtered, 10);
  const loaded = total !== undefined;

  function updateFilter<K extends keyof CircuitAuditFilters>(key: K, value: CircuitAuditFilters[K]) {
    setFilters((current) => ({ ...current, [key]: value }));
    if (key === 'from' || key === 'to') setQuickRange(null);
    pagination.resetPage();
  }

  function applyRange(range: QuickRange) {
    const now = new Date();
    const start = new Date(now);
    if (range === 'hour') start.setTime(now.getTime() - 3_600_000);
    if (range === 'today') start.setHours(0, 0, 0, 0);
    if (range === 'week') start.setDate(now.getDate() - 7);
    setFilters((current) => ({
      ...current,
      from: range === 'all' ? '' : localInput(start),
      to: range === 'all' ? '' : localInput(now),
    }));
    setQuickRange(range);
    pagination.resetPage();
  }

  function reset() {
    setFilters(EMPTY_FILTERS);
    setQuickRange('all');
    pagination.resetPage();
  }

  return (
    <div className="space-y-apple-lg" aria-busy={loading}>
      <div className="grid grid-cols-1 gap-apple-lg sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="累计事件记录" value={total ?? '—'}
          footer={<span className="text-apple-ink-muted-80">当前加载：系统自动 {systems} · 人工操作 {operators}</span>} />
        <StatCard label="熔断跳闸事件 (OPEN)" value={loaded ? counts.TRIP : '—'}
          badge={<Badge tone="red" dot>熔断</Badge>}
          footer={<Button type="button" variant="ghost" size="sm" onClick={() => updateFilter('kind', 'TRIP')}>仅看熔断 →</Button>} />
        <StatCard label="半开探测 / 自动恢复" value={loaded ? counts.HALF + counts.RECOVER : '—'}
          badge={<Badge tone="green">恢复</Badge>}
          footer={<span className="text-apple-ink-muted-80">半开 {counts.HALF} · 恢复 {counts.RECOVER}</span>} />
        <StatCard label="路由策略 / 阈值变更" value={loaded ? counts.POLICY : '—'}
          badge={<Badge tone="indigo">配置</Badge>}
          footer={<span className="text-apple-ink-muted-80">记录策略与阈值调整</span>} />
      </div>

      <Card className="overflow-hidden">
        <div className="space-y-apple-sm border-b border-apple-divider-soft bg-apple-surface-pearl p-apple-md">
          <div className="flex flex-wrap items-center gap-apple-xs">
            <Input type="search" aria-label="搜索熔断与切换日志" className="rounded-apple-pill sm:min-w-64 sm:flex-1"
              value={filters.keyword} placeholder="通道 / 账号 / 方式 / 原因 / 变更摘要"
              onChange={(event) => updateFilter('keyword', event.target.value)} />
            <Select aria-label="日志币种" value={filters.currency} className="w-auto"
              onChange={(event) => updateFilter('currency', event.target.value)}>
              <option value="">币种：全部</option>
              {filters.currency && !currencies.includes(filters.currency) && <option value={filters.currency}>{filters.currency}</option>}
              {currencies.map((currency) => <option key={currency}>{currency}</option>)}
            </Select>
            <Select aria-label="事件类型" value={filters.kind} className="w-auto"
              onChange={(event) => updateFilter('kind', event.target.value as CircuitAuditFilters['kind'])}>
              <option value="">事件：全部</option>
              {(['TRIP', 'HALF', 'RECOVER', 'POLICY'] as const).map((kind) => (
                <option key={kind} value={kind}>{EVENT_TYPES[kind].label}</option>
              ))}
            </Select>
            <Select aria-label="执行方" value={filters.source} className="w-auto"
              onChange={(event) => updateFilter('source', event.target.value as CircuitAuditFilters['source'])}>
              <option value="">执行方：全部</option>
              <option value="SYSTEM">系统自动</option>
              <option value="MANUAL">运营人工</option>
            </Select>
          </div>
          <div className="flex flex-wrap items-end justify-between gap-apple-sm">
            <div className="flex flex-wrap items-end gap-apple-sm">
              <div className="flex flex-wrap gap-apple-xxs" role="group" aria-label="日志时间范围快选">
                {QUICK_RANGES.map(({ key, label }) => (
                  <Button key={key} type="button" size="sm" variant={quickRange === key ? 'primary' : 'secondary'}
                    aria-pressed={quickRange === key} onClick={() => applyRange(key)}>{label}</Button>
                ))}
              </div>
              <div>
                <Label htmlFor="circuit-log-from">起始时间（本地）</Label>
                <Input id="circuit-log-from" type="datetime-local" value={filters.from} aria-invalid={invalidRange}
                  onChange={(event) => updateFilter('from', event.target.value)} />
              </div>
              <div>
                <Label htmlFor="circuit-log-to">截止时间（本地）</Label>
                <Input id="circuit-log-to" type="datetime-local" value={filters.to} aria-invalid={invalidRange}
                  onChange={(event) => updateFilter('to', event.target.value)} />
              </div>
            </div>
            <div className="flex flex-wrap gap-apple-xs">
              <Button type="button" variant="ghost" size="sm" onClick={reset}>
                <RotateCcw className="size-4" aria-hidden="true" />重置
              </Button>
              <Button type="button" variant="secondary" size="sm" disabled={filtered.length === 0}
                onClick={() => exportLogs(filtered)}>
                <Download className="size-4" aria-hidden="true" />导出日志 CSV
              </Button>
            </div>
          </div>
          {invalidRange && <Alert tone="amber">起始时间不能晚于截止时间。</Alert>}
          {loaded && (
            <p className="text-apple-fine-print text-apple-ink-muted-80">
              当前匹配 {filtered.length} / {events.length} 条{total > events.length ? '（仅筛选及导出最近加载的记录）' : ''}
            </p>
          )}
        </div>

        <div className="overflow-x-auto" tabIndex={0} role="region" aria-label="熔断与切换日志表">
          <table className="w-full text-left text-apple-fine-print">
            <thead className="border-b border-apple-divider-soft bg-apple-surface-pearl text-apple-ink-muted-80">
              <tr>{HEADERS.map((header) => <th key={header} scope="col" className={cell}>{header}</th>)}</tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {pagination.pageItems.map((event, index) => (
                <tr key={event.log.id ?? index} className="hover:bg-apple-surface-pearl">
                  <td className={`${cell} whitespace-nowrap font-mono`}>
                    {Number.isFinite(event.timestamp)
                      ? <time dateTime={event.log.created_at} title={event.log.created_at}>{LOCAL_TIME.format(event.timestamp)}</time>
                      : event.log.created_at || '—'}
                  </td>
                  <td className={cell}>
                    <div className="break-words font-semibold text-apple-ink">{event.target}</div>
                    {event.channel && event.channel !== event.target && (
                      <div className="font-mono text-apple-ink-muted-48">{event.channel}</div>
                    )}
                  </td>
                  <td className={cell}>{event.currency ? <Badge className="font-mono">{event.currency}</Badge> : '—'}</td>
                  <td className={cell}><Badge tone={EVENT_TYPES[event.kind].tone} dot>{event.label}</Badge></td>
                  <td className={`${cell} min-w-36 break-words text-apple-ink-muted-80`}>{event.detail}</td>
                  <td className={cell}>
                    <Badge tone={event.source === 'MANUAL' ? 'indigo' : 'slate'}>{event.sourceLabel}</Badge>
                    {event.source === 'MANUAL' && Boolean(event.log.operator_id) && (
                      <div className="mt-apple-xxs font-mono text-apple-ink-muted-48">#{event.log.operator_id}</div>
                    )}
                  </td>
                </tr>
              ))}
              {pagination.total === 0 && (
                <tr><td colSpan={HEADERS.length} className="p-apple-xxl text-center text-apple-caption text-apple-ink-muted-48">
                  {loading ? '正在加载熔断与切换日志…' : !loaded ? '日志未加载，请刷新重试' : '暂无符合筛选条件的熔断与切换日志'}
                </td></tr>
              )}
            </tbody>
          </table>
        </div>
        <PaginationBar total={pagination.total} page={pagination.page} pageSize={pagination.pageSize} loading={loading}
          unit="条日志" onPageChange={pagination.setPage} onPageSizeChange={pagination.setPageSize} />
      </Card>
    </div>
  );
}
