import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowRight,
  Ban,
  ChevronDown,
  ChevronUp,
  Download,
  ExternalLink,
  RefreshCw,
  RotateCcw,
  Search,
  Send,
  ShieldAlert,
} from 'lucide-react';
import { adminApi, type ChannelInfo, type CurrencyInfo, type MerchantInfo } from '@/lib/api';
import {
  tradeApi,
  type PayinCardExtInfo,
  type PayinCreateFailInfo,
  type PayinOrderInfo,
  type PayinOrderLogInfo,
} from '@/lib/tradeApi';
import {
  exportRowsToCsv,
  FAIL_STAGE_LABELS,
  formatMoney,
  formatUtcTime,
  getStatusMeta,
  LEDGER_STATUS_MAP,
  NOTIFY_STATUS_MAP,
  ORDER_LOG_OPERATOR_LABELS,
  PAYIN_EVENT_LABELS,
  PAYIN_STATUS_MAP,
  RISK_DECISION_MAP,
  type QuickTimeRange,
} from '@/components/trades/tradeMeta';
import { VerticalTimeline, type TimelineEntry } from '@/components/trades/CaseTimelineDrawer';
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

type SubTab = 'orders' | 'fails';

const METHOD_OPTIONS = ['CARD', 'APPLE_PAY', 'GOOGLE_PAY', 'PIX', 'SPEI', 'SEPA', 'FPX', 'GCASH'];

const THREE_DS_STATUS_LABELS: Record<number, { label: string; tone: 'slate' | 'green' | 'amber' | 'red' | 'indigo' }> = {
  0: { label: '未启用', tone: 'slate' },
  1: { label: '无感通过', tone: 'green' },
  2: { label: 'Challenge 中', tone: 'amber' },
  3: { label: 'Challenge 通过', tone: 'green' },
  4: { label: '3DS 失败', tone: 'red' },
  5: { label: 'TRA 豁免', tone: 'indigo' },
};

const CAPTURE_STATUS_LABELS: Record<number, { label: string; tone: 'slate' | 'amber' | 'indigo' | 'green' | 'red' }> = {
  0: { label: '非预授权 (SALE)', tone: 'slate' },
  1: { label: '待请款', tone: 'amber' },
  2: { label: '部分请款', tone: 'indigo' },
  3: { label: '已全部请款', tone: 'green' },
  4: { label: '已撤销 (VOID)', tone: 'slate' },
};

const FAIL_HANDLE_STATUS_MAP: Record<number, { label: string; tone: 'amber' | 'indigo' | 'green' }> = {
  0: { label: '待跟进', tone: 'amber' },
  1: { label: '处理中', tone: 'indigo' },
  2: { label: '已解决', tone: 'green' },
};

/** 将本地 datetime-local 值格式化为本地时间戳字符串，或转为服务端可解析的 RFC3339 */
function toServerTimeParam(localVal: string): string | undefined {
  const s = localVal.trim();
  if (!s) return undefined;
  const d = new Date(s);
  if (Number.isNaN(d.getTime())) return s;
  return d.toISOString();
}

function formatLocalDateTimeInput(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function PayinOrdersPage() {
  const navigate = useNavigate();
  const [subTab, setSubTab] = useState<SubTab>('orders');
  const [notice, setNotice] = useState<{ tone: 'green' | 'red' | 'amber'; text: string } | null>(null);

  // 基础字典（商户、通道、币种下拉）
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);

  // 代收主订单列表状态
  const [orders, setOrders] = useState<PayinOrderInfo[]>([]);
  const [orderTotal, setOrderTotal] = useState(0);
  const [orderPage, setOrderPage] = useState(1);
  const [orderLoading, setOrderLoading] = useState(false);

  // 代收主订单独立查询条件（每个字段完全独立，绝不混用输入框）
  const [orderNoFilter, setOrderNoFilter] = useState('');
  const [merchantOrderNoFilter, setMerchantOrderNoFilter] = useState('');
  const [channelOrderNoFilter, setChannelOrderNoFilter] = useState('');
  const [merchantIdFilter, setMerchantIdFilter] = useState('');
  const [channelCodeFilter, setChannelCodeFilter] = useState('');
  const [accountCodeFilter, setAccountCodeFilter] = useState('');
  const [methodFilter, setMethodFilter] = useState('');
  const [currencyFilter, setCurrencyFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [notifyFilter, setNotifyFilter] = useState('');
  const [tradeModeFilter, setTradeModeFilter] = useState('');
  const [ledgerStatusFilter, setLedgerStatusFilter] = useState('');
  const [countryCodeFilter, setCountryCodeFilter] = useState('');
  const [memberIdFilter, setMemberIdFilter] = useState('');
  const [platformUserNoFilter, setPlatformUserNoFilter] = useState('');
  const [clientIpFilter, setClientIpFilter] = useState('');
  const [payerNameFilter, setPayerNameFilter] = useState('');
  const [payerEmailFilter, setPayerEmailFilter] = useState('');
  const [quickRange, setQuickRange] = useState<QuickTimeRange>('all');
  const [startAt, setStartAt] = useState('');
  const [endAt, setEndAt] = useState('');
  const [showMoreFilters, setShowMoreFilters] = useState(false);

  // 拉单失败排查列表状态（独立条件）
  const [fails, setFails] = useState<PayinCreateFailInfo[]>([]);
  const [failTotal, setFailTotal] = useState(0);
  const [failPage, setFailPage] = useState(1);
  const [failLoading, setFailLoading] = useState(false);
  const [failNoFilter, setFailNoFilter] = useState('');
  const [failMerchantOrderNo, setFailMerchantOrderNo] = useState('');
  const [failMerchantId, setFailMerchantId] = useState('');
  const [failChannelCode, setFailChannelCode] = useState('');
  const [failStageFilter, setFailStageFilter] = useState('');
  const [failErrorCodeFilter, setFailErrorCodeFilter] = useState('');
  const [failHandleStatusFilter, setFailHandleStatusFilter] = useState('');
  const [failStartAt, setFailStartAt] = useState('');
  const [failEndAt, setFailEndAt] = useState('');

  // 详情抽屉
  const [detailOrder, setDetailOrder] = useState<PayinOrderInfo | null>(null);
  const [detailCardExt, setDetailCardExt] = useState<PayinCardExtInfo | null>(null);
  const [detailLogs, setDetailLogs] = useState<PayinOrderLogInfo[]>([]);
  const [detailLoading, setDetailLoading] = useState(false);
  const [syncingNo, setSyncingNo] = useState('');
  const [resendingNo, setResendingNo] = useState('');

  // 预授权请款 / 撤销弹窗
  const [captureTarget, setCaptureTarget] = useState<PayinOrderInfo | null>(null);
  const [captureAmount, setCaptureAmount] = useState('');
  const [captureRemark, setCaptureRemark] = useState('');
  const [capturing, setCapturing] = useState(false);
  const [voidTarget, setVoidTarget] = useState<PayinOrderInfo | null>(null);
  const [voidReason, setVoidReason] = useState('');
  const [voiding, setVoiding] = useState(false);

  // 人工关单弹窗
  const [closeTarget, setCloseTarget] = useState<PayinOrderInfo | null>(null);
  const [closeReason, setCloseReason] = useState('');
  const [closing, setClosing] = useState(false);

  const [pageSize, setPageSize] = useState(20);

  useEffect(() => {
    void (async () => {
      try {
        const [mRes, chRes, cRes, fCountRes] = await Promise.all([
          adminApi.listMerchants({ page: 1, page_size: 200 }),
          adminApi.listChannels({ page: 1, page_size: 200 }),
          adminApi.listCurrencies({ status: 1 }),
          tradeApi.listPayinCreateFails({ page: 1, page_size: 1 }),
        ]);
        setMerchants(mRes.items ?? []);
        setChannels(chRes.items ?? []);
        setCurrencies(cRes.items ?? []);
        setFailTotal(fCountRes.total ?? 0);
      } catch {
        // 字典加载失败不阻塞主表
      }
    })();
  }, []);

  const merchantMap = useMemo(() => {
    const map = new Map<number, MerchantInfo>();
    for (const m of merchants) {
      if (m.id) map.set(m.id, m);
    }
    return map;
  }, [merchants]);

  const extraFilterCount = useMemo(
    () =>
      [
        platformUserNoFilter,
        countryCodeFilter,
        payerNameFilter,
        payerEmailFilter,
        tradeModeFilter,
        ledgerStatusFilter,
      ].filter((v) => v.trim() !== '').length,
    [
      platformUserNoFilter,
      countryCodeFilter,
      payerNameFilter,
      payerEmailFilter,
      tradeModeFilter,
      ledgerStatusFilter,
    ],
  );

  const loadOrders = useCallback(async () => {
    setOrderLoading(true);
    try {
      const isPendingCombo = statusFilter === 'PENDING';
      const res = await tradeApi.listPayinOrders({
        page: orderPage,
        page_size: pageSize,
        order_no: orderNoFilter.trim() || undefined,
        merchant_order_no: merchantOrderNoFilter.trim() || undefined,
        channel_order_no: channelOrderNoFilter.trim() || undefined,
        merchant_id: merchantIdFilter ? Number(merchantIdFilter) : undefined,
        channel_code: channelCodeFilter || undefined,
        account_code: accountCodeFilter.trim() || undefined,
        method_code: methodFilter || undefined,
        currency: currencyFilter || undefined,
        status: !isPendingCombo && statusFilter ? Number(statusFilter) : undefined,
        statuses: isPendingCombo ? '2,3' : undefined,
        notify_status: notifyFilter !== '' ? Number(notifyFilter) : undefined,
        ledger_status: ledgerStatusFilter !== '' ? Number(ledgerStatusFilter) : undefined,
        trade_mode: tradeModeFilter ? Number(tradeModeFilter) : undefined,
        country_code: countryCodeFilter.trim().toUpperCase() || undefined,
        member_id: memberIdFilter.trim() || undefined,
        platform_user_no: platformUserNoFilter.trim() || undefined,
        client_ip: clientIpFilter.trim() || undefined,
        payer_name: payerNameFilter.trim() || undefined,
        payer_email: payerEmailFilter.trim() || undefined,
        start_time: toServerTimeParam(startAt),
        end_time: toServerTimeParam(endAt),
      });
      setOrders(res.items ?? []);
      setOrderTotal(res.total ?? 0);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载代收订单失败' });
    } finally {
      setOrderLoading(false);
    }
  }, [
    orderPage,
    pageSize,
    orderNoFilter,
    merchantOrderNoFilter,
    channelOrderNoFilter,
    merchantIdFilter,
    channelCodeFilter,
    accountCodeFilter,
    methodFilter,
    currencyFilter,
    statusFilter,
    notifyFilter,
    ledgerStatusFilter,
    tradeModeFilter,
    countryCodeFilter,
    memberIdFilter,
    platformUserNoFilter,
    clientIpFilter,
    payerNameFilter,
    payerEmailFilter,
    startAt,
    endAt,
  ]);

  const loadFails = useCallback(async () => {
    setFailLoading(true);
    try {
      const res = await tradeApi.listPayinCreateFails({
        page: failPage,
        page_size: pageSize,
        fail_no: failNoFilter.trim() || undefined,
        merchant_id: failMerchantId ? Number(failMerchantId) : undefined,
        merchant_order_no: failMerchantOrderNo.trim() || undefined,
        channel_code: failChannelCode || undefined,
        fail_stage: failStageFilter ? Number(failStageFilter) : undefined,
        std_error_code: failErrorCodeFilter.trim() || undefined,
        handle_status: failHandleStatusFilter !== '' ? Number(failHandleStatusFilter) : undefined,
        start_time: toServerTimeParam(failStartAt),
        end_time: toServerTimeParam(failEndAt),
      });
      setFails(res.items ?? []);
      setFailTotal(res.total ?? 0);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载拉单失败记录失败' });
    } finally {
      setFailLoading(false);
    }
  }, [
    failPage,
    pageSize,
    failNoFilter,
    failMerchantId,
    failMerchantOrderNo,
    failChannelCode,
    failStageFilter,
    failErrorCodeFilter,
    failHandleStatusFilter,
    failStartAt,
    failEndAt,
  ]);

  useEffect(() => {
    if (subTab === 'orders') {
      void loadOrders();
    } else {
      void loadFails();
    }
  }, [subTab, loadOrders, loadFails]);

  // 4 宫格 KPI 指标（基于当前查询结果页）
  const kpiStats = useMemo(() => {
    const success = orders.filter((o) => o.status === 4).length;
    const pending = orders.filter((o) => o.status === 2 || o.status === 3).length;
    const notifyFail = orders.filter((o) => o.notify_status === 3).length;
    const rate = orders.length > 0 ? ((success / orders.length) * 100).toFixed(1) : '0.0';
    return { success, pending, notifyFail, rate };
  }, [orders]);

  const applyQuickRange = (range: QuickTimeRange) => {
    setQuickRange(range);
    setOrderPage(1);
    if (range === 'all') {
      setStartAt('');
      setEndAt('');
      return;
    }
    const now = new Date();
    const start = new Date(now);
    if (range === 'today') {
      start.setHours(0, 0, 0, 0);
    } else if (range === '7d') {
      start.setDate(start.getDate() - 7);
      start.setHours(0, 0, 0, 0);
    }
    setStartAt(formatLocalDateTimeInput(start));
    setEndAt(formatLocalDateTimeInput(now));
  };

  const openDetail = async (order: PayinOrderInfo) => {
    setDetailOrder(order);
    setDetailCardExt(null);
    setDetailLogs([]);
    setDetailLoading(true);
    try {
      const [detailRes, logsRes] = await Promise.all([
        tradeApi.getPayinOrder(order.order_no),
        tradeApi.listPayinOrderLogs(order.order_no, 1, 50),
      ]);
      if (detailRes.order) setDetailOrder(detailRes.order);
      setDetailCardExt(detailRes.card_ext ?? null);
      setDetailLogs(logsRes.items ?? []);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '获取订单详情失败' });
    } finally {
      setDetailLoading(false);
    }
  };

  const handleCaptureConfirm = async () => {
    if (!captureTarget) return;
    setCapturing(true);
    try {
      const res = await tradeApi.capturePayinOrder(captureTarget.order_no, {
        capture_amount: captureAmount.trim() || undefined,
        remark: captureRemark.trim() || undefined,
      });
      setNotice({
        tone: res.captured ? 'green' : 'amber',
        text: res.captured
          ? `预授权单 ${captureTarget.order_no} 已请款成功（金额 ${res.captured_amount || captureTarget.amount}）`
          : `预授权单 ${captureTarget.order_no} 请款请求已受理，请稍后查单确认`,
      });
      const targetOrder = res.order ?? captureTarget;
      setCaptureTarget(null);
      setCaptureAmount('');
      setCaptureRemark('');
      await loadOrders();
      if (detailOrder?.order_no === targetOrder.order_no) {
        await openDetail(targetOrder);
      }
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '预授权请款失败' });
    } finally {
      setCapturing(false);
    }
  };

  const handleVoidConfirm = async () => {
    if (!voidTarget) return;
    setVoiding(true);
    try {
      const res = await tradeApi.voidPayinOrder(voidTarget.order_no, voidReason.trim());
      setNotice({
        tone: res.voided ? 'green' : 'amber',
        text: res.voided
          ? `预授权单 ${voidTarget.order_no} 已撤销（VOIDED），持卡人授权额度已释放`
          : `预授权单 ${voidTarget.order_no} 撤销结果待确认`,
      });
      const targetOrder = res.order ?? voidTarget;
      setVoidTarget(null);
      setVoidReason('');
      await loadOrders();
      if (detailOrder?.order_no === targetOrder.order_no) {
        await openDetail(targetOrder);
      }
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '预授权撤销失败' });
    } finally {
      setVoiding(false);
    }
  };

  const handleSync = async (order: PayinOrderInfo) => {
    setSyncingNo(order.order_no);
    setNotice(null);
    try {
      const res = await tradeApi.syncPayinOrder(order.order_no);
      setNotice({
        tone: 'green',
        text: res.transitioned
          ? `订单 ${order.order_no} 查单同步成功，状态已推进更新`
          : `订单 ${order.order_no} 查单完成，当前上游状态无变更`,
      });
      await loadOrders();
      if (detailOrder?.order_no === order.order_no) {
        await openDetail(order);
      }
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '查单同步失败' });
    } finally {
      setSyncingNo('');
    }
  };

  const handleResendNotify = async (order: PayinOrderInfo) => {
    setResendingNo(order.order_no);
    setNotice(null);
    try {
      const res = await tradeApi.resendOrderWebhook({
        order_no: order.order_no,
        biz_domain: 'payin',
      });
      setNotice({
        tone: res.accepted ? 'green' : 'amber',
        text: res.accepted
          ? `订单 ${order.order_no} 商户回调已补发成功${res.notify_no ? `（通知号：${res.notify_no}）` : ''}`
          : `订单 ${order.order_no} 回调已重推，但商户端未返回成功回执，请前往回调日志排查`,
      });
      await loadOrders();
      if (detailOrder?.order_no === order.order_no) {
        await openDetail(order);
      }
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '补发商户回调失败' });
    } finally {
      setResendingNo('');
    }
  };

  const handleCloseConfirm = async () => {
    if (!closeTarget || !closeReason.trim()) return;
    setClosing(true);
    setNotice(null);
    try {
      await tradeApi.closePayinOrder(closeTarget.order_no, closeReason.trim());
      setNotice({ tone: 'green', text: `订单 ${closeTarget.order_no} 已人工关单` });
      const closedNo = closeTarget.order_no;
      setCloseTarget(null);
      setCloseReason('');
      await loadOrders();
      if (detailOrder?.order_no === closedNo) {
        const refreshed = await tradeApi.getPayinOrder(closedNo);
        if (refreshed.order) setDetailOrder(refreshed.order);
        const logs = await tradeApi.listPayinOrderLogs(closedNo, 1, 50);
        setDetailLogs(logs.items ?? []);
      }
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '人工关单失败' });
    } finally {
      setClosing(false);
    }
  };

  const handleExportCsv = () => {
    exportRowsToCsv(
      `payin_orders_${new Date().toISOString().slice(0, 10)}.csv`,
      [
        '平台单号',
        '商户单号',
        '上游单号',
        '商户号',
        '商户用户编号',
        '平台用户编号',
        '付款人IP',
        '支付方式',
        '通道',
        'MID',
        '币种',
        '交易金额',
        '商户手续费',
        '上游成本',
        '平台净利润',
        '已退金额',
        '拒付金额',
        '订单状态',
        '回调状态',
        '创建时间',
      ],
      orders.map((o) => [
        o.order_no,
        o.merchant_order_no || '',
        o.channel_order_no || '',
        o.merchant_no || o.merchant_id || '',
        o.member_id || '',
        o.platform_user_no || '',
        o.client_ip || '',
        o.method_code || '',
        o.channel_code || '',
        o.account_code || '',
        o.currency || '',
        o.amount || '0',
        o.merchant_fee || '0',
        o.channel_cost_fee || '0',
        o.platform_profit || '0',
        o.refunded_amount || '0',
        o.disputed_amount || '0',
        getStatusMeta(PAYIN_STATUS_MAP, o.status).label,
        getStatusMeta(NOTIFY_STATUS_MAP, o.notify_status).label,
        formatUtcTime(o.created_at),
      ]),
    );
  };

  const resetOrderFilters = () => {
    setOrderNoFilter('');
    setMerchantOrderNoFilter('');
    setChannelOrderNoFilter('');
    setMerchantIdFilter('');
    setChannelCodeFilter('');
    setAccountCodeFilter('');
    setMethodFilter('');
    setCurrencyFilter('');
    setStatusFilter('');
    setNotifyFilter('');
    setTradeModeFilter('');
    setLedgerStatusFilter('');
    setCountryCodeFilter('');
    setMemberIdFilter('');
    setPlatformUserNoFilter('');
    setClientIpFilter('');
    setPayerNameFilter('');
    setPayerEmailFilter('');
    setQuickRange('all');
    setStartAt('');
    setEndAt('');
    setOrderPage(1);
  };

  const resetFailFilters = () => {
    setFailNoFilter('');
    setFailMerchantOrderNo('');
    setFailMerchantId('');
    setFailChannelCode('');
    setFailStageFilter('');
    setFailErrorCodeFilter('');
    setFailHandleStatusFilter('');
    setFailStartAt('');
    setFailEndAt('');
    setFailPage(1);
  };

  const onOrderEnter = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter') {
      setOrderPage(1);
      void loadOrders();
    }
  };

  const onFailEnter = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter') {
      setFailPage(1);
      void loadFails();
    }
  };

  const timelineEntries: TimelineEntry[] = useMemo(
    () =>
      detailLogs.map((log, idx) => ({
        id: log.id ?? idx,
        title: PAYIN_EVENT_LABELS[log.event_type ?? 0] ?? `事件 #${log.event_type ?? 0}`,
        badgeText: ORDER_LOG_OPERATOR_LABELS[log.operator_type ?? 1] ?? '系统',
        badgeTone: log.operator_type === 3 ? 'amber' : log.operator_type === 2 ? 'cyan' : 'indigo',
        transition: `${getStatusMeta(PAYIN_STATUS_MAP, log.from_status).label} → ${getStatusMeta(PAYIN_STATUS_MAP, log.to_status).label}`,
        time: formatUtcTime(log.created_at),
        meta: [
          log.channel_code ? `通道：${log.channel_code}` : null,
          log.result_code ? `结果码：${log.result_code}` : null,
          log.trace_id ? `Trace：${log.trace_id}` : null,
        ]
          .filter(Boolean)
          .join(' · '),
        detail: log.remark || undefined,
      })),
    [detailLogs],
  );

  return (
    <div className="space-y-4">
      <PageHeader
        eyebrow={
          <Badge tone="indigo" dot>
            PAYIN ORDERS · trade_payin.t_payin_order
          </Badge>
        }
        title="代收订单"
        subtitle="实时检索全平台代收交易、三方单号与费用毛利拆解；支持按独立单号与多维条件精确查询、查单同步、人工关单及直达售后处理。"
        actions={
          <>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => navigate('/trades/refunds')}
            >
              <RotateCcw className="h-3.5 w-3.5" />
              退款管理
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => navigate('/disputes/pre-disputes')}
            >
              <ShieldAlert className="h-3.5 w-3.5" />
              预拒付
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => navigate('/disputes/chargebacks')}
            >
              <AlertTriangle className="h-3.5 w-3.5" />
              正式拒付
            </Button>
            {subTab === 'orders' && (
              <Button
                type="button"
                size="sm"
                variant="secondary"
                disabled={orders.length === 0}
                onClick={handleExportCsv}
              >
                <Download className="h-3.5 w-3.5" />
                导出 CSV
              </Button>
            )}
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => (subTab === 'orders' ? void loadOrders() : void loadFails())}
              disabled={orderLoading || failLoading}
              aria-label="刷新数据"
            >
              <RefreshCw
                className={`h-3.5 w-3.5 ${orderLoading || failLoading ? 'animate-spin' : ''}`}
              />
              刷新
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

      {/* 主 Tab 紧跟 PageHeader 下方 */}
      <div className="flex flex-wrap items-center gap-2" role="tablist">
        <button
          type="button"
          role="tab"
          aria-selected={subTab === 'orders'}
          onClick={() => setSubTab('orders')}
          className={`inline-flex items-center gap-2 rounded-apple-md border px-4 py-2 text-xs font-semibold transition-all cursor-pointer ${
            subTab === 'orders'
              ? 'border-apple-primary bg-apple-primary/8 text-apple-primary'
              : 'border-apple-hairline bg-apple-canvas text-apple-ink-muted-80 hover:text-apple-ink'
          }`}
        >
          <span>代收主订单</span>
          <span className="font-mono opacity-80">({orderTotal})</span>
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={subTab === 'fails'}
          onClick={() => setSubTab('fails')}
          className={`inline-flex items-center gap-2 rounded-apple-md border px-4 py-2 text-xs font-semibold transition-all cursor-pointer ${
            subTab === 'fails'
              ? 'border-apple-primary bg-apple-primary/8 text-apple-primary'
              : 'border-apple-hairline bg-apple-canvas text-apple-ink-muted-80 hover:text-apple-ink'
          }`}
        >
          <span>拉单失败排查</span>
          <span className="font-mono opacity-80">({failTotal})</span>
        </button>
      </div>

      {subTab === 'orders' ? (
        <div className="space-y-4">
          {/* 4 宫格 KPI 卡片 */}
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5">
            <StatCard
              label="代收总订单"
              badge={<Badge tone="indigo">全币种</Badge>}
              value={orderTotal}
              footer={
                <div className="flex items-center justify-between gap-2 text-apple-ink-muted-80">
                  <span>本页成功率 {kpiStats.rate}%</span>
                  <span className="text-apple-ink-muted-48">含直扣与预授权</span>
                </div>
              }
            />
            <StatCard
              label="交易成功单数（本页）"
              badge={
                <Badge tone="green" dot>
                  已入账
                </Badge>
              }
              value={<span className="text-emerald-700">{kpiStats.success}</span>}
              footer={
                <div className="flex items-center justify-between gap-2">
                  <span className="text-apple-ink-muted-48">自动生成六池分录</span>
                  <button
                    type="button"
                    className="inline-flex items-center gap-0.5 font-semibold text-emerald-700 hover:underline cursor-pointer"
                    onClick={() => {
                      setStatusFilter('4');
                      setNotifyFilter('');
                      setOrderPage(1);
                    }}
                  >
                    仅看成功
                    <ArrowRight className="h-3 w-3" />
                  </button>
                </div>
              }
            />
            <StatCard
              label="支付中 / 预授权待请款"
              badge={
                <Badge tone="amber" dot>
                  待跟进
                </Badge>
              }
              value={<span className="text-amber-700">{kpiStats.pending}</span>}
              footer={
                <div className="flex items-center justify-between gap-2">
                  <span className="text-apple-ink-muted-48">支持查单同步或关单</span>
                  <button
                    type="button"
                    className="inline-flex items-center gap-0.5 font-semibold text-amber-700 hover:underline cursor-pointer"
                    onClick={() => {
                      setStatusFilter('PENDING');
                      setNotifyFilter('');
                      setOrderPage(1);
                    }}
                  >
                    仅看待处理
                    <ArrowRight className="h-3 w-3" />
                  </button>
                </div>
              }
            />
            <StatCard
              label="回调失败待补发"
              badge={
                <Badge tone="red" dot>
                  Notify Fail
                </Badge>
              }
              value={
                <span className={kpiStats.notifyFail > 0 ? 'text-rose-700' : ''}>
                  {kpiStats.notifyFail}
                </span>
              }
              footer={
                <div className="flex items-center justify-between gap-2">
                  <span className="text-apple-ink-muted-48">阶梯重试 / 人工排查</span>
                  <button
                    type="button"
                    className="inline-flex items-center gap-0.5 font-semibold text-rose-700 hover:underline cursor-pointer"
                    onClick={() => {
                      setStatusFilter('');
                      setNotifyFilter('3');
                      setOrderPage(1);
                    }}
                  >
                    仅看失败
                    <ArrowRight className="h-3 w-3" />
                  </button>
                </div>
              }
            />
          </div>

          {/* 多维独立查询条件卡片（每个条件独立控件，全量透传后端 SQL 精确过滤） */}
          <Card className="p-4 space-y-3.5">
            {/* 常驻 3 行 × 4 列独立查询网格 */}
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
              <div>
                <Label htmlFor="q-order-no" className="mb-1">
                  平台订单号
                </Label>
                <Input
                  id="q-order-no"
                  className="h-9 text-xs font-mono"
                  value={orderNoFilter}
                  onChange={(e) => setOrderNoFilter(e.target.value)}
                  onKeyDown={onOrderEnter}
                  placeholder="精确输入平台单号 (PI...)"
                />
              </div>

              <div>
                <Label htmlFor="q-merchant-order-no" className="mb-1">
                  商户订单号
                </Label>
                <Input
                  id="q-merchant-order-no"
                  className="h-9 text-xs font-mono"
                  value={merchantOrderNoFilter}
                  onChange={(e) => setMerchantOrderNoFilter(e.target.value)}
                  onKeyDown={onOrderEnter}
                  placeholder="精确输入商户单号"
                />
              </div>

              <div>
                <Label htmlFor="q-channel-order-no" className="mb-1">
                  上游订单号
                </Label>
                <Input
                  id="q-channel-order-no"
                  className="h-9 text-xs font-mono"
                  value={channelOrderNoFilter}
                  onChange={(e) => setChannelOrderNoFilter(e.target.value)}
                  onKeyDown={onOrderEnter}
                  placeholder="精确输入上游渠道单号"
                />
              </div>

              <div>
                <Label htmlFor="q-merchant" className="mb-1">
                  商户
                </Label>
                <Select
                  id="q-merchant"
                  className="h-9 text-xs"
                  value={merchantIdFilter}
                  onChange={(e) => {
                    setMerchantIdFilter(e.target.value);
                    setOrderPage(1);
                  }}
                >
                  <option value="">全部商户</option>
                  {merchants.map((m) => (
                    <option key={m.id} value={String(m.id)}>
                      {m.merchant_no} · {m.merchant_name}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <Label htmlFor="q-member-id" className="mb-1">
                  商户用户编号
                </Label>
                <Input
                  id="q-member-id"
                  className="h-9 text-xs font-mono"
                  value={memberIdFilter}
                  onChange={(e) => setMemberIdFilter(e.target.value)}
                  onKeyDown={onOrderEnter}
                  placeholder="精确输入商户用户编号 (member_id)"
                />
              </div>

              <div>
                <Label htmlFor="q-client-ip" className="mb-1">
                  付款人 IP
                </Label>
                <Input
                  id="q-client-ip"
                  className="h-9 text-xs font-mono"
                  value={clientIpFilter}
                  onChange={(e) => setClientIpFilter(e.target.value)}
                  onKeyDown={onOrderEnter}
                  placeholder="精确输入付款人 IP，如 203.0.113.10"
                />
              </div>

              <div>
                <Label htmlFor="q-channel" className="mb-1">
                  上游通道
                </Label>
                <Select
                  id="q-channel"
                  className="h-9 text-xs font-mono"
                  value={channelCodeFilter}
                  onChange={(e) => {
                    setChannelCodeFilter(e.target.value);
                    setOrderPage(1);
                  }}
                >
                  <option value="">全部通道</option>
                  {channels.map((ch) => (
                    <option key={ch.channel_code} value={ch.channel_code}>
                      {ch.channel_code} · {ch.channel_name}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <Label htmlFor="q-account-code" className="mb-1">
                  通道账户 / MID
                </Label>
                <Input
                  id="q-account-code"
                  className="h-9 text-xs font-mono"
                  value={accountCodeFilter}
                  onChange={(e) => setAccountCodeFilter(e.target.value)}
                  onKeyDown={onOrderEnter}
                  placeholder="输入通道账户编码"
                />
              </div>

              <div>
                <Label htmlFor="q-method" className="mb-1">
                  支付方式
                </Label>
                <Select
                  id="q-method"
                  className="h-9 text-xs font-mono"
                  value={methodFilter}
                  onChange={(e) => {
                    setMethodFilter(e.target.value);
                    setOrderPage(1);
                  }}
                >
                  <option value="">全部支付方式</option>
                  {METHOD_OPTIONS.map((code) => (
                    <option key={code} value={code}>
                      {code}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <Label htmlFor="q-currency" className="mb-1">
                  交易币种
                </Label>
                <Select
                  id="q-currency"
                  className="h-9 text-xs font-mono"
                  value={currencyFilter}
                  onChange={(e) => {
                    setCurrencyFilter(e.target.value);
                    setOrderPage(1);
                  }}
                >
                  <option value="">全部币种</option>
                  {currencies.map((c) => (
                    <option key={c.code} value={c.code}>
                      {c.code}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <Label htmlFor="q-status" className="mb-1">
                  订单状态
                </Label>
                <Select
                  id="q-status"
                  className="h-9 text-xs"
                  value={statusFilter}
                  onChange={(e) => {
                    setStatusFilter(e.target.value);
                    setOrderPage(1);
                  }}
                >
                  <option value="">全部状态</option>
                  <option value="PENDING">支付中 / 预授权待请款</option>
                  {Object.entries(PAYIN_STATUS_MAP).map(([k, v]) => (
                    <option key={k} value={k}>
                      {k} · {v.label}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <Label htmlFor="q-notify" className="mb-1">
                  回调状态
                </Label>
                <Select
                  id="q-notify"
                  className="h-9 text-xs"
                  value={notifyFilter}
                  onChange={(e) => {
                    setNotifyFilter(e.target.value);
                    setOrderPage(1);
                  }}
                >
                  <option value="">全部回调状态</option>
                  {Object.entries(NOTIFY_STATUS_MAP).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v.label}
                    </option>
                  ))}
                </Select>
              </div>
            </div>

            {/* 可展开的高级独立条件（平台用户编号 / 国家 / 付款人姓名 / 付款人邮箱 / 交易模式 / 入账状态） */}
            {showMoreFilters && (
              <div className="pt-3 border-t border-apple-divider-soft grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
                <div>
                  <Label htmlFor="q-platform-user-no" className="mb-1">
                    平台用户编号
                  </Label>
                  <Input
                    id="q-platform-user-no"
                    className="h-9 text-xs font-mono"
                    value={platformUserNoFilter}
                    onChange={(e) => setPlatformUserNoFilter(e.target.value)}
                    onKeyDown={onOrderEnter}
                    placeholder="精确输入平台用户号 (EU...)"
                  />
                </div>

                <div>
                  <Label htmlFor="q-country" className="mb-1">
                    交易国家码 (ISO-2)
                  </Label>
                  <Input
                    id="q-country"
                    className="h-9 text-xs font-mono uppercase"
                    maxLength={2}
                    value={countryCodeFilter}
                    onChange={(e) => setCountryCodeFilter(e.target.value)}
                    onKeyDown={onOrderEnter}
                    placeholder="如 US / BR / GB"
                  />
                </div>

                <div>
                  <Label htmlFor="q-payer-name" className="mb-1">
                    付款人姓名
                  </Label>
                  <Input
                    id="q-payer-name"
                    className="h-9 text-xs"
                    value={payerNameFilter}
                    onChange={(e) => setPayerNameFilter(e.target.value)}
                    onKeyDown={onOrderEnter}
                    placeholder="输入付款人姓名"
                  />
                </div>

                <div>
                  <Label htmlFor="q-payer-email" className="mb-1">
                    付款人邮箱
                  </Label>
                  <Input
                    id="q-payer-email"
                    className="h-9 text-xs font-mono"
                    value={payerEmailFilter}
                    onChange={(e) => setPayerEmailFilter(e.target.value)}
                    onKeyDown={onOrderEnter}
                    placeholder="输入付款人邮箱"
                  />
                </div>

                <div>
                  <Label htmlFor="q-trade-mode" className="mb-1">
                    交易模式
                  </Label>
                  <Select
                    id="q-trade-mode"
                    className="h-9 text-xs"
                    value={tradeModeFilter}
                    onChange={(e) => {
                      setTradeModeFilter(e.target.value);
                      setOrderPage(1);
                    }}
                  >
                    <option value="">全部模式</option>
                    <option value="1">1 · SALE 直接扣款</option>
                    <option value="2">2 · AUTH_ONLY 预授权</option>
                  </Select>
                </div>

                <div>
                  <Label htmlFor="q-ledger-status" className="mb-1">
                    账务入账状态
                  </Label>
                  <Select
                    id="q-ledger-status"
                    className="h-9 text-xs"
                    value={ledgerStatusFilter}
                    onChange={(e) => {
                      setLedgerStatusFilter(e.target.value);
                      setOrderPage(1);
                    }}
                  >
                    <option value="">全部入账状态</option>
                    {Object.entries(LEDGER_STATUS_MAP).map(([k, v]) => (
                      <option key={k} value={k}>
                        {v.label}
                      </option>
                    ))}
                  </Select>
                </div>
              </div>
            )}

            {/* 底部时间区间与查询操作行 */}
            <div className="pt-3 border-t border-apple-divider-soft flex flex-wrap items-center justify-between gap-3 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-apple-ink-muted-48 font-medium">下单时间：</span>
                {(
                  [
                    ['all', '全部'],
                    ['today', '今天'],
                    ['7d', '近 7 天'],
                  ] as const
                ).map(([val, label]) => (
                  <button
                    key={val}
                    type="button"
                    onClick={() => applyQuickRange(val)}
                    className={`rounded-apple-sm border px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer ${
                      quickRange === val
                        ? 'border-apple-primary bg-apple-primary/8 text-apple-primary font-semibold'
                        : 'border-apple-hairline bg-apple-canvas text-apple-ink-muted-80 hover:text-apple-ink'
                    }`}
                  >
                    {label}
                  </button>
                ))}
                <span className="text-apple-ink-muted-48 ml-1">起</span>
                <input
                  type="datetime-local"
                  value={startAt}
                  onChange={(e) => {
                    setStartAt(e.target.value);
                    setQuickRange('all');
                    setOrderPage(1);
                  }}
                  className="h-8 rounded-apple-sm border border-apple-hairline bg-apple-canvas px-2.5 font-mono text-xs text-apple-ink focus:border-apple-primary-focus focus:outline-none"
                />
                <span className="text-apple-ink-muted-48">至</span>
                <input
                  type="datetime-local"
                  value={endAt}
                  onChange={(e) => {
                    setEndAt(e.target.value);
                    setQuickRange('all');
                    setOrderPage(1);
                  }}
                  className="h-8 rounded-apple-sm border border-apple-hairline bg-apple-canvas px-2.5 font-mono text-xs text-apple-ink focus:border-apple-primary-focus focus:outline-none"
                />
              </div>

              <div className="flex flex-wrap items-center gap-2 ml-auto">
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  onClick={() => setShowMoreFilters((v) => !v)}
                >
                  {showMoreFilters ? (
                    <ChevronUp className="h-3.5 w-3.5" />
                  ) : (
                    <ChevronDown className="h-3.5 w-3.5" />
                  )}
                  更多条件
                  {extraFilterCount > 0 && (
                    <span className="ml-1 rounded-apple-full bg-apple-primary/15 px-1.5 py-0.5 text-xs font-mono text-apple-primary leading-none">
                      {extraFilterCount}
                    </span>
                  )}
                </Button>
                <Button type="button" size="sm" variant="secondary" onClick={resetOrderFilters}>
                  重置
                </Button>
                <Button
                  type="button"
                  size="sm"
                  onClick={() => {
                    setOrderPage(1);
                    void loadOrders();
                  }}
                >
                  <Search className="h-3.5 w-3.5" />
                  查询
                </Button>
              </div>
            </div>
          </Card>

          {/* 6 列代收订单表 */}
          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                  <tr>
                    <th className="px-4 py-3 font-semibold">平台单号 / 商户单号 / 上游单号</th>
                    <th className="px-4 py-3 font-semibold">商户与产品 / 通道</th>
                    <th className="px-4 py-3 font-semibold">交易金额与毛利</th>
                    <th className="px-4 py-3 font-semibold">订单状态 / 回调状态</th>
                    <th className="px-4 py-3 font-semibold">售后标记（退款 / 拒付）</th>
                    <th className="px-4 py-3 font-semibold text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft">
                  {orderLoading ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        正在加载代收订单…
                      </td>
                    </tr>
                  ) : orders.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        暂无匹配的代收订单
                      </td>
                    </tr>
                  ) : (
                    orders.map((o) => {
                      const st = getStatusMeta(PAYIN_STATUS_MAP, o.status);
                      const nf = getStatusMeta(NOTIFY_STATUS_MAP, o.notify_status);
                      const merchant = o.merchant_id ? merchantMap.get(o.merchant_id) : undefined;
                      const refundedVal = Number(o.refunded_amount || 0);
                      const disputedVal = Number(o.disputed_amount || 0);
                      return (
                        <tr
                          key={o.order_no}
                          onClick={() => void openDetail(o)}
                          className="hover:bg-apple-surface-pearl/70 transition-colors cursor-pointer"
                        >
                          <td className="px-4 py-3 align-top font-mono">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="font-semibold text-apple-primary hover:underline">
                                {o.order_no}
                              </span>
                              {o.trade_mode === 2 && <Badge tone="indigo">预授权</Badge>}
                              {o.channel_code === 'SANDBOX' && <Badge tone="amber">沙盒</Badge>}
                            </div>
                            <div className="text-apple-ink-muted-80 mt-0.5">
                              商：{o.merchant_order_no || '—'}
                            </div>
                            <div className="text-apple-ink-muted-48">
                              上：{o.channel_order_no || '—'} · {formatUtcTime(o.created_at)}
                            </div>
                          </td>
                          <td className="px-4 py-3 align-top">
                            <div className="font-semibold text-apple-ink">
                              <span className="font-mono text-apple-primary">
                                {merchant?.merchant_no || o.merchant_no || `#${o.merchant_id ?? '—'}`}
                              </span>
                              {merchant?.merchant_name ? ` · ${merchant.merchant_name}` : ''}
                            </div>
                            <div className="mt-1 flex flex-wrap items-center gap-1.5">
                              <Badge tone="indigo" className="font-mono">
                                {o.method_code || '—'}
                              </Badge>
                              <span className="font-mono text-apple-ink-muted-80">
                                {o.channel_code || '未路由'}
                                {o.account_code ? ` / ${o.account_code}` : ''}
                              </span>
                            </div>
                          </td>
                          <td className="px-4 py-3 align-top font-mono tabular-nums">
                            <div className="text-sm font-semibold text-apple-ink">
                              {formatMoney(o.amount)} {o.currency || ''}
                            </div>
                            <div className="text-apple-ink-muted-48 mt-0.5">
                              收 {formatMoney(o.merchant_fee)} / 本 {formatMoney(o.channel_cost_fee)}
                            </div>
                            <div className="text-emerald-700 font-semibold">
                              净利 +{formatMoney(o.platform_profit)} {o.currency || ''}
                            </div>
                          </td>
                          <td className="px-4 py-3 align-top space-y-1.5">
                            <div>
                              <Badge tone={st.tone} dot>
                                {st.label}
                              </Badge>
                            </div>
                            <div>
                              <Badge tone={nf.tone}>回调：{nf.label}</Badge>
                            </div>
                          </td>
                          <td className="px-4 py-3 align-top font-mono space-y-0.5">
                            {refundedVal > 0 && (
                              <div className="font-semibold text-amber-700">
                                已退 {formatMoney(o.refunded_amount)} {o.currency || ''}
                              </div>
                            )}
                            {disputedVal > 0 && (
                              <div className="font-semibold text-rose-700">
                                拒付 {formatMoney(o.disputed_amount)} {o.currency || ''}
                              </div>
                            )}
                            {refundedVal <= 0 && disputedVal <= 0 && (
                              <span className="text-apple-ink-muted-48">无售后争议</span>
                            )}
                          </td>
                          <td
                            className="px-4 py-3 align-top text-right whitespace-nowrap"
                            onClick={(e) => e.stopPropagation()}
                          >
                            <Button
                              type="button"
                              size="sm"
                              variant="secondary"
                              onClick={() => void openDetail(o)}
                            >
                              详情与操作
                            </Button>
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
                page={orderPage}
                pageSize={pageSize}
                total={orderTotal}
                onPageChange={setOrderPage}
                onPageSizeChange={(next) => {
                  setPageSize(next);
                  setOrderPage(1);
                }}
              />
            </div>
          </Card>
        </div>
      ) : (
        <div className="space-y-4">
          {/* 拉单失败排查独立多条件筛选卡 */}
          <Card className="p-4 space-y-3.5">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
              <div>
                <Label htmlFor="qf-fail-no" className="mb-1">
                  失败编号
                </Label>
                <Input
                  id="qf-fail-no"
                  className="h-9 text-xs font-mono"
                  value={failNoFilter}
                  onChange={(e) => setFailNoFilter(e.target.value)}
                  onKeyDown={onFailEnter}
                  placeholder="精确输入失败编号"
                />
              </div>

              <div>
                <Label htmlFor="qf-morder" className="mb-1">
                  商户订单号
                </Label>
                <Input
                  id="qf-morder"
                  className="h-9 text-xs font-mono"
                  value={failMerchantOrderNo}
                  onChange={(e) => setFailMerchantOrderNo(e.target.value)}
                  onKeyDown={onFailEnter}
                  placeholder="精确输入商户单号"
                />
              </div>

              <div>
                <Label htmlFor="qf-merchant" className="mb-1">
                  商户
                </Label>
                <Select
                  id="qf-merchant"
                  className="h-9 text-xs"
                  value={failMerchantId}
                  onChange={(e) => {
                    setFailMerchantId(e.target.value);
                    setFailPage(1);
                  }}
                >
                  <option value="">全部商户</option>
                  {merchants.map((m) => (
                    <option key={m.id} value={String(m.id)}>
                      {m.merchant_no} · {m.merchant_name}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <Label htmlFor="qf-channel" className="mb-1">
                  上游通道
                </Label>
                <Select
                  id="qf-channel"
                  className="h-9 text-xs font-mono"
                  value={failChannelCode}
                  onChange={(e) => {
                    setFailChannelCode(e.target.value);
                    setFailPage(1);
                  }}
                >
                  <option value="">全部通道</option>
                  {channels.map((ch) => (
                    <option key={ch.channel_code} value={ch.channel_code}>
                      {ch.channel_code} · {ch.channel_name}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <Label htmlFor="qf-stage" className="mb-1">
                  失败阶段
                </Label>
                <Select
                  id="qf-stage"
                  className="h-9 text-xs"
                  value={failStageFilter}
                  onChange={(e) => {
                    setFailStageFilter(e.target.value);
                    setFailPage(1);
                  }}
                >
                  <option value="">全部阶段</option>
                  {Object.entries(FAIL_STAGE_LABELS).map(([k, v]) => (
                    <option key={k} value={k}>
                      {k} · {v}
                    </option>
                  ))}
                </Select>
              </div>

              <div>
                <Label htmlFor="qf-err-code" className="mb-1">
                  标准错误码
                </Label>
                <Input
                  id="qf-err-code"
                  className="h-9 text-xs font-mono"
                  value={failErrorCodeFilter}
                  onChange={(e) => setFailErrorCodeFilter(e.target.value)}
                  onKeyDown={onFailEnter}
                  placeholder="精确输入标准错误码"
                />
              </div>

              <div>
                <Label htmlFor="qf-handle" className="mb-1">
                  运营跟进状态
                </Label>
                <Select
                  id="qf-handle"
                  className="h-9 text-xs"
                  value={failHandleStatusFilter}
                  onChange={(e) => {
                    setFailHandleStatusFilter(e.target.value);
                    setFailPage(1);
                  }}
                >
                  <option value="">全部跟进状态</option>
                  <option value="0">待跟进</option>
                  <option value="1">处理中</option>
                  <option value="2">已解决</option>
                </Select>
              </div>
            </div>

            <div className="pt-3 border-t border-apple-divider-soft flex flex-wrap items-center justify-between gap-3 text-xs">
              <div className="flex flex-wrap items-center gap-2 text-apple-ink-muted-48">
                <span className="font-medium">发生时间：</span>
                <span>起</span>
                <input
                  type="datetime-local"
                  value={failStartAt}
                  onChange={(e) => {
                    setFailStartAt(e.target.value);
                    setFailPage(1);
                  }}
                  className="h-8 rounded-apple-sm border border-apple-hairline bg-apple-canvas px-2.5 font-mono text-xs text-apple-ink focus:border-apple-primary-focus focus:outline-none"
                />
                <span>至</span>
                <input
                  type="datetime-local"
                  value={failEndAt}
                  onChange={(e) => {
                    setFailEndAt(e.target.value);
                    setFailPage(1);
                  }}
                  className="h-8 rounded-apple-sm border border-apple-hairline bg-apple-canvas px-2.5 font-mono text-xs text-apple-ink focus:border-apple-primary-focus focus:outline-none"
                />
              </div>

              <div className="flex items-center gap-2 ml-auto">
                <Button type="button" size="sm" variant="secondary" onClick={resetFailFilters}>
                  重置
                </Button>
                <Button
                  type="button"
                  size="sm"
                  onClick={() => {
                    setFailPage(1);
                    void loadFails();
                  }}
                >
                  <Search className="h-3.5 w-3.5" />
                  查询
                </Button>
              </div>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                  <tr>
                    <th className="px-4 py-3 font-semibold">失败编号 / 时间</th>
                    <th className="px-4 py-3 font-semibold">商户与请求金额</th>
                    <th className="px-4 py-3 font-semibold">失败阶段与错误码</th>
                    <th className="px-4 py-3 font-semibold">失败原因</th>
                    <th className="px-4 py-3 font-semibold">上游通道</th>
                    <th className="px-4 py-3 font-semibold">跟进状态</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft">
                  {failLoading ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        正在加载拉单失败记录…
                      </td>
                    </tr>
                  ) : fails.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        暂无拉单失败记录
                      </td>
                    </tr>
                  ) : (
                    fails.map((f, idx) => {
                      const hs = FAIL_HANDLE_STATUS_MAP[f.handle_status ?? 0] ?? FAIL_HANDLE_STATUS_MAP[0];
                      return (
                        <tr key={f.fail_no || idx} className="hover:bg-apple-surface-pearl/70">
                          <td className="px-4 py-3 font-mono">
                            <div className="font-semibold text-rose-700">{f.fail_no || '—'}</div>
                            <div className="text-apple-ink-muted-48 mt-0.5">
                              {formatUtcTime(f.created_at)}
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            <div className="font-semibold text-apple-ink">
                              <span className="font-mono text-apple-primary">
                                {f.merchant_no || `#${f.merchant_id ?? 0}`}
                              </span>
                            </div>
                            <div className="font-mono text-apple-ink-muted-80 mt-0.5">
                              {f.merchant_order_no || '—'} · {formatMoney(f.amount)} {f.currency || ''}
                              {f.method_code ? ` (${f.method_code})` : ''}
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            <Badge tone="amber">
                              {FAIL_STAGE_LABELS[f.fail_stage ?? 0] ?? `阶段(${f.fail_stage ?? 0})`}
                            </Badge>
                            <div className="mt-1 font-mono text-rose-700">
                              {f.std_error_code || '—'}
                              {f.raw_error_code ? ` (${f.raw_error_code})` : ''}
                            </div>
                          </td>
                          <td className="px-4 py-3 max-w-md text-apple-ink-muted-80 break-all">
                            {f.fail_reason || '—'}
                          </td>
                          <td className="px-4 py-3 font-mono text-apple-ink-muted-48">
                            {f.channel_code || '未请求上游'}
                          </td>
                          <td className="px-4 py-3">
                            <Badge tone={hs.tone} dot>
                              {hs.label}
                            </Badge>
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
                page={failPage}
                pageSize={pageSize}
                total={failTotal}
                onPageChange={setFailPage}
                onPageSizeChange={(next) => {
                  setPageSize(next);
                  setFailPage(1);
                }}
              />
            </div>
          </Card>
        </div>
      )}

      {/* 订单详情与操作抽屉 */}
      <Drawer
        open={Boolean(detailOrder)}
        onClose={() => setDetailOrder(null)}
        title={detailOrder?.order_no ?? ''}
        subtitle={
          detailOrder
            ? `商户单号 ${detailOrder.merchant_order_no || '—'} · 通道 ${detailOrder.channel_code || '未路由'}`
            : ''
        }
        badge={
          detailOrder ? (
            <div className="flex items-center gap-1.5">
              <Badge tone={getStatusMeta(PAYIN_STATUS_MAP, detailOrder.status).tone} dot>
                {getStatusMeta(PAYIN_STATUS_MAP, detailOrder.status).label}
              </Badge>
              <Badge tone="slate">
                {detailOrder.trade_mode === 2 ? 'AUTH_ONLY 预授权' : 'SALE 直接扣款'}
              </Badge>
            </div>
          ) : undefined
        }
        size="lg"
        footer={
          detailOrder ? (
            <div className="w-full flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                {(detailOrder.status === 1 || detailOrder.status === 2 || detailOrder.status === 3) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="secondary"
                    disabled={syncingNo === detailOrder.order_no}
                    onClick={() => void handleSync(detailOrder)}
                  >
                    <RefreshCw
                      className={`h-3.5 w-3.5 ${syncingNo === detailOrder.order_no ? 'animate-spin' : ''}`}
                    />
                    查单同步上游状态
                  </Button>
                )}
                {(detailOrder.status === 1 || detailOrder.status === 2) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="danger"
                    onClick={() => {
                      setCloseTarget(detailOrder);
                      setCloseReason('');
                    }}
                  >
                    <Ban className="h-3.5 w-3.5" />
                    人工关单
                  </Button>
                )}
                {detailOrder.status === 3 && (
                  <>
                    <Button
                      type="button"
                      size="sm"
                      onClick={() => {
                        setCaptureTarget(detailOrder);
                        setCaptureAmount(detailOrder.amount ?? '');
                        setCaptureRemark('');
                      }}
                    >
                      <ArrowRight className="h-3.5 w-3.5" />
                      预授权请款 (Capture)
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="danger"
                      onClick={() => {
                        setVoidTarget(detailOrder);
                        setVoidReason('');
                      }}
                    >
                      <Ban className="h-3.5 w-3.5" />
                      撤销预授权 (Void)
                    </Button>
                  </>
                )}
                {(detailOrder.status === 4 || detailOrder.status === 5 || detailOrder.status === 6) &&
                  (detailOrder.notify_url || (detailOrder.notify_status ?? 0) > 0) && (
                    <Button
                      type="button"
                      size="sm"
                      variant="secondary"
                      disabled={resendingNo === detailOrder.order_no}
                      onClick={() => void handleResendNotify(detailOrder)}
                    >
                      <Send className="h-3.5 w-3.5" />
                      {resendingNo === detailOrder.order_no ? '补发中…' : '补发商户回调'}
                    </Button>
                  )}
                {detailOrder.status === 4 && (
                  <Button
                    type="button"
                    size="sm"
                    onClick={() => {
                      const no = detailOrder.order_no;
                      setDetailOrder(null);
                      navigate(`/trades/refunds?create_order=${encodeURIComponent(no)}`);
                    }}
                  >
                    <RotateCcw className="h-3.5 w-3.5" />
                    发起退款
                  </Button>
                )}
              </div>
              <Button type="button" size="sm" variant="secondary" onClick={() => setDetailOrder(null)}>
                关闭
              </Button>
            </div>
          ) : undefined
        }
      >
        {detailOrder && (
          <div className="space-y-5">
            {/* 顶部 5 列毛利拆解条 */}
            <div className="grid grid-cols-2 sm:grid-cols-5 gap-2.5">
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-xs text-apple-ink-muted-48">交易金额</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(detailOrder.amount, detailOrder.currency)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-xs text-apple-ink-muted-48">商户手续费</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(detailOrder.merchant_fee)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-xs text-apple-ink-muted-48">上游成本</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(detailOrder.channel_cost_fee)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-xs text-apple-ink-muted-48">代理分润</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(detailOrder.agent_commission)}
                </div>
              </div>
              <div className="rounded-apple-md border border-emerald-200 bg-emerald-50/70 px-3 py-2.5">
                <div className="text-xs text-emerald-700 font-medium">平台净利润</div>
                <div className="mt-1 font-mono text-sm font-semibold text-emerald-800 tabular-nums">
                  +{formatMoney(detailOrder.platform_profit)}
                </div>
              </div>
            </div>

            {detailOrder.fail_reason && (
              <Alert tone="red">
                失败诊断：{detailOrder.std_error_code || 'ERR'}
                {detailOrder.raw_error_code ? ` (${detailOrder.raw_error_code})` : ''} —{' '}
                {detailOrder.fail_reason}
              </Alert>
            )}

            {/* 3x3 核心字段 KV 网格 */}
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 text-xs">
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">商户订单号</div>
                <div className="mt-0.5 font-mono text-apple-ink break-all">
                  {detailOrder.merchant_order_no || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">上游订单号</div>
                <div className="mt-0.5 font-mono text-apple-ink break-all">
                  {detailOrder.channel_order_no || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">路由通道 / MID</div>
                <div className="mt-0.5 font-mono text-apple-ink">
                  {detailOrder.channel_code || '—'} / {detailOrder.account_code || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">付款人 / 商户用户编号</div>
                <div className="mt-0.5 text-apple-ink break-all">
                  {detailOrder.payer_name || '—'}
                  {detailOrder.member_id ? ` (${detailOrder.member_id})` : ''}
                </div>
                {detailOrder.platform_user_no && (
                  <div className="font-mono text-apple-ink-muted-48 truncate">
                    平台号：{detailOrder.platform_user_no}
                  </div>
                )}
                {detailOrder.payer_email && (
                  <div className="font-mono text-apple-ink-muted-48 truncate">
                    {detailOrder.payer_email}
                  </div>
                )}
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">来源 IP / 风控决策</div>
                <div className="mt-0.5 font-mono text-apple-ink">
                  {detailOrder.client_ip || '—'} · Score {detailOrder.risk_score ?? 0}
                </div>
                <div className="mt-1">
                  <Badge tone={getStatusMeta(RISK_DECISION_MAP, detailOrder.risk_decision).tone}>
                    {getStatusMeta(RISK_DECISION_MAP, detailOrder.risk_decision).label}
                  </Badge>
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">账务入账 / 回调状态</div>
                <div className="mt-1 flex flex-wrap gap-1">
                  <Badge tone={getStatusMeta(LEDGER_STATUS_MAP, detailOrder.ledger_status).tone}>
                    {getStatusMeta(LEDGER_STATUS_MAP, detailOrder.ledger_status).label}
                  </Badge>
                  <Badge tone={getStatusMeta(NOTIFY_STATUS_MAP, detailOrder.notify_status).tone}>
                    {getStatusMeta(NOTIFY_STATUS_MAP, detailOrder.notify_status).label}
                  </Badge>
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">商户结算净额</div>
                <div className="mt-0.5 font-mono font-medium text-apple-ink">
                  {formatMoney(detailOrder.settle_amount, detailOrder.currency)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">累计已退 / 拒付额</div>
                <div className="mt-0.5 font-mono font-medium text-apple-ink">
                  {formatMoney(detailOrder.refunded_amount)} / {formatMoney(detailOrder.disputed_amount)}{' '}
                  {detailOrder.currency || ''}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">支付完成 / 创建时间</div>
                <div className="mt-0.5 font-mono text-apple-ink">
                  {detailOrder.paid_at ? formatUtcTime(detailOrder.paid_at) : '未完成'}
                </div>
                <div className="font-mono text-apple-ink-muted-48">
                  {formatUtcTime(detailOrder.created_at)}
                </div>
              </div>
            </div>

            {detailCardExt && (
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3.5 space-y-2.5 text-xs">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="font-semibold text-apple-ink">
                    国际卡交易扩展与 3DS / 预授权元数据（t_payin_card_ext · PCI Req 3.5.1）
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Badge tone={getStatusMeta(THREE_DS_STATUS_LABELS, detailCardExt.three_ds_status).tone}>
                      3DS {detailCardExt.three_ds_version || ''} ·{' '}
                      {getStatusMeta(THREE_DS_STATUS_LABELS, detailCardExt.three_ds_status).label}
                    </Badge>
                    <Badge tone={getStatusMeta(CAPTURE_STATUS_LABELS, detailCardExt.capture_status).tone}>
                      {getStatusMeta(CAPTURE_STATUS_LABELS, detailCardExt.capture_status).label}
                    </Badge>
                  </div>
                </div>
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
                  <div>
                    <div className="text-apple-ink-muted-48">卡组织 / 卡种</div>
                    <div className="font-mono text-apple-ink mt-0.5">
                      {detailCardExt.card_scheme || '—'} / {detailCardExt.card_type || '—'}
                      {detailCardExt.is_commercial ? ' · 商务卡' : ''}
                    </div>
                  </div>
                  <div>
                    <div className="text-apple-ink-muted-48">脱敏卡号 (6+4) / 发卡国</div>
                    <div className="font-mono text-apple-ink mt-0.5">
                      {detailCardExt.card_bin ? `${detailCardExt.card_bin}******${detailCardExt.card_last4 || '****'}` : '—'}
                      {detailCardExt.issuer_country ? ` (${detailCardExt.issuer_country})` : ''}
                    </div>
                  </div>
                  <div>
                    <div className="text-apple-ink-muted-48">授权码 / ECI</div>
                    <div className="font-mono text-apple-ink mt-0.5">
                      {detailCardExt.auth_code || '—'} / {detailCardExt.eci || '—'}
                    </div>
                  </div>
                  <div>
                    <div className="text-apple-ink-muted-48">预授权 / 已请款</div>
                    <div className="font-mono text-apple-ink mt-0.5 tabular-nums">
                      {formatMoney(detailCardExt.authorized_amount)} / {formatMoney(detailCardExt.captured_amount)}
                    </div>
                  </div>
                  <div>
                    <div className="text-apple-ink-muted-48">ARN 追踪号</div>
                    <div className="font-mono text-apple-ink mt-0.5 truncate" title={detailCardExt.arn}>
                      {detailCardExt.arn || '—'}
                    </div>
                  </div>
                  <div>
                    <div className="text-apple-ink-muted-48">RRN 参考号</div>
                    <div className="font-mono text-apple-ink mt-0.5 truncate" title={detailCardExt.rrn}>
                      {detailCardExt.rrn || '—'}
                    </div>
                  </div>
                  <div>
                    <div className="text-apple-ink-muted-48">账单描述符</div>
                    <div className="font-mono text-apple-ink mt-0.5 truncate">
                      {detailCardExt.billing_descriptor || '—'}
                    </div>
                  </div>
                  <div>
                    <div className="text-apple-ink-muted-48">卡片指纹</div>
                    <div className="font-mono text-apple-ink mt-0.5 truncate" title={detailCardExt.card_fingerprint}>
                      {detailCardExt.card_fingerprint || '—'}
                    </div>
                  </div>
                </div>
              </div>
            )}

            {detailOrder.pay_url && (
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3.5 py-2.5 text-xs flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-apple-ink-muted-48">收银台 / 3DS 支付链接</div>
                  <div className="font-mono text-apple-ink truncate mt-0.5">{detailOrder.pay_url}</div>
                </div>
                <a
                  href={detailOrder.pay_url}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 text-apple-primary hover:underline shrink-0"
                >
                  打开
                  <ExternalLink className="h-3.5 w-3.5" />
                </a>
              </div>
            )}

            <div className="space-y-2.5">
              <div className="flex items-center justify-between">
                <h4 className="text-xs font-semibold text-apple-ink">
                  订单状态轨迹与上下游交互日志（t_payin_order_log）
                </h4>
                <span className="text-xs text-apple-ink-muted-48 font-mono">
                  共 {detailLogs.length} 条
                </span>
              </div>
              {detailLoading ? (
                <div className="py-8 text-center text-xs text-apple-ink-muted-48">正在加载轨迹…</div>
              ) : (
                <VerticalTimeline entries={timelineEntries} emptyText="暂无状态流转日志" />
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
        subtitle={closeTarget ? `订单号：${closeTarget.order_no}` : ''}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCloseTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              variant="danger"
              disabled={closing || !closeReason.trim()}
              onClick={() => void handleCloseConfirm()}
            >
              {closing ? '处理中…' : '确认关单'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Alert tone="amber">
            仅初始化/支付中订单允许人工关单；若上游已实际扣款，建议先执行「查单同步状态」核实。
          </Alert>
          <div>
            <Label htmlFor="close-reason">关单原因 *</Label>
            <Textarea
              id="close-reason"
              rows={3}
              className="mt-1.5"
              value={closeReason}
              onChange={(e) => setCloseReason(e.target.value)}
              placeholder="例如：消费者超时未完成 3DS 验证，运营确认关单"
            />
          </div>
        </div>
      </Modal>

      {/* 国际卡预授权请款弹窗 */}
      <Modal
        open={Boolean(captureTarget)}
        onClose={() => setCaptureTarget(null)}
        title="国际卡预授权请款 (Capture)"
        subtitle={captureTarget ? `订单号：${captureTarget.order_no} · 预授权金额：${formatMoney(captureTarget.amount, captureTarget.currency)}` : ''}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCaptureTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={capturing}
              onClick={() => void handleCaptureConfirm()}
            >
              {capturing ? '请款中…' : '确认请款'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Alert tone="indigo">
            支持全额请款或输入小于预授权金额的部分请款；请款成功后订单将推进为交易成功并触发商户账务入账。
          </Alert>
          <div>
            <Label htmlFor="capture-amount">请款金额（留空默认全额）</Label>
            <Input
              id="capture-amount"
              className="mt-1.5 font-mono"
              value={captureAmount}
              onChange={(e) => setCaptureAmount(e.target.value)}
              placeholder={captureTarget?.amount ?? '0.00'}
            />
          </div>
          <div>
            <Label htmlFor="capture-remark">操作备注</Label>
            <Textarea
              id="capture-remark"
              rows={2}
              className="mt-1.5"
              value={captureRemark}
              onChange={(e) => setCaptureRemark(e.target.value)}
              placeholder="例如：商户确认发货后执行请款"
            />
          </div>
        </div>
      </Modal>

      {/* 国际卡预授权撤销弹窗 */}
      <Modal
        open={Boolean(voidTarget)}
        onClose={() => setVoidTarget(null)}
        title="撤销国际卡预授权 (Void)"
        subtitle={voidTarget ? `订单号：${voidTarget.order_no}` : ''}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setVoidTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              variant="danger"
              disabled={voiding || !voidReason.trim()}
              onClick={() => void handleVoidConfirm()}
            >
              {voiding ? '撤销中…' : '确认撤销'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Alert tone="amber">
            撤销后订单将进入不可逆终态「预授权已撤销 (VOIDED)」，并立即释放持卡人冻结额度。
          </Alert>
          <div>
            <Label htmlFor="void-reason">撤销原因 *</Label>
            <Textarea
              id="void-reason"
              rows={3}
              className="mt-1.5"
              value={voidReason}
              onChange={(e) => setVoidReason(e.target.value)}
              placeholder="例如：商户取消订单，请求提前释放持卡人预授权额度"
            />
          </div>
        </div>
      </Modal>
    </div>
  );
}
