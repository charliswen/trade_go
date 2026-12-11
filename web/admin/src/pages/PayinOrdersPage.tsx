import { useCallback, useEffect, useState } from 'react';
import {
  AlertTriangle,
  ArrowDownLeft,
  Eye,
  RefreshCw,
  RotateCcw,
  Search,
  XCircle,
} from 'lucide-react';
import {
  tradeApi,
  type PayinCreateFailInfo,
  type PayinOrderInfo,
  type PayinOrderLogInfo,
} from '@/lib/tradeApi';
import {
  FAIL_STAGE_LABELS,
  formatUtcTime,
  getStatusMeta,
  NOTIFY_STATUS_MAP,
  PAYIN_STATUS_MAP,
  REFUND_REASON_OPTIONS,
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

type PayinTab = 'orders' | 'fails';

export function PayinOrdersPage() {
  const [activeTab, setActiveTab] = useState<PayinTab>('orders');

  // 代收订单列表状态
  const [orders, setOrders] = useState<PayinOrderInfo[]>([]);
  const [orderTotal, setOrderTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const [filterOrderNo, setFilterOrderNo] = useState('');
  const [filterMerchantOrderNo, setFilterMerchantOrderNo] = useState('');
  const [filterMerchantId, setFilterMerchantId] = useState('');
  const [filterChannel, setFilterChannel] = useState('');
  const [filterCurrency, setFilterCurrency] = useState('');
  const [filterStatus, setFilterStatus] = useState('');

  // 下单失败排查状态
  const [fails, setFails] = useState<PayinCreateFailInfo[]>([]);
  const [failTotal, setFailTotal] = useState(0);
  const [failPage, setFailPage] = useState(1);
  const [failPageSize, setFailPageSize] = useState(20);
  const [failStage, setFailStage] = useState('');

  // 详情与状态轨迹抽屉
  const [selectedOrder, setSelectedOrder] = useState<PayinOrderInfo | null>(null);
  const [orderLogs, setOrderLogs] = useState<PayinOrderLogInfo[]>([]);
  const [logsLoading, setLogsLoading] = useState(false);
  const [actionBusy, setActionBusy] = useState('');

  // 人工关单弹窗
  const [closeTarget, setCloseTarget] = useState<PayinOrderInfo | null>(null);
  const [closeReason, setCloseReason] = useState('');

  // 发起退款弹窗
  const [refundTarget, setRefundTarget] = useState<PayinOrderInfo | null>(null);
  const [refundAmount, setRefundAmount] = useState('');
  const [refundReasonType, setRefundReasonType] = useState(3);
  const [refundReasonDetail, setRefundReasonDetail] = useState('');

  const loadOrders = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await tradeApi.listPayinOrders({
        page,
        page_size: pageSize,
        order_no: filterOrderNo.trim() || undefined,
        merchant_order_no: filterMerchantOrderNo.trim() || undefined,
        merchant_id: Number(filterMerchantId) > 0 ? Number(filterMerchantId) : undefined,
        channel_code: filterChannel.trim() || undefined,
        currency: filterCurrency.trim().toUpperCase() || undefined,
        status: Number(filterStatus) > 0 ? Number(filterStatus) : undefined,
      });
      setOrders(res.items ?? []);
      setOrderTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载代收订单失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, filterOrderNo, filterMerchantOrderNo, filterMerchantId, filterChannel, filterCurrency, filterStatus]);

  const loadFails = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await tradeApi.listPayinCreateFails({
        page: failPage,
        page_size: failPageSize,
        merchant_id: Number(filterMerchantId) > 0 ? Number(filterMerchantId) : undefined,
        merchant_order_no: filterMerchantOrderNo.trim() || undefined,
        channel_code: filterChannel.trim() || undefined,
        fail_stage: Number(failStage) > 0 ? Number(failStage) : undefined,
      });
      setFails(res.items ?? []);
      setFailTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载代收失败记录失败');
    } finally {
      setLoading(false);
    }
  }, [failPage, failPageSize, filterMerchantId, filterMerchantOrderNo, filterChannel, failStage]);

  useEffect(() => {
    if (activeTab === 'orders') {
      void loadOrders();
    } else {
      void loadFails();
    }
  }, [activeTab, loadOrders, loadFails]);

  const openDetail = async (order: PayinOrderInfo) => {
    setSelectedOrder(order);
    setLogsLoading(true);
    try {
      const [detailRes, logsRes] = await Promise.all([
        tradeApi.getPayinOrder(order.order_no).catch(() => null),
        tradeApi.listPayinOrderLogs(order.order_no),
      ]);
      if (detailRes?.order) setSelectedOrder(detailRes.order);
      setOrderLogs(logsRes.items ?? []);
    } catch {
      setOrderLogs([]);
    } finally {
      setLogsLoading(false);
    }
  };

  const handleSyncOrder = async (orderNo: string) => {
    setActionBusy(orderNo);
    setError('');
    setNotice('');
    try {
      const res = await tradeApi.syncPayinOrder(orderNo);
      setNotice(
        res.transitioned
          ? `订单 ${orderNo} 已同步上游最新终态。`
          : `订单 ${orderNo} 查单完成，当前状态无变更。`,
      );
      await loadOrders();
      if (selectedOrder?.order_no === orderNo && res.order) {
        setSelectedOrder(res.order);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '主动查单失败');
    } finally {
      setActionBusy('');
    }
  };

  const handleConfirmClose = async () => {
    if (!closeTarget) return;
    setActionBusy(closeTarget.order_no);
    setError('');
    setNotice('');
    try {
      await tradeApi.closePayinOrder(closeTarget.order_no, closeReason.trim() || '运营人工关单');
      setNotice(`订单 ${closeTarget.order_no} 已关闭。`);
      setCloseTarget(null);
      setCloseReason('');
      await loadOrders();
    } catch (err) {
      setError(err instanceof Error ? err.message : '人工关单失败');
    } finally {
      setActionBusy('');
    }
  };

  const openRefundModal = (order: PayinOrderInfo) => {
    setRefundTarget(order);
    const base = Number(order.actual_paid_amount || order.amount || '0');
    const refunded = Number(order.refunded_amount || '0');
    const rem = Math.max(0, base - refunded);
    setRefundAmount(rem > 0 ? rem.toFixed(2) : order.amount || '');
    setRefundReasonType(3);
    setRefundReasonDetail('');
  };

  const handleSubmitRefund = async () => {
    if (!refundTarget) return;
    setActionBusy(refundTarget.order_no);
    setError('');
    setNotice('');
    try {
      const res = await tradeApi.createPayinRefund({
        idempotent_key: `ADMIN-RF-${refundTarget.order_no}-${Date.now()}`,
        order_no: refundTarget.order_no,
        refund_amount: refundAmount.trim(),
        reason_type: refundReasonType,
        reason_detail: refundReasonDetail.trim(),
      });
      setNotice(`退款单 ${res.refund_no || ''} 已发起（退款手续费 ${res.refund_fee || '0'}）。`);
      setRefundTarget(null);
      await loadOrders();
    } catch (err) {
      setError(err instanceof Error ? err.message : '发起退款失败');
    } finally {
      setActionBusy('');
    }
  };

  const successCount = orders.filter((o) => o.status === 4).length;
  const pendingCount = orders.filter((o) => o.status === 1 || o.status === 2).length;

  return (
    <div className="space-y-6 pb-8">
      <PageHeader
        eyebrow={
          <Badge tone="cyan" dot>
            trade_payin · 代收交易中心
          </Badge>
        }
        title="代收订单 (PayIn)"
        subtitle="实时查询代收主订单、利润链快照与下单失败排查，支持上游查单补单、人工关单与发起退款"
        actions={
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={loading}
            onClick={() => void (activeTab === 'orders' ? loadOrders() : loadFails())}
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新数据
          </Button>
        }
      />

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatCard
          label="匹配代收订单总数"
          value={orderTotal}
          footer={`当前页成功 ${successCount} 笔 · 支付中 ${pendingCount} 笔`}
          icon={<ArrowDownLeft className="h-4 w-4" />}
        />
        <StatCard
          label="当前页已成功"
          value={successCount}
          footer="终态成功支持发起全额或部分退款"
          badge={<Badge tone="green">SUCCESS</Badge>}
        />
        <StatCard
          label="下单失败排查记录"
          value={failTotal}
          footer="覆盖风控拦截、路由缺失与上游拉单失败"
          icon={<AlertTriangle className="h-4 w-4" />}
        />
      </div>

      {/* 子视图切换 */}
      <div className="flex flex-wrap gap-1.5 rounded-apple-md border border-apple-hairline bg-apple-canvas p-1.5">
        {(
          [
            { id: 'orders', label: `代收订单列表 (${orderTotal})` },
            { id: 'fails', label: `下单失败排查 (${failTotal})` },
          ] as const
        ).map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setActiveTab(t.id)}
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

      {/* 筛选栏 */}
      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
          {activeTab === 'orders' && (
            <div>
              <Label>平台订单号</Label>
              <Input
                placeholder="PI..."
                value={filterOrderNo}
                onChange={(e) => setFilterOrderNo(e.target.value)}
              />
            </div>
          )}
          <div>
            <Label>商户订单号</Label>
            <Input
              placeholder="商户侧单号"
              value={filterMerchantOrderNo}
              onChange={(e) => setFilterMerchantOrderNo(e.target.value)}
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
          <div>
            <Label>通道编码</Label>
            <Input
              placeholder="如 SANDBOX"
              value={filterChannel}
              onChange={(e) => setFilterChannel(e.target.value)}
            />
          </div>
          {activeTab === 'orders' ? (
            <>
              <div>
                <Label>币种</Label>
                <Input
                  placeholder="USD / BRL"
                  value={filterCurrency}
                  onChange={(e) => setFilterCurrency(e.target.value)}
                />
              </div>
              <div>
                <Label>订单状态</Label>
                <Select value={filterStatus} onChange={(e) => setFilterStatus(e.target.value)}>
                  <option value="">全部状态</option>
                  {Object.entries(PAYIN_STATUS_MAP).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v.label}
                    </option>
                  ))}
                </Select>
              </div>
            </>
          ) : (
            <div>
              <Label>失败阶段</Label>
              <Select value={failStage} onChange={(e) => setFailStage(e.target.value)}>
                <option value="">全部阶段</option>
                {Object.entries(FAIL_STAGE_LABELS).map(([k, v]) => (
                  <option key={k} value={k}>
                    {k} - {v}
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
              setFilterMerchantOrderNo('');
              setFilterMerchantId('');
              setFilterChannel('');
              setFilterCurrency('');
              setFilterStatus('');
              setFailStage('');
              setPage(1);
              setFailPage(1);
            }}
          >
            重置
          </Button>
          <Button
            type="button"
            size="sm"
            onClick={() => {
              if (activeTab === 'orders') {
                setPage(1);
                void loadOrders();
              } else {
                setFailPage(1);
                void loadFails();
              }
            }}
          >
            <Search className="h-3.5 w-3.5" />
            查询
          </Button>
        </div>
      </Card>

      {activeTab === 'orders' ? (
        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                <tr>
                  <th className="px-4 py-3 font-medium">订单号 / 商户单号</th>
                  <th className="px-4 py-3 font-medium">商户 / 方式</th>
                  <th className="px-4 py-3 font-medium">金额 / 实付 / 已退</th>
                  <th className="px-4 py-3 font-medium">手续费 / 利润</th>
                  <th className="px-4 py-3 font-medium">通道 / 风控</th>
                  <th className="px-4 py-3 font-medium">状态 / 通知</th>
                  <th className="px-4 py-3 font-medium">创建时间</th>
                  <th className="px-4 py-3 font-medium text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-apple-divider-soft">
                {orders.length === 0 ? (
                  <tr>
                    <td colSpan={8} className="px-4 py-12 text-center text-apple-ink-muted-48">
                      {loading ? '加载代收订单中…' : '暂无符合条件的代收订单'}
                    </td>
                  </tr>
                ) : (
                  orders.map((o) => {
                    const st = getStatusMeta(PAYIN_STATUS_MAP, o.status);
                    const nst = getStatusMeta(NOTIFY_STATUS_MAP, o.notify_status);
                    const rst = getStatusMeta(RISK_DECISION_MAP, o.risk_decision);
                    const canSyncOrClose = o.status === 1 || o.status === 2;
                    const canRefund = o.status === 4;
                    return (
                      <tr key={o.order_no} className="hover:bg-apple-surface-pearl/70 transition-colors">
                        <td className="px-4 py-3">
                          <div className="font-mono font-semibold text-apple-ink">{o.order_no}</div>
                          <div className="font-mono text-apple-ink-muted-48 mt-0.5">
                            {o.merchant_order_no || '—'}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <div className="font-medium text-apple-ink">
                            {o.merchant_no || `#${o.merchant_id ?? 0}`}
                          </div>
                          <div className="text-apple-ink-muted-48 mt-0.5">
                            {o.method_code || '—'} · {o.country_code || '—'}
                          </div>
                        </td>
                        <td className="px-4 py-3 font-mono">
                          <div className="font-semibold text-apple-ink">
                            {o.amount || '0'} {o.currency}
                          </div>
                          <div className="text-apple-ink-muted-48 mt-0.5">
                            实付 {o.actual_paid_amount || '0'} · 已退 {o.refunded_amount || '0'}
                          </div>
                        </td>
                        <td className="px-4 py-3 font-mono">
                          <div className="text-apple-ink">商户费 {o.merchant_fee || '0'}</div>
                          <div className="text-apple-ink-muted-48 mt-0.5">
                            利润 {o.platform_profit || '0'}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <div className="font-mono text-apple-ink">{o.channel_code || '—'}</div>
                          <div className="mt-1 flex items-center gap-1.5">
                            <Badge tone={rst.tone}>{rst.label}</Badge>
                            {typeof o.risk_score === 'number' && o.risk_score > 0 && (
                              <span className="font-mono text-apple-ink-muted-48">{o.risk_score}分</span>
                            )}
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
                            {canSyncOrClose && (
                              <>
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="secondary"
                                  disabled={actionBusy === o.order_no}
                                  onClick={() => void handleSyncOrder(o.order_no)}
                                >
                                  查单
                                </Button>
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="secondary"
                                  disabled={actionBusy === o.order_no}
                                  onClick={() => {
                                    setCloseTarget(o);
                                    setCloseReason('');
                                  }}
                                >
                                  关单
                                </Button>
                              </>
                            )}
                            {canRefund && (
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                onClick={() => openRefundModal(o)}
                              >
                                <RotateCcw className="h-3.5 w-3.5" />
                                退款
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
          </div>
          <div className="border-t border-apple-hairline px-4 py-3">
            <PaginationBar
              page={page}
              pageSize={pageSize}
              total={orderTotal}
              onPageChange={setPage}
              onPageSizeChange={(next) => {
                setPageSize(next);
                setPage(1);
              }}
            />
          </div>
        </Card>
      ) : (
        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                <tr>
                  <th className="px-4 py-3 font-medium">失败单号 / 商户单号</th>
                  <th className="px-4 py-3 font-medium">商户 / 方式 / 金额</th>
                  <th className="px-4 py-3 font-medium">失败阶段 / 通道</th>
                  <th className="px-4 py-3 font-medium">错误码 / 原因</th>
                  <th className="px-4 py-3 font-medium">发生时间</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-apple-divider-soft">
                {fails.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-4 py-12 text-center text-apple-ink-muted-48">
                      {loading ? '加载失败排查记录中…' : '暂无代收创建失败记录'}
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
                        <div className="font-medium text-apple-ink">
                          {f.merchant_no || `#${f.merchant_id ?? 0}`}
                        </div>
                        <div className="font-mono text-apple-ink-muted-48 mt-0.5">
                          {f.method_code || '—'} · {f.amount || '0'} {f.currency}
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
          </div>
          <div className="border-t border-apple-hairline px-4 py-3">
            <PaginationBar
              page={failPage}
              pageSize={failPageSize}
              total={failTotal}
              onPageChange={setFailPage}
              onPageSizeChange={(next) => {
                setFailPageSize(next);
                setFailPage(1);
              }}
            />
          </div>
        </Card>
      )}

      {/* 订单详情与状态轨迹抽屉 */}
      <Drawer
        open={Boolean(selectedOrder)}
        onClose={() => setSelectedOrder(null)}
        title={`代收订单详情 · ${selectedOrder?.order_no ?? ''}`}
        subtitle={selectedOrder ? `商户单号：${selectedOrder.merchant_order_no || '—'}` : undefined}
        size="lg"
      >
        {selectedOrder && (
          <div className="space-y-5">
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-3 rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-4 text-xs">
              <div>
                <div className="text-apple-ink-muted-48">订单状态</div>
                <div className="mt-1">
                  <Badge tone={getStatusMeta(PAYIN_STATUS_MAP, selectedOrder.status).tone} dot>
                    {getStatusMeta(PAYIN_STATUS_MAP, selectedOrder.status).label}
                  </Badge>
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">交易金额 / 实付</div>
                <div className="mt-1 font-mono font-semibold text-apple-ink">
                  {selectedOrder.amount} / {selectedOrder.actual_paid_amount || '0'} {selectedOrder.currency}
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">已退款 / 结算额</div>
                <div className="mt-1 font-mono text-apple-ink">
                  {selectedOrder.refunded_amount || '0'} / {selectedOrder.settle_amount || '0'}
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">通道 / MID</div>
                <div className="mt-1 font-mono text-apple-ink">
                  {selectedOrder.channel_code || '—'} · {selectedOrder.account_code || '—'}
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">上游订单号</div>
                <div className="mt-1 font-mono text-apple-ink break-all">
                  {selectedOrder.channel_order_no || '—'}
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">利润链（商户费 / 通道成本 / 利润）</div>
                <div className="mt-1 font-mono text-apple-ink">
                  {selectedOrder.merchant_fee || '0'} / {selectedOrder.channel_cost_fee || '0'} /{' '}
                  {selectedOrder.platform_profit || '0'}
                </div>
              </div>
              <div>
                <div className="text-apple-ink-muted-48">支付完成时间</div>
                <div className="mt-1 font-mono text-apple-ink">{formatUtcTime(selectedOrder.paid_at)}</div>
              </div>
              <div className="col-span-2">
                <div className="text-apple-ink-muted-48">失败码 / 原因</div>
                <div className="mt-1 text-apple-ink break-all">
                  {selectedOrder.std_error_code || selectedOrder.raw_error_code || '—'}{' '}
                  {selectedOrder.fail_reason ? `· ${selectedOrder.fail_reason}` : ''}
                </div>
              </div>
            </div>

            <div className="space-y-2.5">
              <h3 className="text-xs font-semibold text-apple-ink">状态变更轨迹 ({orderLogs.length})</h3>
              {logsLoading ? (
                <div className="text-xs text-apple-ink-muted-48">加载状态轨迹中…</div>
              ) : orderLogs.length === 0 ? (
                <div className="rounded-apple-md border border-dashed border-apple-hairline p-6 text-center text-xs text-apple-ink-muted-48">
                  暂无状态流转日志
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

      {/* 人工关单弹窗 */}
      <Modal
        open={Boolean(closeTarget)}
        onClose={() => setCloseTarget(null)}
        title="人工关闭代收订单"
        subtitle={closeTarget ? `订单号：${closeTarget.order_no}` : undefined}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCloseTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={!closeTarget || actionBusy === closeTarget.order_no}
              onClick={() => void handleConfirmClose()}
            >
              <XCircle className="h-4 w-4" />
              确认关单
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Alert tone="amber">仅允许关闭未支付终态订单；关闭后不可逆向恢复。</Alert>
          <div>
            <Label htmlFor="close-reason">关单原因</Label>
            <Textarea
              id="close-reason"
              rows={3}
              placeholder="例如：超时未支付，运营人工核销关单"
              value={closeReason}
              onChange={(e) => setCloseReason(e.target.value)}
            />
          </div>
        </div>
      </Modal>

      {/* 发起退款弹窗 */}
      <Modal
        open={Boolean(refundTarget)}
        onClose={() => setRefundTarget(null)}
        title="发起代收退款"
        subtitle={refundTarget ? `原订单：${refundTarget.order_no}（${refundTarget.currency}）` : undefined}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setRefundTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={!refundTarget || !refundAmount.trim() || actionBusy === refundTarget.order_no}
              onClick={() => void handleSubmitRefund()}
            >
              <RotateCcw className="h-4 w-4" />
              提交退款
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div>
            <Label htmlFor="refund-amount">退款本金金额（支持部分退款，防超退校验）</Label>
            <Input
              id="refund-amount"
              className="font-mono"
              value={refundAmount}
              onChange={(e) => setRefundAmount(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="refund-reason-type">退款原因分类</Label>
            <Select
              id="refund-reason-type"
              value={String(refundReasonType)}
              onChange={(e) => setRefundReasonType(Number(e.target.value))}
            >
              {REFUND_REASON_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label htmlFor="refund-reason-detail">原因补充说明</Label>
            <Textarea
              id="refund-reason-detail"
              rows={3}
              placeholder="填写退款背景或工单号"
              value={refundReasonDetail}
              onChange={(e) => setRefundReasonDetail(e.target.value)}
            />
          </div>
        </div>
      </Modal>
    </div>
  );
}
