import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  Clock,
  Download,
  History,
  Link2,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldAlert,
  Upload,
} from 'lucide-react';
import { tradeApi, type PayinOrderInfo, type PayinPreDisputeInfo } from '@/lib/tradeApi';
import {
  DEDUCT_STATUS_MAP,
  exportRowsToCsv,
  formatMoney,
  formatUtcTime,
  getStatusMeta,
  MATCH_STATUS_MAP,
  PRE_DISPUTE_STATUS_MAP,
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
  Input,
  Label,
  Modal,
  PageHeader,
  PaginationBar,
  Select,
  StatCard,
  Textarea,
} from '@/components/ui';

const PRE_DISPUTE_CSV_TEMPLATE = `channel_code,upstream_case_no,order_no,merchant_order_no,channel_order_no,card_scheme,currency,pre_dispute_amount,reason_code,reason_desc,channel_cost_fee,auto_refund
PAYPLUS,RDR-20261211-01,PI261211000001,,,VISA,USD,120.00,10.4,Ethoca/RDR 持卡人未授权预警,12.00,true
PAYPLUS,RDR-20261211-02,,MORD-99988,,MASTERCARD,USD,85.50,13.1,商品未收到预拒付预警,12.00,false`;

export function PayinPreDisputesPage() {
  const navigate = useNavigate();
  const [items, setItems] = useState<PayinPreDisputeInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  const [notice, setNotice] = useState<{ tone: 'green' | 'red' | 'amber'; text: string } | null>(null);

  // 紧凑筛选条件
  const [keyword, setKeyword] = useState('');
  const [matchFilter, setMatchFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [channelFilter, setChannelFilter] = useState('');

  // 最近成功订单（用于人工匹配弹窗快捷下拉）
  const [recentOrders, setRecentOrders] = useState<PayinOrderInfo[]>([]);

  // 手工登记弹窗
  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState({
    channel_code: '',
    upstream_case_no: '',
    order_no: '',
    merchant_order_no: '',
    channel_order_no: '',
    card_scheme: 'VISA',
    currency: 'USD',
    pre_dispute_amount: '',
    reason_code: '',
    reason_desc: '',
    channel_cost_fee: '0',
    auto_refund: true,
  });
  const [creating, setCreating] = useState(false);

  // 处置弹窗
  const [actionModal, setActionModal] = useState<{
    item: PayinPreDisputeInfo;
    action: string;
    title: string;
    needOrderNo?: boolean;
  } | null>(null);
  const [actionOrderNo, setActionOrderNo] = useState('');
  const [actionRemark, setActionRemark] = useState('');
  const [handling, setHandling] = useState(false);

  // 批量导入与时间轴
  const [importOpen, setImportOpen] = useState(false);
  const [timelineTarget, setTimelineTarget] = useState<{ caseNo: string; orderNo?: string } | null>(
    null,
  );

  const [pageSize, setPageSize] = useState(20);

  useEffect(() => {
    void (async () => {
      try {
        const res = await tradeApi.listPayinOrders({ page: 1, page_size: 100, status: 4 });
        setRecentOrders(res.items ?? []);
      } catch {
        // 辅助下拉失败不影响页面
      }
    })();
  }, []);

  const loadList = useCallback(async () => {
    setLoading(true);
    try {
      const kw = keyword.trim();
      const res = await tradeApi.listPayinPreDisputes({
        page,
        page_size: pageSize,
        pre_dispute_no: kw.startsWith('PD') ? kw : undefined,
        order_no: kw && !kw.startsWith('PD') ? kw : undefined,
        channel_code: channelFilter.trim() || undefined,
        status: statusFilter ? Number(statusFilter) : undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载预拒付列表失败' });
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, keyword, channelFilter, statusFilter]);

  useEffect(() => {
    void loadList();
  }, [loadList]);

  const visibleItems = useMemo(() => {
    return items.filter((item) => {
      if (matchFilter && String(item.match_status ?? '') !== matchFilter) return false;
      return true;
    });
  }, [items, matchFilter]);

  const kpiStats = useMemo(() => {
    const pending = items.filter((i) => i.status === 1 || i.status === 2).length;
    const unmatched = items.filter((i) => i.match_status === 2).length;
    const refundFailed = items.filter((i) => i.status === 3).length;
    const resolved = items.filter((i) => i.status === 4).length;
    return { pending, unmatched, refundFailed, resolved };
  }, [items]);

  const handleCreate = async () => {
    if (!form.channel_code.trim() || !form.pre_dispute_amount.trim()) return;
    setCreating(true);
    setNotice(null);
    try {
      const res = await tradeApi.createPayinPreDispute({
        channel_code: form.channel_code.trim(),
        upstream_case_no: form.upstream_case_no.trim() || undefined,
        order_no: form.order_no.trim() || undefined,
        merchant_order_no: form.merchant_order_no.trim() || undefined,
        channel_order_no: form.channel_order_no.trim() || undefined,
        card_scheme: form.card_scheme.trim() || undefined,
        currency: form.currency.trim() || undefined,
        pre_dispute_amount: form.pre_dispute_amount.trim(),
        reason_code: form.reason_code.trim() || undefined,
        reason_desc: form.reason_desc.trim() || undefined,
        channel_cost_fee: form.channel_cost_fee.trim() || undefined,
        auto_refund: form.auto_refund,
      });
      setNotice({
        tone: 'green',
        text: res.deduplicated
          ? `检测到重复预警，已幂等返回既有单号 ${res.item?.pre_dispute_no || ''}`
          : `预拒付单 ${res.item?.pre_dispute_no || ''} 登记成功${res.item?.match_status === 2 ? '（未匹配到原单，已转待人工匹配队列）' : ''}`,
      });
      setCreateOpen(false);
      await loadList();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '登记预拒付失败' });
    } finally {
      setCreating(false);
    }
  };

  const handleActionSubmit = async () => {
    if (!actionModal) return;
    if (actionModal.needOrderNo && !actionOrderNo.trim()) return;
    setHandling(true);
    setNotice(null);
    try {
      const res = await tradeApi.handlePayinPreDispute(actionModal.item.pre_dispute_no, {
        action: actionModal.action,
        order_no: actionModal.needOrderNo ? actionOrderNo.trim() : undefined,
        remark: actionRemark.trim() || undefined,
      });
      setNotice({
        tone: 'green',
        text: res.converted_dispute_no
          ? `预拒付 ${actionModal.item.pre_dispute_no} 已转正式拒付：${res.converted_dispute_no}`
          : `预拒付 ${actionModal.item.pre_dispute_no} 操作「${actionModal.title}」执行成功`,
      });
      setActionModal(null);
      setActionOrderNo('');
      setActionRemark('');
      await loadList();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '操作失败' });
    } finally {
      setHandling(false);
    }
  };

  const validateImportRow = useCallback((row: Record<string, string>): PreviewValidationResult => {
    const refNo = row.order_no || row.merchant_order_no || row.channel_order_no || row.upstream_case_no || '';
    const amount = row.pre_dispute_amount || '';
    const amtNum = Number(amount);
    const hasChannel = Boolean(row.channel_code);
    const ok = hasChannel && Number.isFinite(amtNum) && amtNum > 0;
    return {
      keyLabel: refNo || '无单号（将入待人工匹配）',
      amountLabel: `${row.currency || 'USD'} ${amount || '0'}`,
      summary: `${row.card_scheme || 'CARD'} · ${row.reason_code || ''} ${row.reason_desc || ''}`.trim(),
      ok,
      reason: !hasChannel ? '缺少 channel_code' : !ok ? '金额需 > 0' : undefined,
    };
  }, []);

  const handleExportCsv = () => {
    exportRowsToCsv(
      `payin_pre_disputes_${new Date().toISOString().slice(0, 10)}.csv`,
      [
        '预拒付单号',
        '上游案件号',
        '卡组',
        '通道',
        '匹配状态',
        '原代收单号',
        '商户号',
        '币种',
        '预警金额',
        '预拒付处理费',
        '原因码',
        '案件状态',
        '扣款状态',
        '关联退款单',
        '转正式拒付单',
        '通知时间',
      ],
      visibleItems.map((i) => [
        i.pre_dispute_no,
        i.upstream_case_no || '',
        i.card_scheme || '',
        i.channel_code || '',
        getStatusMeta(MATCH_STATUS_MAP, i.match_status).label,
        i.order_no || '',
        i.merchant_no || i.merchant_id || '',
        i.currency || '',
        i.pre_dispute_amount || '0',
        i.pre_dispute_fee || '0',
        i.reason_code || '',
        getStatusMeta(PRE_DISPUTE_STATUS_MAP, i.status).label,
        getStatusMeta(DEDUCT_STATUS_MAP, i.deduct_status).label,
        i.refund_no || '',
        i.converted_dispute_no || '',
        formatUtcTime(i.notified_at || i.created_at),
      ]),
    );
  };

  return (
    <div className="space-y-5">
      <PageHeader
        title="预拒付管理 (Ethoca / RDR)"
        subtitle="在 24h 黄金窗口内处置卡组预警：支持原单人工匹配（未匹配严禁自动扣费）、联动自动退款止损、重试扣费及一键升级正式拒付。"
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
              onClick={() => navigate('/trades/refunds')}
            >
              <RotateCcw className="h-3.5 w-3.5" />
              退款管理
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => navigate('/disputes/chargebacks')}
            >
              <AlertTriangle className="h-3.5 w-3.5" />
              正式拒付管理
            </Button>
            <Button type="button" size="sm" variant="secondary" onClick={() => void loadList()}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="h-3.5 w-3.5" />
              手工登记预拒付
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
          label="待处理预警（24h SLA）"
          value={<span className={kpiStats.pending > 0 ? 'text-amber-700' : ''}>{kpiStats.pending}</span>}
          icon={<Clock className="h-4 w-4 text-amber-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">建议尽快退款止损</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setMatchFilter('');
                  setStatusFilter('1');
                  setPage(1);
                }}
              >
                仅看待处理
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
        <StatCard
          label="待人工匹配原单"
          value={<span className={kpiStats.unmatched > 0 ? 'text-rose-700' : ''}>{kpiStats.unmatched}</span>}
          icon={<Link2 className="h-4 w-4 text-rose-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">未匹配禁止自动扣费</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setStatusFilter('');
                  setMatchFilter('2');
                }}
              >
                仅看未匹配
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
        <StatCard
          label="退款失败待跟进"
          value={
            <span className={kpiStats.refundFailed > 0 ? 'text-rose-700' : ''}>
              {kpiStats.refundFailed}
            </span>
          }
          icon={<AlertTriangle className="h-4 w-4 text-rose-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">禁止未退款直接关单</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setMatchFilter('');
                  setStatusFilter('3');
                  setPage(1);
                }}
              >
                仅看失败
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
        <StatCard
          label="已止损解决（免计拒付率）"
          value={<span className="text-emerald-700">{kpiStats.resolved}</span>}
          icon={<CheckCircle2 className="h-4 w-4 text-emerald-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">成功阻断正式拒付</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setMatchFilter('');
                  setStatusFilter('4');
                  setPage(1);
                }}
              >
                仅看已解决
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
      </div>

      {/* 原型同款紧凑单行筛选栏（含右侧批量导入与导出） */}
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
                placeholder="搜索预拒付单号 (PD...) / 原代收单号"
              />
            </div>

            <div className="w-40">
              <Select value={matchFilter} onChange={(e) => setMatchFilter(e.target.value)}>
                <option value="">原单匹配：全部</option>
                {Object.entries(MATCH_STATUS_MAP).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v.label}
                  </option>
                ))}
              </Select>
            </div>

            <div className="w-44">
              <Select
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">处置状态：全部</option>
                {Object.entries(PRE_DISPUTE_STATUS_MAP).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v.label}
                  </option>
                ))}
              </Select>
            </div>

            <div className="w-36">
              <Input
                value={channelFilter}
                onChange={(e) => setChannelFilter(e.target.value)}
                placeholder="上游通道编码"
              />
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
                setMatchFilter('');
                setStatusFilter('');
                setChannelFilter('');
                setPage(1);
              }}
            >
              重置
            </Button>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" size="sm" variant="secondary" onClick={() => setImportOpen(true)}>
              <Upload className="h-3.5 w-3.5" />
              批量导入预拒付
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

      {/* 原型同款 6 列预拒付工作台表 */}
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
              <tr>
                <th className="px-4 py-3 font-semibold">预拒付单号 / 卡组 / 上游案件号</th>
                <th className="px-4 py-3 font-semibold">原单匹配与商户</th>
                <th className="px-4 py-3 font-semibold text-right">涉及金额与预拒付处理费</th>
                <th className="px-4 py-3 font-semibold">预警原因与通知时间</th>
                <th className="px-4 py-3 font-semibold">处理状态 / 关联单号</th>
                <th className="px-4 py-3 font-semibold text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {loading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    正在加载预拒付案件…
                  </td>
                </tr>
              ) : visibleItems.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    暂无符合条件的预拒付预警记录
                  </td>
                </tr>
              ) : (
                visibleItems.map((item) => {
                  const st = getStatusMeta(PRE_DISPUTE_STATUS_MAP, item.status);
                  const ms = getStatusMeta(MATCH_STATUS_MAP, item.match_status);
                  const ds = getStatusMeta(DEDUCT_STATUS_MAP, item.deduct_status);
                  const isUnmatched = item.match_status === 2;
                  const canOperate = item.status === 1 || item.status === 2 || item.status === 3;
                  const canRetryDeduct =
                    !isUnmatched &&
                    (item.deduct_status === 1 || item.deduct_status === 4 || item.deduct_status === 5);

                  return (
                    <tr
                      key={item.pre_dispute_no}
                      className="hover:bg-apple-surface-pearl/70 transition-colors"
                    >
                      <td className="px-4 py-3 align-top font-mono">
                        <div className="font-semibold text-apple-ink">{item.pre_dispute_no}</div>
                        <div className="mt-1 flex flex-wrap items-center gap-1">
                          {item.card_scheme && <Badge tone="indigo">{item.card_scheme}</Badge>}
                          <span className="text-apple-ink-muted-48">{item.channel_code || '—'}</span>
                        </div>
                        {item.upstream_case_no && (
                          <div className="text-apple-ink-muted-48 mt-0.5">
                            上游：{item.upstream_case_no}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3 align-top">
                        {isUnmatched ? (
                          <div className="space-y-1">
                            <Badge tone="amber">待人工匹配（禁止自动扣费）</Badge>
                            {item.merchant_order_no && (
                              <div className="font-mono text-apple-ink-muted-48">
                                线索单号：{item.merchant_order_no}
                              </div>
                            )}
                          </div>
                        ) : (
                          <>
                            <div className="flex items-center gap-1.5">
                              <span className="font-mono font-medium text-apple-ink">
                                {item.order_no || '—'}
                              </span>
                              <Badge tone={ms.tone}>{ms.label}</Badge>
                            </div>
                            <div className="text-apple-ink-muted-80 mt-0.5">
                              商户：{item.merchant_no || `#${item.merchant_id ?? '—'}`}
                            </div>
                          </>
                        )}
                      </td>
                      <td className="px-4 py-3 align-top text-right font-mono tabular-nums">
                        <div className="font-semibold text-apple-ink">
                          {formatMoney(item.pre_dispute_amount, item.currency)}
                        </div>
                        <div className="text-apple-ink-muted-48 mt-0.5">
                          处理费 {formatMoney(item.pre_dispute_fee)} · 上游成本{' '}
                          {formatMoney(item.channel_cost_fee)}
                        </div>
                      </td>
                      <td className="px-4 py-3 align-top max-w-xs">
                        <div className="font-mono font-medium text-apple-ink">
                          {item.reason_code || 'ALERT'}
                        </div>
                        <div className="text-apple-ink-muted-80 break-all">
                          {item.reason_desc || '上游卡组预警'}
                        </div>
                        <div className="mt-1 font-mono text-apple-ink-muted-48">
                          通知：{formatUtcTime(item.notified_at || item.created_at)}
                        </div>
                      </td>
                      <td className="px-4 py-3 align-top">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <Badge tone={st.tone}>{st.label}</Badge>
                          <Badge tone={ds.tone}>{ds.label}</Badge>
                        </div>
                        {item.refund_no && (
                          <div className="mt-1 font-mono text-apple-ink-muted-80">
                            退款单：{item.refund_no}
                          </div>
                        )}
                        {item.converted_dispute_no && (
                          <div className="mt-1 font-mono text-rose-700">
                            已转拒付：{item.converted_dispute_no}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3 align-top text-right">
                        <div className="inline-flex flex-wrap justify-end gap-1.5">
                          {isUnmatched && canOperate && (
                            <Button
                              type="button"
                              size="sm"
                              onClick={() => {
                                setActionModal({
                                  item,
                                  action: 'match_order',
                                  title: '人工匹配原代收订单',
                                  needOrderNo: true,
                                });
                                setActionOrderNo(item.order_no || '');
                                setActionRemark('');
                              }}
                            >
                              <Link2 className="h-3.5 w-3.5" />
                              人工匹配原单
                            </Button>
                          )}
                          {!isUnmatched && (item.status === 1 || item.status === 3) && (
                            <Button
                              type="button"
                              size="sm"
                              onClick={() => {
                                setActionModal({
                                  item,
                                  action: 'trigger_refund',
                                  title: '发起联动退款止损',
                                });
                                setActionRemark('');
                              }}
                            >
                              退款止损
                            </Button>
                          )}
                          {!isUnmatched && canOperate && (
                            <>
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                onClick={() => {
                                  setActionModal({
                                    item,
                                    action: 'resolve',
                                    title: '标记已解决（不计拒付率）',
                                  });
                                  setActionRemark('');
                                }}
                              >
                                已解决
                              </Button>
                              <Button
                                type="button"
                                size="sm"
                                variant="danger"
                                onClick={() => {
                                  setActionModal({
                                    item,
                                    action: 'convert_dispute',
                                    title: '转为正式拒付',
                                  });
                                  setActionRemark('');
                                }}
                              >
                                转正式拒付
                              </Button>
                            </>
                          )}
                          {canRetryDeduct && (
                            <Button
                              type="button"
                              size="sm"
                              variant="secondary"
                              onClick={() => {
                                setActionModal({
                                  item,
                                  action: 'retry_deduct',
                                  title: '重试扣除预拒付处理费',
                                });
                                setActionRemark('');
                              }}
                            >
                              重试扣费
                            </Button>
                          )}
                          <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            onClick={() =>
                              setTimelineTarget({
                                caseNo: item.pre_dispute_no,
                                orderNo: item.order_no,
                              })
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

      {/* 手工登记预拒付弹窗 */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="手工登记预拒付预警"
        subtitle="填写上游卡组/渠道预警信息；若未能定位原单将自动进入「待人工匹配」队列且不触发自动扣费"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={creating || !form.channel_code.trim() || !form.pre_dispute_amount.trim()}
              onClick={() => void handleCreate()}
            >
              {creating ? '提交中…' : '确认登记'}
            </Button>
          </>
        }
      >
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
          <div>
            <Label htmlFor="pd-channel">上游通道编码 *</Label>
            <Input
              id="pd-channel"
              className="mt-1.5 font-mono"
              value={form.channel_code}
              onChange={(e) => setForm({ ...form, channel_code: e.target.value })}
              placeholder="如 PAYPLUS"
            />
          </div>
          <div>
            <Label htmlFor="pd-case">上游预警案件号（幂等键）</Label>
            <Input
              id="pd-case"
              className="mt-1.5 font-mono"
              value={form.upstream_case_no}
              onChange={(e) => setForm({ ...form, upstream_case_no: e.target.value })}
              placeholder="Ethoca / RDR Alert ID"
            />
          </div>
          <div>
            <Label htmlFor="pd-order">平台原代收单号（优先匹配）</Label>
            <Input
              id="pd-order"
              className="mt-1.5 font-mono"
              value={form.order_no}
              onChange={(e) => setForm({ ...form, order_no: e.target.value })}
              placeholder="PI..."
            />
          </div>
          <div>
            <Label htmlFor="pd-ch-order">上游订单号（备选匹配）</Label>
            <Input
              id="pd-ch-order"
              className="mt-1.5 font-mono"
              value={form.channel_order_no}
              onChange={(e) => setForm({ ...form, channel_order_no: e.target.value })}
            />
          </div>
          <div>
            <Label htmlFor="pd-scheme">卡组</Label>
            <Select
              id="pd-scheme"
              className="mt-1.5"
              value={form.card_scheme}
              onChange={(e) => setForm({ ...form, card_scheme: e.target.value })}
            >
              <option value="VISA">VISA</option>
              <option value="MASTERCARD">MASTERCARD</option>
              <option value="AMEX">AMEX</option>
              <option value="JCB">JCB</option>
            </Select>
          </div>
          <div>
            <Label htmlFor="pd-cur">币种</Label>
            <Input
              id="pd-cur"
              className="mt-1.5 font-mono"
              value={form.currency}
              onChange={(e) => setForm({ ...form, currency: e.target.value })}
            />
          </div>
          <div>
            <Label htmlFor="pd-amt">预警金额 *</Label>
            <Input
              id="pd-amt"
              className="mt-1.5 font-mono"
              value={form.pre_dispute_amount}
              onChange={(e) => setForm({ ...form, pre_dispute_amount: e.target.value })}
              placeholder="120.00"
            />
          </div>
          <div>
            <Label htmlFor="pd-cost">上游成本处理费</Label>
            <Input
              id="pd-cost"
              className="mt-1.5 font-mono"
              value={form.channel_cost_fee}
              onChange={(e) => setForm({ ...form, channel_cost_fee: e.target.value })}
            />
          </div>
          <div>
            <Label htmlFor="pd-rcode">Reason Code</Label>
            <Input
              id="pd-rcode"
              className="mt-1.5 font-mono"
              value={form.reason_code}
              onChange={(e) => setForm({ ...form, reason_code: e.target.value })}
              placeholder="如 10.4 / 4837"
            />
          </div>
          <div className="flex items-end pb-2">
            <label className="inline-flex items-center gap-2 text-xs text-apple-ink cursor-pointer">
              <input
                type="checkbox"
                checked={form.auto_refund}
                onChange={(e) => setForm({ ...form, auto_refund: e.target.checked })}
              />
              匹配成功时立即联动自动退款止损
            </label>
          </div>
          <div className="md:col-span-2">
            <Label htmlFor="pd-desc">原因描述</Label>
            <Textarea
              id="pd-desc"
              rows={2}
              className="mt-1.5"
              value={form.reason_desc}
              onChange={(e) => setForm({ ...form, reason_desc: e.target.value })}
            />
          </div>
        </div>
      </Modal>

      {/* 处置操作弹窗（人工匹配支持从近期成功订单选择） */}
      <Modal
        open={Boolean(actionModal)}
        onClose={() => setActionModal(null)}
        title={actionModal?.title ?? ''}
        subtitle={actionModal ? `预拒付单：${actionModal.item.pre_dispute_no}` : ''}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setActionModal(null)}>
              取消
            </Button>
            <Button
              type="button"
              variant={actionModal?.action === 'convert_dispute' ? 'danger' : 'primary'}
              disabled={handling || (Boolean(actionModal?.needOrderNo) && !actionOrderNo.trim())}
              onClick={() => void handleActionSubmit()}
            >
              {handling ? '执行中…' : '确认执行'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          {actionModal?.needOrderNo && (
            <>
              <Alert tone="amber">
                人工绑定原代收订单后，系统将补齐商户归属并计收预拒付处理费。请仔细核对金额与时间一致。
              </Alert>
              {recentOrders.length > 0 && (
                <div>
                  <Label htmlFor="pd-match-select">从近期成功订单快速选择</Label>
                  <Select
                    id="pd-match-select"
                    className="mt-1.5"
                    value={actionOrderNo}
                    onChange={(e) => setActionOrderNo(e.target.value)}
                  >
                    <option value="">请选择原代收订单（或在下方手动输入）…</option>
                    {recentOrders.map((o) => (
                      <option key={o.order_no} value={o.order_no}>
                        {o.order_no} · {o.merchant_no || `#${o.merchant_id}`} ·{' '}
                        {formatMoney(o.amount, o.currency)}
                      </option>
                    ))}
                  </Select>
                </div>
              )}
              <div>
                <Label htmlFor="pd-match-order">目标原代收订单号 *</Label>
                <Input
                  id="pd-match-order"
                  className="mt-1.5 font-mono"
                  value={actionOrderNo}
                  onChange={(e) => setActionOrderNo(e.target.value)}
                  placeholder="输入要绑定的原代收单号（PI...）"
                />
              </div>
            </>
          )}
          {actionModal?.action === 'convert_dispute' && (
            <Alert tone="amber">
              转为正式拒付后，系统将自动创建关联的正式拒付案件并带入原单与已退金额快照（防重复扣本金）。
            </Alert>
          )}
          <div>
            <Label htmlFor="pd-action-remark">处理备注</Label>
            <Textarea
              id="pd-action-remark"
              rows={3}
              className="mt-1.5"
              value={actionRemark}
              onChange={(e) => setActionRemark(e.target.value)}
              placeholder="填写操作说明（自动写入案件时间轴）"
            />
          </div>
        </div>
      </Modal>

      <BatchImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title="批量导入预拒付预警"
        subtitle="支持上游 Ethoca / RDR 报表 CSV 上传或粘贴，单批最多 500 行，自动匹配原单，未匹配自动入人工匹配队列"
        templateFilename="payin_pre_disputes_template.csv"
        templateCsv={PRE_DISPUTE_CSV_TEMPLATE}
        validateRow={validateImportRow}
        onSubmitRows={(rows) =>
          tradeApi.batchImportPayinPreDisputes(
            rows.map((r) => ({
              channel_code: r.channel_code,
              upstream_case_no: r.upstream_case_no,
              order_no: r.order_no,
              merchant_order_no: r.merchant_order_no,
              channel_order_no: r.channel_order_no,
              card_scheme: r.card_scheme,
              currency: r.currency,
              pre_dispute_amount: r.pre_dispute_amount,
              reason_code: r.reason_code,
              reason_desc: r.reason_desc,
              channel_cost_fee: r.channel_cost_fee,
              auto_refund: r.auto_refund === 'true' || r.auto_refund === '1',
            })),
          )
        }
        onImported={() => void loadList()}
      />

      <CaseTimelineDrawer
        open={Boolean(timelineTarget)}
        onClose={() => setTimelineTarget(null)}
        caseType={2}
        caseNo={timelineTarget?.caseNo ?? ''}
        orderNo={timelineTarget?.orderNo}
      />
    </div>
  );
}
