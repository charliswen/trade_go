import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  Plus,
  RefreshCw,
  RotateCcw,
  Trash2,
  Wrench,
} from 'lucide-react';
import {
  adminApi,
  type AdminProfile,
  type CreateReconcileDiffInput,
  type ReconcileBatchInfo,
  type ReconcileDiffInfo,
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
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  FINANCE_PERMS,
  RECONCILE_BATCH_STATUS_META,
  RECONCILE_DIFF_TYPE_META,
  RECONCILE_HANDLE_STATUS_META,
  formatMoneyCell,
  hasAdminPermission,
} from './constants';

type ReconcileSubTab = 'batches' | 'diffs';

export function ReconcilePanel({
  profile,
  currencies,
}: {
  profile: AdminProfile | null;
  currencies: string[];
}) {
  const canHandle = hasAdminPermission(profile, FINANCE_PERMS.RECONCILE_HANDLE);
  const [subTab, setSubTab] = useState<ReconcileSubTab>('batches');

  // --- 对账批次查询 ---
  const [bChannel, setBChannel] = useState('');
  const [bDate, setBDate] = useState('');
  const [bBizType, setBBizType] = useState('');
  const [bStatus, setBStatus] = useState(0);
  const [bBatchNo, setBBatchNo] = useState('');
  const [bPage, setBPage] = useState(1);
  const [bPageSize, setBPageSize] = useState(20);
  const [batches, setBatches] = useState<ReconcileBatchInfo[]>([]);
  const [bTotal, setBTotal] = useState(0);
  const [bLoading, setBLoading] = useState(false);
  const [bError, setBError] = useState('');

  // --- 差错明细查询 ---
  const [dBatchNo, setDBatchNo] = useState('');
  const [dChannel, setDChannel] = useState('');
  const [dDiffType, setDDiffType] = useState(0);
  const [dHandleStatus, setDHandleStatus] = useState(0);
  const [dOrderNo, setDOrderNo] = useState('');
  const [dPage, setDPage] = useState(1);
  const [dPageSize, setDPageSize] = useState(20);
  const [diffs, setDiffs] = useState<ReconcileDiffInfo[]>([]);
  const [dTotal, setDTotal] = useState(0);
  const [dLoading, setDLoading] = useState(false);
  const [dError, setDError] = useState('');

  // --- 新建对账批次 ---
  const [createOpen, setCreateOpen] = useState(false);
  const [cChannel, setCChannel] = useState('');
  const [cDate, setCDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [cBizType, setCBizType] = useState('PAYIN');
  const [cCurrency, setCCurrency] = useState(currencies[0] || 'BRL');
  const [cLocalCount, setCLocalCount] = useState('0');
  const [cLocalAmount, setCLocalAmount] = useState('0');
  const [cChannelCount, setCChannelCount] = useState('0');
  const [cChannelAmount, setCChannelAmount] = useState('0');
  const [cChannelFee, setCChannelFee] = useState('0');
  const [cBillKey, setCBillKey] = useState('');
  const [cDiffs, setCDiffs] = useState<CreateReconcileDiffInput[]>([]);
  const [creating, setCreating] = useState(false);
  const [createErr, setCreateErr] = useState('');

  // --- 处置差错 ---
  const [handleTarget, setHandleTarget] = useState<ReconcileDiffInfo | null>(null);
  const [hStatus, setHStatus] = useState<number>(3);
  const [hAdjustNo, setHAdjustNo] = useState('');
  const [hRemark, setHRemark] = useState('');
  const [handling, setHandling] = useState(false);
  const [handleErr, setHandleErr] = useState('');

  const loadBatches = useCallback(async () => {
    setBLoading(true);
    setBError('');
    try {
      const res = await adminApi.listFinanceReconcileBatches({
        page: bPage,
        page_size: bPageSize,
        channel_code: bChannel.trim() || undefined,
        reconcile_date: bDate || undefined,
        biz_type: bBizType || undefined,
        status: bStatus || undefined,
        batch_no: bBatchNo.trim() || undefined,
      });
      setBatches(res.items ?? []);
      setBTotal(res.total ?? 0);
    } catch (err) {
      setBError(err instanceof Error ? err.message : '加载对账批次失败');
    } finally {
      setBLoading(false);
    }
  }, [bPage, bPageSize, bChannel, bDate, bBizType, bStatus, bBatchNo]);

  const loadDiffs = useCallback(async () => {
    setDLoading(true);
    setDError('');
    try {
      const res = await adminApi.listFinanceReconcileDiffs({
        page: dPage,
        page_size: dPageSize,
        batch_no: dBatchNo.trim() || undefined,
        channel_code: dChannel.trim() || undefined,
        diff_type: dDiffType || undefined,
        handle_status: dHandleStatus || undefined,
        order_no: dOrderNo.trim() || undefined,
      });
      setDiffs(res.items ?? []);
      setDTotal(res.total ?? 0);
    } catch (err) {
      setDError(err instanceof Error ? err.message : '加载对账差错失败');
    } finally {
      setDLoading(false);
    }
  }, [dPage, dPageSize, dBatchNo, dChannel, dDiffType, dHandleStatus, dOrderNo]);

  useEffect(() => {
    if (subTab === 'batches') void loadBatches();
    else void loadDiffs();
  }, [subTab, loadBatches, loadDiffs]);

  const handleCreateBatch = async (e: React.FormEvent) => {
    e.preventDefault();
    setCreateErr('');
    if (!cChannel.trim() || !cDate.trim()) {
      setCreateErr('请填写通道编码与对账日期');
      return;
    }
    setCreating(true);
    try {
      await adminApi.createFinanceReconcileBatch({
        channel_code: cChannel.trim(),
        reconcile_date: cDate.trim(),
        biz_type: cBizType,
        currency: cCurrency,
        local_count: Math.max(0, Number(cLocalCount) || 0),
        local_amount: cLocalAmount.trim() || '0',
        channel_count: Math.max(0, Number(cChannelCount) || 0),
        channel_amount: cChannelAmount.trim() || '0',
        channel_fee_amount: cChannelFee.trim() || '0',
        bill_file_key: cBillKey.trim() || undefined,
        diffs: cDiffs,
      });
      setCreateOpen(false);
      setBPage(1);
      await loadBatches();
    } catch (err) {
      setCreateErr(err instanceof Error ? err.message : '创建对账批次失败');
    } finally {
      setCreating(false);
    }
  };

  const handleSubmitDiff = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!handleTarget) return;
    setHandling(true);
    setHandleErr('');
    try {
      await adminApi.handleFinanceReconcileDiff(handleTarget.diff_no, {
        handle_status: hStatus,
        adjust_no: hAdjustNo.trim() || undefined,
        remark: hRemark.trim() || undefined,
      });
      setHandleTarget(null);
      await loadDiffs();
    } catch (err) {
      setHandleErr(err instanceof Error ? err.message : '差错处置失败');
    } finally {
      setHandling(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="inline-flex rounded-xl border border-slate-200 bg-slate-50 p-1 gap-1">
          <button
            type="button"
            onClick={() => setSubTab('batches')}
            className={cn(
              'rounded-lg px-3.5 py-1.5 text-xs font-medium transition-all cursor-pointer',
              subTab === 'batches'
                ? 'bg-white text-slate-900 shadow-xs border border-slate-200/80'
                : 'text-slate-600 hover:text-slate-900',
            )}
          >
            日终三方对账批次
          </button>
          <button
            type="button"
            onClick={() => setSubTab('diffs')}
            className={cn(
              'rounded-lg px-3.5 py-1.5 text-xs font-medium transition-all cursor-pointer',
              subTab === 'diffs'
                ? 'bg-white text-slate-900 shadow-xs border border-slate-200/80'
                : 'text-slate-600 hover:text-slate-900',
            )}
          >
            对账差错明细与处置
          </button>
        </div>

        {canHandle && (
          <Button
            type="button"
            size="sm"
            onClick={() => {
              setCChannel('');
              setCDate(new Date().toISOString().slice(0, 10));
              setCBizType('PAYIN');
              setCCurrency(currencies[0] || 'BRL');
              setCLocalCount('0');
              setCLocalAmount('0');
              setCChannelCount('0');
              setCChannelAmount('0');
              setCChannelFee('0');
              setCBillKey('');
              setCDiffs([]);
              setCreateErr('');
              setCreateOpen(true);
            }}
          >
            <Plus className="h-3.5 w-3.5" />
            录入对账批次
          </Button>
        )}
      </div>

      {subTab === 'batches' && (
        <div className="space-y-4">
          <Card className="p-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
              <Input
                value={bChannel}
                onChange={(e) => {
                  setBChannel(e.target.value);
                  setBPage(1);
                }}
                placeholder="上游通道编码"
              />
              <Input
                type="date"
                value={bDate}
                onChange={(e) => {
                  setBDate(e.target.value);
                  setBPage(1);
                }}
              />
              <Select
                value={bBizType}
                onChange={(e) => {
                  setBBizType(e.target.value);
                  setBPage(1);
                }}
              >
                <option value="">全部业务类型</option>
                <option value="PAYIN">PAYIN</option>
                <option value="PAYOUT">PAYOUT</option>
                <option value="REFUND">REFUND</option>
                <option value="DISPUTE">DISPUTE</option>
              </Select>
              <Select
                value={bStatus}
                onChange={(e) => {
                  setBStatus(Number(e.target.value));
                  setBPage(1);
                }}
              >
                <option value={0}>全部状态</option>
                <option value={2}>2 - 平账</option>
                <option value={3}>3 - 有差异</option>
                <option value={4}>4 - 差异已处理</option>
                <option value={5}>5 - 执行失败</option>
              </Select>
              <Input
                value={bBatchNo}
                onChange={(e) => {
                  setBBatchNo(e.target.value);
                  setBPage(1);
                }}
                placeholder="批次号"
              />
              <div className="flex items-center justify-end gap-2">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setBChannel('');
                    setBDate('');
                    setBBizType('');
                    setBStatus(0);
                    setBBatchNo('');
                    setBPage(1);
                  }}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => void loadBatches()}
                  disabled={bLoading}
                >
                  <RefreshCw className={cn('h-3.5 w-3.5', bLoading && 'animate-spin')} />
                </Button>
              </div>
            </div>
          </Card>

          {bError && <Alert tone="red">{bError}</Alert>}

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                    <th className="py-3 px-3.5 font-medium">批次号 / 账期</th>
                    <th className="py-3 px-3.5 font-medium">通道 / 业务 / 币种</th>
                    <th className="py-3 px-3.5 font-medium text-right">本地成功笔数与金额</th>
                    <th className="py-3 px-3.5 font-medium text-right">通道账单笔数与金额</th>
                    <th className="py-3 px-3.5 font-medium text-right">差异笔数</th>
                    <th className="py-3 px-3.5 font-medium">状态</th>
                    <th className="py-3 px-3.5 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {batches.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-12 text-center text-slate-400">
                        {bLoading ? '加载中...' : '暂无对账批次记录'}
                      </td>
                    </tr>
                  ) : (
                    batches.map((row) => {
                      const st = RECONCILE_BATCH_STATUS_META[row.status];
                      return (
                        <tr key={row.id} className="hover:bg-slate-50/70">
                          <td className="py-3 px-3.5 font-mono">
                            <div className="font-semibold text-slate-900">{row.batch_no}</div>
                            <div className="text-[11px] text-slate-500">{row.reconcile_date}</div>
                          </td>
                          <td className="py-3 px-3.5 font-mono">
                            <div className="font-medium text-slate-800">{row.channel_code}</div>
                            <div className="text-[11px] text-slate-500">
                              {row.biz_type} · {row.currency}
                            </div>
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono">
                            <div className="text-slate-900 font-medium">
                              {formatMoneyCell(row.local_amount)} {row.currency}
                            </div>
                            <div className="text-[11px] text-slate-400">{row.local_count} 笔</div>
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono">
                            <div className="text-slate-900 font-medium">
                              {formatMoneyCell(row.channel_amount)} {row.currency}
                            </div>
                            <div className="text-[11px] text-slate-400">
                              {row.channel_count} 笔 · 费 {formatMoneyCell(row.channel_fee_amount)}
                            </div>
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono font-semibold">
                            <span className={row.diff_count > 0 ? 'text-rose-700' : 'text-emerald-700'}>
                              {row.diff_count}
                            </span>
                          </td>
                          <td className="py-3 px-3.5">
                            <Badge tone={st?.tone ?? 'slate'} dot>
                              {st?.label ?? `状态${row.status}`}
                            </Badge>
                          </td>
                          <td className="py-3 px-3.5 text-right">
                            <Button
                              type="button"
                              size="sm"
                              variant="ghost"
                              onClick={() => {
                                setDBatchNo(row.batch_no);
                                setDPage(1);
                                setSubTab('diffs');
                              }}
                            >
                              查看差错
                            </Button>
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
            <PaginationBar
              total={bTotal}
              page={bPage}
              pageSize={bPageSize}
              loading={bLoading}
              unit="个对账批次"
              onPageChange={setBPage}
              onPageSizeChange={(nextSize) => {
                setBPageSize(nextSize);
                setBPage(1);
              }}
            />
          </Card>
        </div>
      )}

      {subTab === 'diffs' && (
        <div className="space-y-4">
          <Card className="p-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
              <Input
                value={dBatchNo}
                onChange={(e) => {
                  setDBatchNo(e.target.value);
                  setDPage(1);
                }}
                placeholder="对账批次号"
              />
              <Input
                value={dChannel}
                onChange={(e) => {
                  setDChannel(e.target.value);
                  setDPage(1);
                }}
                placeholder="通道编码"
              />
              <Select
                value={dDiffType}
                onChange={(e) => {
                  setDDiffType(Number(e.target.value));
                  setDPage(1);
                }}
              >
                <option value={0}>全部差异类型</option>
                {Object.entries(RECONCILE_DIFF_TYPE_META).map(([k, label]) => (
                  <option key={k} value={k}>
                    {k} - {label}
                  </option>
                ))}
              </Select>
              <Select
                value={dHandleStatus}
                onChange={(e) => {
                  setDHandleStatus(Number(e.target.value));
                  setDPage(1);
                }}
              >
                <option value={0}>全部处置状态</option>
                <option value={1}>1 - 待处理</option>
                <option value={2}>2 - 补单/调账中</option>
                <option value={3}>3 - 已平账</option>
                <option value={4}>4 - 挂账忽略</option>
              </Select>
              <Input
                value={dOrderNo}
                onChange={(e) => {
                  setDOrderNo(e.target.value);
                  setDPage(1);
                }}
                placeholder="平台业务单号"
              />
              <div className="flex items-center justify-end gap-2">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setDBatchNo('');
                    setDChannel('');
                    setDDiffType(0);
                    setDHandleStatus(0);
                    setDOrderNo('');
                    setDPage(1);
                  }}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => void loadDiffs()}
                  disabled={dLoading}
                >
                  <RefreshCw className={cn('h-3.5 w-3.5', dLoading && 'animate-spin')} />
                </Button>
              </div>
            </div>
          </Card>

          {dError && <Alert tone="red">{dError}</Alert>}

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                    <th className="py-3 px-3.5 font-medium">差错单号 / 批次</th>
                    <th className="py-3 px-3.5 font-medium">通道 / 账期 / 业务单号</th>
                    <th className="py-3 px-3.5 font-medium">差异类型</th>
                    <th className="py-3 px-3.5 font-medium text-right">本地金额 vs 通道金额</th>
                    <th className="py-3 px-3.5 font-medium">处置状态 / 关联调账</th>
                    <th className="py-3 px-3.5 font-medium">处置时间与备注</th>
                    <th className="py-3 px-3.5 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {diffs.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-12 text-center text-slate-400">
                        {dLoading ? '加载中...' : '暂无对账差错明细'}
                      </td>
                    </tr>
                  ) : (
                    diffs.map((row) => {
                      const st = RECONCILE_HANDLE_STATUS_META[row.handle_status];
                      return (
                        <tr key={row.id} className="hover:bg-slate-50/70">
                          <td className="py-3 px-3.5 font-mono">
                            <div className="font-semibold text-slate-900">{row.diff_no}</div>
                            <div className="text-[11px] text-slate-400">{row.batch_no}</div>
                          </td>
                          <td className="py-3 px-3.5 font-mono">
                            <div>
                              {row.channel_code} · {row.reconcile_date} ({row.biz_type})
                            </div>
                            <div className="text-[11px] text-slate-500">
                              平台: {row.order_no || '-'} / 渠道: {row.channel_order_no || '-'}
                            </div>
                          </td>
                          <td className="py-3 px-3.5">
                            {RECONCILE_DIFF_TYPE_META[row.diff_type] ?? `类型${row.diff_type}`}
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono">
                            <div>
                              {formatMoneyCell(row.local_amount)} vs {formatMoneyCell(row.channel_amount)}{' '}
                              {row.currency}
                            </div>
                            <div className="text-[11px] text-slate-400">
                              {row.local_status || '-'} / {row.channel_status || '-'}
                            </div>
                          </td>
                          <td className="py-3 px-3.5">
                            <Badge tone={st?.tone ?? 'slate'} dot>
                              {st?.label ?? `状态${row.handle_status}`}
                            </Badge>
                            {row.adjust_no && (
                              <div className="mt-1 font-mono text-[11px] text-slate-600">
                                调账: {row.adjust_no}
                              </div>
                            )}
                          </td>
                          <td className="py-3 px-3.5 max-w-[180px]">
                            <div className="text-slate-600 truncate" title={row.remark}>
                              {row.remark || '-'}
                            </div>
                            {row.handled_at && (
                              <div className="text-[11px] font-mono text-slate-400">
                                {formatDateTime(row.handled_at)}
                              </div>
                            )}
                          </td>
                          <td className="py-3 px-3.5 text-right">
                            {canHandle ? (
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                onClick={() => {
                                  setHandleTarget(row);
                                  setHStatus(row.handle_status === 1 ? 3 : row.handle_status);
                                  setHAdjustNo(row.adjust_no || '');
                                  setHRemark(row.remark || '');
                                  setHandleErr('');
                                }}
                              >
                                <Wrench className="h-3.5 w-3.5" />
                                处置
                              </Button>
                            ) : (
                              <span className="text-slate-400">-</span>
                            )}
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
            <PaginationBar
              total={dTotal}
              page={dPage}
              pageSize={dPageSize}
              loading={dLoading}
              unit="条对账差异"
              onPageChange={setDPage}
              onPageSizeChange={(nextSize) => {
                setDPageSize(nextSize);
                setDPage(1);
              }}
            />
          </Card>
        </div>
      )}

      {/* 创建对账批次弹窗 */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="录入日终三方对账批次"
        subtitle="核对本地与上游通道账单汇总及差异明细（差异数 >0 自动标为有差异）"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)} disabled={creating}>
              取消
            </Button>
            <Button type="submit" form="create-reconcile-form" disabled={creating}>
              {creating ? '保存中...' : '创建对账批次'}
            </Button>
          </>
        }
      >
        <form id="create-reconcile-form" onSubmit={(e) => void handleCreateBatch(e)} className="space-y-3.5">
          {createErr && <Alert tone="red">{createErr}</Alert>}
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div>
              <Label required>上游通道编码</Label>
              <Input
                value={cChannel}
                onChange={(e) => setCChannel(e.target.value)}
                placeholder="PAYBR / STRIPE"
              />
            </div>
            <div>
              <Label required>对账账期</Label>
              <Input type="date" value={cDate} onChange={(e) => setCDate(e.target.value)} />
            </div>
            <div>
              <Label required>业务类型</Label>
              <Select value={cBizType} onChange={(e) => setCBizType(e.target.value)}>
                <option value="PAYIN">PAYIN</option>
                <option value="PAYOUT">PAYOUT</option>
                <option value="REFUND">REFUND</option>
                <option value="DISPUTE">DISPUTE</option>
              </Select>
            </div>
            <div>
              <Label required>币种</Label>
              <Select value={cCurrency} onChange={(e) => setCCurrency(e.target.value)}>
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
            <div>
              <Label>本地笔数</Label>
              <Input
                type="number"
                min={0}
                value={cLocalCount}
                onChange={(e) => setCLocalCount(e.target.value)}
              />
            </div>
            <div>
              <Label>本地总额</Label>
              <Input value={cLocalAmount} onChange={(e) => setCLocalAmount(e.target.value)} />
            </div>
            <div>
              <Label>通道笔数</Label>
              <Input
                type="number"
                min={0}
                value={cChannelCount}
                onChange={(e) => setCChannelCount(e.target.value)}
              />
            </div>
            <div>
              <Label>通道总额</Label>
              <Input value={cChannelAmount} onChange={(e) => setCChannelAmount(e.target.value)} />
            </div>
            <div>
              <Label>通道手续费</Label>
              <Input value={cChannelFee} onChange={(e) => setCChannelFee(e.target.value)} />
            </div>
          </div>

          <div>
            <Label>账单文件对象 Key（选填）</Label>
            <Input
              value={cBillKey}
              onChange={(e) => setCBillKey(e.target.value)}
              placeholder="reconcile/2026-12-07/paybr.csv"
            />
          </div>

          <div className="space-y-2 pt-1">
            <div className="flex items-center justify-between">
              <Label className="mb-0">差错明细项（可选，共 {cDiffs.length} 条）</Label>
              <Button
                type="button"
                size="sm"
                variant="secondary"
                onClick={() =>
                  setCDiffs((prev) => [
                    ...prev,
                    { order_no: '', channel_order_no: '', diff_type: 1, local_amount: '0', channel_amount: '0' },
                  ])
                }
              >
                <Plus className="h-3.5 w-3.5" />
                添加一条差错
              </Button>
            </div>
            {cDiffs.map((d, idx) => (
              <div key={idx} className="grid grid-cols-12 gap-2 items-center rounded-lg border border-slate-200 p-2 bg-slate-50/60">
                <div className="col-span-3">
                  <Select
                    value={d.diff_type}
                    onChange={(e) =>
                      setCDiffs((prev) =>
                        prev.map((item, i) => (i === idx ? { ...item, diff_type: Number(e.target.value) } : item)),
                      )
                    }
                  >
                    {Object.entries(RECONCILE_DIFF_TYPE_META).map(([k, label]) => (
                      <option key={k} value={k}>
                        {k} - {label}
                      </option>
                    ))}
                  </Select>
                </div>
                <div className="col-span-3">
                  <Input
                    value={d.order_no || ''}
                    onChange={(e) =>
                      setCDiffs((prev) =>
                        prev.map((item, i) => (i === idx ? { ...item, order_no: e.target.value } : item)),
                      )
                    }
                    placeholder="平台单号"
                  />
                </div>
                <div className="col-span-2">
                  <Input
                    value={d.local_amount || ''}
                    onChange={(e) =>
                      setCDiffs((prev) =>
                        prev.map((item, i) => (i === idx ? { ...item, local_amount: e.target.value } : item)),
                      )
                    }
                    placeholder="本地额"
                  />
                </div>
                <div className="col-span-3">
                  <Input
                    value={d.channel_amount || ''}
                    onChange={(e) =>
                      setCDiffs((prev) =>
                        prev.map((item, i) => (i === idx ? { ...item, channel_amount: e.target.value } : item)),
                      )
                    }
                    placeholder="通道额"
                  />
                </div>
                <div className="col-span-1 text-right">
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    onClick={() => setCDiffs((prev) => prev.filter((_, i) => i !== idx))}
                  >
                    <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                  </Button>
                </div>
              </div>
            ))}
          </div>
        </form>
      </Modal>

      {/* 差错处置弹窗 */}
      <Modal
        open={handleTarget !== null}
        onClose={() => setHandleTarget(null)}
        title="对账差错闭环处置"
        subtitle={
          handleTarget
            ? `${handleTarget.diff_no} · ${handleTarget.channel_code} · 单号 ${handleTarget.order_no || handleTarget.channel_order_no || '-'}`
            : undefined
        }
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setHandleTarget(null)} disabled={handling}>
              取消
            </Button>
            <Button type="submit" form="handle-diff-form" disabled={handling}>
              {handling ? '保存中...' : '确认处置'}
            </Button>
          </>
        }
      >
        <form id="handle-diff-form" onSubmit={(e) => void handleSubmitDiff(e)} className="space-y-3.5">
          {handleErr && <Alert tone="red">{handleErr}</Alert>}
          <Alert tone="cyan">
            当所属批次内全部差错单均处置为「已平账」或「挂账忽略」时，对账批次状态将自动推进为「差异已处理」。
          </Alert>
          <div>
            <Label required>处置状态</Label>
            <Select value={hStatus} onChange={(e) => setHStatus(Number(e.target.value))}>
              <option value={2}>2 - 补单 / 人工调账中</option>
              <option value={3}>3 - 已平账（完结）</option>
              <option value={4}>4 - 挂账忽略（完结）</option>
            </Select>
          </div>
          <div>
            <Label>关联人工调账单号 (adjust_no)</Label>
            <Input
              value={hAdjustNo}
              onChange={(e) => setHAdjustNo(e.target.value)}
              placeholder="AD..."
            />
          </div>
          <div>
            <Label>处置说明备注</Label>
            <Textarea
              rows={2}
              value={hRemark}
              onChange={(e) => setHRemark(e.target.value)}
              placeholder="说明补单核对或差错平账依据..."
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
