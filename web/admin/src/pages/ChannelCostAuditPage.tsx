import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { formatDateTime, trimDecimal } from '@trade/shared';
import {
  ArrowDownRight,
  ArrowLeft,
  ArrowLeftRight,
  ArrowUpRight,
  Download,
  RefreshCw,
  RotateCcw,
  Search,
  SlidersHorizontal,
} from 'lucide-react';
import {
  adminApi,
  type ChannelAccountInfo,
  type ChannelAuditLogInfo,
  type ChannelInfo,
  type ChannelProductInfo,
  type CurrencyInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  PageHeader,
  PaginationBar,
  Select,
  StatCard,
  useClientPagination,
} from '@/components/ui';
import { COST_FEE_SCENE_META, formatRatePercent } from '@/components/channels/opsConstants';
import { cn } from '@/lib/cn';

type ChangeDirection = 'down' | 'up' | 'structure';
type TimeRangePreset = 'all' | 'today' | '7d' | '30d';

interface ParsedCostSnapshot {
  ruleCode: string;
  channelProductId: number;
  channelAccountId: number;
  channelCode: string;
  bizType: number;
  feeScene: number;
  calcMode: number;
  rate: string;
  fixedFee: string;
  minFee: string;
  maxFee: string;
  feeCurrency: string;
  version: number;
  status: number;
  remark: string;
}

interface EnrichedCostAuditRow {
  log: ChannelAuditLogInfo;
  action: 'CREATE' | 'UPDATE' | 'DELETE';
  before: ParsedCostSnapshot | null;
  after: ParsedCostSnapshot | null;
  channelCode: string;
  channelName: string;
  adapterCode: string;
  accountCode: string;
  accountName: string;
  methodCode: string;
  productId: number;
  productCode: string;
  matchedProductCode: string;
  bizType: number;
  currency: string;
  feeScene: number;
  direction: ChangeDirection;
  beforeFormula: string;
  afterFormula: string;
  operatorLabel: string;
  reasonText: string;
  createdAtMs: number;
}

function readStr(rec: Record<string, unknown>, ...keys: string[]): string {
  for (const k of keys) {
    const val = rec[k];
    if (val !== undefined && val !== null && String(val).trim() !== '') {
      return String(val).trim();
    }
  }
  return '';
}

function readNum(rec: Record<string, unknown>, ...keys: string[]): number {
  for (const k of keys) {
    const val = rec[k];
    if (val !== undefined && val !== null && String(val).trim() !== '') {
      const n = Number(val);
      if (Number.isFinite(n)) return n;
    }
  }
  return 0;
}

function parseCostSnapshot(raw?: string): ParsedCostSnapshot | null {
  if (!raw || !raw.trim()) return null;
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null;
    const rec = parsed as Record<string, unknown>;
    const ruleCode = readStr(rec, 'rule_code', 'RuleCode');
    const feeScene = readNum(rec, 'fee_scene', 'FeeScene');
    const calcMode = readNum(rec, 'calc_mode', 'CalcMode');
    if (!ruleCode && feeScene <= 0 && calcMode <= 0) {
      return null;
    }
    return {
      ruleCode,
      channelProductId: readNum(rec, 'channel_product_id', 'ChannelProductId'),
      channelAccountId: readNum(rec, 'channel_account_id', 'ChannelAccountId'),
      channelCode: readStr(rec, 'channel_code', 'ChannelCode'),
      bizType: readNum(rec, 'biz_type', 'BizType'),
      feeScene,
      calcMode,
      rate: readStr(rec, 'rate', 'Rate') || '0',
      fixedFee: readStr(rec, 'fixed_fee', 'FixedFee') || '0',
      minFee: readStr(rec, 'min_fee', 'MinFee') || '0',
      maxFee: readStr(rec, 'max_fee', 'MaxFee') || '0',
      feeCurrency: readStr(rec, 'fee_currency', 'FeeCurrency'),
      version: readNum(rec, 'version', 'Version'),
      status: readNum(rec, 'status', 'Status'),
      remark: readStr(rec, 'remark', 'Remark'),
    };
  } catch {
    return null;
  }
}

function formatCostFormula(snap: ParsedCostSnapshot | null, fallbackCcy: string): string {
  if (!snap) return '-';
  const ccy = snap.feeCurrency || fallbackCcy;
  const rateNum = Number(snap.rate || 0);
  const fixedStr = trimDecimal(snap.fixedFee) || '0';
  const fixedNum = Number(fixedStr);
  const minStr = trimDecimal(snap.minFee) || '0';
  const maxStr = trimDecimal(snap.maxFee) || '0';
  const hasMin = Number(minStr) > 0;
  const hasMax = Number(maxStr) > 0;

  let base = '';
  if (snap.calcMode === 1) {
    base = formatRatePercent(snap.rate);
  } else if (snap.calcMode === 2) {
    base = `${fixedStr}${ccy ? ` ${ccy}` : ''}`;
  } else {
    const parts: string[] = [];
    if (rateNum !== 0) parts.push(formatRatePercent(snap.rate));
    if (fixedNum !== 0 || parts.length === 0) {
      parts.push(`${fixedStr}${ccy ? ` ${ccy}` : ''}`);
    }
    base = parts.join(' + ');
  }

  const bounds: string[] = [];
  if (hasMin) bounds.push(`保底 ${minStr}`);
  if (hasMax) bounds.push(`封顶 ${maxStr}`);
  if (bounds.length > 0) {
    return `${base}（${bounds.join(' / ')}）`;
  }
  return base || '0';
}

function computeDirection(
  action: 'CREATE' | 'UPDATE' | 'DELETE',
  feeScene: number,
  before: ParsedCostSnapshot | null,
  after: ParsedCostSnapshot | null,
): ChangeDirection {
  // 渠道返佣（scene=8）及新增/删除均归类为结构或返佣调整
  if (action === 'CREATE' || action === 'DELETE' || feeScene === 8 || !before || !after) {
    return 'structure';
  }
  const fields: [number, number][] = [
    [Number(before.rate || 0), Number(after.rate || 0)],
    [Number(before.fixedFee || 0), Number(after.fixedFee || 0)],
    [Number(before.minFee || 0), Number(after.minFee || 0)],
    [Number(before.maxFee || 0), Number(after.maxFee || 0)],
  ];
  let hasIncrease = false;
  let hasDecrease = false;
  for (const [prev, next] of fields) {
    if (next > prev + 1e-12) hasIncrease = true;
    else if (next < prev - 1e-12) hasDecrease = true;
  }
  if (hasDecrease && !hasIncrease) return 'down';
  if (hasIncrease && !hasDecrease) return 'up';
  return 'structure';
}

function escapeCsvCell(raw: string): string {
  const escaped = raw.replace(/"/g, '""');
  return `"${escaped}"`;
}

export function ChannelCostAuditPage() {
  const [logs, setLogs] = useState<ChannelAuditLogInfo[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [products, setProducts] = useState<ChannelProductInfo[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const [keyword, setKeyword] = useState('');
  const [channelFilter, setChannelFilter] = useState('');
  const [bizFilter, setBizFilter] = useState('');
  const [currencyFilter, setCurrencyFilter] = useState('');
  const [sceneFilter, setSceneFilter] = useState('');
  const [directionFilter, setDirectionFilter] = useState('');
  const [timePreset, setTimePreset] = useState<TimeRangePreset>('all');
  const [startLocal, setStartLocal] = useState('');
  const [endLocal, setEndLocal] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [firstAudit, chRes, accRes, prodRes, ccyRes] = await Promise.all([
        adminApi.listChannelAuditLogs({ target_type: 4, page: 1, page_size: 100 }),
        adminApi.listChannels({ page: 1, page_size: 200 }).catch(() => ({ items: [] as ChannelInfo[] })),
        adminApi.listChannelAccounts().catch(() => ({ items: [] as ChannelAccountInfo[] })),
        adminApi.listChannelProducts().catch(() => ({ items: [] as ChannelProductInfo[] })),
        adminApi.listCurrencies({ status: 1 }).catch(() => ({ items: [] as CurrencyInfo[] })),
      ]);

      let allLogs = firstAudit.items ?? [];
      const total = Number(firstAudit.total ?? allLogs.length);
      if (total > 100) {
        const extraPages = Math.min(5, Math.ceil(total / 100));
        const pageReqs: Promise<{ items?: ChannelAuditLogInfo[] }>[] = [];
        for (let p = 2; p <= extraPages; p++) {
          pageReqs.push(adminApi.listChannelAuditLogs({ target_type: 4, page: p, page_size: 100 }));
        }
        const rest = await Promise.all(pageReqs);
        for (const r of rest) {
          if (r.items?.length) allLogs = allLogs.concat(r.items);
        }
      }

      setLogs(allLogs);
      setChannels(chRes.items ?? []);
      setAccounts(accRes.items ?? []);
      setProducts(prodRes.items ?? []);
      setCurrencies(ccyRes.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载通道产品成本变更记录失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const channelByCode = useMemo(() => {
    const m = new Map<string, ChannelInfo>();
    for (const c of channels) {
      m.set(c.channel_code, c);
    }
    return m;
  }, [channels]);

  const accountById = useMemo(() => {
    const m = new Map<number, ChannelAccountInfo>();
    for (const a of accounts) {
      m.set(a.id, a);
    }
    return m;
  }, [accounts]);

  const channelDefaultAccountByCode = useMemo(() => {
    const m = new Map<string, ChannelAccountInfo>();
    for (const a of accounts) {
      if (!a.channel_code) continue;
      const existing = m.get(a.channel_code);
      if (!existing || (existing.status !== 1 && a.status === 1)) {
        m.set(a.channel_code, a);
      }
    }
    return m;
  }, [accounts]);

  const productById = useMemo(() => {
    const m = new Map<number, ChannelProductInfo>();
    for (const p of products) {
      m.set(p.id, p);
    }
    return m;
  }, [products]);

  const records = useMemo<EnrichedCostAuditRow[]>(() => {
    const out: EnrichedCostAuditRow[] = [];
    for (const log of logs) {
      const rawAction = (log.action || '').toUpperCase();
      if (rawAction !== 'CREATE' && rawAction !== 'UPDATE' && rawAction !== 'DELETE') {
        continue;
      }
      const before = parseCostSnapshot(log.before_data);
      const after = parseCostSnapshot(log.after_data);
      if (!before && !after) {
        continue;
      }
      const ref = after ?? before;
      const action: 'CREATE' | 'UPDATE' | 'DELETE' =
        rawAction === 'CREATE' ? 'CREATE' : rawAction === 'DELETE' ? 'DELETE' : 'UPDATE';

      const productId = ref?.channelProductId || 0;
      const prod = productId > 0 ? productById.get(productId) : undefined;
      const accountId = ref?.channelAccountId || prod?.channel_account_id || 0;
      const acc = accountId > 0 ? accountById.get(accountId) : undefined;
      const channelCode = log.channel_code || ref?.channelCode || acc?.channel_code || prod?.channel_code || '';
      const ch = channelCode ? channelByCode.get(channelCode) : undefined;
      const defaultAcc = channelCode ? channelDefaultAccountByCode.get(channelCode) : undefined;
      const accountCode = acc?.account_code || prod?.account_code || defaultAcc?.account_code || '';

      const bizType = ref?.bizType || prod?.biz_type || 0;
      const feeScene = ref?.feeScene || after?.feeScene || before?.feeScene || 1;
      const currency =
        ref?.feeCurrency ||
        prod?.currency ||
        acc?.settlement_currency ||
        acc?.limit_currency ||
        '';
      const direction = computeDirection(action, feeScene, before, after);

      const beforeFormula =
        action === 'CREATE'
          ? ''
          : formatCostFormula(before, prod?.currency || currency);
      const afterFormula =
        action === 'DELETE'
          ? ''
          : formatCostFormula(after, prod?.currency || currency);

      const operatorLabel =
        log.operator_id && log.operator_id > 0
          ? `操作员 #${log.operator_id}`
          : log.trigger_source === 3
            ? '定时任务'
            : '系统自动';

      const createdAtMs = log.created_at ? Date.parse(log.created_at) : 0;

      out.push({
        log,
        action,
        before,
        after,
        channelCode,
        channelName: ch?.channel_name || channelCode || '-',
        adapterCode: ch?.adapter_code || '',
        accountCode,
        accountName: acc?.account_name || ch?.channel_name || channelCode || '-',
        methodCode: prod?.method_code || '',
        productId,
        productCode: prod?.product_code || ref?.ruleCode || '',
        matchedProductCode: prod?.product_code || '',
        bizType,
        currency,
        feeScene,
        direction,
        beforeFormula,
        afterFormula,
        operatorLabel,
        reasonText: log.reason || ref?.remark || '-',
        createdAtMs: Number.isFinite(createdAtMs) ? createdAtMs : 0,
      });
    }
    return out;
  }, [logs, productById, accountById, channelByCode, channelDefaultAccountByCode]);

  const stats = useMemo(() => {
    const channelSet = new Set<string>();
    let downCount = 0;
    let upCount = 0;
    let structureCount = 0;
    for (const r of records) {
      if (r.channelCode) channelSet.add(r.channelCode);
      if (r.direction === 'down') downCount++;
      else if (r.direction === 'up') upCount++;
      else structureCount++;
    }
    return {
      totalCount: records.length,
      channelCount: channelSet.size,
      downCount,
      upCount,
      structureCount,
    };
  }, [records]);

  const currencySelectOptions = useMemo(() => {
    const set = new Set<string>();
    for (const r of records) {
      if (r.currency) set.add(r.currency);
    }
    for (const c of currencies) {
      if (c.code) set.add(c.code);
    }
    return Array.from(set).sort();
  }, [records, currencies]);

  const filteredRecords = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    const now = Date.now();
    let minMs = 0;
    let maxMs = Number.MAX_SAFE_INTEGER;

    if (timePreset === 'today') {
      const d = new Date();
      d.setHours(0, 0, 0, 0);
      minMs = d.getTime();
    } else if (timePreset === '7d') {
      minMs = now - 7 * 24 * 3600 * 1000;
    } else if (timePreset === '30d') {
      minMs = now - 30 * 24 * 3600 * 1000;
    }
    if (startLocal) {
      const s = Date.parse(startLocal);
      if (Number.isFinite(s)) minMs = Math.max(minMs, s);
    }
    if (endLocal) {
      const e = Date.parse(endLocal);
      if (Number.isFinite(e)) maxMs = Math.min(maxMs, e);
    }

    return records.filter((r) => {
      if (channelFilter && r.channelCode !== channelFilter) return false;
      if (bizFilter && String(r.bizType) !== bizFilter) return false;
      if (currencyFilter && r.currency !== currencyFilter) return false;
      if (sceneFilter && String(r.feeScene) !== sceneFilter) return false;
      if (directionFilter && r.direction !== directionFilter) return false;
      if (r.createdAtMs > 0 && (r.createdAtMs < minMs || r.createdAtMs > maxMs)) return false;

      if (!q) return true;
      const haystacks = [
        r.channelCode,
        r.channelName,
        r.accountCode,
        r.accountName,
        r.methodCode,
        r.productCode,
        r.adapterCode,
        r.operatorLabel,
        r.reasonText,
      ];
      return haystacks.some((h) => h.toLowerCase().includes(q));
    });
  }, [
    records,
    keyword,
    channelFilter,
    bizFilter,
    currencyFilter,
    sceneFilter,
    directionFilter,
    timePreset,
    startLocal,
    endLocal,
  ]);

  const {
    page,
    pageSize,
    total,
    pageItems,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(filteredRecords, 20);

  useEffect(() => {
    resetPage();
  }, [
    keyword,
    channelFilter,
    bizFilter,
    currencyFilter,
    sceneFilter,
    directionFilter,
    timePreset,
    startLocal,
    endLocal,
    resetPage,
  ]);

  const handleReset = () => {
    setKeyword('');
    setChannelFilter('');
    setBizFilter('');
    setCurrencyFilter('');
    setSceneFilter('');
    setDirectionFilter('');
    setTimePreset('all');
    setStartLocal('');
    setEndLocal('');
  };

  const handleExportCsv = () => {
    const header = [
      '变更时间',
      '通道编码',
      '上游商户编码',
      '支付方式',
      '业务方向',
      '币种',
      '费用场景',
      '动作',
      '变更前',
      '变更后',
      '变动方向',
      '操作人',
      '变更原因',
    ];
    const rows = filteredRecords.map((r) => {
      const sceneLabel = COST_FEE_SCENE_META[r.feeScene]?.label || `场景${r.feeScene}`;
      const dirLabel =
        r.direction === 'down'
          ? '成本下调'
          : r.direction === 'up'
            ? '成本上调'
            : '结构/返佣调整';
      const bizLabel = r.bizType === 2 ? '代付' : r.bizType === 1 ? '代收' : '-';
      return [
        formatDateTime(r.log.created_at),
        r.channelCode,
        r.accountCode,
        r.methodCode,
        bizLabel,
        r.currency,
        `${r.feeScene}:${sceneLabel}`,
        r.action,
        r.beforeFormula || '-',
        r.afterFormula || '-',
        dirLabel,
        r.operatorLabel,
        r.reasonText,
      ]
        .map(escapeCsvCell)
        .join(',');
    });

    const csv = '\ufeff' + [header.map(escapeCsvCell).join(','), ...rows].join('\n');
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    const today = new Date().toISOString().slice(0, 10).replace(/-/g, '');
    link.download = `channel-cost-audit-${today}.csv`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
  };

  return (
    <div className="space-y-6 pb-10">
      <PageHeader
        eyebrow={
          <Badge tone="cyan" dot>
            CHANNEL COST AUDIT TRAIL
          </Badge>
        }
        title="通道产品成本变更记录"
        subtitle="完整留痕上游通道 1~8 类动态费用项（百分比、固定值、最小值保底与最大值封顶）的每次新增、修改与删除对比，支撑毛利核算与财务对账。"
        actions={
          <>
            <Link to="/channels">
              <Button variant="secondary" size="sm">
                <ArrowLeft className="h-3.5 w-3.5" />
                返回通道列表
              </Button>
            </Link>
            <Button type="button" variant="secondary" size="sm" disabled={loading} onClick={() => void load()}>
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
              刷新
            </Button>
            <Button type="button" size="sm" disabled={filteredRecords.length === 0} onClick={handleExportCsv}>
              <Download className="h-3.5 w-3.5" />
              导出审计 CSV
            </Button>
          </>
        }
      />

      {error && <Alert tone="red">{error}</Alert>}

      {/* 顶部 4 项审计统计 */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        <StatCard
          label="累计成本变更次数"
          value={stats.totalCount}
          badge={<Badge tone="cyan">财务审计</Badge>}
          footer={
            <div className="flex items-center justify-between text-apple-ink-muted-48">
              <span>涉及 {stats.channelCount} 条上游通道</span>
              <span>实时自动留痕</span>
            </div>
          }
        />

        <StatCard
          label="成本下调（降本优化）"
          value={stats.downCount}
          badge={
            <Badge tone="green" dot>
              <ArrowDownRight className="h-3 w-3" />
              降本
            </Badge>
          }
          footer={
            <div className="flex items-center justify-between text-apple-ink-muted-48">
              <span>费率或固定成本降低</span>
              <button
                type="button"
                onClick={() => setDirectionFilter('down')}
                className="text-emerald-700 hover:underline font-medium cursor-pointer"
              >
                仅看下调 →
              </button>
            </div>
          }
        />

        <StatCard
          label="成本上调（涨价关注）"
          value={stats.upCount}
          badge={
            <Badge tone="red" dot>
              <ArrowUpRight className="h-3 w-3" />
              上调
            </Badge>
          }
          footer={
            <div className="flex items-center justify-between text-apple-ink-muted-48">
              <span>需核对下游商户毛利倒挂</span>
              <button
                type="button"
                onClick={() => setDirectionFilter('up')}
                className="text-rose-700 hover:underline font-medium cursor-pointer"
              >
                仅看上调 →
              </button>
            </div>
          }
        />

        <StatCard
          label="结构 / 返佣调整"
          value={stats.structureCount}
          badge={<Badge tone="slate">新增 / 删除 / 返佣</Badge>}
          footer={
            <div className="flex items-center justify-between text-apple-ink-muted-48">
              <span>调整费用项结构或渠道返佣</span>
              <button
                type="button"
                onClick={() => setDirectionFilter('structure')}
                className="text-apple-primary hover:text-apple-primary-focus font-medium cursor-pointer"
              >
                仅看结构 →
              </button>
            </div>
          }
        />
      </div>

      {/* 多维筛选条 */}
      <Card className="p-4 space-y-3">
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-12 gap-2.5 items-center">
          <div className="relative xl:col-span-3">
            <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
            <Input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder="搜索通道编码 / 名称 / 方式 / 操作人 / 变更原因..."
              className="h-9 pl-8 rounded-apple-pill"
            />
          </div>

          <div className="xl:col-span-2">
            <Select value={channelFilter} onChange={(e) => setChannelFilter(e.target.value)} className="h-9">
              <option value="">通道：全部</option>
              {channels.map((ch) => (
                <option key={ch.channel_code} value={ch.channel_code}>
                  {ch.channel_name} ({ch.channel_code})
                </option>
              ))}
            </Select>
          </div>

          <div className="xl:col-span-1">
            <Select value={bizFilter} onChange={(e) => setBizFilter(e.target.value)} className="h-9">
              <option value="">业务：全部</option>
              <option value="1">代收</option>
              <option value="2">代付</option>
            </Select>
          </div>

          <div className="xl:col-span-1">
            <Select value={currencyFilter} onChange={(e) => setCurrencyFilter(e.target.value)} className="h-9">
              <option value="">币种：全部</option>
              {currencySelectOptions.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>
          </div>

          <div className="xl:col-span-2">
            <Select value={sceneFilter} onChange={(e) => setSceneFilter(e.target.value)} className="h-9">
              <option value="">费用类型：全部</option>
              {Object.entries(COST_FEE_SCENE_META).map(([k, meta]) => (
                <option key={k} value={k}>
                  {k}: {meta.label}
                </option>
              ))}
            </Select>
          </div>

          <div className="xl:col-span-2">
            <Select value={directionFilter} onChange={(e) => setDirectionFilter(e.target.value)} className="h-9">
              <option value="">变动方向：全部</option>
              <option value="down">↓ 成本下调</option>
              <option value="up">↑ 成本上调</option>
              <option value="structure">⇄ 结构 / 返佣调整</option>
            </Select>
          </div>

          <div className="xl:col-span-1 flex justify-end">
            <Button type="button" variant="secondary" size="sm" onClick={handleReset} className="w-full xl:w-auto">
              <RotateCcw className="h-3.5 w-3.5" />
              重置
            </Button>
          </div>
        </div>

        <div className="pt-2.5 border-t border-apple-divider-soft flex flex-wrap items-center justify-between gap-3 text-xs">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="text-apple-ink-muted-48 mr-1">变更时间（服务器时间）：</span>
            {[
              { key: 'all' as const, label: '全部' },
              { key: 'today' as const, label: '今天' },
              { key: '7d' as const, label: '近 7 天' },
              { key: '30d' as const, label: '近 30 天' },
            ].map((item) => (
              <button
                key={item.key}
                type="button"
                onClick={() => setTimePreset(item.key)}
                className={cn(
                  'px-3 py-1 rounded-apple-pill text-xs font-medium border transition-colors cursor-pointer',
                  timePreset === item.key
                    ? 'bg-apple-ink text-apple-on-dark border-apple-ink'
                    : 'bg-apple-surface-pearl text-apple-ink-muted-80 border-apple-hairline hover:bg-apple-canvas',
                )}
              >
                {item.label}
              </button>
            ))}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <span className="text-apple-ink-muted-48">起</span>
            <Input
              type="datetime-local"
              value={startLocal}
              onChange={(e) => setStartLocal(e.target.value)}
              className="h-8 w-44 text-xs font-mono"
            />
            <span className="text-apple-ink-muted-48">至</span>
            <Input
              type="datetime-local"
              value={endLocal}
              onChange={(e) => setEndLocal(e.target.value)}
              className="h-8 w-44 text-xs font-mono"
            />
          </div>
        </div>
      </Card>

      {/* 变更明细表格 */}
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-apple-surface-pearl border-b border-apple-divider-soft text-xs font-semibold text-apple-ink-muted-48">
              <tr>
                <th className="px-4 py-3">变更时间（服务器时间）</th>
                <th className="px-4 py-3">上游通道 / 产品</th>
                <th className="px-4 py-3">成本变更明细（变更前 → 变更后）</th>
                <th className="px-4 py-3">变动方向</th>
                <th className="px-4 py-3">操作人与变更原因</th>
                <th className="px-4 py-3 text-right">快捷操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {pageItems.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-xs text-apple-ink-muted-48">
                    {loading
                      ? '正在加载成本变更记录…'
                      : records.length === 0
                        ? '暂无通道产品成本变更记录；当在「产品配置」或「成本规则」修改费率时将自动生成审计留痕'
                        : '没有符合当前筛选条件的成本变更记录'}
                  </td>
                </tr>
              ) : (
                pageItems.map((r) => {
                  const sceneMeta = COST_FEE_SCENE_META[r.feeScene] || {
                    label: `费用场景 ${r.feeScene}`,
                    tone: 'slate' as const,
                  };
                  const version = r.after?.version || r.before?.version || 0;
                  const diffToneClass =
                    r.direction === 'down'
                      ? 'border-emerald-200/80 bg-emerald-50/70'
                      : r.direction === 'up'
                        ? 'border-rose-200/80 bg-rose-50/70'
                        : 'border-apple-divider-soft bg-apple-surface-pearl';
                  const targetHref = (() => {
                    if (r.accountCode) {
                      const sp = new URLSearchParams({
                        account_code: r.accountCode,
                        tab: 'products',
                      });
                      if (r.productId > 0) sp.set('highlight_product_id', String(r.productId));
                      const pCode = r.matchedProductCode || r.productCode;
                      if (pCode) sp.set('highlight_product_code', pCode);
                      if (r.methodCode) sp.set('highlight_method', r.methodCode);
                      if (r.bizType > 0) sp.set('highlight_biz', String(r.bizType));
                      if (r.currency) sp.set('highlight_currency', r.currency);
                      if (r.feeScene > 0) sp.set('highlight_scene', String(r.feeScene));
                      return `/channels/setup?${sp.toString()}`;
                    }
                    if (r.channelCode) {
                      return `/channels/setup?channel_code=${encodeURIComponent(r.channelCode)}`;
                    }
                    return '/channels/ops';
                  })();

                  return (
                    <tr key={r.log.id} className="hover:bg-apple-surface-pearl/60 transition-colors align-top">
                      <td className="px-4 py-3.5 whitespace-nowrap font-mono text-xs text-apple-ink-muted-80">
                        <div>{formatDateTime(r.log.created_at)}</div>
                        {version > 0 && (
                          <div className="text-[11px] text-apple-ink-muted-48 mt-0.5">v{version}</div>
                        )}
                      </td>

                      <td className="px-4 py-3.5 min-w-[200px]">
                        <div className="flex flex-wrap items-center gap-1.5 mb-1">
                          {r.bizType > 0 && (
                            <Badge tone={r.bizType === 2 ? 'green' : 'cyan'}>
                              {r.bizType === 2 ? '代付' : '代收'}
                            </Badge>
                          )}
                          {r.methodCode && (
                            <span className="font-mono text-xs font-semibold text-apple-ink">
                              {r.methodCode}
                            </span>
                          )}
                          {r.currency && <Badge tone="slate">{r.currency}</Badge>}
                        </div>
                        <div className="text-xs font-medium text-apple-ink">{r.accountName}</div>
                        <div className="font-mono text-[11px] text-apple-ink-muted-48 mt-0.5 break-all">
                          {r.accountCode || r.channelCode}
                          {r.adapterCode ? ` · ${r.adapterCode}` : ''}
                        </div>
                      </td>

                      <td className="px-4 py-3.5 min-w-[340px]">
                        <div
                          className={cn(
                            'rounded-apple-md border px-3 py-2 flex flex-wrap items-center justify-between gap-2 text-xs',
                            diffToneClass,
                          )}
                        >
                          <div className="flex items-center gap-1.5 shrink-0">
                            {r.action === 'CREATE' && <Badge tone="cyan">新增</Badge>}
                            {r.action === 'DELETE' && <Badge tone="slate">删除</Badge>}
                            <span className="font-medium text-apple-ink-muted-80">
                              {r.feeScene}:{sceneMeta.label}
                            </span>
                          </div>

                          <div className="font-mono tabular-nums text-right">
                            {r.action === 'CREATE' ? (
                              <span className="font-semibold text-apple-ink">{r.afterFormula}</span>
                            ) : r.action === 'DELETE' ? (
                              <span className="line-through text-apple-ink-muted-48">{r.beforeFormula}</span>
                            ) : (
                              <span className="inline-flex flex-wrap items-center justify-end gap-1.5">
                                <span className="line-through text-apple-ink-muted-48">
                                  {r.beforeFormula}
                                </span>
                                <span className="text-apple-ink-muted-48">→</span>
                                <span
                                  className={cn(
                                    'font-semibold',
                                    r.direction === 'down'
                                      ? 'text-emerald-700'
                                      : r.direction === 'up'
                                        ? 'text-rose-700'
                                        : 'text-apple-ink',
                                  )}
                                >
                                  {r.afterFormula}
                                </span>
                              </span>
                            )}
                          </div>
                        </div>
                      </td>

                      <td className="px-4 py-3.5 whitespace-nowrap">
                        {r.direction === 'down' ? (
                          <Badge tone="green">
                            <ArrowDownRight className="h-3 w-3" />
                            成本下调
                          </Badge>
                        ) : r.direction === 'up' ? (
                          <Badge tone="red">
                            <ArrowUpRight className="h-3 w-3" />
                            成本上调
                          </Badge>
                        ) : (
                          <Badge tone="slate">
                            <ArrowLeftRight className="h-3 w-3" />
                            结构调整
                          </Badge>
                        )}
                      </td>

                      <td className="px-4 py-3.5 min-w-[210px] space-y-1">
                        <div>
                          <span className="inline-flex items-center rounded-apple-pill border border-apple-hairline bg-apple-surface-pearl px-2 py-0.5 font-mono text-[11px] text-apple-ink-muted-80">
                            {r.operatorLabel}
                          </span>
                        </div>
                        <p className="text-xs text-apple-ink-muted-80 leading-relaxed">{r.reasonText}</p>
                      </td>

                      <td className="px-4 py-3.5 text-right whitespace-nowrap">
                        <Link to={targetHref}>
                          <Button variant="secondary" size="sm">
                            <SlidersHorizontal className="h-3.5 w-3.5" />
                            去改费率
                          </Button>
                        </Link>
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
          unit="条成本变更记录"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>
    </div>
  );
}
