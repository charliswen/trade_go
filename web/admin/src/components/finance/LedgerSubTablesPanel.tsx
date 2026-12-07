import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { RefreshCw, RotateCcw } from 'lucide-react';
import {
  adminApi,
  type AdvanceRecordInfo,
  type FreezeRecordInfo,
  type PendingDeductInfo,
  type PendingItemInfo,
  type ReserveRecordInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, PaginationBar, Select } from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  ADVANCE_STATUS_META,
  ADVANCE_TYPE_META,
  FREEZE_STATUS_META,
  FREEZE_TYPE_META,
  OWNER_TYPE_META,
  PENDING_DEDUCT_SOURCE_META,
  PENDING_DEDUCT_STATUS_META,
  PENDING_ITEM_STATUS_META,
  RESERVE_SOURCE_META,
  RESERVE_STATUS_META,
  RESERVE_TYPE_META,
  formatMoneyCell,
} from './constants';

export type SubLedgerTab = 'freezes' | 'pending-items' | 'reserves' | 'advances' | 'pending-deducts';

const SUB_TABS: { id: SubLedgerTab; label: string }[] = [
  { id: 'freezes', label: '资金冻结记录' },
  { id: 'pending-items', label: '待结算批次' },
  { id: 'reserves', label: '保证金台账' },
  { id: 'advances', label: '预支/透支台账' },
  { id: 'pending-deducts', label: '待补扣队列' },
];

export function LedgerSubTablesPanel({
  currencies,
  initialAccountId,
  initialOwnerId,
  initialCurrency,
}: {
  currencies: string[];
  initialAccountId?: number;
  initialOwnerId?: number;
  initialCurrency?: string;
}) {
  const [subTab, setSubTab] = useState<SubLedgerTab>('freezes');
  const [accountId, setAccountId] = useState(initialAccountId ? String(initialAccountId) : '');
  const [ownerId, setOwnerId] = useState(initialOwnerId ? String(initialOwnerId) : '');
  const [currency, setCurrency] = useState(initialCurrency || '');
  const [status, setStatus] = useState(0);
  const [subTypeFilter, setSubTypeFilter] = useState(0);
  const [bizNo, setBizNo] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [freezes, setFreezes] = useState<FreezeRecordInfo[]>([]);
  const [pendingItems, setPendingItems] = useState<PendingItemInfo[]>([]);
  const [reserves, setReserves] = useState<ReserveRecordInfo[]>([]);
  const [advances, setAdvances] = useState<AdvanceRecordInfo[]>([]);
  const [pendingDeducts, setPendingDeducts] = useState<PendingDeductInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    setAccountId(initialAccountId ? String(initialAccountId) : '');
    setOwnerId(initialOwnerId ? String(initialOwnerId) : '');
    setCurrency(initialCurrency || '');
    setPage(1);
  }, [initialAccountId, initialOwnerId, initialCurrency]);

  const switchSubTab = (next: SubLedgerTab) => {
    setSubTab(next);
    setStatus(0);
    setSubTypeFilter(0);
    setPage(1);
  };

  const loadData = useCallback(async () => {
    setLoading(true);
    setError('');
    const accNum = Number(accountId) || undefined;
    const ownerNum = Number(ownerId) || undefined;
    const ccy = currency || undefined;
    const st = status || undefined;
    const bn = bizNo.trim() || undefined;

    try {
      if (subTab === 'freezes') {
        const res = await adminApi.listFinanceFreezes({
          page,
          page_size: pageSize,
          account_id: accNum,
          owner_id: ownerNum,
          currency: ccy,
          freeze_type: subTypeFilter || undefined,
          status: st,
          biz_no: bn,
        });
        setFreezes(res.items ?? []);
        setTotal(res.total ?? 0);
      } else if (subTab === 'pending-items') {
        const res = await adminApi.listFinancePendingItems({
          page,
          page_size: pageSize,
          account_id: accNum,
          merchant_id: ownerNum,
          currency: ccy,
          status: st,
          biz_no: bn,
        });
        setPendingItems(res.items ?? []);
        setTotal(res.total ?? 0);
      } else if (subTab === 'reserves') {
        const res = await adminApi.listFinanceReserves({
          page,
          page_size: pageSize,
          account_id: accNum,
          merchant_id: ownerNum,
          currency: ccy,
          reserve_type: subTypeFilter || undefined,
          status: st,
          biz_no: bn,
        });
        setReserves(res.items ?? []);
        setTotal(res.total ?? 0);
      } else if (subTab === 'advances') {
        const res = await adminApi.listFinanceAdvances({
          page,
          page_size: pageSize,
          account_id: accNum,
          owner_id: ownerNum,
          currency: ccy,
          status: st,
          biz_no: bn,
        });
        setAdvances(res.items ?? []);
        setTotal(res.total ?? 0);
      } else {
        const res = await adminApi.listFinancePendingDeducts({
          page,
          page_size: pageSize,
          account_id: accNum,
          merchant_id: ownerNum,
          currency: ccy,
          source_type: subTypeFilter || undefined,
          status: st,
          biz_no: bn,
        });
        setPendingDeducts(res.items ?? []);
        setTotal(res.total ?? 0);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载台账明细失败');
    } finally {
      setLoading(false);
    }
  }, [subTab, page, pageSize, accountId, ownerId, currency, status, subTypeFilter, bizNo]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-1.5 rounded-xl border border-slate-200 bg-slate-50 p-1">
        {SUB_TABS.map((t) => {
          const active = subTab === t.id;
          return (
            <button
              key={t.id}
              type="button"
              onClick={() => switchSubTab(t.id)}
              className={cn(
                'flex-1 min-w-[120px] rounded-lg px-3 py-2 text-xs font-medium transition-all cursor-pointer',
                active
                  ? 'bg-white text-slate-900 shadow-xs border border-slate-200/80'
                  : 'text-slate-600 hover:text-slate-900 hover:bg-white/60',
              )}
            >
              {t.label}
            </button>
          );
        })}
      </div>

      <Card className="p-4">
        <div className="grid grid-cols-2 md:grid-cols-6 gap-3">
          <Input
            type="number"
            min={1}
            value={accountId}
            onChange={(e) => {
              setAccountId(e.target.value);
              setPage(1);
            }}
            placeholder="账户 ID"
          />
          <Input
            type="number"
            min={1}
            value={ownerId}
            onChange={(e) => {
              setOwnerId(e.target.value);
              setPage(1);
            }}
            placeholder="主体 / 商户 ID"
          />
          <Select
            value={currency}
            onChange={(e) => {
              setCurrency(e.target.value);
              setPage(1);
            }}
          >
            <option value="">全部币种</option>
            {currencies.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </Select>

          {subTab === 'freezes' && (
            <Select
              value={subTypeFilter}
              onChange={(e) => {
                setSubTypeFilter(Number(e.target.value));
                setPage(1);
              }}
            >
              <option value={0}>全部冻结类型</option>
              <option value={1}>1 - 代付冻结</option>
              <option value={2}>2 - 拒付冻结</option>
              <option value={3}>3 - 退款冻结</option>
              <option value={4}>4 - 风控/人工冻结</option>
            </Select>
          )}
          {subTab === 'reserves' && (
            <Select
              value={subTypeFilter}
              onChange={(e) => {
                setSubTypeFilter(Number(e.target.value));
                setPage(1);
              }}
            >
              <option value={0}>全部保证金类型</option>
              <option value={1}>1 - 滚动保证金</option>
              <option value={2}>2 - 定额保证金</option>
            </Select>
          )}
          {subTab === 'pending-deducts' && (
            <Select
              value={subTypeFilter}
              onChange={(e) => {
                setSubTypeFilter(Number(e.target.value));
                setPage(1);
              }}
            >
              <option value={0}>全部扣款来源</option>
              {Object.entries(PENDING_DEDUCT_SOURCE_META).map(([k, label]) => (
                <option key={k} value={k}>
                  {k} - {label}
                </option>
              ))}
            </Select>
          )}
          {(subTab === 'pending-items' || subTab === 'advances') && (
            <Input
              type="number"
              min={0}
              value={status || ''}
              onChange={(e) => {
                setStatus(Number(e.target.value) || 0);
                setPage(1);
              }}
              placeholder="状态码 (0=全部)"
            />
          )}

          {subTab !== 'pending-items' && subTab !== 'advances' && (
            <Input
              type="number"
              min={0}
              value={status || ''}
              onChange={(e) => {
                setStatus(Number(e.target.value) || 0);
                setPage(1);
              }}
              placeholder="状态码 (0=全部)"
            />
          )}

          <div className="flex items-center gap-2">
            <Input
              value={bizNo}
              onChange={(e) => {
                setBizNo(e.target.value);
                setPage(1);
              }}
              placeholder="关联业务单号"
            />
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setAccountId('');
                setOwnerId('');
                setCurrency('');
                setStatus(0);
                setSubTypeFilter(0);
                setBizNo('');
                setPage(1);
              }}
              title="重置"
            >
              <RotateCcw className="h-3.5 w-3.5" />
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => void loadData()}
              disabled={loading}
              title="刷新"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            </Button>
          </div>
        </div>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          {subTab === 'freezes' && (
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                  <th className="py-2.5 px-3.5 font-medium">冻结单号</th>
                  <th className="py-2.5 px-3.5 font-medium">账户 / 主体 / 币种</th>
                  <th className="py-2.5 px-3.5 font-medium">冻结类型</th>
                  <th className="py-2.5 px-3.5 font-medium">业务单号</th>
                  <th className="py-2.5 px-3.5 font-medium text-right">冻结 / 已解 / 已扣 / 剩余</th>
                  <th className="py-2.5 px-3.5 font-medium">状态</th>
                  <th className="py-2.5 px-3.5 font-medium">原因与时间</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {freezes.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="py-12 text-center text-slate-400">
                      {loading ? '加载中...' : '暂无冻结记录'}
                    </td>
                  </tr>
                ) : (
                  freezes.map((row) => {
                    const ft = FREEZE_TYPE_META[row.freeze_type];
                    const st = FREEZE_STATUS_META[row.status];
                    const ot = OWNER_TYPE_META[row.owner_type];
                    return (
                      <tr key={row.id} className="hover:bg-slate-50/70">
                        <td className="py-2.5 px-3.5 font-mono text-slate-900">{row.freeze_no}</td>
                        <td className="py-2.5 px-3.5">
                          <span className="font-mono text-slate-700 mr-1.5">#{row.account_id}</span>
                          <Badge tone={ot?.tone ?? 'slate'} className="mr-1">
                            {ot?.label ?? '主体'} {row.owner_id}
                          </Badge>
                          <Badge tone="slate">{row.currency}</Badge>
                        </td>
                        <td className="py-2.5 px-3.5">
                          <Badge tone={ft?.tone ?? 'slate'}>{ft?.label ?? `类型${row.freeze_type}`}</Badge>
                        </td>
                        <td className="py-2.5 px-3.5 font-mono text-slate-700">{row.biz_no}</td>
                        <td className="py-2.5 px-3.5 text-right font-mono">
                          <div className="text-slate-900 font-medium">
                            {formatMoneyCell(row.freeze_amount)} / 剩 {formatMoneyCell(row.remain_amount)}
                          </div>
                          <div className="text-[11px] text-slate-400">
                            解 {formatMoneyCell(row.unfrozen_amount)} · 扣 {formatMoneyCell(row.deducted_amount)}
                          </div>
                        </td>
                        <td className="py-2.5 px-3.5">
                          <Badge tone={st?.tone ?? 'slate'}>{st?.label ?? `状态${row.status}`}</Badge>
                        </td>
                        <td className="py-2.5 px-3.5">
                          <div className="text-slate-600 truncate max-w-[180px]">{row.reason || '-'}</div>
                          <div className="text-[11px] font-mono text-slate-400">
                            {formatDateTime(row.created_at)}
                          </div>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          )}

          {subTab === 'pending-items' && (
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                  <th className="py-2.5 px-3.5 font-medium">批次号</th>
                  <th className="py-2.5 px-3.5 font-medium">账户 / 商户 / 币种</th>
                  <th className="py-2.5 px-3.5 font-medium">业务类型 / 单号</th>
                  <th className="py-2.5 px-3.5 font-medium text-right">待结金额 / 已结金额</th>
                  <th className="py-2.5 px-3.5 font-medium">预计释放时间</th>
                  <th className="py-2.5 px-3.5 font-medium">状态</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {pendingItems.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-12 text-center text-slate-400">
                      {loading ? '加载中...' : '暂无待结算批次'}
                    </td>
                  </tr>
                ) : (
                  pendingItems.map((row) => {
                    const st = PENDING_ITEM_STATUS_META[row.status];
                    return (
                      <tr key={row.id} className="hover:bg-slate-50/70">
                        <td className="py-2.5 px-3.5 font-mono text-slate-900">{row.item_no}</td>
                        <td className="py-2.5 px-3.5">
                          <span className="font-mono text-slate-700 mr-1.5">#{row.account_id}</span>
                          <Badge tone="indigo" className="mr-1">商户 {row.merchant_id}</Badge>
                          <Badge tone="slate">{row.currency}</Badge>
                        </td>
                        <td className="py-2.5 px-3.5 font-mono">
                          <div>{row.biz_type}</div>
                          <div className="text-[11px] text-slate-400">{row.biz_no}</div>
                        </td>
                        <td className="py-2.5 px-3.5 text-right font-mono">
                          <span className="font-medium text-slate-900">{formatMoneyCell(row.amount)}</span>
                          <span className="text-slate-400"> / {formatMoneyCell(row.settled_amount)}</span>
                        </td>
                        <td className="py-2.5 px-3.5 font-mono text-slate-500">
                          {formatDateTime(row.settle_at)}
                        </td>
                        <td className="py-2.5 px-3.5">
                          <Badge tone={st?.tone ?? 'slate'}>{st?.label ?? `状态${row.status}`}</Badge>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          )}

          {subTab === 'reserves' && (
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                  <th className="py-2.5 px-3.5 font-medium">保证金单号</th>
                  <th className="py-2.5 px-3.5 font-medium">账户 / 商户 / 币种</th>
                  <th className="py-2.5 px-3.5 font-medium">类型 / 来源</th>
                  <th className="py-2.5 px-3.5 font-medium text-right">总额 / 剩余</th>
                  <th className="py-2.5 px-3.5 font-medium">状态</th>
                  <th className="py-2.5 px-3.5 font-medium">创建时间</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {reserves.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-12 text-center text-slate-400">
                      {loading ? '加载中...' : '暂无保证金台账'}
                    </td>
                  </tr>
                ) : (
                  reserves.map((row) => {
                    const rt = RESERVE_TYPE_META[row.reserve_type];
                    const st = RESERVE_STATUS_META[row.status];
                    return (
                      <tr key={row.id} className="hover:bg-slate-50/70">
                        <td className="py-2.5 px-3.5 font-mono">
                          <div className="text-slate-900">{row.reserve_no}</div>
                          <div className="text-[11px] text-slate-400">{row.biz_no}</div>
                        </td>
                        <td className="py-2.5 px-3.5">
                          <span className="font-mono text-slate-700 mr-1.5">#{row.account_id}</span>
                          <Badge tone="indigo" className="mr-1">商户 {row.merchant_id}</Badge>
                          <Badge tone="slate">{row.currency}</Badge>
                        </td>
                        <td className="py-2.5 px-3.5">
                          <Badge tone={rt?.tone ?? 'slate'} className="mr-1">
                            {rt?.label ?? `类型${row.reserve_type}`}
                          </Badge>
                          <span className="text-slate-500">
                            {RESERVE_SOURCE_META[row.source_type] ?? `来源${row.source_type}`}
                          </span>
                        </td>
                        <td className="py-2.5 px-3.5 text-right font-mono">
                          <div className="text-slate-900 font-medium">
                            {formatMoneyCell(row.amount)} / 剩 {formatMoneyCell(row.remain_amount)}
                          </div>
                          <div className="text-[11px] text-slate-400">
                            释 {formatMoneyCell(row.released_amount)} · 扣 {formatMoneyCell(row.deducted_amount)}
                          </div>
                        </td>
                        <td className="py-2.5 px-3.5">
                          <Badge tone={st?.tone ?? 'slate'}>{st?.label ?? `状态${row.status}`}</Badge>
                        </td>
                        <td className="py-2.5 px-3.5 font-mono text-slate-500">
                          {formatDateTime(row.created_at)}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          )}

          {subTab === 'advances' && (
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                  <th className="py-2.5 px-3.5 font-medium">预支单号</th>
                  <th className="py-2.5 px-3.5 font-medium">账户 / 主体 / 币种</th>
                  <th className="py-2.5 px-3.5 font-medium">类型 / 关联单号</th>
                  <th className="py-2.5 px-3.5 font-medium text-right">本金 / 已还 / 待还</th>
                  <th className="py-2.5 px-3.5 font-medium">约定归还时间</th>
                  <th className="py-2.5 px-3.5 font-medium">状态</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {advances.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-12 text-center text-slate-400">
                      {loading ? '加载中...' : '暂无预支/透支台账'}
                    </td>
                  </tr>
                ) : (
                  advances.map((row) => {
                    const at = ADVANCE_TYPE_META[row.advance_type];
                    const st = ADVANCE_STATUS_META[row.status];
                    const ot = OWNER_TYPE_META[row.owner_type];
                    return (
                      <tr key={row.id} className="hover:bg-slate-50/70">
                        <td className="py-2.5 px-3.5 font-mono text-slate-900">{row.advance_no}</td>
                        <td className="py-2.5 px-3.5">
                          <span className="font-mono text-slate-700 mr-1.5">#{row.account_id}</span>
                          <Badge tone={ot?.tone ?? 'slate'} className="mr-1">
                            {ot?.label ?? '主体'} {row.owner_id}
                          </Badge>
                          <Badge tone="slate">{row.currency}</Badge>
                        </td>
                        <td className="py-2.5 px-3.5">
                          <Badge tone={at?.tone ?? 'slate'} className="mr-1">
                            {at?.label ?? `类型${row.advance_type}`}
                          </Badge>
                          <span className="font-mono text-slate-500">{row.biz_no}</span>
                        </td>
                        <td className="py-2.5 px-3.5 text-right font-mono">
                          <div className="text-slate-900 font-medium">
                            {formatMoneyCell(row.principal_amount)} / 剩 {formatMoneyCell(row.remain_amount)}
                          </div>
                          <div className="text-[11px] text-slate-400">
                            已还 {formatMoneyCell(row.repaid_amount)}
                          </div>
                        </td>
                        <td className="py-2.5 px-3.5 font-mono text-slate-500">
                          {row.due_at ? formatDateTime(row.due_at) : '-'}
                        </td>
                        <td className="py-2.5 px-3.5">
                          <Badge tone={st?.tone ?? 'slate'}>{st?.label ?? `状态${row.status}`}</Badge>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          )}

          {subTab === 'pending-deducts' && (
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                  <th className="py-2.5 px-3.5 font-medium">补扣单号</th>
                  <th className="py-2.5 px-3.5 font-medium">账户 / 商户 / 币种</th>
                  <th className="py-2.5 px-3.5 font-medium">来源 / 业务单号</th>
                  <th className="py-2.5 px-3.5 font-medium text-right">应扣 / 已扣 / 待扣</th>
                  <th className="py-2.5 px-3.5 font-medium">状态</th>
                  <th className="py-2.5 px-3.5 font-medium">创建时间</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {pendingDeducts.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-12 text-center text-slate-400">
                      {loading ? '加载中...' : '暂无待补扣记录'}
                    </td>
                  </tr>
                ) : (
                  pendingDeducts.map((row) => {
                    const st = PENDING_DEDUCT_STATUS_META[row.status];
                    return (
                      <tr key={row.id} className="hover:bg-slate-50/70">
                        <td className="py-2.5 px-3.5 font-mono text-slate-900">{row.deduct_no}</td>
                        <td className="py-2.5 px-3.5">
                          <span className="font-mono text-slate-700 mr-1.5">#{row.account_id}</span>
                          <Badge tone="indigo" className="mr-1">商户 {row.merchant_id}</Badge>
                          <Badge tone="slate">{row.currency}</Badge>
                        </td>
                        <td className="py-2.5 px-3.5">
                          <span className="text-slate-700 mr-1.5">
                            {PENDING_DEDUCT_SOURCE_META[row.source_type] ?? `来源${row.source_type}`}
                          </span>
                          <span className="font-mono text-slate-500">{row.biz_no}</span>
                        </td>
                        <td className="py-2.5 px-3.5 text-right font-mono">
                          <div className="text-slate-900 font-medium">
                            {formatMoneyCell(row.total_amount)} / 剩 {formatMoneyCell(row.remain_amount)}
                          </div>
                          <div className="text-[11px] text-slate-400">
                            已扣 {formatMoneyCell(row.deducted_amount)}
                          </div>
                        </td>
                        <td className="py-2.5 px-3.5">
                          <Badge tone={st?.tone ?? 'slate'}>{st?.label ?? `状态${row.status}`}</Badge>
                        </td>
                        <td className="py-2.5 px-3.5 font-mono text-slate-500">
                          {formatDateTime(row.created_at)}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          )}
        </div>

        <PaginationBar
          total={total}
          page={page}
          pageSize={pageSize}
          loading={loading}
          unit="条记录"
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      </Card>
    </div>
  );
}
