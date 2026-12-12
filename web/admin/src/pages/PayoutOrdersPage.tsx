import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowRight,
  Ban,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Clock,
  Download,
  ExternalLink,
  FileText,
  Landmark,
  RefreshCw,
  Search,
  Send,
  ShieldCheck,
  Wallet,
  XCircle,
} from 'lucide-react';
import { adminApi, type ChannelInfo, type CurrencyInfo, type MerchantInfo } from '@/lib/api';
import {
  tradeApi,
  type PayoutConfirmInfo,
  type PayoutCreateFailInfo,
  type PayoutOrderInfo,
  type PayoutOrderLogInfo,
  type PayoutPartialRefundInfo,
  type PayoutReceiptInfo,
} from '@/lib/tradeApi';
import {
  exportRowsToCsv,
  formatMoney,
  formatUtcTime,
  getStatusMeta,
  NOTIFY_STATUS_MAP,
  ORDER_LOG_OPERATOR_LABELS,
  PARTIAL_REFUND_STATUS_MAP,
  PAYOUT_CONFIRM_REASON_MAP,
  PAYOUT_CONFIRM_STATUS_MAP,
  PAYOUT_EVENT_LABELS,
  PAYOUT_FAIL_STAGE_LABELS,
  PAYOUT_STATUS_MAP,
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

type SubTab = 'orders' | 'confirms' | 'partials' | 'fails';

/** PCI DSS & 敏感账号脱敏展示（卡号严格 6+4，其余收款账号隐藏中间位，防止列表与 CSV 导出泄露明文） */
function maskPayeeAccount(raw?: string): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  if (s.includes('*')) return s;
  const at = s.indexOf('@');
  if (at > 0) {
    const local = s.slice(0, at);
    const domain = s.slice(at);
    return `${local.slice(0, Math.min(2, local.length))}***${domain}`;
  }
  const compact = s.replace(/[\s-]/g, '');
  if (/^\d{13,19}$/.test(compact)) {
    return `${compact.slice(0, 6)}${'*'.repeat(Math.max(4, compact.length - 10))}${compact.slice(-4)}`;
  }
  if (s.length <= 4) return '*'.repeat(s.length);
  if (s.length <= 8) return `****${s.slice(-4)}`;
  return `${s.slice(0, 4)}****${s.slice(-4)}`;
}

/** 将本地 datetime-local 值转为服务端 RFC3339 时间参数 */
function toPayoutServerTimeParam(localVal: string): string | undefined {
  const s = localVal.trim();
  if (!s) return undefined;
  const d = new Date(s);
  if (Number.isNaN(d.getTime())) return s;
  return d.toISOString();
}

function formatPayoutLocalDateTime(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function PayoutOrdersPage() {
  const navigate = useNavigate();
  const [subTab, setSubTab] = useState<SubTab>('orders');
  const [notice, setNotice] = useState<{ tone: 'green' | 'red' | 'amber'; text: string } | null>(null);

  // 基础字典
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);

  // 1. 主订单（每个查询维度完全独立，走服务端精确/时间窗过滤）
  const [orders, setOrders] = useState<PayoutOrderInfo[]>([]);
  const [orderTotal, setOrderTotal] = useState(0);
  const [orderPage, setOrderPage] = useState(1);
  const [orderLoading, setOrderLoading] = useState(false);
  const [orderNoFilter, setOrderNoFilter] = useState('');
  const [merchantOrderNoFilter, setMerchantOrderNoFilter] = useState('');
  const [channelOrderNoFilter, setChannelOrderNoFilter] = useState('');
  const [merchantIdFilter, setMerchantIdFilter] = useState('');
  const [currencyFilter, setCurrencyFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [channelFilter, setChannelFilter] = useState('');
  const [accountCodeFilter, setAccountCodeFilter] = useState('');
  const [methodFilter, setMethodFilter] = useState('');
  const [notifyFilter, setNotifyFilter] = useState('');
  const [deductModeFilter, setDeductModeFilter] = useState('');
  const [batchNoFilter, setBatchNoFilter] = useState('');
  const [memberIdFilter, setMemberIdFilter] = useState('');
  const [platformUserNoFilter, setPlatformUserNoFilter] = useState('');
  const [payeeNameFilter, setPayeeNameFilter] = useState('');
  const [payeeAccountFilter, setPayeeAccountFilter] = useState('');
  const [showMoreFilters, setShowMoreFilters] = useState(false);
  const [quickRange, setQuickRange] = useState<QuickTimeRange>('all');
  const [startAt, setStartAt] = useState('');
  const [endAt, setEndAt] = useState('');

  // 2. 待二次确认
  const [confirms, setConfirms] = useState<PayoutConfirmInfo[]>([]);
  const [confirmTotal, setConfirmTotal] = useState(0);
  const [pendingConfirmBadge, setPendingConfirmBadge] = useState(0);
  const [confirmPage, setConfirmPage] = useState(1);
  const [confirmStatusFilter, setConfirmStatusFilter] = useState('1');
  const [confirmOrderNoFilter, setConfirmOrderNoFilter] = useState('');
  const [confirmLoading, setConfirmLoading] = useState(false);

  // 3. 部分成功退回
  const [partials, setPartials] = useState<PayoutPartialRefundInfo[]>([]);
  const [partialTotal, setPartialTotal] = useState(0);
  const [pendingPartialBadge, setPendingPartialBadge] = useState(0);
  const [partialPage, setPartialPage] = useState(1);
  const [partialStatusFilter, setPartialStatusFilter] = useState('1');
  const [partialOrderNoFilter, setPartialOrderNoFilter] = useState('');
  const [partialLoading, setPartialLoading] = useState(false);

  // 4. 下单失败
  const [fails, setFails] = useState<PayoutCreateFailInfo[]>([]);
  const [failTotal, setFailTotal] = useState(0);
  const [failPage, setFailPage] = useState(1);
  const [failMerchantOrderNo, setFailMerchantOrderNo] = useState('');
  const [failStageFilter, setFailStageFilter] = useState('');
  const [failLoading, setFailLoading] = useState(false);

  // 详情抽屉
  const [detailOrder, setDetailOrder] = useState<PayoutOrderInfo | null>(null);
  const [detailLogs, setDetailLogs] = useState<PayoutOrderLogInfo[]>([]);
  const [detailLoading, setDetailLoading] = useState(false);
  const [syncingNo, setSyncingNo] = useState('');
  const [resendingNo, setResendingNo] = useState('');

  // 电子回执单弹窗
  const [receiptOpen, setReceiptOpen] = useState(false);
  const [receiptLoading, setReceiptLoading] = useState(false);
  const [receiptData, setReceiptData] = useState<PayoutReceiptInfo | null>(null);

  // 安全撤单弹窗
  const [cancelTarget, setCancelTarget] = useState<PayoutOrderInfo | null>(null);
  const [cancelReason, setCancelReason] = useState('');
  const [canceling, setCanceling] = useState(false);

  // 二次确认审批弹窗
  const [confirmModal, setConfirmModal] = useState<{ item: PayoutConfirmInfo; approved: boolean } | null>(
    null,
  );
  const [confirmRemark, setConfirmRemark] = useState('');
  const [confirmSubmitting, setConfirmSubmitting] = useState(false);

  // 部分成功退回弹窗（双人复核 Maker-Checker：submit 初审提交 -> approve 复核放行 / reject 驳回重审）
  const [partialTarget, setPartialTarget] = useState<PayoutPartialRefundInfo | null>(null);
  const [partialAction, setPartialAction] = useState<'submit' | 'approve' | 'reject'>('submit');
  const [partialAmount, setPartialAmount] = useState('');
  const [partialVerifyNote, setPartialVerifyNote] = useState('');
  const [partialRemark, setPartialRemark] = useState('');
  const [partialSubmitting, setPartialSubmitting] = useState(false);

  const [pageSize, setPageSize] = useState(20);

  useEffect(() => {
    void (async () => {
      try {
        const [mRes, chRes, cRes, cfBadge, prBadge] = await Promise.all([
          adminApi.listMerchants({ page: 1, page_size: 200 }),
          adminApi.listChannels(),
          adminApi.listCurrencies({ status: 1 }),
          tradeApi.listPayoutConfirms({ page: 1, page_size: 1, status: 1 }),
          tradeApi.listPayoutPartialRefunds({ page: 1, page_size: 1, status: 1 }),
        ]);
        setMerchants(mRes.items ?? []);
        setChannels(chRes.items ?? []);
        setCurrencies(cRes.items ?? []);
        setPendingConfirmBadge(cfBadge.total ?? 0);
        setPendingPartialBadge(prBadge.total ?? 0);
      } catch {
        // 辅助计数不阻塞主视图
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
        batchNoFilter,
        accountCodeFilter,
        deductModeFilter,
        memberIdFilter,
        platformUserNoFilter,
        payeeNameFilter,
        payeeAccountFilter,
      ].filter((v) => v.trim() !== '').length,
    [
      batchNoFilter,
      accountCodeFilter,
      deductModeFilter,
      memberIdFilter,
      platformUserNoFilter,
      payeeNameFilter,
      payeeAccountFilter,
    ],
  );

  const loadOrders = useCallback(async () => {
    setOrderLoading(true);
    try {
      const res = await tradeApi.listPayoutOrders({
        page: orderPage,
        page_size: pageSize,
        order_no: orderNoFilter.trim() || undefined,
        merchant_order_no: merchantOrderNoFilter.trim() || undefined,
        channel_order_no: channelOrderNoFilter.trim() || undefined,
        merchant_id: merchantIdFilter ? Number(merchantIdFilter) : undefined,
        currency: currencyFilter || undefined,
        channel_code: channelFilter.trim() || undefined,
        account_code: accountCodeFilter.trim() || undefined,
        method_code: methodFilter.trim() || undefined,
        status: statusFilter ? Number(statusFilter) : undefined,
        notify_status: notifyFilter !== '' ? Number(notifyFilter) : undefined,
        deduct_mode: deductModeFilter ? Number(deductModeFilter) : undefined,
        batch_no: batchNoFilter.trim() || undefined,
        member_id: memberIdFilter.trim() || undefined,
        platform_user_no: platformUserNoFilter.trim() || undefined,
        payee_name: payeeNameFilter.trim() || undefined,
        payee_account: payeeAccountFilter.trim() || undefined,
        start_time: toPayoutServerTimeParam(startAt),
        end_time: toPayoutServerTimeParam(endAt),
      });
      setOrders(res.items ?? []);
      setOrderTotal(res.total ?? 0);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载代付订单失败' });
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
    currencyFilter,
    channelFilter,
    accountCodeFilter,
    methodFilter,
    statusFilter,
    notifyFilter,
    deductModeFilter,
    batchNoFilter,
    memberIdFilter,
    platformUserNoFilter,
    payeeNameFilter,
    payeeAccountFilter,
    startAt,
    endAt,
  ]);

  const loadConfirms = useCallback(async () => {
    setConfirmLoading(true);
    try {
      const res = await tradeApi.listPayoutConfirms({
        page: confirmPage,
        page_size: pageSize,
        order_no: confirmOrderNoFilter.trim() || undefined,
        status: confirmStatusFilter ? Number(confirmStatusFilter) : undefined,
      });
      setConfirms(res.items ?? []);
      setConfirmTotal(res.total ?? 0);
      if (confirmStatusFilter === '1' && !confirmOrderNoFilter.trim()) {
        setPendingConfirmBadge(res.total ?? 0);
      }
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载二次确认队列失败' });
    } finally {
      setConfirmLoading(false);
    }
  }, [confirmPage, pageSize, confirmOrderNoFilter, confirmStatusFilter]);

  const loadPartials = useCallback(async () => {
    setPartialLoading(true);
    try {
      const res = await tradeApi.listPayoutPartialRefunds({
        page: partialPage,
        page_size: pageSize,
        order_no: partialOrderNoFilter.trim() || undefined,
        status: partialStatusFilter ? Number(partialStatusFilter) : undefined,
      });
      setPartials(res.items ?? []);
      setPartialTotal(res.total ?? 0);
      if (partialStatusFilter === '1' && !partialOrderNoFilter.trim()) {
        setPendingPartialBadge(res.total ?? 0);
      }
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载部分成功退回任务失败' });
    } finally {
      setPartialLoading(false);
    }
  }, [partialPage, pageSize, partialOrderNoFilter, partialStatusFilter]);

  const loadFails = useCallback(async () => {
    setFailLoading(true);
    try {
      const res = await tradeApi.listPayoutCreateFails({
        page: failPage,
        page_size: pageSize,
        merchant_order_no: failMerchantOrderNo.trim() || undefined,
        fail_stage: failStageFilter ? Number(failStageFilter) : undefined,
      });
      setFails(res.items ?? []);
      setFailTotal(res.total ?? 0);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载下单失败记录失败' });
    } finally {
      setFailLoading(false);
    }
  }, [failPage, pageSize, failMerchantOrderNo, failStageFilter]);

  useEffect(() => {
    if (subTab === 'orders') void loadOrders();
    if (subTab === 'confirms') void loadConfirms();
    if (subTab === 'partials') void loadPartials();
    if (subTab === 'fails') void loadFails();
  }, [subTab, loadOrders, loadConfirms, loadPartials, loadFails]);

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
    setStartAt(formatPayoutLocalDateTime(start));
    setEndAt(formatPayoutLocalDateTime(now));
  };

  const visibleOrders = orders;

  const kpiStats = useMemo(() => {
    const success = orders.filter((o) => o.status === 4).length;
    const processing = orders.filter((o) => o.status === 3 || o.status === 8).length;
    return { success, processing };
  }, [orders]);

  const refreshActiveTab = () => {
    if (subTab === 'orders') void loadOrders();
    if (subTab === 'confirms') void loadConfirms();
    if (subTab === 'partials') void loadPartials();
    if (subTab === 'fails') void loadFails();
  };

  const openDetail = async (order: PayoutOrderInfo) => {
    setDetailOrder(order);
    setDetailLogs([]);
    setDetailLoading(true);
    try {
      const [detailRes, logsRes] = await Promise.all([
        tradeApi.getPayoutOrder(order.order_no),
        tradeApi.listPayoutOrderLogs(order.order_no, 1, 50),
      ]);
      if (detailRes.order) setDetailOrder(detailRes.order);
      setDetailLogs(logsRes.items ?? []);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '获取代付详情失败' });
    } finally {
      setDetailLoading(false);
    }
  };

  const handleSync = async (order: PayoutOrderInfo) => {
    setSyncingNo(order.order_no);
    setNotice(null);
    try {
      const res = await tradeApi.syncPayoutOrder(order.order_no);
      setNotice({
        tone: 'green',
        text: res.transitioned
          ? `代付单 ${order.order_no} 查单同步成功，状态已更新`
          : `代付单 ${order.order_no} 查单完成，上游状态暂无变化`,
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

  const handleCancel = async () => {
    if (!cancelTarget || !cancelReason.trim()) return;
    setCanceling(true);
    setNotice(null);
    try {
      const res = await tradeApi.cancelPayoutOrder(cancelTarget.order_no, cancelReason.trim());
      setNotice({
        tone: 'green',
        text: `代付单 ${cancelTarget.order_no} 已安全撤单并解冻${res.ledger_journal_no ? `（凭证：${res.ledger_journal_no}）` : ''}`,
      });
      const canceledNo = cancelTarget.order_no;
      setCancelTarget(null);
      setCancelReason('');
      await loadOrders();
      if (detailOrder?.order_no === canceledNo) {
        const refreshed = await tradeApi.getPayoutOrder(canceledNo);
        if (refreshed.order) setDetailOrder(refreshed.order);
        const logs = await tradeApi.listPayoutOrderLogs(canceledNo, 1, 50);
        setDetailLogs(logs.items ?? []);
      }
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '撤单失败' });
    } finally {
      setCanceling(false);
    }
  };

  const handleResendNotify = async (order: PayoutOrderInfo) => {
    setResendingNo(order.order_no);
    setNotice(null);
    try {
      const res = await tradeApi.resendOrderWebhook({
        order_no: order.order_no,
        biz_domain: 'payout',
      });
      setNotice({
        tone: res.accepted ? 'green' : 'amber',
        text: res.accepted
          ? `代付单 ${order.order_no} 商户回调已补发成功${res.notify_no ? `（通知号：${res.notify_no}）` : ''}`
          : `代付单 ${order.order_no} 回调已重推，但商户端未返回成功回执，请前往回调日志排查`,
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

  const handleOpenReceipt = async (order: PayoutOrderInfo) => {
    setReceiptOpen(true);
    setReceiptLoading(true);
    setReceiptData(null);
    setNotice(null);
    try {
      const res = await tradeApi.getPayoutReceipt(order.order_no);
      setReceiptData(res);
    } catch (err) {
      setReceiptOpen(false);
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '获取出款电子回执失败' });
    } finally {
      setReceiptLoading(false);
    }
  };

  const handleConfirmSubmit = async () => {
    if (!confirmModal) return;
    setConfirmSubmitting(true);
    setNotice(null);
    try {
      await tradeApi.approvePayoutConfirm({
        confirm_no: confirmModal.item.confirm_no,
        order_no: confirmModal.item.order_no,
        approved: confirmModal.approved,
        remark: confirmRemark.trim() || undefined,
      });
      setNotice({
        tone: 'green',
        text: confirmModal.approved
          ? `二次确认单 ${confirmModal.item.confirm_no} 已审批通过，进入上游出款队列`
          : `二次确认单 ${confirmModal.item.confirm_no} 已拒绝并解冻资金`,
      });
      setConfirmModal(null);
      setConfirmRemark('');
      await loadConfirms();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '审批失败' });
    } finally {
      setConfirmSubmitting(false);
    }
  };

  const handleRemindConfirm = async (confirmNo: string) => {
    try {
      const res = await tradeApi.remindPayoutConfirm(confirmNo);
      setNotice({
        tone: 'green',
        text: `已触发催办通知（${confirmNo}，累计催办 ${res.confirm?.remind_count ?? 1} 次）`,
      });
      await loadConfirms();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '手动催办失败' });
    }
  };

  const handleUpdateFailStatus = async (failNo: string, nextStatus: number) => {
    try {
      await tradeApi.updatePayoutCreateFail(failNo, {
        handle_status: nextStatus,
        handle_remark: nextStatus === 2 ? '运营已核查并解决' : '运营跟进处理中',
      });
      setNotice({ tone: 'green', text: `失败记录 ${failNo} 跟进状态已更新` });
      await loadFails();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '更新跟进状态失败' });
    }
  };

  const handlePartialSubmit = async () => {
    if (!partialTarget) return;
    if (partialAction === 'submit' && partialVerifyNote.trim().length < 4) return;
    setPartialSubmitting(true);
    setNotice(null);
    try {
      const res = await tradeApi.processPayoutPartialRefund({
        order_no: partialTarget.order_no,
        refund_no: partialTarget.refund_no,
        action: partialAction,
        refund_amount: partialAction === 'submit' ? partialAmount.trim() || undefined : undefined,
        upstream_verify_note: partialVerifyNote.trim() || undefined,
        remark: partialRemark.trim() || undefined,
      });
      if (partialAction === 'submit') {
        setNotice({
          tone: 'green',
          text: `退回申请 ${res.refund_no || partialTarget.refund_no} 已提交核实，等待另一位财务/运营复核放行。`,
        });
      } else if (partialAction === 'reject') {
        setNotice({
          tone: 'amber',
          text: `退回申请 ${res.refund_no || partialTarget.refund_no} 已驳回至待处理，请重新核实上游回单。`,
        });
      } else {
        setNotice({
          tone: 'green',
          text: `部分成功差额已复核退回商户（凭证：${res.ledger_journal_no || res.refund_no || '已记账'}）`,
        });
      }
      setPartialTarget(null);
      setPartialAmount('');
      setPartialVerifyNote('');
      setPartialRemark('');
      await loadPartials();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '退回处理失败' });
    } finally {
      setPartialSubmitting(false);
    }
  };

  const handleExportCsv = () => {
    exportRowsToCsv(
      `payout_orders_${new Date().toISOString().slice(0, 10)}.csv`,
      [
        '平台代付单号',
        '商户单号',
        '商户号',
        '代付方式',
        '通道',
        '币种',
        '申请金额',
        '实际扣款',
        '收款实收',
        '手续费',
        '平台净利',
        '收款人',
        '收款账号',
        '状态',
        '创建时间',
      ],
      visibleOrders.map((o) => [
        o.order_no,
        o.merchant_order_no || '',
        o.merchant_no || o.merchant_id || '',
        o.method_code || '',
        o.channel_code || '',
        o.currency || '',
        o.apply_amount || '0',
        o.actual_deduct_amount || '0',
        o.payee_receive_amount || '0',
        o.merchant_fee || '0',
        o.platform_profit || '0',
        o.payee_name || '',
        maskPayeeAccount(o.payee_account),
        getStatusMeta(PAYOUT_STATUS_MAP, o.status).label,
        formatUtcTime(o.created_at),
      ]),
    );
  };

  const timelineEntries: TimelineEntry[] = useMemo(
    () =>
      detailLogs.map((log, idx) => ({
        id: log.id ?? idx,
        title: PAYOUT_EVENT_LABELS[log.event_type ?? 0] ?? `事件 #${log.event_type ?? 0}`,
        badgeText: ORDER_LOG_OPERATOR_LABELS[log.operator_type ?? 1] ?? '系统',
        badgeTone: log.operator_type === 3 || log.operator_type === 5 ? 'amber' : 'indigo',
        transition: `${getStatusMeta(PAYOUT_STATUS_MAP, log.from_status).label} → ${getStatusMeta(PAYOUT_STATUS_MAP, log.to_status).label}`,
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
    <div className="space-y-5">
      <PageHeader
        eyebrow={
          <Badge tone="indigo" dot>
            PAYOUT WORKBENCH · trade_payout
          </Badge>
        }
        title="代付订单与审单"
        subtitle="集中管理 API 与批量代付、大额二次确认审单、部分成功差额退回与下单失败排查，严守 UNKNOWN 永不解冻红线。"
        actions={
          <>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => navigate('/finance/operations?tab=withdraws')}
            >
              <Landmark className="h-3.5 w-3.5" />
              提现管理
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => navigate('/finance/accounts')}
            >
              <Wallet className="h-3.5 w-3.5" />
              资金流水与总账
            </Button>
            <Button type="button" size="sm" onClick={refreshActiveTab}>
              <RefreshCw
                className={`h-3.5 w-3.5 ${
                  orderLoading || confirmLoading || partialLoading || failLoading ? 'animate-spin' : ''
                }`}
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

      {/* 对齐 payout-orders.html：4 模块 Tab 紧跟 PageHeader 下方，KPI 卡片归属「代付主订单」面板 */}
      <div className="flex flex-wrap items-center gap-2" role="tablist">
        {(
          [
            { id: 'orders', label: '代付主订单', count: orderTotal, urgent: false },
            { id: 'confirms', label: '待二次确认审单', count: pendingConfirmBadge, urgent: true },
            { id: 'partials', label: '部分成功与退回', count: pendingPartialBadge, urgent: true },
            { id: 'fails', label: '拉单失败排查', count: failTotal, urgent: false },
          ] as const
        ).map((tab) => {
          const active = subTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => setSubTab(tab.id)}
              className={`inline-flex items-center gap-2 rounded-apple-md border px-4 py-2 text-xs font-semibold transition-all cursor-pointer ${
                active
                  ? 'border-apple-primary bg-apple-primary/8 text-apple-primary'
                  : 'border-apple-hairline bg-apple-canvas text-apple-ink-muted-80 hover:text-apple-ink'
              }`}
            >
              <span>{tab.label}</span>
              <span
                className={`rounded-apple-full px-1.5 py-0.5 text-xs font-mono leading-none ${
                  tab.urgent && tab.count > 0
                    ? 'bg-amber-100 text-amber-800'
                    : active
                      ? 'bg-apple-primary/15 text-apple-primary'
                      : 'bg-apple-surface-pearl text-apple-ink-muted-80'
                }`}
              >
                {tab.count}
              </span>
            </button>
          );
        })}
      </div>

      {/* Tab 1: 代付主订单 */}
      {subTab === 'orders' && (
        <div className="space-y-4">
          {/* 原型同款 4 宫格 KPI 卡片 */}
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5">
            <StatCard
              label="代付总订单"
              badge={<Badge tone="indigo">全币种</Badge>}
              value={orderTotal}
              footer={
                <div className="flex items-center justify-between gap-2 text-apple-ink-muted-80">
                  <span>全额成功 {kpiStats.success} 笔</span>
                  <span className="text-apple-ink-muted-48">先冻结后派发</span>
                </div>
              }
            />
            <StatCard
              label="待二次确认审单"
              badge={
                <Badge tone="amber" dot>
                  冻结挂起
                </Badge>
              }
              value={
                <span className={pendingConfirmBadge > 0 ? 'text-amber-700' : ''}>
                  {pendingConfirmBadge}
                </span>
              }
              footer={
                <div className="flex items-center justify-between gap-2">
                  <span className="text-apple-ink-muted-48">大额超阈 / 短时突发</span>
                  <button
                    type="button"
                    className="inline-flex items-center gap-0.5 font-semibold text-amber-700 hover:underline cursor-pointer"
                    onClick={() => setSubTab('confirms')}
                  >
                    进入审单
                    <ArrowRight className="h-3 w-3" />
                  </button>
                </div>
              }
            />
            <StatCard
              label="出款中 / 待领取"
              badge={
                <Badge tone="indigo" dot>
                  在途追踪
                </Badge>
              }
              value={<span className="text-apple-primary">{kpiStats.processing}</span>}
              footer={
                <div className="flex items-center justify-between gap-2">
                  <span className="text-apple-ink-muted-48">UNKNOWN 禁止撤单</span>
                  <button
                    type="button"
                    className="inline-flex items-center gap-0.5 font-semibold text-apple-primary hover:underline cursor-pointer"
                    onClick={() => {
                      setStatusFilter('3');
                      setOrderPage(1);
                    }}
                  >
                    仅看出款中
                    <ArrowRight className="h-3 w-3" />
                  </button>
                </div>
              }
            />
            <StatCard
              label="部分成功待退回"
              badge={
                <Badge tone="red" dot>
                  Partial Refund
                </Badge>
              }
              value={
                <span className={pendingPartialBadge > 0 ? 'text-rose-700' : ''}>
                  {pendingPartialBadge}
                </span>
              }
              footer={
                <div className="flex items-center justify-between gap-2">
                  <span className="text-apple-ink-muted-48">须先核实上游回单</span>
                  <button
                    type="button"
                    className="inline-flex items-center gap-0.5 font-semibold text-rose-700 hover:underline cursor-pointer"
                    onClick={() => setSubTab('partials')}
                  >
                    去处理退回
                    <ArrowRight className="h-3 w-3" />
                  </button>
                </div>
              }
            />
          </div>

          <Card className="p-4 space-y-3">
            {/* 核心独立查询条件（每个字段独立输入，杜绝单框混查） */}
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
              <div>
                <Label htmlFor="po-order-no" className="mb-1">
                  平台代付单号
                </Label>
                <Input
                  id="po-order-no"
                  className="h-9 text-xs font-mono"
                  value={orderNoFilter}
                  onChange={(e) => setOrderNoFilter(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      setOrderPage(1);
                      void loadOrders();
                    }
                  }}
                  placeholder="精确输入 PO..."
                />
              </div>
              <div>
                <Label htmlFor="po-merchant-order-no" className="mb-1">
                  商户代付单号
                </Label>
                <Input
                  id="po-merchant-order-no"
                  className="h-9 text-xs font-mono"
                  value={merchantOrderNoFilter}
                  onChange={(e) => setMerchantOrderNoFilter(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      setOrderPage(1);
                      void loadOrders();
                    }
                  }}
                  placeholder="精确输入商户单号"
                />
              </div>
              <div>
                <Label htmlFor="po-channel-order-no" className="mb-1">
                  上游渠道单号
                </Label>
                <Input
                  id="po-channel-order-no"
                  className="h-9 text-xs font-mono"
                  value={channelOrderNoFilter}
                  onChange={(e) => setChannelOrderNoFilter(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      setOrderPage(1);
                      void loadOrders();
                    }
                  }}
                  placeholder="精确输入上游流水号"
                />
              </div>
              <div>
                <Label htmlFor="po-merchant" className="mb-1">
                  所属商户
                </Label>
                <Select
                  id="po-merchant"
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
                <Label htmlFor="po-channel" className="mb-1">
                  出款通道
                </Label>
                <Select
                  id="po-channel"
                  className="h-9 text-xs font-mono"
                  value={channelFilter}
                  onChange={(e) => {
                    setChannelFilter(e.target.value);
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
                <Label htmlFor="po-method" className="mb-1">
                  出款方式
                </Label>
                <Input
                  id="po-method"
                  className="h-9 text-xs font-mono"
                  value={methodFilter}
                  onChange={(e) => setMethodFilter(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      setOrderPage(1);
                      void loadOrders();
                    }
                  }}
                  placeholder="如 PIX / BANK_TRANSFER / PAYPAL"
                />
              </div>
              <div>
                <Label htmlFor="po-currency" className="mb-1">
                  出款币种
                </Label>
                <Select
                  id="po-currency"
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
                <Label htmlFor="po-status" className="mb-1">
                  订单状态
                </Label>
                <Select
                  id="po-status"
                  className="h-9 text-xs"
                  value={statusFilter}
                  onChange={(e) => {
                    setStatusFilter(e.target.value);
                    setOrderPage(1);
                  }}
                >
                  <option value="">全部状态</option>
                  {Object.entries(PAYOUT_STATUS_MAP).map(([k, v]) => (
                    <option key={k} value={k}>
                      {k} · {v.label}
                    </option>
                  ))}
                </Select>
              </div>
            </div>

            {showMoreFilters && (
              <div className="pt-3 border-t border-apple-divider-soft grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
                <div>
                  <Label htmlFor="po-notify" className="mb-1">
                    回调状态
                  </Label>
                  <Select
                    id="po-notify"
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
                <div>
                  <Label htmlFor="po-deduct-mode" className="mb-1">
                    扣费模式
                  </Label>
                  <Select
                    id="po-deduct-mode"
                    className="h-9 text-xs"
                    value={deductModeFilter}
                    onChange={(e) => {
                      setDeductModeFilter(e.target.value);
                      setOrderPage(1);
                    }}
                  >
                    <option value="">全部模式</option>
                    <option value="1">1 · 外扣（商户另付手续费）</option>
                    <option value="2">2 · 内扣（收款人实收扣费）</option>
                  </Select>
                </div>
                <div>
                  <Label htmlFor="po-account-code" className="mb-1">
                    通道账户 / MID
                  </Label>
                  <Input
                    id="po-account-code"
                    className="h-9 text-xs font-mono"
                    value={accountCodeFilter}
                    onChange={(e) => setAccountCodeFilter(e.target.value)}
                    placeholder="输入通道账户编码"
                  />
                </div>
                <div>
                  <Label htmlFor="po-batch-no" className="mb-1">
                    批量代付批次号
                  </Label>
                  <Input
                    id="po-batch-no"
                    className="h-9 text-xs font-mono"
                    value={batchNoFilter}
                    onChange={(e) => setBatchNoFilter(e.target.value)}
                    placeholder="输入批次号"
                  />
                </div>
                <div>
                  <Label htmlFor="po-member-id" className="mb-1">
                    商户用户编号
                  </Label>
                  <Input
                    id="po-member-id"
                    className="h-9 text-xs font-mono"
                    value={memberIdFilter}
                    onChange={(e) => setMemberIdFilter(e.target.value)}
                    placeholder="商户传入 member_id"
                  />
                </div>
                <div>
                  <Label htmlFor="po-platform-user" className="mb-1">
                    平台用户编号
                  </Label>
                  <Input
                    id="po-platform-user"
                    className="h-9 text-xs font-mono"
                    value={platformUserNoFilter}
                    onChange={(e) => setPlatformUserNoFilter(e.target.value)}
                    placeholder="输入 EU..."
                  />
                </div>
                <div>
                  <Label htmlFor="po-payee-name" className="mb-1">
                    收款人姓名
                  </Label>
                  <Input
                    id="po-payee-name"
                    className="h-9 text-xs"
                    value={payeeNameFilter}
                    onChange={(e) => setPayeeNameFilter(e.target.value)}
                    placeholder="支持模糊匹配"
                  />
                </div>
                <div>
                  <Label htmlFor="po-payee-account" className="mb-1">
                    收款账号 / 卡尾号
                  </Label>
                  <Input
                    id="po-payee-account"
                    className="h-9 text-xs font-mono"
                    value={payeeAccountFilter}
                    onChange={(e) => setPayeeAccountFilter(e.target.value)}
                    placeholder="精确账号或卡号后4位"
                  />
                </div>
              </div>
            )}

            <div className="pt-3 border-t border-apple-divider-soft flex flex-wrap items-center justify-between gap-2.5 text-xs">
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
                <span className="text-apple-ink-muted-48">起</span>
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

              <div className="flex flex-wrap items-center gap-1.5 ml-auto">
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
                  更多条件{extraFilterCount > 0 ? ` (${extraFilterCount})` : ''}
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
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    setOrderNoFilter('');
                    setMerchantOrderNoFilter('');
                    setChannelOrderNoFilter('');
                    setMerchantIdFilter('');
                    setCurrencyFilter('');
                    setStatusFilter('');
                    setChannelFilter('');
                    setAccountCodeFilter('');
                    setMethodFilter('');
                    setNotifyFilter('');
                    setDeductModeFilter('');
                    setBatchNoFilter('');
                    setMemberIdFilter('');
                    setPlatformUserNoFilter('');
                    setPayeeNameFilter('');
                    setPayeeAccountFilter('');
                    setQuickRange('all');
                    setStartAt('');
                    setEndAt('');
                    setOrderPage(1);
                  }}
                >
                  重置
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  disabled={visibleOrders.length === 0}
                  onClick={handleExportCsv}
                >
                  <Download className="h-3.5 w-3.5" />
                  导出
                </Button>
              </div>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                  <tr>
                    <th className="px-4 py-3 font-semibold">平台单号 / 商户单号</th>
                    <th className="px-4 py-3 font-semibold">商户与通道</th>
                    <th className="px-4 py-3 font-semibold text-right">金额与扣款拆解</th>
                    <th className="px-4 py-3 font-semibold">收款人信息</th>
                    <th className="px-4 py-3 font-semibold">状态 / 回调</th>
                    <th className="px-4 py-3 font-semibold">创建时间</th>
                    <th className="px-4 py-3 font-semibold text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft">
                  {orderLoading ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        正在加载代付订单…
                      </td>
                    </tr>
                  ) : visibleOrders.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        暂无符合条件的代付订单
                      </td>
                    </tr>
                  ) : (
                    visibleOrders.map((o) => {
                      const st = getStatusMeta(PAYOUT_STATUS_MAP, o.status);
                      const nf = getStatusMeta(NOTIFY_STATUS_MAP, o.notify_status);
                      const merchant = o.merchant_id ? merchantMap.get(o.merchant_id) : undefined;
                      return (
                        <tr
                          key={o.order_no}
                          onClick={() => void openDetail(o)}
                          className="hover:bg-apple-surface-pearl/70 transition-colors cursor-pointer"
                        >
                          <td className="px-4 py-3 align-top font-mono">
                            <div className="font-semibold text-apple-ink">{o.order_no}</div>
                            <div className="text-apple-ink-muted-80 mt-0.5">
                              商户：{o.merchant_order_no || '—'}
                            </div>
                            {o.channel_order_no && (
                              <div className="text-apple-ink-muted-48">上游：{o.channel_order_no}</div>
                            )}
                          </td>
                          <td className="px-4 py-3 align-top">
                            <div className="font-medium text-apple-ink">
                              {merchant
                                ? `${merchant.merchant_no} · ${merchant.merchant_name}`
                                : o.merchant_no || `#${o.merchant_id ?? '—'}`}
                            </div>
                            <div className="font-mono text-apple-ink-muted-80 mt-0.5">
                              {o.method_code || '—'}
                              {o.country_code ? ` (${o.country_code})` : ''}
                            </div>
                            <div className="font-mono text-apple-ink-muted-48">
                              {o.channel_code || '未路由'}
                            </div>
                          </td>
                          <td className="px-4 py-3 align-top text-right font-mono tabular-nums">
                            <div className="font-semibold text-apple-ink">
                              {formatMoney(o.apply_amount, o.currency)}
                            </div>
                            <div className="text-apple-ink-muted-48 mt-0.5">
                              实扣 {formatMoney(o.actual_deduct_amount)} · 费 {formatMoney(o.merchant_fee)}
                            </div>
                            {o.status === 5 && (
                              <div className="text-amber-700 font-medium">
                                成功 {formatMoney(o.success_amount)} / 差额 {formatMoney(o.failed_amount)}
                              </div>
                            )}
                          </td>
                          <td className="px-4 py-3 align-top">
                            <div className="font-medium text-apple-ink">{o.payee_name || '—'}</div>
                            <div className="font-mono text-apple-ink-muted-80 mt-0.5">
                              {maskPayeeAccount(o.payee_account) || '—'}
                            </div>
                            {o.bank_code && (
                              <div className="font-mono text-apple-ink-muted-48">银行：{o.bank_code}</div>
                            )}
                          </td>
                          <td className="px-4 py-3 align-top">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <Badge tone={st.tone}>{st.label}</Badge>
                              <Badge tone={nf.tone}>{nf.label}</Badge>
                            </div>
                          </td>
                          <td className="px-4 py-3 align-top font-mono text-apple-ink-muted-48">
                            {formatUtcTime(o.created_at)}
                          </td>
                          <td
                            className="px-4 py-3 align-top text-right"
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
      )}

      {/* Tab 2: 待二次确认审单 */}
      {subTab === 'confirms' && (
        <div className="space-y-4">
          <Alert tone="amber">
            大额 / 突发二次确认风控机制：触发阈值的代付单在冻结商户余额后暂停派发上游。运营核实商户授权与业务合理性后，审批通过将进入上游出款队列；拒绝将自动解冻并返还商户可用余额。
          </Alert>

          <Card className="p-4">
            <div className="flex flex-wrap items-center gap-2.5">
              <div className="relative flex-1 min-w-52">
                <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
                <Input
                  className="pl-8"
                  value={confirmOrderNoFilter}
                  onChange={(e) => setConfirmOrderNoFilter(e.target.value)}
                  placeholder="搜索关联代付订单号"
                />
              </div>
              <div className="w-44">
                <Select
                  value={confirmStatusFilter}
                  onChange={(e) => {
                    setConfirmStatusFilter(e.target.value);
                    setConfirmPage(1);
                  }}
                >
                  <option value="">确认状态：全部</option>
                  {Object.entries(PAYOUT_CONFIRM_STATUS_MAP).filter(([key]) => key !== '0').map(([k, v]) => (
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
                  setConfirmPage(1);
                  void loadConfirms();
                }}
              >
                查询
              </Button>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                  <tr>
                    <th className="px-4 py-3 font-semibold">确认单号 / 代付单号</th>
                    <th className="px-4 py-3 font-semibold">商户</th>
                    <th className="px-4 py-3 font-semibold text-right">代付金额</th>
                    <th className="px-4 py-3 font-semibold">触发原因 / 过期时间</th>
                    <th className="px-4 py-3 font-semibold">审批状态 / 审批人</th>
                    <th className="px-4 py-3 font-semibold text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft">
                  {confirmLoading ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        正在加载待二次确认单…
                      </td>
                    </tr>
                  ) : confirms.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        当前无匹配记录
                      </td>
                    </tr>
                  ) : (
                    confirms.map((c) => {
                      const st = getStatusMeta(PAYOUT_CONFIRM_STATUS_MAP, c.status);
                      const rs = getStatusMeta(PAYOUT_CONFIRM_REASON_MAP, c.confirm_reason);
                      return (
                        <tr key={c.confirm_no} className="hover:bg-apple-surface-pearl/70">
                          <td className="px-4 py-3 font-mono">
                            <div className="font-semibold text-apple-ink">{c.confirm_no}</div>
                            <div className="text-apple-ink-muted-80">{c.order_no}</div>
                          </td>
                          <td className="px-4 py-3 font-medium text-apple-ink">
                            {c.merchant_no || `#${c.merchant_id ?? '—'}`}
                          </td>
                          <td className="px-4 py-3 text-right font-mono font-semibold tabular-nums">
                            {formatMoney(c.amount, c.currency)}
                          </td>
                          <td className="px-4 py-3">
                            <Badge tone={rs.tone}>{rs.label}</Badge>
                            <div className="mt-1 font-mono text-apple-ink-muted-48">
                              截止：{formatUtcTime(c.expire_at)}
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            <Badge tone={st.tone}>{st.label}</Badge>
                            {c.confirmed_by && (
                              <div className="mt-1 text-apple-ink-muted-48">
                                审批人：{c.confirmed_by}
                              </div>
                            )}
                          </td>
                          <td className="px-4 py-3 text-right">
                            {c.status === 1 ? (
                              <div className="inline-flex items-center gap-1.5">
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="secondary"
                                  onClick={() => void handleRemindConfirm(c.confirm_no)}
                                >
                                  催办{c.remind_count ? `(${c.remind_count})` : ''}
                                </Button>
                                <Button
                                  type="button"
                                  size="sm"
                                  onClick={() => {
                                    setConfirmModal({ item: c, approved: true });
                                    setConfirmRemark('');
                                  }}
                                >
                                  <CheckCircle2 className="h-3.5 w-3.5" />
                                  通过派发
                                </Button>
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="danger"
                                  onClick={() => {
                                    setConfirmModal({ item: c, approved: false });
                                    setConfirmRemark('');
                                  }}
                                >
                                  <XCircle className="h-3.5 w-3.5" />
                                  拒绝解冻
                                </Button>
                              </div>
                            ) : (
                              <span className="text-apple-ink-muted-48">已终结</span>
                            )}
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
                page={confirmPage}
                pageSize={pageSize}
                total={confirmTotal}
                onPageChange={setConfirmPage}
                onPageSizeChange={(next) => {
                  setPageSize(next);
                  setConfirmPage(1);
                }}
              />
            </div>
          </Card>
        </div>
      )}

      {/* Tab 3: 部分成功与退回 */}
      {subTab === 'partials' && (
        <div className="space-y-4">
          <Alert tone="indigo">
            资金安全红线：上游返回部分成功（0 &lt; 成功额 &lt; 申请额）时，未成功差额默认保持隔离；运营须先向渠道核实银行退回回单并填写核实凭证后，方可触发差额退还商户余额。
          </Alert>

          <Card className="p-4">
            <div className="flex flex-wrap items-center gap-2.5">
              <div className="relative flex-1 min-w-52">
                <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
                <Input
                  className="pl-8"
                  value={partialOrderNoFilter}
                  onChange={(e) => setPartialOrderNoFilter(e.target.value)}
                  placeholder="搜索原代付订单号"
                />
              </div>
              <div className="w-44">
                <Select
                  value={partialStatusFilter}
                  onChange={(e) => {
                    setPartialStatusFilter(e.target.value);
                    setPartialPage(1);
                  }}
                >
                  <option value="">退回状态：全部</option>
                  <option value="1">待人工核实</option>
                  <option value="2">退回处理中</option>
                  <option value="3">已退回商户</option>
                  <option value="4">退回失败</option>
                </Select>
              </div>
              <Button
                type="button"
                size="sm"
                onClick={() => {
                  setPartialPage(1);
                  void loadPartials();
                }}
              >
                查询
              </Button>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                  <tr>
                    <th className="px-4 py-3 font-semibold">退回单号 / 原代付单号</th>
                    <th className="px-4 py-3 font-semibold">通道 / 商户</th>
                    <th className="px-4 py-3 font-semibold text-right">申请 / 成功 / 未成功差额</th>
                    <th className="px-4 py-3 font-semibold">退回状态 / 账务凭证</th>
                    <th className="px-4 py-3 font-semibold">核实说明</th>
                    <th className="px-4 py-3 font-semibold text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft">
                  {partialLoading ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        正在加载部分成功退回任务…
                      </td>
                    </tr>
                  ) : partials.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        当前无部分成功待退回记录
                      </td>
                    </tr>
                  ) : (
                    partials.map((p) => {
                      const st = getStatusMeta(PARTIAL_REFUND_STATUS_MAP, p.status);
                      return (
                        <tr key={p.refund_no} className="hover:bg-apple-surface-pearl/70">
                          <td className="px-4 py-3 font-mono">
                            <div className="font-semibold text-apple-ink">{p.refund_no}</div>
                            <div className="text-apple-ink-muted-80">{p.order_no}</div>
                          </td>
                          <td className="px-4 py-3">
                            <div className="font-mono text-apple-ink">{p.channel_code || '—'}</div>
                            <div className="text-apple-ink-muted-48">商户 #{p.merchant_id ?? '—'}</div>
                          </td>
                          <td className="px-4 py-3 text-right font-mono tabular-nums">
                            <div className="text-apple-ink">
                              申 {formatMoney(p.apply_amount, p.currency)} / 成 {formatMoney(p.success_amount)}
                            </div>
                            <div className="text-amber-700 font-semibold">
                              差额 {formatMoney(p.failed_amount)}（本次退 {formatMoney(p.refund_amount)}）
                            </div>
                          </td>
                          <td className="px-4 py-3">
                            <Badge tone={st.tone}>{st.label}</Badge>
                            {p.ledger_journal_no && (
                              <div className="mt-1 font-mono text-apple-ink-muted-48">
                                {p.ledger_journal_no}
                              </div>
                            )}
                          </td>
                          <td className="px-4 py-3 max-w-xs text-apple-ink-muted-80 break-all">
                            {p.upstream_verify_note || '待运营填写上游核实回单'}
                          </td>
                          <td className="px-4 py-3 text-right">
                            {p.status === 1 || p.status === 4 ? (
                              <Button
                                type="button"
                                size="sm"
                                onClick={() => {
                                  setPartialTarget(p);
                                  setPartialAction('submit');
                                  setPartialAmount(p.refund_amount || p.failed_amount || '');
                                  setPartialVerifyNote(p.upstream_verify_note || '');
                                  setPartialRemark('');
                                }}
                              >
                                初审核实提交
                              </Button>
                            ) : p.status === 2 ? (
                              <div className="inline-flex items-center gap-1.5">
                                <Button
                                  type="button"
                                  size="sm"
                                  onClick={() => {
                                    setPartialTarget(p);
                                    setPartialAction('approve');
                                    setPartialAmount(p.refund_amount || '');
                                    setPartialVerifyNote(p.upstream_verify_note || '');
                                    setPartialRemark('');
                                  }}
                                >
                                  复核放行
                                </Button>
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="secondary"
                                  onClick={() => {
                                    setPartialTarget(p);
                                    setPartialAction('reject');
                                    setPartialAmount(p.refund_amount || '');
                                    setPartialVerifyNote(p.upstream_verify_note || '');
                                    setPartialRemark('');
                                  }}
                                >
                                  驳回
                                </Button>
                              </div>
                            ) : (
                              <span className="text-apple-ink-muted-48">已处理</span>
                            )}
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
                page={partialPage}
                pageSize={pageSize}
                total={partialTotal}
                onPageChange={setPartialPage}
                onPageSizeChange={(next) => {
                  setPageSize(next);
                  setPartialPage(1);
                }}
              />
            </div>
          </Card>
        </div>
      )}

      {/* Tab 4: 拉单失败排查 */}
      {subTab === 'fails' && (
        <div className="space-y-4">
          <Alert tone="indigo">
            拉单失败隔离约束：在参数校验、余额/冻结、风控或路由阶段被拦截的请求不会向上游派发，channel_code 强制为空，不影响上游通道成功率指标。
          </Alert>

          <Card className="p-4">
            <div className="flex flex-wrap items-center gap-2.5">
              <div className="relative flex-1 min-w-52">
                <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
                <Input
                  className="pl-8"
                  value={failMerchantOrderNo}
                  onChange={(e) => setFailMerchantOrderNo(e.target.value)}
                  placeholder="搜索商户订单号"
                />
              </div>
              <div className="w-48">
                <Select
                  value={failStageFilter}
                  onChange={(e) => {
                    setFailStageFilter(e.target.value);
                    setFailPage(1);
                  }}
                >
                  <option value="">失败阶段：全部</option>
                  {Object.entries(PAYOUT_FAIL_STAGE_LABELS).map(([k, v]) => (
                    <option key={k} value={k}>
                      {k} - {v}
                    </option>
                  ))}
                </Select>
              </div>
              <Button
                type="button"
                size="sm"
                onClick={() => {
                  setFailPage(1);
                  void loadFails();
                }}
              >
                查询
              </Button>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                  <tr>
                    <th className="px-4 py-3 font-semibold">失败编号 / 商户单号</th>
                    <th className="px-4 py-3 font-semibold">商户 / 代付方式</th>
                    <th className="px-4 py-3 font-semibold text-right">申请金额</th>
                    <th className="px-4 py-3 font-semibold">失败阶段 / 上游通道</th>
                    <th className="px-4 py-3 font-semibold">错误码与原因</th>
                    <th className="px-4 py-3 font-semibold">跟进状态 / 发生时间</th>
                    <th className="px-4 py-3 font-semibold text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-apple-divider-soft">
                  {failLoading ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        正在加载拉单失败记录…
                      </td>
                    </tr>
                  ) : fails.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="px-4 py-12 text-center text-apple-ink-muted-48">
                        暂无拉单失败记录
                      </td>
                    </tr>
                  ) : (
                    fails.map((f, idx) => (
                      <tr key={f.fail_no || idx} className="hover:bg-apple-surface-pearl/70">
                        <td className="px-4 py-3 font-mono">
                          <div className="font-semibold text-apple-ink">{f.fail_no || '—'}</div>
                          <div className="text-apple-ink-muted-48">{f.merchant_order_no || '—'}</div>
                        </td>
                        <td className="px-4 py-3">
                          <div className="font-medium text-apple-ink">
                            {f.merchant_no || `#${f.merchant_id ?? 0}`}
                          </div>
                          <div className="font-mono text-apple-ink-muted-48">{f.method_code || '—'}</div>
                        </td>
                        <td className="px-4 py-3 text-right font-mono tabular-nums">
                          {formatMoney(f.amount, f.currency)}
                        </td>
                        <td className="px-4 py-3">
                          <Badge tone="amber">
                            {PAYOUT_FAIL_STAGE_LABELS[f.fail_stage ?? 0] ?? `阶段(${f.fail_stage ?? 0})`}
                          </Badge>
                          <div className="mt-1 font-mono text-apple-ink-muted-48">
                            {f.channel_code || '未请求上游'}
                          </div>
                        </td>
                        <td className="px-4 py-3 max-w-sm">
                          <div className="font-mono text-rose-700">
                            {f.std_error_code || '—'}
                            {f.raw_error_code ? ` (${f.raw_error_code})` : ''}
                          </div>
                          <div className="text-apple-ink-muted-80 break-all">{f.fail_reason || '—'}</div>
                        </td>
                        <td className="px-4 py-3">
                          <Badge
                            tone={
                              f.handle_status === 2 ? 'green' : f.handle_status === 1 ? 'indigo' : 'amber'
                            }
                          >
                            {f.handle_status === 2 ? '已解决' : f.handle_status === 1 ? '处理中' : '待跟进'}
                          </Badge>
                          <div className="mt-1 font-mono text-apple-ink-muted-48">
                            {formatUtcTime(f.created_at)}
                          </div>
                        </td>
                        <td className="px-4 py-3 text-right">
                          {f.fail_no && f.handle_status !== 2 ? (
                            <div className="inline-flex items-center gap-1.5">
                              {f.handle_status !== 1 && (
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="secondary"
                                  onClick={() => void handleUpdateFailStatus(f.fail_no!, 1)}
                                >
                                  跟进中
                                </Button>
                              )}
                              <Button
                                type="button"
                                size="sm"
                                onClick={() => void handleUpdateFailStatus(f.fail_no!, 2)}
                              >
                                标已解决
                              </Button>
                            </div>
                          ) : (
                            <span className="text-apple-ink-muted-48">已闭环</span>
                          )}
                        </td>
                      </tr>
                    ))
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

      {/* 原型同款代付详情与操作抽屉 */}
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
            <Badge tone={getStatusMeta(PAYOUT_STATUS_MAP, detailOrder.status).tone}>
              {getStatusMeta(PAYOUT_STATUS_MAP, detailOrder.status).label}
            </Badge>
          ) : undefined
        }
        size="lg"
        footer={
          detailOrder ? (
            <div className="w-full flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                {(detailOrder.status === 2 || detailOrder.status === 3 || detailOrder.status === 8) && (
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
                {(detailOrder.status === 1 ||
                  detailOrder.status === 2 ||
                  detailOrder.status === 3 ||
                  detailOrder.status === 8) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="danger"
                    onClick={() => {
                      setCancelTarget(detailOrder);
                      setCancelReason('');
                    }}
                  >
                    <Ban className="h-3.5 w-3.5" />
                    {detailOrder.status === 3 || detailOrder.status === 8
                      ? '向上游请求撤单'
                      : '安全撤单并解冻'}
                  </Button>
                )}
                {(detailOrder.status === 4 || detailOrder.status === 5) && (
                  <Button
                    type="button"
                    size="sm"
                    variant="secondary"
                    onClick={() => void handleOpenReceipt(detailOrder)}
                  >
                    <FileText className="h-3.5 w-3.5" />
                    电子回执单
                  </Button>
                )}
                {(detailOrder.status === 4 ||
                  detailOrder.status === 5 ||
                  detailOrder.status === 6 ||
                  detailOrder.status === 7) &&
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
            {/* 顶部 5 列金额与利润条 */}
            <div className="grid grid-cols-2 sm:grid-cols-5 gap-2.5">
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-xs text-apple-ink-muted-48">申请金额</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(detailOrder.apply_amount, detailOrder.currency)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-xs text-apple-ink-muted-48">商户实扣</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(detailOrder.actual_deduct_amount)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-xs text-apple-ink-muted-48">收款人实收</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(detailOrder.payee_receive_amount)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-xs text-apple-ink-muted-48">商户手续费</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(detailOrder.merchant_fee)}
                </div>
              </div>
              <div className="rounded-apple-md border border-emerald-200 bg-emerald-50/70 px-3 py-2.5">
                <div className="text-xs text-emerald-700 font-medium">平台净利润</div>
                <div className="mt-1 font-mono text-sm font-semibold text-emerald-800 tabular-nums">
                  {formatMoney(detailOrder.platform_profit)}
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

            {/* 3x3 KV 网格 */}
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 text-xs">
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">下游商户</div>
                <div className="mt-0.5 font-medium text-apple-ink">
                  {detailOrder.merchant_no || `#${detailOrder.merchant_id ?? '—'}`}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">代付方式 / 国家</div>
                <div className="mt-0.5 font-mono text-apple-ink">
                  {detailOrder.method_code || '—'} / {detailOrder.country_code || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">出款通道 / MID</div>
                <div className="mt-0.5 font-mono text-apple-ink">
                  {detailOrder.channel_code || '—'} / {detailOrder.account_code || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">收款人姓名</div>
                <div className="mt-0.5 font-medium text-apple-ink">
                  {detailOrder.payee_name || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">收款账号 / 银行</div>
                <div className="mt-0.5 font-mono text-apple-ink break-all">
                  {maskPayeeAccount(detailOrder.payee_account) || '—'}
                  {detailOrder.bank_code ? ` (${detailOrder.bank_code})` : ''}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">上游单号</div>
                <div className="mt-0.5 font-mono text-apple-ink break-all">
                  {detailOrder.channel_order_no || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">账务冻结单号</div>
                <div className="mt-0.5 font-mono text-apple-ink break-all">
                  {detailOrder.freeze_no || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">账务终态凭证号</div>
                <div className="mt-0.5 font-mono text-apple-ink break-all">
                  {detailOrder.ledger_journal_no || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">完成 / 创建时间</div>
                <div className="mt-0.5 font-mono text-apple-ink">
                  {detailOrder.completed_at
                    ? formatUtcTime(detailOrder.completed_at)
                    : formatUtcTime(detailOrder.created_at)}
                </div>
              </div>
            </div>

            {detailOrder.draw_url && (
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3.5 py-2.5 text-xs flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-apple-ink-muted-48">待收款人领取链接（Claim Link）</div>
                  <div className="font-mono text-apple-ink truncate mt-0.5">{detailOrder.draw_url}</div>
                </div>
                <a
                  href={detailOrder.draw_url}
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
                  状态流转轨迹（t_payout_order_log）
                </h4>
                <span className="text-xs text-apple-ink-muted-48 font-mono">
                  共 {detailLogs.length} 条
                </span>
              </div>
              {detailLoading ? (
                <div className="py-8 text-center text-xs text-apple-ink-muted-48">正在加载轨迹…</div>
              ) : (
                <VerticalTimeline entries={timelineEntries} emptyText="暂无状态流转轨迹" />
              )}
            </div>
          </div>
        )}
      </Drawer>

      {/* 安全撤单弹窗 */}
      <Modal
        open={Boolean(cancelTarget)}
        onClose={() => setCancelTarget(null)}
        title="安全撤单并解冻资金"
        subtitle={cancelTarget ? `代付单号：${cancelTarget.order_no}` : ''}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCancelTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              variant="danger"
              disabled={canceling || !cancelReason.trim()}
              onClick={() => void handleCancel()}
            >
              {canceling ? '处理中…' : '确认撤单并解冻'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Alert tone="amber">
            仅「待二次确认 / 待出款排队」且尚未派发上游的代付单允许撤单解冻。出款中（含 UNKNOWN）严禁撤单。
          </Alert>
          <div>
            <Label htmlFor="cancel-reason">撤单原因 *</Label>
            <Textarea
              id="cancel-reason"
              rows={3}
              className="mt-1.5"
              value={cancelReason}
              onChange={(e) => setCancelReason(e.target.value)}
              placeholder="请填写运营撤单说明（写入审计日志与订单轨迹）"
            />
          </div>
        </div>
      </Modal>

      {/* 二次确认审批弹窗 */}
      <Modal
        open={Boolean(confirmModal)}
        onClose={() => setConfirmModal(null)}
        title={confirmModal?.approved ? '确认放行大额代付' : '拒绝代付并解冻余额'}
        subtitle={
          confirmModal
            ? `确认单 ${confirmModal.item.confirm_no} · 订单 ${confirmModal.item.order_no}`
            : ''
        }
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setConfirmModal(null)}>
              取消
            </Button>
            <Button
              type="button"
              variant={confirmModal?.approved ? 'primary' : 'danger'}
              disabled={confirmSubmitting}
              onClick={() => void handleConfirmSubmit()}
            >
              {confirmSubmitting ? '提交中…' : confirmModal?.approved ? '确认放行' : '确认拒绝'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          {confirmModal && (
            <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3.5 py-2.5 text-xs space-y-1">
              <div>
                金额：
                <strong className="font-mono text-apple-ink">
                  {formatMoney(confirmModal.item.amount, confirmModal.item.currency)}
                </strong>
              </div>
              <div>
                商户：<strong>{confirmModal.item.merchant_no || `#${confirmModal.item.merchant_id}`}</strong>
              </div>
            </div>
          )}
          <div>
            <Label htmlFor="confirm-remark">审批备注</Label>
            <Textarea
              id="confirm-remark"
              rows={3}
              className="mt-1.5"
              value={confirmRemark}
              onChange={(e) => setConfirmRemark(e.target.value)}
              placeholder={
                confirmModal?.approved ? '可选：填写核实记录' : '建议填写拒绝原因（将透传给商户）'
              }
            />
          </div>
        </div>
      </Modal>

      {/* 部分成功双人复核退回弹窗 */}
      <Modal
        open={Boolean(partialTarget)}
        onClose={() => setPartialTarget(null)}
        title={
          partialAction === 'submit'
            ? '初审核实上游回单（第 1 步）'
            : partialAction === 'approve'
              ? '财务双人复核并放行退回（第 2 步）'
              : '驳回部分退回申请'
        }
        subtitle={partialTarget ? `退回单 ${partialTarget.refund_no} · 原单 ${partialTarget.order_no}` : ''}
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setPartialTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              variant={partialAction === 'reject' ? 'danger' : 'primary'}
              disabled={
                partialSubmitting ||
                (partialAction === 'submit' && partialVerifyNote.trim().length < 4)
              }
              onClick={() => void handlePartialSubmit()}
            >
              {partialSubmitting
                ? '处理中…'
                : partialAction === 'submit'
                  ? '提交待复核'
                  : partialAction === 'approve'
                    ? '复核放行并退回余额'
                    : '确认驳回重审'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          {partialAction === 'submit' ? (
            <Alert tone="indigo">
              单次可填部分金额以支持分次退回，且不得超过未成功差额{' '}
              {partialTarget ? formatMoney(partialTarget.failed_amount, partialTarget.currency) : ''}。提交后需由另一位复核人放行入账。
            </Alert>
          ) : (
            <Alert tone="amber">
              双人复核红线：复核放行人不可与初审提交人（操作员 #{partialTarget?.operator_id ?? '—'}）为同一账号。本次锁定退回金额：
              {partialTarget ? formatMoney(partialTarget.refund_amount, partialTarget.currency) : ''}。
            </Alert>
          )}
          <div>
            <Label htmlFor="partial-amount">
              {partialAction === 'submit' ? '本次退回金额（留空默认退全额剩余差额）' : '本次锁定退回金额'}
            </Label>
            <Input
              id="partial-amount"
              className="mt-1.5 font-mono"
              disabled={partialAction !== 'submit'}
              value={partialAmount}
              onChange={(e) => setPartialAmount(e.target.value)}
              placeholder={partialTarget?.refund_amount || partialTarget?.failed_amount || '0.00'}
            />
          </div>
          <div>
            <Label htmlFor="partial-verify">上游退回核实凭证 / 回单号 *</Label>
            <Input
              id="partial-verify"
              className="mt-1.5"
              disabled={partialAction !== 'submit'}
              value={partialVerifyNote}
              onChange={(e) => setPartialVerifyNote(e.target.value)}
              placeholder="例如：银行退汇回单号 BANK-RET-20261211-001（至少 4 字符）"
            />
          </div>
          <div>
            <Label htmlFor="partial-remark">处理备注</Label>
            <Textarea
              id="partial-remark"
              rows={2}
              className="mt-1.5"
              value={partialRemark}
              onChange={(e) => setPartialRemark(e.target.value)}
              placeholder={partialAction === 'reject' ? '请填写驳回原因' : '可选：核实或复核说明'}
            />
          </div>
        </div>
      </Modal>

      {/* 代付电子回执单预览弹窗 */}
      <Modal
        open={receiptOpen}
        onClose={() => setReceiptOpen(false)}
        title="出款电子回执单"
        subtitle={
          receiptData?.order_no
            ? `平台单号 ${receiptData.order_no} · 上游流水 ${receiptData.channel_order_no || '—'}`
            : detailOrder?.order_no
        }
        footer={
          <Button type="button" size="sm" variant="secondary" onClick={() => setReceiptOpen(false)}>
            关闭
          </Button>
        }
      >
        {receiptLoading ? (
          <div className="py-10 text-center text-xs text-apple-ink-muted-48">
            正在向上游通道拉取电子回执单…
          </div>
        ) : receiptData ? (
          <div className="space-y-3 text-xs">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl px-3 py-2">
                <div className="text-apple-ink-muted-48">回执类型</div>
                <div className="mt-0.5 font-mono font-semibold text-apple-ink">
                  {receiptData.receipt_type || 'STRUCTURED'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl px-3 py-2">
                <div className="text-apple-ink-muted-48">银行参考号</div>
                <div className="mt-0.5 font-mono font-semibold text-apple-ink">
                  {receiptData.bank_reference_no || '—'}
                </div>
              </div>
            </div>
            {receiptData.receipt_url && (
              <div className="rounded-apple-md border border-apple-hairline bg-apple-canvas p-3 flex items-center justify-between gap-2">
                <div className="truncate font-mono text-apple-ink-muted-80">
                  {receiptData.receipt_url}
                </div>
                <a
                  href={receiptData.receipt_url}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 font-semibold text-apple-primary hover:underline shrink-0"
                >
                  打开回执
                  <ExternalLink className="h-3.5 w-3.5" />
                </a>
              </div>
            )}
            {receiptData.content_base64 && (
              <div className="space-y-2">
                {receiptData.content_type?.startsWith('image/') && (
                  <img
                    src={`data:${receiptData.content_type};base64,${receiptData.content_base64}`}
                    alt={receiptData.file_name || 'payout-receipt'}
                    className="max-h-96 w-full object-contain rounded-apple-md border border-apple-hairline"
                  />
                )}
                <a
                  href={`data:${receiptData.content_type || 'application/octet-stream'};base64,${receiptData.content_base64}`}
                  download={receiptData.file_name || `${receiptData.order_no || 'receipt'}.pdf`}
                  className="inline-flex items-center gap-1.5 font-semibold text-apple-primary hover:underline"
                >
                  <Download className="h-3.5 w-3.5" />
                  下载回执文件（{receiptData.file_name || receiptData.content_type || 'attachment'}）
                </a>
              </div>
            )}
            {receiptData.structured_json && (
              <pre className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3 font-mono text-xs text-apple-ink overflow-x-auto max-h-64">
                {receiptData.structured_json}
              </pre>
            )}
            {!receiptData.receipt_url &&
              !receiptData.content_base64 &&
              !receiptData.structured_json && (
                <Alert tone="amber">
                  上游通道暂未返回电子回执文件（{receiptData.raw_message || receiptData.raw_code || '无附带载荷'}）。
                </Alert>
              )}
          </div>
        ) : null}
      </Modal>
    </div>
  );
}
