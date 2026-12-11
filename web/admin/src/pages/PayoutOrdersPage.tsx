import { useCallback, useEffect, useState } from 'react';
import {
  AlertTriangle,
  ArrowUpRight,
  CheckCircle2,
  Eye,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldCheck,
  XCircle,
} from 'lucide-react';
import {
  tradeApi,
  type PayoutConfirmInfo,
  type PayoutCreateFailInfo,
  type PayoutOrderInfo,
  type PayoutOrderLogInfo,
  type PayoutPartialRefundInfo,
} from '@/lib/tradeApi';
import {
  FAIL_STAGE_LABELS,
  formatUtcTime,
  getStatusMeta,
  NOTIFY_STATUS_MAP,
  PARTIAL_REFUND_STATUS_MAP,
  PAYOUT_CONFIRM_STATUS_MAP,
  PAYOUT_STATUS_MAP,
  RISK_DECISION_MAP,
} from '@/components/trades/tradeMeta';
import {
  Alert,
  Badge,
  Button,
  Card,
  Drawer,
  Input,
  Label,
  Modal,
  PageHeader,
  PaginationBar,
  Select,
  StatCard,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';

type PayoutTab = 'orders' | 'confirms' | 'partial_refunds' | 'fails';

export function PayoutOrdersPage() {
  const [activeTab, setActiveTab] = useState<PayoutTab>('orders');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [actionBusy, setActionBusy] = useState('');

  // 共用筛选
  const [filterOrderNo, setFilterOrderNo] = useState('');
  const [filterMerchantId, setFilterMerchantId] = useState('');
  const [filterChannel, setFilterChannel] = useState('');
  const [filterCurrency, setFilterCurrency] = useState('');
  const [filterStatus, setFilterStatus] = useState('');

  // 四类数据列表
  const [orders, setOrders] = useState<PayoutOrderInfo[]>([]);
  const [orderTotal, setOrderTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [confirms, setConfirms] = useState<PayoutConfirmInfo[]>([]);
  const [confirmTotal, setConfirmTotal] = useState(0);

  const [partialRefunds, setPartialRefunds] = useState<PayoutPartialRefundInfo[]>([]);
  const [partialTotal, setPartialTotal] = useState(0);

  const [fails, setFails] = useState<PayoutCreateFailInfo[]>([]);
  const [failTotal, setFailTotal] = useState(0);

  // 详情抽屉
  const [selectedOrder, setSelectedOrder] = useState<PayoutOrderInfo | null>(null);
  const [orderLogs, setOrderLogs] = useState<PayoutOrderLogInfo[]>([]);
  const [logsLoading, setLogsLoading] = useState(false);

  // 人工撤单弹窗
  const [cancelTarget, setCancelTarget] = useState<PayoutOrderInfo | null>(null);
  const [cancelReason, setCancelReason] = useState('');

  // 二次确认审批弹窗
  const [confirmTarget, setConfirmTarget] = useState<{ item: PayoutConfirmInfo; approved: boolean } | null>(null);
  const [confirmRemark, setConfirmRemark] = useState('');

  // 部分成功退回弹窗
  const [partialTarget, setPartialTarget] = useState<PayoutPartialRefundInfo | null>(null);
  const [partialAmount, setPartialAmount] = useState('');
  const [partialVerifyNote, setPartialVerifyNote] = useState('');
  const [partialRemark, setPartialRemark] = useState('');

  const loadData = useCallback(async () => {
    setLoading(true);
    setError('');
    const merchantId = Number(filterMerchantId) > 0 ? Number(filterMerchantId) : undefined;
    const statusNum = Number(filterStatus) > 0 ? Number(filterStatus) : undefined;
    try {
      if (activeTab === 'orders') {
        const res = await tradeApi.listPayoutOrders({
          page,
          page_size: pageSize,
          order_no: filterOrderNo.trim() || undefined,
          merchant_id: merchantId,
          channel_code: filterChannel.trim() || undefined,
          currency: filterCurrency.trim().toUpperCase() || undefined,
          status: statusNum,
        });
        setOrders(res.items ?? []);
        setOrderTotal(res.total ?? 0);
      } else if (activeTab === 'confirms') {
        const res = await tradeApi.listPayoutConfirms({
          page,
          page_size: pageSize,
          order_no: filterOrderNo.trim() || undefined,
          merchant_id: merchantId,
          status: statusNum,
        });
        setConfirms(res.items ?? []);
        setConfirmTotal(res.total ?? 0);
      } else if (activeTab === 'partial_refunds') {
        const res = await tradeApi.listPayoutPartialRefunds({
          page,
          page_size: pageSize,
          order_no: filterOrderNo.trim() || undefined,
          merchant_id: merchantId,
          status: statusNum,
        });
        setPartialRefunds(res.items ?? []);
        setPartialTotal(res.total ?? 0);
      } else {
        const res = await tradeApi.listPayoutCreateFails({
          page,
          page_size: pageSize,
          merchant_id: merchantId,
          merchant_order_no: filterOrderNo.trim() || undefined,
        });
        setFails(res.items ?? []);
        setFailTotal(res.total ?? 0);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载代付数据失败');
    } finally {
      setLoading(false);
    }
  }, [activeTab, page, pageSize, filterOrderNo, filterMerchantId, filterChannel, filterCurrency, filterStatus]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const openDetail = async (order: PayoutOrderInfo) => {
    setSelectedOrder(order);
    setLogsLoading(true);
    try {
      const [detailRes, logsRes] = await Promise.all([
        tradeApi.getPayoutOrder(order.order_no).catch(() => null),
        tradeApi.listPayoutOrderLogs(order.order_no),
      ]);
      if (detailRes?.order) setSelectedOrder(detailRes.order);
      setOrderLogs(logsRes.items ?? []);
    } catch {
      setOrderLogs([]);
    } finally {
      setLogsLoading(false);
    }
  };

  const handleSync = async (orderNo: string) => {
    setActionBusy(orderNo);
    setError('');
    setNotice('');
    try {
      const res = await tradeApi.syncPayoutOrder(orderNo);
      setNotice(res.transitioned ? `代付单 ${orderNo} 已更新终态。` : `代付单 ${orderNo} 查单完成，状态未变。`);
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : '代付查单失败');
    } finally {
      setActionBusy('');
    }
  };

  const handleCancel = async () => {
    if (!cancelTarget) return;
    setActionBusy(cancelTarget.order_no);
    setError('');
    setNotice('');
    try {
      const res = await tradeApi.cancelPayoutOrder(cancelTarget.order_no, cancelReason.trim() || '运营人工撤单');
      setNotice(`代付单 ${cancelTarget.order_no} 已安全撤单解冻（账务凭证 ${res.ledger_journal_no || '—'}）。`);
      setCancelTarget(null);
      setCancelReason('');
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : '人工撤单失败');
    } finally {
      setActionBusy('');
    }
  };

  const handleConfirmApproval = async () => {
    if (!confirmTarget) return;
    setActionBusy(confirmTarget.item.confirm_no);
    setError('');
    setNotice('');
    try {
      await tradeApi.approvePayoutConfirm({
        confirm_no: confirmTarget.item.confirm_no,
        order_no: confirmTarget.item.order_no,
        approved: confirmTarget.approved,
        remark: confirmRemark.trim(),
      });
      setNotice(
        confirmTarget.approved
          ? `二次确认单 ${confirmTarget.item.confirm_no} 已审批放行。`
          : `二次确认单 ${confirmTarget.item.confirm_no} 已驳回并触发资金解冻。`,
      );
      setConfirmTarget(null);
      setConfirmRemark('');
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : '二次确认审批失败');
    } finally {
      setActionBusy('');
    }
  };

  const handleProcessPartialRefund = async () => {
    if (!partialTarget) return;
    setActionBusy(partialTarget.refund_no);
    setError('');
    setNotice('');
    try {
      const res = await tradeApi.processPayoutPartialRefund({
        order_no: partialTarget.order_no,
        refund_no: partialTarget.refund_no,
        refund_amount: partialAmount.trim() || undefined,
        upstream_verify_note: partialVerifyNote.trim(),
        remark: partialRemark.trim(),
      });
      setNotice(`部分成功差额已退回商户（退回额 ${res.refunded_amount || '—'}，凭证 ${res.ledger_journal_no || '—'}）。`);
      setPartialTarget(null);
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : '执行部分成功退回失败');
    } finally {
      setActionBusy('');
    }
  };

  const currentTotal =
    activeTab === 'orders'
      ? orderTotal
      : activeTab === 'confirms'
        ? confirmTotal
        : activeTab === 'partial_refunds'
          ? partialTotal
          : failTotal;

  return (
    <div className="space-y-6 pb-8">
      <PageHeader
        eyebrow={
          <Badge tone="indigo" dot>
            trade_payout · 出款与审批中心
          </Badge>
        }
        title="代付订单 (PayOut)"
        subtitle="追踪先冻后扣出款单、大额/突发二次确认审批、部分成功人工核实退回与下单失败排查"
        actions={
          <Button type="button" variant="secondary" size="sm" disabled={loading} onClick={() => void loadData()}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新数据
          </Button>
        }
      />

      <div className="grid grid-cols-1 sm:grid-cols-4 gap-4">
        <StatCard label="代付订单总数" value={orderTotal} icon={<ArrowUpRight className="h-4 w-4" />} />
        <StatCard
          label="二次确认审批单"
          value={confirmTotal}
          footer="大额 / 短时突发挂起待确认"
          icon={<ShieldCheck className="h-4 w-4" />}
        />
        <StatCard
          label="部分成功退回单"
          value={partialTotal}
          footer="保留原 apply_amount 核实退回"
          icon={<RotateCcw className="h-4 w-4" />}
        />
        <StatCard
          label="下单失败排查"
          value={failTotal}
          footer="冻资前风控拦截或路由异常"
          icon={<AlertTriangle className="h-4 w-4" />}
        />
      </div>

      <div className="flex flex-wrap gap-1.5 rounded-apple-md border border-apple-hairline bg-apple-canvas p-1.5">
        {(
          [
            { id: 'orders', label: '代付订单列表' },
            { id: 'confirms', label: '二次确认审批' },
            { id: 'partial_refunds', label: '部分成功人工退回' },
            { id: 'fails', label: '下单失败排查' },
          ] as const
        ).map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => {
              setActiveTab(t.id);
              setFilterStatus('');
              setPage(1);
            }}
            className={cn(
              'rounded-apple-sm px-4 py-2 text-xs font-semibold transition-all cursor-pointer',
              activeTab === t.id
                ? 'bg-apple-ink text-apple-on-dark'
                : 'text-apple-ink-muted-80 hover:bg-apple-surface-pearl',
            )}
          >
            {t.label}
          </button>
        ))}
      </div>

      {notice && <Alert tone="green">{notice}</Alert>}
      {error && <Alert tone="red">{error}</Alert>}

      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
          <div>
            <Label>{activeTab === 'fails' ? '商户订单号' : '平台代付单号'}</Label>
            <Input
              placeholder={activeTab === 'fails' ? '商户单号' : 'PO...'}
              value={filterOrderNo}
              onChange={(e) => setFilterOrderNo(e.target.value)}
            />
          </div>
          <div>
            <Label>商户 ID</Label>
            <Input
              placeholder="如 1001"
              value={filterMerchantId}
              onChange={(e) => setFilterMerchantId(e.target.value)}
            />
          </div>
          {activeTab === 'orders' && (
            <>
              <div>
                <Label>通道编码</Label>
                <Input
                  placeholder="SANDBOX"
                  value={filterChannel}
                  onChange={(e) => setFilterChannel(e.target.value)}
                />
              </div>
              <div>
                <Label>币种</Label>
                <Input
                  placeholder="USD / BRL"
                  value={filterCurrency}
                  onChange={(e) => setFilterCurrency(e.target.value)}
                />
              </div>
            </>
          )}
          {activeTab !== 'fails' && (
            <div>
              <Label>状态</Label>
              <Select value={filterStatus} onChange={(e) => setFilterStatus(e.target.value)}>
                <option value="">全部状态</option>
                {Object.entries(
                  activeTab === 'orders'
                    ? PAYOUT_STATUS_MAP
                    : activeTab === 'confirms'
                      ? PAYOUT_CONFIRM_STATUS_MAP
                      : PARTIAL_REFUND_STATUS_MAP,
                ).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v.label}
                  </option>
                ))}
              </Select>
            </div>
          )}
        </div>
        <div className="mt-3 flex justify-end gap-2">
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => {
              setFilterOrderNo('');
              setFilterMerchantId('');
              setFilterChannel('');
              setFilterCurrency('');
              setFilterStatus('');
              setPage(1);
            }}
          >
            重置
          </Button>
          <Button
            type="button"
            size="sm"
            onClick={() => {
              setPage(1);
              void loadData();
            }}
          >
            <Search className="h-3.5 w-3.5" />
            查询
          </Button>
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          {activeTab === 'orders' && (
            <table className="w-full text-left text-xs">
              <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                <tr>
                  <th className="px-4 py-3 font-medium">代付单号 / 商户单号</th>
                  <th className="px-4 py-3 font-medium">商户 / 收款户</th>
                  <th className="px-4 py-3 font-medium">申请 / 成功 / 失败</th>
                  <th className="px-4 py-3 font-medium">通道 / 风控</th>
                  <th className="px-4 py-3 font-medium">状态 / 通知</th>
                  <th className="px-4 py-3 font-medium">创建时间</th>
                  <th className="px-4 py-3 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-apple-divider-soft">
                {orders.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="px-4 py-12 text-center text-apple-ink-muted-48">
                      {loading ? '加载代付订单中…' : '暂无代付订单'}
                    </td>
                  </tr>
                ) : (
                  orders.map((o) => {
                    const st = getStatusMeta(PAYOUT_STATUS_MAP, o.status);
                    const nst = getStatusMeta(NOTIFY_STATUS_MAP, o.notify_status);
                    const rst = getStatusMeta(RISK_DECISION_MAP, o.risk_decision);
                    const canSync = o.status === 1 || o.status === 3 || o.status === 4;
                    const canCancel = o.status === 1 || o.status === 2;
                    return (
                      <tr key={o.order_no} className="hover:bg-apple-surface-pearl/70">
                        <td className="px-4 py-3 font-mono">
                          <div className="font-semibold text-apple-ink">{o.order_no}</div>
                          <div className="text-apple-ink-muted-48 mt-0.5">{o.merchant_order_no || '—'}</div>
                        </td>
                        <td className="px-4 py-3">
                          <div className="font-medium text-apple-ink">{o.merchant_no || `#${o.merchant_id ?? 0}`}</div>
                          <div className="font-mono text-apple-ink-muted-48 mt-0.5">
                            {o.bank_code || '—'} · {o.payee_name || '—'}
                          </div>
                        </td>
                        <td className="px-4 py-3 font-mono">
                          <div className="font-semibold text-apple-ink">
                            {o.apply_amount || '0'} {o.currency}
                          </div>
                          <div className="text-apple-ink-muted-48 mt-0.5">
                            成功 {o.success_amount || '0'} · 失败 {o.failed_amount || '0'}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <div className="font-mono text-apple-ink">{o.channel_code || '—'}</div>
                          <div className="mt-1">
                            <Badge tone={rst.tone}>{rst.label}</Badge>
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex flex-col items-start gap-1">
                            <Badge tone={st.tone} dot>
                              {st.label}
                            </Badge>
                            <Badge tone={nst.tone}>回调：{nst.label}</Badge>
                          </div>
                        </td>
                        <td className="px-4 py-3 font-mono text-apple-ink-muted-80">
                          {formatUtcTime(o.created_at)}
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex items-center justify-end gap-1.5">
                            <Button type="button" size="sm" variant="secondary" onClick={() => void openDetail(o)}>
                              <Eye className="h-3.5 w-3.5" />
                              详情
                            </Button>
                            {canSync && (
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={actionBusy === o.order_no}
                                onClick={() => void handleSync(o.order_no)}
                              >
                                查单
                              </Button>
                            )}
                            {canCancel && (
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={actionBusy === o.order_no}
                                onClick={() => {
                                  setCancelTarget(o);
                                  setCancelReason('');
                                }}
                              >
                                撤单
                              </Button>
                            )}
                          </div>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          )}

          {activeTab === 'confirms' && (
            <table className="w-full text-left text-xs">
              <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                <tr>
                  <th className="px-4 py-3 font-medium">确认单号 / 代付单号</th>
                  <th className="px-4 py-3 font-medium">商户 / 金额</th>
                  <th className="px-4 py-3 font-medium">状态 / 审批人</th>
                  <th className="px-4 py-3 font-medium">过期时间 / 创建时间</th>
                  <th className="px-4 py-3 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-apple-divider-soft">
                {confirms.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-4 py-12 text-center text-apple-ink-muted-48">
                      {loading ? '加载二次确认单中…' : '暂无代付二次确认审批单'}
                    </td>
                  </tr>
                ) : (
                  confirms.map((c) => {
                    const st = getStatusMeta(PAYOUT_CONFIRM_STATUS_MAP, c.status);
                    return (
                      <tr key={c.confirm_no} className="hover:bg-apple-surface-pearl/70">
                        <td className="px-4 py-3 font-mono">
                          <div className="font-semibold text-apple-ink">{c.confirm_no}</div>
                          <div className="text-apple-ink-muted-48 mt-0.5">{c.order_no}</div>
                        </td>
                        <td className="px-4 py-3">
                          <div className="font-medium text-apple-ink">{c.merchant_no || `#${c.merchant_id ?? 0}`}</div>
                          <div className="font-mono font-semibold text-apple-ink mt-0.5">
                            {c.amount} {c.currency}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <Badge tone={st.tone} dot>
                            {st.label}
                          </Badge>
                          {c.confirmed_by && (
                            <div className="text-apple-ink-muted-48 mt-0.5">审批：{c.confirmed_by}</div>
                          )}
                        </td>
                        <td className="px-4 py-3 font-mono text-apple-ink-muted-80">
                          <div>过期：{formatUtcTime(c.expire_at)}</div>
                          <div className="text-apple-ink-muted-48 mt-0.5">创建：{formatUtcTime(c.created_at)}</div>
                        </td>
                        <td className="px-4 py-3">
                          {c.status === 1 ? (
                            <div className="flex items-center justify-end gap-1.5">
                              <Button
                                type="button"
                                size="sm"
                                onClick={() => {
                                  setConfirmTarget({ item: c, approved: true });
                                  setConfirmRemark('');
                                }}
                              >
                                <CheckCircle2 className="h-3.5 w-3.5" />
                                放行
                              </Button>
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                onClick={() => {
                                  setConfirmTarget({ item: c, approved: false });
                                  setConfirmRemark('');
                                }}
                              >
                                <XCircle className="h-3.5 w-3.5" />
                                驳回
                              </Button>
                            </div>
                          ) : (
                            <div className="text-right text-apple-ink-muted-48">已处理</div>
                          )}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          )}

          {activeTab === 'partial_refunds' && (
            <table className="w-full text-left text-xs">
              <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                <tr>
                  <th className="px-4 py-3 font-medium">退回单号 / 原代付单</th>
                  <th className="px-4 py-3 font-medium">申请 / 成功 / 失败 / 应退</th>
                  <th className="px-4 py-3 font-medium">状态 / 账务凭证</th>
                  <th className="px-4 py-3 font-medium">核实说明</th>
                  <th className="px-4 py-3 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-apple-divider-soft">
                {partialRefunds.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-4 py-12 text-center text-apple-ink-muted-48">
                      {loading ? '加载部分成功退回工单中…' : '暂无部分成功人工退回工单'}
                    </td>
                  </tr>
                ) : (
                  partialRefunds.map((pr) => {
                    const st = getStatusMeta(PARTIAL_REFUND_STATUS_MAP, pr.status);
                    return (
                      <tr key={pr.refund_no} className="hover:bg-apple-surface-pearl/70">
                        <td className="px-4 py-3 font-mono">
                          <div className="font-semibold text-apple-ink">{pr.refund_no}</div>
                          <div className="text-apple-ink-muted-48 mt-0.5">{pr.order_no}</div>
                        </td>
                        <td className="px-4 py-3 font-mono">
                          <div className="text-apple-ink">
                            申请 {pr.apply_amount} · 成功 {pr.success_amount} {pr.currency}
                          </div>
                          <div className="text-apple-ink-muted-48 mt-0.5">
                            失败 {pr.failed_amount} · 退回 {pr.refund_amount}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <Badge tone={st.tone} dot>
                            {st.label}
                          </Badge>
                          {pr.ledger_journal_no && (
                            <div className="font-mono text-apple-ink-muted-48 mt-0.5">{pr.ledger_journal_no}</div>
                          )}
                        </td>
                        <td className="px-4 py-3 text-apple-ink-muted-80 max-w-xs break-all">
                          {pr.upstream_verify_note || '—'}
                        </td>
                        <td className="px-4 py-3 text-right">
                          {pr.status === 1 ? (
                            <Button
                              type="button"
                              size="sm"
                              onClick={() => {
                                setPartialTarget(pr);
                                setPartialAmount(pr.failed_amount || pr.refund_amount || '');
                                setPartialVerifyNote('');
                                setPartialRemark('');
                              }}
                            >
                              核实退回
                            </Button>
                          ) : (
                            <span className="text-apple-ink-muted-48">已完结</span>
                          )}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          )}

          {activeTab === 'fails' && (
            <table className="w-full text-left text-xs">
              <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                <tr>
                  <th className="px-4 py-3 font-medium">失败单号 / 商户单号</th>
                  <th className="px-4 py-3 font-medium">商户 / 金额</th>
                  <th className="px-4 py-3 font-medium">失败阶段 / 通道</th>
                  <th className="px-4 py-3 font-medium">错误码 / 原因</th>
                  <th className="px-4 py-3 font-medium">发生时间</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-apple-divider-soft">
                {fails.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-4 py-12 text-center text-apple-ink-muted-48">
                      {loading ? '加载代付失败记录中…' : '暂无代付创建失败记录'}
                    </td>
                  </tr>
                ) : (
                  fails.map((f) => (
                    <tr key={f.fail_no || f.id} className="hover:bg-apple-surface-pearl/70">
                      <td className="px-4 py-3 font-mono">
                        <div className="font-semibold text-apple-ink">{f.fail_no || '—'}</div>
                        <div className="text-apple-ink-muted-48 mt-0.5">{f.merchant_order_no || '—'}</div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-medium text-apple-ink">{f.merchant_no || `#${f.merchant_id ?? 0}`}</div>
                        <div className="font-mono text-apple-ink-muted-48 mt-0.5">
                          {f.amount || '0'} {f.currency}
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <Badge tone="amber">
                          {FAIL_STAGE_LABELS[f.fail_stage ?? 0] ?? `阶段 ${f.fail_stage}`}
                        </Badge>
                        <div className="font-mono text-apple-ink-muted-48 mt-1">{f.channel_code || '未路由'}</div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-mono text-rose-700">
                          {f.std_error_code || f.raw_error_code || '—'}
                        </div>
                        <div className="text-apple-ink-muted-80 mt-0.5 max-w-md break-all">
                          {f.fail_reason || '—'}
                        </div>
                      </td>
                      <td className="px-4 py-3 font-mono text-apple-ink-muted-80">
                        {formatUtcTime(f.created_at)}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          )}
        </div>
        <div className="border-t border-apple-hairline px-4 py-3">
          <PaginationBar
            page={page}
            pageSize={pageSize}
            total={currentTotal}
            onPageChange={setPage}
            onPageSizeChange={(next) => {
              setPageSize(next);
              setPage(1);
            }}
          />
        </div>
      </Card>

      {/* 代付订单详情与轨迹抽屉 */}
      <Drawer
        open={Boolean(selectedOrder)}
        onClose={() => setSelectedOrder(null)}
        title={`代付订单详情 · ${selectedOrder?.order_no ?? ''}`}
        subtitle={selectedOrder ? `商户单号：${selectedOrder.merchant_order_no || '—'}` : undefined}
        size="lg"
      >
        {selectedOrder && (
          <div className="space-y-5">
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-3 rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-4 text-xs">
              <div>
                <div className="text-apple-ink-muted-48">状态</div>
                <div className="mt-1">
                  <Badge tone={getStatusMeta(PAYOUT_STATUS_MAP, selectedOrder.status).tone} dot>
                    {getStatusMeta(PAYOUT_STATUS_MAP, selectedOrder.status).label}
                  </Badge>
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">申请 / 成功 / 失败</div>
                <div className="mt-1 font-mono font-semibold text-apple-ink">
                  {selectedOrder.apply_amount} / {selectedOrder.success_amount || '0'} /{' '}
                  {selectedOrder.failed_amount || '0'} {selectedOrder.currency}
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">冻资单号 / 账务凭证</div>
                <div className="mt-1 font-mono text-apple-ink break-all">
                  {selectedOrder.freeze_no || '—'} / {selectedOrder.ledger_journal_no || '—'}
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">收款银行 / 户名</div>
                <div className="mt-1 text-apple-ink">
                  {selectedOrder.bank_code || '—'} · {selectedOrder.payee_name || '—'}
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">收款账号</div>
                <div className="mt-1 font-mono text-apple-ink">{selectedOrder.payee_account || '—'}</div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">上游单号</div>
                <div className="mt-1 font-mono text-apple-ink break-all">
                  {selectedOrder.channel_order_no || '—'}
                </div>
              </div>
              {selectedOrder.draw_url && (
                <div className="col-span-3">
                  <div className="text-apple-ink-muted-48">待领取链接 (draw_url)</div>
                  <div className="mt-1 font-mono text-apple-primary break-all">{selectedOrder.draw_url}</div>
                </div>
              )}
            </div>

            <div className="space-y-2.5">
              <h3 className="text-xs font-semibold text-apple-ink">代付状态轨迹 ({orderLogs.length})</h3>
              {logsLoading ? (
                <div className="text-xs text-apple-ink-muted-48">加载中…</div>
              ) : orderLogs.length === 0 ? (
                <div className="rounded-apple-md border border-dashed border-apple-hairline p-6 text-center text-xs text-apple-ink-muted-48">
                  暂无状态流转轨迹
                </div>
              ) : (
                <ol className="space-y-2">
                  {orderLogs.map((log) => (
                    <li
                      key={log.id}
                      className="rounded-apple-md border border-apple-hairline bg-apple-canvas p-3 text-xs space-y-1"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-mono font-semibold text-apple-ink">
                          状态 {log.from_status} → {log.to_status}
                          {log.result_code ? ` (${log.result_code})` : ''}
                        </span>
                        <span className="font-mono text-apple-ink-muted-48">{formatUtcTime(log.created_at)}</span>
                      </div>
                      {log.remark && <p className="text-apple-ink-muted-80 break-all">{log.remark}</p>}
                    </li>
                  ))}
                </ol>
              )}
            </div>
          </div>
        )}
      </Drawer>

      {/* 人工撤单弹窗 */}
      <Modal
        open={Boolean(cancelTarget)}
        onClose={() => setCancelTarget(null)}
        title="代付安全撤单并解冻资金"
        subtitle={cancelTarget ? `订单号：${cancelTarget.order_no}` : undefined}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCancelTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={!cancelTarget || actionBusy === cancelTarget.order_no}
              onClick={() => void handleCancel()}
            >
              确认撤单
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Alert tone="amber">仅允许撤消未发往上游的初始化或待二次确认订单，撤单后自动解冻商户冻结余额。</Alert>
          <div>
            <Label htmlFor="cancel-payout-reason">撤单原因</Label>
            <Textarea
              id="cancel-payout-reason"
              rows={3}
              value={cancelReason}
              onChange={(e) => setCancelReason(e.target.value)}
              placeholder="填写运营撤单说明"
            />
          </div>
        </div>
      </Modal>

      {/* 二次确认审批弹窗 */}
      <Modal
        open={Boolean(confirmTarget)}
        onClose={() => setConfirmTarget(null)}
        title={confirmTarget?.approved ? '审批放行代付二次确认' : '驳回代付二次确认'}
        subtitle={
          confirmTarget
            ? `${confirmTarget.item.confirm_no} · ${confirmTarget.item.amount} ${confirmTarget.item.currency}`
            : undefined
        }
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setConfirmTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={!confirmTarget || actionBusy === confirmTarget.item.confirm_no}
              onClick={() => void handleConfirmApproval()}
            >
              {confirmTarget?.approved ? '确认放行出款' : '确认驳回解冻'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div>
            <Label htmlFor="confirm-remark">审批备注</Label>
            <Textarea
              id="confirm-remark"
              rows={3}
              value={confirmRemark}
              onChange={(e) => setConfirmRemark(e.target.value)}
              placeholder="填写核实记录或驳回理由"
            />
          </div>
        </div>
      </Modal>

      {/* 部分成功人工核实退回弹窗 */}
      <Modal
        open={Boolean(partialTarget)}
        onClose={() => setPartialTarget(null)}
        title="代付部分成功人工核实退回"
        subtitle={partialTarget ? `原单：${partialTarget.order_no} · 退回单：${partialTarget.refund_no}` : undefined}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setPartialTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={!partialTarget || actionBusy === partialTarget.refund_no}
              onClick={() => void handleProcessPartialRefund()}
            >
              执行解冻退回
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div>
            <Label htmlFor="partial-refund-amt">退回金额（留空按全部剩余未出款额退回）</Label>
            <Input
              id="partial-refund-amt"
              className="font-mono"
              value={partialAmount}
              onChange={(e) => setPartialAmount(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="partial-verify-note">上游出款核实记录</Label>
            <Textarea
              id="partial-verify-note"
              rows={2}
              value={partialVerifyNote}
              onChange={(e) => setPartialVerifyNote(e.target.value)}
              placeholder="填写上游对账单/回执确认结果"
            />
          </div>
          <div>
            <Label htmlFor="partial-remark">运营备注</Label>
            <Input
              id="partial-remark"
              value={partialRemark}
              onChange={(e) => setPartialRemark(e.target.value)}
            />
          </div>
        </div>
      </Modal>
    </div>
  );
}
