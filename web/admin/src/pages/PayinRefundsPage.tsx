import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  Clock,
  Download,
  History,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldAlert,
  Upload,
} from 'lucide-react';
import { adminApi, type MerchantInfo } from '@/lib/api';
import { tradeApi, type PayinOrderInfo, type PayinRefundInfo } from '@/lib/tradeApi';
import {
  DEDUCT_STATUS_MAP,
  exportRowsToCsv,
  formatMoney,
  formatUtcTime,
  getStatusMeta,
  REFUND_REASON_LABELS,
  REFUND_REASON_OPTIONS,
  REFUND_STATUS_MAP,
} from '@/components/trades/tradeMeta';
import {
  BatchImportModal,
  type PreviewValidationResult,
} from '@/components/trades/BatchImportModal';
import { CaseTimelineDrawer } from '@/components/trades/CaseTimelineDrawer';
import {
  Alert,
  Badge,
  Button,
  Card,
  Drawer,
  Input,
  Label,
  PageHeader,
  PaginationBar,
  Select,
  StatCard,
  Textarea,
} from '@/components/ui';

const REFUND_CSV_TEMPLATE = `order_no,refund_amount,reason_type,reason_detail,merchant_refund_no,idempotent_key
PI261211000001,100.00,3,消费者协商部分退款,MREF-001,
PI261211000002,50.00,2,消费者拒付风险止损退款,MREF-002,`;

export function PayinRefundsPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [items, setItems] = useState<PayinRefundInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  const [notice, setNotice] = useState<{ tone: 'green' | 'red' | 'amber'; text: string } | null>(null);

  // 基础字典与可退款订单列表
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);
  const [refundableOrders, setRefundableOrders] = useState<PayinOrderInfo[]>([]);

  // 紧凑筛选条件
  const [keyword, setKeyword] = useState('');
  const [merchantIdFilter, setMerchantIdFilter] = useState('');
  const [reasonFilter, setReasonFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [abnormalOnly, setAbnormalOnly] = useState(false);

  // 发起退款右侧抽屉（对齐 payin-refunds.html）
  const [createOpen, setCreateOpen] = useState(false);
  const [manualOrderMode, setManualOrderMode] = useState(false);
  const [formOrderNo, setFormOrderNo] = useState('');
  const [formAmount, setFormAmount] = useState('');
  const [formReasonType, setFormReasonType] = useState('3');
  const [formReasonDetail, setFormReasonDetail] = useState('');
  const [formMerchantRefundNo, setFormMerchantRefundNo] = useState('');
  const [creating, setCreating] = useState(false);

  // 批量导入与时间轴
  const [importOpen, setImportOpen] = useState(false);
  const [syncingRefundNo, setSyncingRefundNo] = useState('');
  const [timelineTarget, setTimelineTarget] = useState<{ caseNo: string; orderNo?: string } | null>(
    null,
  );

  const [pageSize, setPageSize] = useState(20);

  useEffect(() => {
    void (async () => {
      try {
        const [mRes, oRes] = await Promise.all([
          adminApi.listMerchants({ page: 1, page_size: 200 }),
          tradeApi.listPayinOrders({ page: 1, page_size: 100, status: 4 }),
        ]);
        setMerchants(mRes.items ?? []);
        setRefundableOrders(oRes.items ?? []);
      } catch {
        // 辅助列表不阻塞主表
      }
    })();
  }, []);

  // 支持从代收订单详情抽屉通过 ?create_order=PI... 直达发起退款抽屉
  useEffect(() => {
    const prefillOrder = searchParams.get('create_order');
    if (prefillOrder) {
      setFormOrderNo(prefillOrder);
      setCreateOpen(true);
      const next = new URLSearchParams(searchParams);
      next.delete('create_order');
      setSearchParams(next, { replace: true });
    }
  }, [searchParams, setSearchParams]);

  const merchantMap = useMemo(() => {
    const map = new Map<number, MerchantInfo>();
    for (const m of merchants) {
      if (m.id) map.set(m.id, m);
    }
    return map;
  }, [merchants]);

  const loadList = useCallback(async () => {
    setLoading(true);
    try {
      const kw = keyword.trim();
      const res = await tradeApi.listPayinRefunds({
        page,
        page_size: pageSize,
        refund_no: kw.startsWith('RF') ? kw : undefined,
        order_no: kw && !kw.startsWith('RF') ? kw : undefined,
        merchant_id: merchantIdFilter ? Number(merchantIdFilter) : undefined,
        status: statusFilter ? Number(statusFilter) : undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载退款列表失败' });
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, keyword, merchantIdFilter, statusFilter]);

  useEffect(() => {
    void loadList();
  }, [loadList]);

  const handleSyncRefund = async (refund: PayinRefundInfo) => {
    setSyncingRefundNo(refund.refund_no);
    setNotice(null);
    try {
      const res = await tradeApi.syncPayinRefund(refund.refund_no);
      setNotice({
        tone: 'green',
        text: res.transitioned
          ? `退款单 ${refund.refund_no} 上游查单成功，终态已更新`
          : `退款单 ${refund.refund_no} 上游查单完成，当前状态暂无变化`,
      });
      await loadList();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '退款上游查单失败' });
    } finally {
      setSyncingRefundNo('');
    }
  };

  const visibleItems = useMemo(() => {
    return items.filter((r) => {
      if (reasonFilter && String(r.reason_code ?? '') !== reasonFilter) return false;
      if (abnormalOnly && r.status !== 4 && r.deduct_status !== 4 && r.deduct_status !== 5) {
        return false;
      }
      return true;
    });
  }, [items, reasonFilter, abnormalOnly]);

  const kpiStats = useMemo(() => {
    const processing = items.filter((i) => i.status === 1 || i.status === 2).length;
    const succeeded = items.filter((i) => i.status === 3).length;
    const abnormal = items.filter(
      (i) => i.status === 4 || i.deduct_status === 4 || i.deduct_status === 5,
    ).length;
    return { processing, succeeded, abnormal };
  }, [items]);

  // 选中原单的实时可退额与超退校验（对齐 payin-refunds.html 抽屉预览卡片）
  const selectedOrder = useMemo(
    () => refundableOrders.find((o) => o.order_no === formOrderNo.trim()),
    [refundableOrders, formOrderNo],
  );

  const maxRefundable = useMemo(() => {
    if (!selectedOrder) return null;
    const totalAmt = Number(selectedOrder.actual_paid_amount || selectedOrder.amount || 0);
    const refunded = Number(selectedOrder.refunded_amount || 0);
    const rem = totalAmt - refunded;
    return Number.isFinite(rem) ? Math.max(0, rem) : null;
  }, [selectedOrder]);

  const parsedRefundInput = Number(formAmount);
  const isOverRefund =
    maxRefundable !== null &&
    formAmount.trim() !== '' &&
    Number.isFinite(parsedRefundInput) &&
    parsedRefundInput > maxRefundable + 0.000001;

  const handleCreateRefund = async () => {
    if (!formOrderNo.trim() || !formAmount.trim() || isOverRefund) return;
    setCreating(true);
    setNotice(null);
    try {
      const idemKey = `ADMIN-RF-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
      const res = await tradeApi.createPayinRefund({
        idempotent_key: idemKey,
        order_no: formOrderNo.trim(),
        refund_amount: formAmount.trim(),
        reason_type: Number(formReasonType) || 3,
        reason_detail: formReasonDetail.trim() || undefined,
        merchant_refund_no: formMerchantRefundNo.trim() || undefined,
      });
      setNotice({
        tone: 'green',
        text: `退款单 ${res.refund_no || ''} 已发起（退款处理费：${res.refund_fee || '0.00'}）`,
      });
      setCreateOpen(false);
      setFormOrderNo('');
      setFormAmount('');
      setFormReasonDetail('');
      setFormMerchantRefundNo('');
      await loadList();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '发起退款失败' });
    } finally {
      setCreating(false);
    }
  };

  const validateImportRow = useCallback((row: Record<string, string>): PreviewValidationResult => {
    const orderNo = row.order_no || '';
    const amount = row.refund_amount || '';
    const amtNum = Number(amount);
    const ok = Boolean(orderNo) && Number.isFinite(amtNum) && amtNum > 0;
    return {
      keyLabel: orderNo || '缺失 order_no',
      amountLabel: amount || '—',
      summary: row.reason_detail || REFUND_REASON_LABELS[Number(row.reason_type || 3)] || '商户协商退款',
      ok,
      reason: !orderNo ? '缺少原单号' : !ok ? '金额需 > 0' : undefined,
    };
  }, []);

  const handleExportCsv = () => {
    exportRowsToCsv(
      `payin_refunds_${new Date().toISOString().slice(0, 10)}.csv`,
      [
        '退款单号',
        '原代收单号',
        '商户ID',
        '通道',
        '币种',
        '退款本金',
        '退款处理费',
        '应扣总额',
        '退款原因',
        '退款状态',
        '扣款状态',
        '账务凭证',
        '创建时间',
      ],
      visibleItems.map((r) => [
        r.refund_no,
        r.order_no,
        r.merchant_id ?? '',
        r.channel_code || '',
        r.currency || '',
        r.refund_amount || '0',
        r.refund_fee || '0',
        r.merchant_deduct_amount || '0',
        REFUND_REASON_LABELS[r.reason_code ?? 0] || r.reason_detail || '',
        getStatusMeta(REFUND_STATUS_MAP, r.status).label,
        getStatusMeta(DEDUCT_STATUS_MAP, r.deduct_status).label,
        r.ledger_journal_no || r.pending_deduct_no || '',
        formatUtcTime(r.created_at),
      ]),
    );
  };

  return (
    <div className="space-y-5">
      <PageHeader
        title="退款管理"
        subtitle="管理代收全额/部分退款、退款处理费计费、余额不足待补扣队列与上游表格批量导入退款，全链路 CAS 原子防超退。"
        actions={
          <>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => navigate('/trades/payin')}
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              代收订单
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => navigate('/disputes/pre-disputes')}
            >
              <ShieldAlert className="h-3.5 w-3.5" />
              预拒付管理
            </Button>
            <Button type="button" size="sm" variant="secondary" onClick={() => void loadList()}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="h-3.5 w-3.5" />
              发起代收退款
            </Button>
          </>
        }
      />

      {notice && (
        <Alert tone={notice.tone}>
          <div className="flex items-center justify-between gap-2">
            <span>{notice.text}</span>
            <button
              type="button"
              onClick={() => setNotice(null)}
              className="text-xs underline opacity-80 hover:opacity-100 cursor-pointer shrink-0"
            >
              关闭
            </button>
          </div>
        </Alert>
      )}

      {/* 原型同款 4 宫格 KPI 卡片 */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <StatCard
          label="累计退款单"
          value={total}
          icon={<RotateCcw className="h-4 w-4 text-apple-primary" />}
          footer={
            <div className="flex items-center justify-between gap-2 text-apple-ink-muted-80">
              <span>CAS 原子校验防超退</span>
              <span className="text-apple-ink-muted-48">全额 + 部分</span>
            </div>
          }
        />
        <StatCard
          label="退款中 / 待处理（本页）"
          value={<span className="text-sky-700">{kpiStats.processing}</span>}
          icon={<Clock className="h-4 w-4 text-sky-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">等待上游异步回执</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setAbnormalOnly(false);
                  setStatusFilter('2');
                  setPage(1);
                }}
              >
                仅看退款中
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
        <StatCard
          label="退款成功（本页）"
          value={<span className="text-emerald-700">{kpiStats.succeeded}</span>}
          icon={<CheckCircle2 className="h-4 w-4 text-emerald-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">已完成本金与处理费记账</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setAbnormalOnly(false);
                  setStatusFilter('3');
                  setPage(1);
                }}
              >
                仅看成功
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
        <StatCard
          label="退款失败 / 待补扣"
          value={<span className={kpiStats.abnormal > 0 ? 'text-rose-700' : ''}>{kpiStats.abnormal}</span>}
          icon={<AlertTriangle className="h-4 w-4 text-rose-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">余额不足自动入待补扣</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setStatusFilter('');
                  setAbnormalOnly(true);
                }}
              >
                仅看异常
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
      </div>

      {/* 原型同款紧凑单行筛选栏（左侧筛选 + 右侧批量导入 & 导出 CSV） */}
      <Card className="p-4">
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex flex-wrap items-center gap-2.5 flex-1">
            <div className="relative flex-1 min-w-52 max-w-xs">
              <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
              <Input
                className="pl-8"
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    setPage(1);
                    void loadList();
                  }
                }}
                placeholder="搜索退款单号 (RF...) / 原代收单号"
              />
            </div>

            <div className="w-44">
              <Select
                value={merchantIdFilter}
                onChange={(e) => {
                  setMerchantIdFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">商户：全部</option>
                {merchants.map((m) => (
                  <option key={m.id} value={String(m.id)}>
                    {m.merchant_no} · {m.merchant_name}
                  </option>
                ))}
              </Select>
            </div>

            <div className="w-44">
              <Select value={reasonFilter} onChange={(e) => setReasonFilter(e.target.value)}>
                <option value="">原因：全部</option>
                {REFUND_REASON_OPTIONS.map((opt) => (
                  <option key={opt.value} value={String(opt.value)}>
                    {opt.label}
                  </option>
                ))}
              </Select>
            </div>

            <div className="w-36">
              <Select
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setAbnormalOnly(false);
                  setPage(1);
                }}
              >
                <option value="">状态：全部</option>
                {Object.entries(REFUND_STATUS_MAP).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v.label}
                  </option>
                ))}
              </Select>
            </div>

            <Button
              type="button"
              size="sm"
              onClick={() => {
                setPage(1);
                void loadList();
              }}
            >
              查询
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => {
                setKeyword('');
                setMerchantIdFilter('');
                setReasonFilter('');
                setStatusFilter('');
                setAbnormalOnly(false);
                setPage(1);
              }}
            >
              重置
            </Button>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" size="sm" variant="secondary" onClick={() => setImportOpen(true)}>
              <Upload className="h-3.5 w-3.5" />
              批量导入退款
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              disabled={visibleItems.length === 0}
              onClick={handleExportCsv}
            >
              <Download className="h-3.5 w-3.5" />
              导出 CSV
            </Button>
          </div>
        </div>
      </Card>

      {/* 原型同款 6 列退款台账 */}
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
              <tr>
                <th className="px-4 py-3 font-semibold">退款单号 / 原代收单号</th>
                <th className="px-4 py-3 font-semibold">商户与通道</th>
                <th className="px-4 py-3 font-semibold text-right">退款本金 + 处理费 = 应扣总额</th>
                <th className="px-4 py-3 font-semibold">退款原因与发起来源</th>
                <th className="px-4 py-3 font-semibold">退款状态 / 商户扣款状态</th>
                <th className="px-4 py-3 font-semibold text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {loading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    正在加载退款记录…
                  </td>
                </tr>
              ) : visibleItems.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    暂无符合条件的退款记录
                  </td>
                </tr>
              ) : (
                visibleItems.map((r) => {
                  const st = getStatusMeta(REFUND_STATUS_MAP, r.status);
                  const dt = getStatusMeta(DEDUCT_STATUS_MAP, r.deduct_status);
                  const merchant = r.merchant_id ? merchantMap.get(r.merchant_id) : undefined;
                  return (
                    <tr
                      key={r.refund_no}
                      onClick={() => setTimelineTarget({ caseNo: r.refund_no, orderNo: r.order_no })}
                      className="hover:bg-apple-surface-pearl/70 transition-colors cursor-pointer"
                    >
                      <td className="px-4 py-3 align-top font-mono">
                        <div className="font-semibold text-apple-ink">{r.refund_no}</div>
                        <div className="text-apple-ink-muted-80 mt-0.5">原单：{r.order_no}</div>
                        {r.channel_refund_no && (
                          <div className="text-apple-ink-muted-48">上游：{r.channel_refund_no}</div>
                        )}
                      </td>
                      <td className="px-4 py-3 align-top">
                        <div className="font-medium text-apple-ink">
                          {merchant
                            ? `${merchant.merchant_no} · ${merchant.merchant_name}`
                            : `商户 #${r.merchant_id ?? '—'}`}
                        </div>
                        <div className="font-mono text-apple-ink-muted-80 mt-0.5">
                          通道：{r.channel_code || '—'}
                        </div>
                        <div className="font-mono text-apple-ink-muted-48">
                          {formatUtcTime(r.created_at)}
                        </div>
                      </td>
                      <td className="px-4 py-3 align-top text-right font-mono tabular-nums">
                        <div className="font-semibold text-apple-ink">
                          {formatMoney(r.refund_amount, r.currency)}
                        </div>
                        <div className="text-apple-ink-muted-48 mt-0.5">
                          + 费 {formatMoney(r.refund_fee)} = 应扣{' '}
                          <strong className="text-apple-ink">
                            {formatMoney(r.merchant_deduct_amount || r.refund_amount)}
                          </strong>
                        </div>
                        {r.order_amount && (
                          <div className="text-apple-ink-muted-48">
                            原单 {formatMoney(r.order_amount, r.currency)}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3 align-top max-w-xs">
                        <Badge tone={r.reason_code === 4 ? 'indigo' : 'slate'}>
                          {REFUND_REASON_LABELS[r.reason_code ?? 0] ?? `原因 #${r.reason_code ?? 0}`}
                        </Badge>
                        {r.source_pre_dispute_no && (
                          <div className="mt-1 font-mono text-apple-primary">
                            关联预拒付：{r.source_pre_dispute_no}
                          </div>
                        )}
                        {r.reason_detail && (
                          <div className="mt-1 text-apple-ink-muted-80 break-all">{r.reason_detail}</div>
                        )}
                        {r.fail_reason && (
                          <div className="mt-1 text-rose-700 break-all">失败：{r.fail_reason}</div>
                        )}
                      </td>
                      <td className="px-4 py-3 align-top">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <Badge tone={st.tone}>{st.label}</Badge>
                          <Badge tone={dt.tone}>{dt.label}</Badge>
                        </div>
                        {r.ledger_journal_no && (
                          <div className="mt-1 font-mono text-apple-ink-muted-48">
                            凭证：{r.ledger_journal_no}
                          </div>
                        )}
                        {r.pending_deduct_no && (
                          <div className="mt-1 font-mono text-amber-700">
                            待补扣：{r.pending_deduct_no}
                          </div>
                        )}
                      </td>
                      <td
                        className="px-4 py-3 align-top text-right"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <div className="inline-flex items-center gap-1.5">
                          {(r.status === 1 || r.status === 2) && (
                            <Button
                              type="button"
                              size="sm"
                              variant="secondary"
                              disabled={syncingRefundNo === r.refund_no}
                              onClick={() => void handleSyncRefund(r)}
                            >
                              <RefreshCw
                                className={`h-3.5 w-3.5 ${syncingRefundNo === r.refund_no ? 'animate-spin' : ''}`}
                              />
                              查单
                            </Button>
                          )}
                          <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            onClick={() =>
                              setTimelineTarget({ caseNo: r.refund_no, orderNo: r.order_no })
                            }
                          >
                            <History className="h-3.5 w-3.5" />
                            时间轴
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
        <div className="px-4 py-3 border-t border-apple-divider-soft">
          <PaginationBar
            page={page}
            pageSize={pageSize}
            total={total}
            onPageChange={setPage}
            onPageSizeChange={(next) => {
              setPageSize(next);
              setPage(1);
            }}
          />
        </div>
      </Card>

      {/* 原型同款：发起代收退款右侧抽屉（含可退原单下拉、余额预览卡片与实时防超退提示） */}
      <Drawer
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="发起代收退款"
        subtitle="支持全额或多次部分退款；提交后由后端 CAS 原子递增已退额并按规则计收退款处理费"
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={creating || !formOrderNo.trim() || !formAmount.trim() || isOverRefund}
              onClick={() => void handleCreateRefund()}
            >
              {creating ? '提交退款中…' : '确认发起退款'}
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <div>
            <div className="flex items-center justify-between mb-1.5">
              <Label htmlFor="rf-order-select">选择或输入原代收订单 *</Label>
              <button
                type="button"
                className="text-xs font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => setManualOrderMode((v) => !v)}
              >
                {manualOrderMode ? '从成功订单下拉选择' : '手工输入订单号'}
              </button>
            </div>
            {manualOrderMode || refundableOrders.length === 0 ? (
              <Input
                id="rf-order-select"
                className="font-mono"
                value={formOrderNo}
                onChange={(e) => setFormOrderNo(e.target.value)}
                placeholder="输入原代收单号（如 PI261211000001）"
              />
            ) : (
              <Select
                id="rf-order-select"
                value={formOrderNo}
                onChange={(e) => {
                  setFormOrderNo(e.target.value);
                  const found = refundableOrders.find((o) => o.order_no === e.target.value);
                  if (found) {
                    const rem = Math.max(
                      0,
                      Number(found.actual_paid_amount || found.amount || 0) -
                        Number(found.refunded_amount || 0),
                    );
                    setFormAmount(rem.toFixed(2));
                  }
                }}
              >
                <option value="">请选择可退款的成功代收订单…</option>
                {refundableOrders.map((o) => {
                  const rem = Math.max(
                    0,
                    Number(o.actual_paid_amount || o.amount || 0) - Number(o.refunded_amount || 0),
                  );
                  return (
                    <option key={o.order_no} value={o.order_no}>
                      {o.order_no} · {o.merchant_no || `#${o.merchant_id}`} · 可退{' '}
                      {formatMoney(rem, o.currency)}
                    </option>
                  );
                })}
              </Select>
            )}
          </div>

          {/* 蓝色原单实时预览盒（对齐 payin-refunds.html） */}
          {selectedOrder && (
            <div className="rounded-apple-md border border-sky-200 bg-sky-50/70 p-3.5 text-xs space-y-2">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-sky-900">原代收订单可退额度快照</span>
                <span className="font-mono text-sky-700">{selectedOrder.channel_code || '—'}</span>
              </div>
              <div className="grid grid-cols-3 gap-2 pt-1 border-t border-sky-200/70">
                <div>
                  <div className="text-sky-700">原单实付</div>
                  <div className="font-mono font-semibold text-sky-950">
                    {formatMoney(selectedOrder.actual_paid_amount || selectedOrder.amount, selectedOrder.currency)}
                  </div>
                </div>
                <div>
                  <div className="text-sky-700">累计已退</div>
                  <div className="font-mono font-semibold text-sky-950">
                    {formatMoney(selectedOrder.refunded_amount || 0, selectedOrder.currency)}
                  </div>
                </div>
                <div>
                  <div className="text-sky-700">剩余可退上限</div>
                  <div className="font-mono font-semibold text-emerald-700">
                    {formatMoney(maxRefundable ?? 0, selectedOrder.currency)}
                  </div>
                </div>
              </div>
            </div>
          )}

          <div>
            <div className="flex items-center justify-between mb-1.5">
              <Label htmlFor="rf-amount">本次退款金额 *</Label>
              {maxRefundable !== null && maxRefundable > 0 && (
                <button
                  type="button"
                  className="text-xs font-medium text-apple-primary hover:underline cursor-pointer"
                  onClick={() => setFormAmount(maxRefundable.toFixed(2))}
                >
                  填入全额剩余（{maxRefundable.toFixed(2)}）
                </button>
              )}
            </div>
            <Input
              id="rf-amount"
              className="font-mono"
              value={formAmount}
              onChange={(e) => setFormAmount(e.target.value)}
              placeholder="例如：100.00"
            />
            {isOverRefund && (
              <p className="mt-1.5 text-xs text-rose-700 font-medium">
                退款金额超过原单剩余可退上限（{maxRefundable?.toFixed(2)}），无法提交！
              </p>
            )}
          </div>

          <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl px-3.5 py-2.5 text-xs text-apple-ink-muted-80">
            <div>
              预计扣除公式：
              <strong className="text-apple-ink">退款本金 + 退款处理费（后端按商户收费规则自动计收）</strong>
            </div>
            <div className="mt-1 text-apple-ink-muted-48">
              若商户可用余额不足，系统仍按规则记账并自动生成「待补扣记录（pending_deduct）」，在后续清结算时优先冲抵。
            </div>
          </div>

          <div>
            <Label htmlFor="rf-reason-type">退款原因分类 *</Label>
            <Select
              id="rf-reason-type"
              className="mt-1.5"
              value={formReasonType}
              onChange={(e) => setFormReasonType(e.target.value)}
            >
              {REFUND_REASON_OPTIONS.map((opt) => (
                <option key={opt.value} value={String(opt.value)}>
                  {opt.label}
                </option>
              ))}
            </Select>
          </div>

          <div>
            <Label htmlFor="rf-merchant-ref">商户退款单号（可选）</Label>
            <Input
              id="rf-merchant-ref"
              className="mt-1.5 font-mono"
              value={formMerchantRefundNo}
              onChange={(e) => setFormMerchantRefundNo(e.target.value)}
              placeholder="商户侧退款追踪单号"
            />
          </div>

          <div>
            <Label htmlFor="rf-reason-detail">详细说明 / 备注</Label>
            <Textarea
              id="rf-reason-detail"
              rows={3}
              className="mt-1.5"
              value={formReasonDetail}
              onChange={(e) => setFormReasonDetail(e.target.value)}
              placeholder="记录发起原因、工单号或上游通知说明"
            />
          </div>
        </div>
      </Drawer>

      <BatchImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title="批量导入代收退款订单"
        subtitle="支持 CSV 上传或 Excel 粘贴，系统先执行本地预校验，再逐行幂等调用退款接口（单批最多 500 行）"
        templateFilename="payin_refunds_template.csv"
        templateCsv={REFUND_CSV_TEMPLATE}
        validateRow={validateImportRow}
        onSubmitRows={(rows) =>
          tradeApi.batchImportPayinRefunds(
            rows.map((r) => ({
              order_no: r.order_no,
              refund_amount: r.refund_amount,
              reason_type: Number(r.reason_type || 3),
              reason_detail: r.reason_detail,
              merchant_refund_no: r.merchant_refund_no,
              idempotent_key: r.idempotent_key,
            })),
          )
        }
        onImported={() => void loadList()}
      />

      <CaseTimelineDrawer
        open={Boolean(timelineTarget)}
        onClose={() => setTimelineTarget(null)}
        caseType={1}
        caseNo={timelineTarget?.caseNo ?? ''}
        orderNo={timelineTarget?.orderNo}
      />
    </div>
  );
}
