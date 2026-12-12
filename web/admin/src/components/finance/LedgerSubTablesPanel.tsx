import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Pause, Play, RefreshCw, RotateCcw, Unlock, Zap } from 'lucide-react';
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
  const [notice, setNotice] = useState('');
  const [busyKey, setBusyKey] = useState('');

  const handleOperatePendingItem = async (itemNo: string, action: 'release_now' | 'pause' | 'resume') => {
    setBusyKey(`pi:${itemNo}`);
    setError('');
    setNotice('');
    try {
      const res = await adminApi.operateFinancePendingItem(itemNo, { action });
      setNotice(
        action === 'release_now'
          ? `待结算批次 ${itemNo} 已提前释放至可用余额${res.journal_no ? `（凭证：${res.journal_no}）` : ''}`
          : action === 'pause'
            ? `待结算批次 ${itemNo} 已暂停自动释放`
            : `待结算批次 ${itemNo} 已恢复自动释放`,
      );
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作待结算批次失败');
    } finally {
      setBusyKey('');
    }
  };

  const handleOperateReserve = async (reserveNo: string, action: 'release_now' | 'pause' | 'resume') => {
    setBusyKey(`rs:${reserveNo}`);
    setError('');
    setNotice('');
    try {
      const res = await adminApi.operateFinanceReserveRecord(reserveNo, { action });
      setNotice(
        action === 'release_now'
          ? `滚动保证金 ${reserveNo} 已提前释放至可用余额${res.journal_no ? `（凭证：${res.journal_no}）` : ''}`
          : action === 'pause'
            ? `滚动保证金 ${reserveNo} 已暂停自动释放`
            : `滚动保证金 ${reserveNo} 已恢复自动释放`,
      );
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作滚动保证金失败');
    } finally {
      setBusyKey('');
    }
  };

  const handleOperatePendingDeduct = async (deductNo: string, action: 'collect_now' | 'write_off') => {
    setBusyKey(`pd:${deductNo}`);
    setError('');
    setNotice('');
    try {
      const res = await adminApi.operateFinancePendingDeduct(deductNo, { action });
      setNotice(
        action === 'collect_now'
          ? `待补扣单 ${deductNo} 已追缴 ${formatMoneyCell(res.collected_amount)}${res.journal_no ? `（凭证：${res.journal_no}）` : ''}`
          : `待补扣单 ${deductNo} 已核销作废`,
      );
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作待补扣欠款失败');
    } finally {
      setBusyKey('');
    }
  };

  const handleSweepPendingDeducts = async () => {
    setBusyKey('sweep');
    setError('');
    setNotice('');
    try {
      const res = await adminApi.runFinancePendingDeductSweep(100);
      setNotice(
        `批量追缴完成：处理 ${res.processed_count ?? 0} 笔，累计追回 ${formatMoneyCell(res.total_collected_amount)}（失败 ${res.failed_count ?? 0} 笔）。`,
      );
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : '批量追缴待补扣欠款失败');
    } finally {
      setBusyKey('');
    }
  };

  const handleInlineUnfreeze = async (row: FreezeRecordInfo) => {
    setBusyKey(`fz:${row.freeze_no}`);
    setError('');
    setNotice('');
    try {
      const res = await adminApi.operateFinanceManualFreeze({
        idempotency_key: `UNFREEZE:${row.freeze_no}:${Date.now()}`,
        account_id: row.account_id,
        action: 2,
        amount: row.remain_amount,
        freeze_no: row.freeze_no,
        reason: '台账行内快捷解冻',
      });
      setNotice(`人工冻结单 ${row.freeze_no} 已解冻（凭证：${res.journal_no ?? '已记账'}）`);
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : '行内解冻失败');
    } finally {
      setBusyKey('');
    }
  };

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
              <option value={5}>5 - 提现冻结</option>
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

          {/* 语义化状态下拉（按当前子台账动态切换枚举，取代原始数字输入框） */}
          <Select
            value={status}
            onChange={(e) => {
              setStatus(Number(e.target.value) || 0);
              setPage(1);
            }}
          >
            <option value={0}>全部状态</option>
            {Object.entries(
              subTab === 'freezes'
                ? FREEZE_STATUS_META
                : subTab === 'pending-items'
                  ? PENDING_ITEM_STATUS_META
                  : subTab === 'reserves'
                    ? RESERVE_STATUS_META
                    : subTab === 'advances'
                      ? ADVANCE_STATUS_META
                      : PENDING_DEDUCT_STATUS_META,
            ).map(([k, meta]) => (
              <option key={k} value={k}>
                {k} - {meta.label}
              </option>
            ))}
          </Select>

          <div className="flex items-center gap-2">
            <Input
              value={bizNo}
              onChange={(e) => {
                setBizNo(e.target.value);
                setPage(1);
              }}
              placeholder="关联业务单号"
            />
            {subTab === 'pending-deducts' && (
              <Button
                type="button"
                size="sm"
                disabled={busyKey === 'sweep'}
                onClick={() => void handleSweepPendingDeducts()}
                title="自动扫描有可用余额商户并批量追缴待补扣欠款"
              >
                <Zap className="h-3.5 w-3.5" />
                批量追缴
              </Button>
            )}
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

      {notice && <Alert tone="green">{notice}</Alert>}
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
                  <th className="py-2.5 px-3.5 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {freezes.length === 0 ? (
                  <tr>
                    <td colSpan={8} className="py-12 text-center text-slate-400">
                      {loading ? '加载中...' : '暂无冻结记录'}
                    </td>
                  </tr>
                ) : (
                  freezes.map((row) => {
                    const ft = FREEZE_TYPE_META[row.freeze_type];
                    const st = FREEZE_STATUS_META[row.status];
                    const ot = OWNER_TYPE_META[row.owner_type];
                    const canManualUnfreeze =
                      row.freeze_type === 4 && (row.status === 1 || row.status === 2) && Number(row.remain_amount) > 0;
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
                        <td className="py-2.5 px-3.5 text-right">
                          {canManualUnfreeze ? (
                            <Button
                              type="button"
                              size="sm"
                              variant="secondary"
                              disabled={busyKey === `fz:${row.freeze_no}`}
                              onClick={() => void handleInlineUnfreeze(row)}
                            >
                              <Unlock className="h-3 w-3" />
                              解冻
                            </Button>
                          ) : (
                            <span className="text-apple-ink-muted-48">—</span>
                          )}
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
                  <th className="py-2.5 px-3.5 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {pendingItems.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="py-12 text-center text-slate-400">
                      {loading ? '加载中...' : '暂无待结算批次'}
                    </td>
                  </tr>
                ) : (
                  pendingItems.map((row) => {
                    const st = PENDING_ITEM_STATUS_META[row.status];
                    const busy = busyKey === `pi:${row.item_no}`;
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
                        <td className="py-2.5 px-3.5 text-right">
                          {row.status === 1 || row.status === 4 ? (
                            <div className="inline-flex items-center gap-1.5">
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={busy}
                                onClick={() => void handleOperatePendingItem(row.item_no, 'release_now')}
                              >
                                <Zap className="h-3 w-3" />
                                立即结算
                              </Button>
                              {row.status === 1 ? (
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="ghost"
                                  disabled={busy}
                                  onClick={() => void handleOperatePendingItem(row.item_no, 'pause')}
                                >
                                  <Pause className="h-3 w-3" />
                                  暂停
                                </Button>
                              ) : (
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="ghost"
                                  disabled={busy}
                                  onClick={() => void handleOperatePendingItem(row.item_no, 'resume')}
                                >
                                  <Play className="h-3 w-3" />
                                  恢复
                                </Button>
                              )}
                            </div>
                          ) : (
                            <span className="text-apple-ink-muted-48">—</span>
                          )}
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
                  <th className="py-2.5 px-3.5 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {reserves.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="py-12 text-center text-slate-400">
                      {loading ? '加载中...' : '暂无保证金台账'}
                    </td>
                  </tr>
                ) : (
                  reserves.map((row) => {
                    const rt = RESERVE_TYPE_META[row.reserve_type];
                    const st = RESERVE_STATUS_META[row.status];
                    const canOperateRolling =
                      row.reserve_type === 1 && (row.status === 1 || row.status === 2 || row.status === 5) && Number(row.remain_amount) > 0;
                    const busy = busyKey === `rs:${row.reserve_no}`;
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
                        <td className="py-2.5 px-3.5 text-right">
                          {canOperateRolling ? (
                            <div className="inline-flex items-center gap-1.5">
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={busy}
                                onClick={() => void handleOperateReserve(row.reserve_no, 'release_now')}
                              >
                                <Zap className="h-3 w-3" />
                                立即释放
                              </Button>
                              {row.status === 5 ? (
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="ghost"
                                  disabled={busy}
                                  onClick={() => void handleOperateReserve(row.reserve_no, 'resume')}
                                >
                                  <Play className="h-3 w-3" />
                                  恢复
                                </Button>
                              ) : (
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="ghost"
                                  disabled={busy}
                                  onClick={() => void handleOperateReserve(row.reserve_no, 'pause')}
                                >
                                  <Pause className="h-3 w-3" />
                                  暂停
                                </Button>
                              )}
                            </div>
                          ) : (
                            <span className="text-apple-ink-muted-48">—</span>
                          )}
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
                  <th className="py-2.5 px-3.5 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {pendingDeducts.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="py-12 text-center text-slate-400">
                      {loading ? '加载中...' : '暂无待补扣记录'}
                    </td>
                  </tr>
                ) : (
                  pendingDeducts.map((row) => {
                    const st = PENDING_DEDUCT_STATUS_META[row.status];
                    const busy = busyKey === `pd:${row.deduct_no}`;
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
                        <td className="py-2.5 px-3.5 text-right">
                          {row.status === 1 || row.status === 3 ? (
                            <div className="inline-flex items-center gap-1.5">
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={busy}
                                onClick={() => void handleOperatePendingDeduct(row.deduct_no, 'collect_now')}
                              >
                                <Zap className="h-3 w-3" />
                                追缴
                              </Button>
                              <Button
                                type="button"
                                size="sm"
                                variant="ghost"
                                disabled={busy}
                                onClick={() => void handleOperatePendingDeduct(row.deduct_no, 'write_off')}
                              >
                                核销
                              </Button>
                            </div>
                          ) : (
                            <span className="text-apple-ink-muted-48">—</span>
                          )}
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
