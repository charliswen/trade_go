import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  Clock,
  Download,
  FileCheck2,
  Link2,
  Plus,
  RefreshCw,
  Search,
  ShieldAlert,
  ShieldCheck,
  Upload,
} from 'lucide-react';
import { adminApi, type MerchantInfo } from '@/lib/api';
import {
  tradeApi,
  type PayinCaseTimelineInfo,
  type PayinDisputeInfo,
  type PayinOrderInfo,
} from '@/lib/tradeApi';
import {
  DEDUCT_STATUS_MAP,
  DISPUTE_STATUS_MAP,
  EVIDENCE_STATUS_MAP,
  exportRowsToCsv,
  formatMoney,
  formatUtcTime,
  getStatusMeta,
  MATCH_STATUS_MAP,
} from '@/components/trades/tradeMeta';
import {
  BatchImportModal,
  type PreviewValidationResult,
} from '@/components/trades/BatchImportModal';
import {
  mapCaseTimelinesToEntries,
  VerticalTimeline,
} from '@/components/trades/CaseTimelineDrawer';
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

const DISPUTE_CSV_TEMPLATE = `channel_code,upstream_case_no,order_no,merchant_order_no,channel_order_no,card_scheme,currency,dispute_amount,reason_code,reason_desc,channel_cost_fee,support_evidence,evidence_due_at
PAYPLUS,CB-20261211-01,PI261211000001,,,VISA,USD,200.00,10.4,Fraud - Card-Absent Environment,15.00,true,2026-12-20T00:00:00Z
PAYPLUS,CB-20261211-02,,MORD-99988,,MASTERCARD,USD,99.00,4853,Goods or Services Not Provided,15.00,true,2026-12-22T00:00:00Z`;

export function PayinDisputesPage() {
  const navigate = useNavigate();
  const [items, setItems] = useState<PayinDisputeInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  const [notice, setNotice] = useState<{ tone: 'green' | 'red' | 'amber'; text: string } | null>(null);

  // 基础字典与近期成功订单
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);
  const [recentOrders, setRecentOrders] = useState<PayinOrderInfo[]>([]);

  // 紧凑筛选条件
  const [keyword, setKeyword] = useState('');
  const [merchantIdFilter, setMerchantIdFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [afterRefundFilter, setAfterRefundFilter] = useState('');

  // 手工登记拒付弹窗
  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState({
    channel_code: '',
    upstream_case_no: '',
    order_no: '',
    merchant_order_no: '',
    channel_order_no: '',
    card_scheme: 'VISA',
    currency: 'USD',
    dispute_amount: '',
    reason_code: '10.4',
    reason_desc: '',
    channel_cost_fee: '15.00',
    support_evidence: true,
    evidence_due_at: '',
  });
  const [creating, setCreating] = useState(false);

  // 原型同款：一体化抗辩与详情抽屉（含内联证据提交 + 内联人工匹配 + 内联时间轴 + 吸底裁决按钮）
  const [drawerItem, setDrawerItem] = useState<PayinDisputeInfo | null>(null);
  const [drawerTimelines, setDrawerTimelines] = useState<PayinCaseTimelineInfo[]>([]);
  const [drawerLoading, setDrawerLoading] = useState(false);
  const [evidenceInput, setEvidenceInput] = useState('');
  const [evidenceRemark, setEvidenceRemark] = useState('');
  const [matchOrderInput, setMatchOrderInput] = useState('');
  const [decisionRemark, setDecisionRemark] = useState('');
  const [submittingAction, setSubmittingAction] = useState('');

  // 批量导入弹窗
  const [importOpen, setImportOpen] = useState(false);

  const [pageSize, setPageSize] = useState(20);

  useEffect(() => {
    void (async () => {
      try {
        const [mRes, oRes] = await Promise.all([
          adminApi.listMerchants({ page: 1, page_size: 200 }),
          tradeApi.listPayinOrders({ page: 1, page_size: 100, status: 4 }),
        ]);
        setMerchants(mRes.items ?? []);
        setRecentOrders(oRes.items ?? []);
      } catch {
        // 辅助下拉失败不影响主表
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

  const loadList = useCallback(async () => {
    setLoading(true);
    try {
      const kw = keyword.trim();
      const numericStatus = statusFilter && statusFilter !== 'active' ? Number(statusFilter) : undefined;
      const res = await tradeApi.listPayinDisputes({
        page,
        page_size: pageSize,
        dispute_no: kw.startsWith('DP') || kw.startsWith('CB') ? kw : undefined,
        order_no: kw && !kw.startsWith('DP') && !kw.startsWith('CB') ? kw : undefined,
        merchant_id: merchantIdFilter ? Number(merchantIdFilter) : undefined,
        status: numericStatus,
        is_after_refund: afterRefundFilter === '' ? undefined : Number(afterRefundFilter),
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载正式拒付列表失败' });
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, keyword, merchantIdFilter, statusFilter, afterRefundFilter]);

  useEffect(() => {
    void loadList();
  }, [loadList]);

  const visibleItems = useMemo(() => {
    if (statusFilter === 'active') {
      return items.filter((i) => i.status === 1 || i.status === 2);
    }
    return items;
  }, [items, statusFilter]);

  const kpiStats = useMemo(() => {
    const active = items.filter((i) => i.status === 1 || i.status === 2).length;
    const afterRefund = items.filter((i) => i.is_after_refund).length;
    const won = items.filter((i) => i.status === 3 || i.status === 6).length;
    const lost = items.filter((i) => i.status === 4 || i.status === 5).length;
    return { active, afterRefund, won, lost };
  }, [items]);

  const loadDrawerTimeline = async (disputeNo: string) => {
    setDrawerLoading(true);
    try {
      const res = await tradeApi.listPayinCaseTimelines({
        case_type: 3,
        case_no: disputeNo,
        page: 1,
        page_size: 100,
      });
      setDrawerTimelines(res.items ?? []);
    } catch {
      setDrawerTimelines([]);
    } finally {
      setDrawerLoading(false);
    }
  };

  const openRepresentDrawer = (item: PayinDisputeInfo) => {
    setDrawerItem(item);
    setEvidenceInput(item.evidence_files || '');
    setEvidenceRemark('');
    setMatchOrderInput(item.order_no || '');
    setDecisionRemark('');
    void loadDrawerTimeline(item.dispute_no);
  };

  const runDrawerAction = async (
    action: string,
    label: string,
    payload?: { order_no?: string; evidence_files?: string; remark?: string },
  ) => {
    if (!drawerItem) return;
    setSubmittingAction(action);
    setNotice(null);
    try {
      const res = await tradeApi.handlePayinDispute(drawerItem.dispute_no, {
        action,
        order_no: payload?.order_no,
        evidence_files: payload?.evidence_files,
        remark: payload?.remark || decisionRemark.trim() || undefined,
      });
      setNotice({
        tone: 'green',
        text: `拒付案件 ${drawerItem.dispute_no} 执行「${label}」成功${
          res.item?.reverse_journal_no ? `（反向退还凭证：${res.item.reverse_journal_no}）` : ''
        }`,
      });
      if (res.item) {
        setDrawerItem(res.item);
      }
      setEvidenceRemark('');
      setDecisionRemark('');
      await Promise.all([loadList(), loadDrawerTimeline(drawerItem.dispute_no)]);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : `${label}失败` });
    } finally {
      setSubmittingAction('');
    }
  };

  const handleCreate = async () => {
    if (!form.channel_code.trim() || !form.dispute_amount.trim()) return;
    setCreating(true);
    setNotice(null);
    try {
      const res = await tradeApi.createPayinDispute({
        channel_code: form.channel_code.trim(),
        upstream_case_no: form.upstream_case_no.trim() || undefined,
        order_no: form.order_no.trim() || undefined,
        merchant_order_no: form.merchant_order_no.trim() || undefined,
        channel_order_no: form.channel_order_no.trim() || undefined,
        card_scheme: form.card_scheme.trim() || undefined,
        currency: form.currency.trim() || undefined,
        dispute_amount: form.dispute_amount.trim(),
        reason_code: form.reason_code.trim() || undefined,
        reason_desc: form.reason_desc.trim() || undefined,
        channel_cost_fee: form.channel_cost_fee.trim() || undefined,
        support_evidence: form.support_evidence,
        evidence_due_at: form.evidence_due_at.trim() || undefined,
      });
      setNotice({
        tone: 'green',
        text: res.deduplicated
          ? `检测到重复拒付案件，已幂等返回 ${res.item?.dispute_no || ''}`
          : `正式拒付单 ${res.item?.dispute_no || ''} 登记成功${
              res.item?.is_after_refund ? '（已触发退款转争议防重复扣本金保护）' : ''
            }`,
      });
      setCreateOpen(false);
      await loadList();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '登记正式拒付失败' });
    } finally {
      setCreating(false);
    }
  };

  const validateImportRow = useCallback((row: Record<string, string>): PreviewValidationResult => {
    const refNo = row.order_no || row.merchant_order_no || row.channel_order_no || row.upstream_case_no || '';
    const amount = row.dispute_amount || '';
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
      `payin_disputes_${new Date().toISOString().slice(0, 10)}.csv`,
      [
        '拒付单号',
        '上游案件号',
        '卡组',
        'Reason Code',
        '原代收单号',
        '商户号',
        '退款转争议',
        '币种',
        '争议金额',
        '本金扣款',
        '拒付处理费',
        '举证状态',
        '举证截止',
        '案件状态',
        '扣款状态',
        '扣款凭证',
        '胜诉退还凭证',
        '创建时间',
      ],
      visibleItems.map((i) => [
        i.dispute_no,
        i.upstream_case_no || '',
        i.card_scheme || '',
        i.reason_code || '',
        i.order_no || '',
        i.merchant_no || i.merchant_id || '',
        i.is_after_refund ? '是' : '否',
        i.currency || '',
        i.dispute_amount || '0',
        i.dispute_principal_deduct || '0',
        i.dispute_fee || '0',
        getStatusMeta(EVIDENCE_STATUS_MAP, i.evidence_status).label,
        formatUtcTime(i.evidence_due_at),
        getStatusMeta(DISPUTE_STATUS_MAP, i.status).label,
        getStatusMeta(DEDUCT_STATUS_MAP, i.deduct_status).label,
        i.ledger_journal_no || i.pending_deduct_no || '',
        i.reverse_journal_no || '',
        formatUtcTime(i.created_at),
      ]),
    );
  };

  return (
    <div className="space-y-5">
      <PageHeader
        title="正式拒付管理 (Chargeback)"
        subtitle="全生命周期处置卡组正式拒付：支持退款转争议防重复扣本金、一站式举证抗辩抽屉、胜诉反向退还本金凭证及批量导入。"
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
            <Button
              type="button"
              size="sm"
              variant="secondary"
              disabled={visibleItems.length === 0}
              onClick={handleExportCsv}
            >
              <Download className="h-3.5 w-3.5" />
              导出拒付报表
            </Button>
            <Button type="button" size="sm" variant="secondary" onClick={() => void loadList()}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="h-3.5 w-3.5" />
              手工登记拒付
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
          label="待处理 / 举证抗辩中"
          value={<span className={kpiStats.active > 0 ? 'text-amber-700' : ''}>{kpiStats.active}</span>}
          icon={<Clock className="h-4 w-4 text-amber-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">关注举证截止时间</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setAfterRefundFilter('');
                  setStatusFilter('active');
                }}
              >
                仅看进行中
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
        <StatCard
          label="退款转争议保护"
          value={<span className="text-indigo-700">{kpiStats.afterRefund}</span>}
          icon={<ShieldCheck className="h-4 w-4 text-indigo-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">防重复扣本金生效</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setStatusFilter('');
                  setAfterRefundFilter('1');
                  setPage(1);
                }}
              >
                仅看退款转争议
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
        <StatCard
          label="抗辩胜诉 / 撤销（本页）"
          value={<span className="text-emerald-700">{kpiStats.won}</span>}
          icon={<CheckCircle2 className="h-4 w-4 text-emerald-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">本金已生成反向退还凭证</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setAfterRefundFilter('');
                  setStatusFilter('3');
                  setPage(1);
                }}
              >
                仅看胜诉
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
        <StatCard
          label="败诉 / 商户接受不抗辩"
          value={<span className={kpiStats.lost > 0 ? 'text-rose-700' : ''}>{kpiStats.lost}</span>}
          icon={<AlertTriangle className="h-4 w-4 text-rose-600" />}
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">计入商户拒付率指标</span>
              <button
                type="button"
                className="inline-flex items-center gap-0.5 font-medium text-apple-primary hover:underline cursor-pointer"
                onClick={() => {
                  setAfterRefundFilter('');
                  setStatusFilter('4');
                  setPage(1);
                }}
              >
                仅看败诉
                <ArrowRight className="h-3 w-3" />
              </button>
            </div>
          }
        />
      </div>

      {/* 原型同款紧凑单行筛选栏 */}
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
                placeholder="搜索拒付单号 (DP...) / 原代收单号"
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
              <Select
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">案件状态：全部</option>
                <option value="active">进行中（待处理 + 举证中）</option>
                {Object.entries(DISPUTE_STATUS_MAP).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v.label}
                  </option>
                ))}
              </Select>
            </div>

            <div className="w-44">
              <Select
                value={afterRefundFilter}
                onChange={(e) => {
                  setAfterRefundFilter(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">退款转争议：全部</option>
                <option value="1">仅退款转争议</option>
                <option value="0">非退款转争议</option>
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
                setStatusFilter('');
                setAfterRefundFilter('');
                setPage(1);
              }}
            >
              重置
            </Button>
          </div>

          <Button type="button" size="sm" variant="secondary" onClick={() => setImportOpen(true)}>
            <Upload className="h-3.5 w-3.5" />
            批量导入拒付
          </Button>
        </div>
      </Card>

      {/* 原型同款 6 列正式拒付表（点击整行或“抗辩与详情”打开一体化抽屉） */}
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
              <tr>
                <th className="px-4 py-3 font-semibold">拒付单号 / 卡组 / Reason Code</th>
                <th className="px-4 py-3 font-semibold">商户与原代收单号</th>
                <th className="px-4 py-3 font-semibold text-right">争议金额与应扣拆分</th>
                <th className="px-4 py-3 font-semibold">举证状态与截止时间</th>
                <th className="px-4 py-3 font-semibold">案件状态 / 扣款与反向凭证</th>
                <th className="px-4 py-3 font-semibold text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {loading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    正在加载正式拒付案件…
                  </td>
                </tr>
              ) : visibleItems.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    暂无符合条件的正式拒付案件
                  </td>
                </tr>
              ) : (
                visibleItems.map((item) => {
                  const st = getStatusMeta(DISPUTE_STATUS_MAP, item.status);
                  const ev = getStatusMeta(EVIDENCE_STATUS_MAP, item.evidence_status);
                  const ds = getStatusMeta(DEDUCT_STATUS_MAP, item.deduct_status);
                  const merchant = item.merchant_id ? merchantMap.get(item.merchant_id) : undefined;
                  return (
                    <tr
                      key={item.dispute_no}
                      onClick={() => openRepresentDrawer(item)}
                      className="hover:bg-apple-surface-pearl/70 transition-colors cursor-pointer"
                    >
                      <td className="px-4 py-3 align-top font-mono">
                        <div className="font-semibold text-apple-ink">{item.dispute_no}</div>
                        <div className="mt-1 flex flex-wrap items-center gap-1">
                          {item.card_scheme && <Badge tone="indigo">{item.card_scheme}</Badge>}
                          <span className="text-apple-ink-muted-80">{item.reason_code || 'CB'}</span>
                        </div>
                        {item.upstream_case_no && (
                          <div className="text-apple-ink-muted-48 mt-0.5">
                            上游：{item.upstream_case_no}
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3 align-top">
                        {item.match_status === 2 ? (
                          <Badge tone="amber">待人工匹配原单</Badge>
                        ) : (
                          <>
                            <div className="font-medium text-apple-ink">
                              {merchant
                                ? `${merchant.merchant_no} · ${merchant.merchant_name}`
                                : item.merchant_no || `#${item.merchant_id ?? '—'}`}
                            </div>
                            <div className="font-mono text-apple-ink-muted-80 mt-0.5">
                              原单：{item.order_no || '—'}
                            </div>
                          </>
                        )}
                        <div className="mt-1 flex flex-wrap gap-1">
                          {item.is_after_refund && <Badge tone="indigo">退款转争议保护</Badge>}
                          {item.source_pre_dispute_no && (
                            <span className="font-mono text-apple-ink-muted-48">
                              来自 {item.source_pre_dispute_no}
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="px-4 py-3 align-top text-right font-mono tabular-nums">
                        <div className="font-semibold text-apple-ink">
                          {formatMoney(item.dispute_amount, item.currency)}
                        </div>
                        <div className="text-apple-ink-muted-48 mt-0.5">
                          本金 {formatMoney(item.dispute_principal_deduct)} + 费{' '}
                          {formatMoney(item.dispute_fee)}
                        </div>
                        <div className="text-apple-ink font-medium">
                          应扣 {formatMoney(item.merchant_deduct_amount)}
                        </div>
                      </td>
                      <td className="px-4 py-3 align-top">
                        <Badge tone={ev.tone}>{ev.label}</Badge>
                        <div className="mt-1 font-mono text-apple-ink-muted-48">
                          截止：{formatUtcTime(item.evidence_due_at)}
                        </div>
                      </td>
                      <td className="px-4 py-3 align-top">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <Badge tone={st.tone}>{st.label}</Badge>
                          <Badge tone={ds.tone}>{ds.label}</Badge>
                        </div>
                        {item.ledger_journal_no && (
                          <div className="mt-1 font-mono text-apple-ink-muted-48">
                            扣款：{item.ledger_journal_no}
                          </div>
                        )}
                        {item.reverse_journal_no && (
                          <div className="mt-0.5 font-mono text-emerald-700">
                            胜诉退还：{item.reverse_journal_no}
                          </div>
                        )}
                      </td>
                      <td
                        className="px-4 py-3 align-top text-right"
                        onClick={(e) => e.stopPropagation()}
                      >
                        <Button
                          type="button"
                          size="sm"
                          variant="secondary"
                          onClick={() => openRepresentDrawer(item)}
                        >
                          <FileCheck2 className="h-3.5 w-3.5" />
                          抗辩与详情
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

      {/* 原型同款：一体化拒付抗辩与详情抽屉（payin-disputes.html 核心工作区） */}
      <Drawer
        open={Boolean(drawerItem)}
        onClose={() => setDrawerItem(null)}
        title={drawerItem ? `拒付抗辩与详情 · ${drawerItem.dispute_no}` : ''}
        subtitle={
          drawerItem
            ? `${drawerItem.card_scheme || 'CARD'} · Reason ${drawerItem.reason_code || '—'} · 原单 ${drawerItem.order_no || '未匹配'}`
            : ''
        }
        badge={
          drawerItem ? (
            <Badge tone={getStatusMeta(DISPUTE_STATUS_MAP, drawerItem.status).tone}>
              {getStatusMeta(DISPUTE_STATUS_MAP, drawerItem.status).label}
            </Badge>
          ) : undefined
        }
        size="lg"
        footer={
          drawerItem ? (
            <div className="w-full flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                {drawerItem.match_status !== 2 &&
                  (drawerItem.status === 1 || drawerItem.status === 2) && (
                    <>
                      <Button
                        type="button"
                        size="sm"
                        disabled={Boolean(submittingAction)}
                        onClick={() => void runDrawerAction('mark_won', '标记胜诉并反向退还本金')}
                      >
                        <CheckCircle2 className="h-3.5 w-3.5" />
                        标记胜诉
                      </Button>
                      <Button
                        type="button"
                        size="sm"
                        variant="danger"
                        disabled={Boolean(submittingAction)}
                        onClick={() => void runDrawerAction('mark_lost', '标记败诉')}
                      >
                        标记败诉
                      </Button>
                      <Button
                        type="button"
                        size="sm"
                        variant="secondary"
                        disabled={Boolean(submittingAction)}
                        onClick={() => void runDrawerAction('accept', '商户接受不抗辩')}
                      >
                        接受不抗辩
                      </Button>
                      <Button
                        type="button"
                        size="sm"
                        variant="secondary"
                        disabled={Boolean(submittingAction)}
                        onClick={() => void runDrawerAction('withdraw', '标记已撤销')}
                      >
                        撤销
                      </Button>
                    </>
                  )}
                {drawerItem.match_status !== 2 &&
                  (drawerItem.deduct_status === 1 ||
                    drawerItem.deduct_status === 4 ||
                    drawerItem.deduct_status === 5) && (
                    <Button
                      type="button"
                      size="sm"
                      variant="secondary"
                      disabled={Boolean(submittingAction)}
                      onClick={() => void runDrawerAction('retry_deduct', '重试扣款')}
                    >
                      重试扣款
                    </Button>
                  )}
              </div>
              <Button type="button" size="sm" variant="secondary" onClick={() => setDrawerItem(null)}>
                关闭
              </Button>
            </div>
          ) : undefined
        }
      >
        {drawerItem && (
          <div className="space-y-5">
            {/* 退款转争议防重复扣本金保护条 */}
            {drawerItem.is_after_refund && (
              <Alert tone="indigo">
                退款转争议保护已生效：原单此前已通过{' '}
                <strong className="font-mono">{drawerItem.related_refund_no || '历史退款单'}</strong>{' '}
                退款{' '}
                <strong className="font-mono">
                  {formatMoney(drawerItem.refunded_amount_snapshot, drawerItem.currency)}
                </strong>
                ，本案自动扣减已退本金，仅收取差额本金与拒付处理费，杜绝重复扣款。
              </Alert>
            )}

            {/* 待人工匹配原单内联操作区 */}
            {drawerItem.match_status === 2 && (
              <div className="rounded-apple-md border border-amber-200 bg-amber-50/70 p-4 space-y-3">
                <div className="flex items-center gap-2 text-xs font-semibold text-amber-900">
                  <Link2 className="h-4 w-4" />
                  该拒付案件尚未匹配原代收订单（禁止自动扣款）
                </div>
                {recentOrders.length > 0 && (
                  <Select
                    value={matchOrderInput}
                    onChange={(e) => setMatchOrderInput(e.target.value)}
                  >
                    <option value="">快速选择近期成功代收订单…</option>
                    {recentOrders.map((o) => (
                      <option key={o.order_no} value={o.order_no}>
                        {o.order_no} · {o.merchant_no || `#${o.merchant_id}`} ·{' '}
                        {formatMoney(o.amount, o.currency)}
                      </option>
                    ))}
                  </Select>
                )}
                <div className="flex flex-wrap items-center gap-2">
                  <Input
                    className="flex-1 font-mono"
                    value={matchOrderInput}
                    onChange={(e) => setMatchOrderInput(e.target.value)}
                    placeholder="输入目标原代收订单号 (PI...)"
                  />
                  <Button
                    type="button"
                    size="sm"
                    disabled={!matchOrderInput.trim() || Boolean(submittingAction)}
                    onClick={() =>
                      void runDrawerAction('match_order', '人工匹配原单', {
                        order_no: matchOrderInput.trim(),
                      })
                    }
                  >
                    确认绑定并试算扣款
                  </Button>
                </div>
              </div>
            )}

            {/* 3x2 资金与案件摘要 KV 网格（对齐 payin-disputes.html） */}
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 text-xs">
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-apple-ink-muted-48">争议金额</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(drawerItem.dispute_amount, drawerItem.currency)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-apple-ink-muted-48">本金扣款 / 处理费</div>
                <div className="mt-1 font-mono text-sm font-semibold text-apple-ink tabular-nums">
                  {formatMoney(drawerItem.dispute_principal_deduct)} +{' '}
                  {formatMoney(drawerItem.dispute_fee)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl px-3 py-2.5">
                <div className="text-apple-ink-muted-48">上游成本 / 拒付率计入</div>
                <div className="mt-1 flex items-center gap-1.5">
                  <span className="font-mono font-semibold text-apple-ink">
                    {formatMoney(drawerItem.channel_cost_fee)}
                  </span>
                  <Badge tone={drawerItem.count_in_cb_rate ? 'red' : 'slate'}>
                    {drawerItem.count_in_cb_rate ? '计入拒付率' : '不计拒付率'}
                  </Badge>
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">扣款凭证 / 状态</div>
                <div className="mt-1 font-mono text-apple-ink break-all">
                  {drawerItem.ledger_journal_no || drawerItem.pending_deduct_no || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">胜诉反向退还凭证</div>
                <div className="mt-1 font-mono text-emerald-700 break-all">
                  {drawerItem.reverse_journal_no || '—'}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3 py-2">
                <div className="text-apple-ink-muted-48">举证截止时间</div>
                <div className="mt-1 font-mono text-apple-ink">
                  {formatUtcTime(drawerItem.evidence_due_at)}
                </div>
              </div>
            </div>

            {/* 拒付原因说明框 */}
            <div className="rounded-apple-md border border-apple-divider-soft bg-apple-canvas px-3.5 py-2.5 text-xs space-y-1">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-apple-ink">
                  拒付原因说明（{drawerItem.reason_code || 'CB'}）
                </span>
                <span className="font-mono text-apple-ink-muted-48">
                  匹配：{getStatusMeta(MATCH_STATUS_MAP, drawerItem.match_status).label}
                </span>
              </div>
              <p className="text-apple-ink-muted-80 leading-relaxed">
                {drawerItem.reason_desc || '暂无上游详细原因描述'}
              </p>
            </div>

            {/* 内联举证抗辩提交面板（仅状态为待处理/举证中且已匹配原单时显示） */}
            {drawerItem.match_status !== 2 &&
              (drawerItem.status === 1 || drawerItem.status === 2) && (
                <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-4 space-y-3">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-semibold text-apple-ink">
                      抗辩证据提交与裁决备注
                    </span>
                    <Badge tone={getStatusMeta(EVIDENCE_STATUS_MAP, drawerItem.evidence_status).tone}>
                      {getStatusMeta(EVIDENCE_STATUS_MAP, drawerItem.evidence_status).label}
                    </Badge>
                  </div>
                  {drawerItem.support_evidence !== false && (
                    <>
                      <div>
                        <Label htmlFor="dp-ev-files">举证材料 JSON / 物流签收单与 3DS 证明链接</Label>
                        <Textarea
                          id="dp-ev-files"
                          rows={3}
                          className="mt-1.5 font-mono text-xs"
                          value={evidenceInput}
                          onChange={(e) => setEvidenceInput(e.target.value)}
                          placeholder='例如：["https://oss.example.com/delivery-proof.pdf", "3DS-ECI-05-CAVV-OK"]'
                        />
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        <Input
                          className="flex-1"
                          value={evidenceRemark}
                          onChange={(e) => setEvidenceRemark(e.target.value)}
                          placeholder="抗辩提交备注（选填）"
                        />
                        <Button
                          type="button"
                          size="sm"
                          disabled={!evidenceInput.trim() || Boolean(submittingAction)}
                          onClick={() =>
                            void runDrawerAction('submit_evidence', '提交抗辩证据', {
                              evidence_files: evidenceInput.trim(),
                              remark: evidenceRemark.trim() || undefined,
                            })
                          }
                        >
                          <FileCheck2 className="h-3.5 w-3.5" />
                          {submittingAction === 'submit_evidence' ? '提交中…' : '提交抗辩证据'}
                        </Button>
                      </div>
                    </>
                  )}
                  <div className="pt-2 border-t border-apple-divider-soft">
                    <Label htmlFor="dp-decision-remark">
                      裁决备注（点击底部「标记胜诉 / 败诉 / 接受不抗辩 / 撤销」时随请求写入时间轴）
                    </Label>
                    <Input
                      id="dp-decision-remark"
                      className="mt-1.5"
                      value={decisionRemark}
                      onChange={(e) => setDecisionRemark(e.target.value)}
                      placeholder="例如：上游发卡行确认 3DS 责任转移，裁决胜诉并退回本金"
                    />
                  </div>
                </div>
              )}

            {/* 内联案件操作时间轴（t_payin_case_timeline） */}
            <div className="space-y-2.5">
              <div className="flex items-center justify-between">
                <h4 className="text-xs font-semibold text-apple-ink">
                  案件处置时间轴（t_payin_case_timeline）
                </h4>
                <span className="text-xs font-mono text-apple-ink-muted-48">
                  共 {drawerTimelines.length} 条
                </span>
              </div>
              {drawerLoading ? (
                <div className="py-8 text-center text-xs text-apple-ink-muted-48">正在加载时间轴…</div>
              ) : (
                <VerticalTimeline
                  entries={mapCaseTimelinesToEntries(drawerTimelines)}
                  emptyText="暂无操作轨迹记录"
                />
              )}
            </div>
          </div>
        )}
      </Drawer>

      {/* 手工登记正式拒付弹窗 */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="手工登记正式拒付 (Chargeback)"
        subtitle="若原单曾发生退款，系统将自动启用「退款转争议」防重复扣本金计算"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={creating || !form.channel_code.trim() || !form.dispute_amount.trim()}
              onClick={() => void handleCreate()}
            >
              {creating ? '提交中…' : '确认登记'}
            </Button>
          </>
        }
      >
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
          <div>
            <Label htmlFor="dp-channel">上游通道编码 *</Label>
            <Input
              id="dp-channel"
              className="mt-1.5 font-mono"
              value={form.channel_code}
              onChange={(e) => setForm({ ...form, channel_code: e.target.value })}
              placeholder="如 PAYPLUS"
            />
          </div>
          <div>
            <Label htmlFor="dp-case">上游拒付案件号（幂等键）</Label>
            <Input
              id="dp-case"
              className="mt-1.5 font-mono"
              value={form.upstream_case_no}
              onChange={(e) => setForm({ ...form, upstream_case_no: e.target.value })}
            />
          </div>
          <div>
            <Label htmlFor="dp-order">平台原代收单号（优先匹配）</Label>
            <Input
              id="dp-order"
              className="mt-1.5 font-mono"
              value={form.order_no}
              onChange={(e) => setForm({ ...form, order_no: e.target.value })}
              placeholder="PI..."
            />
          </div>
          <div>
            <Label htmlFor="dp-ch-order">上游订单号（备选匹配）</Label>
            <Input
              id="dp-ch-order"
              className="mt-1.5 font-mono"
              value={form.channel_order_no}
              onChange={(e) => setForm({ ...form, channel_order_no: e.target.value })}
            />
          </div>
          <div>
            <Label htmlFor="dp-scheme">卡组</Label>
            <Select
              id="dp-scheme"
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
            <Label htmlFor="dp-cur">币种</Label>
            <Input
              id="dp-cur"
              className="mt-1.5 font-mono"
              value={form.currency}
              onChange={(e) => setForm({ ...form, currency: e.target.value })}
            />
          </div>
          <div>
            <Label htmlFor="dp-amt">争议金额 *</Label>
            <Input
              id="dp-amt"
              className="mt-1.5 font-mono"
              value={form.dispute_amount}
              onChange={(e) => setForm({ ...form, dispute_amount: e.target.value })}
              placeholder="200.00"
            />
          </div>
          <div>
            <Label htmlFor="dp-cost">上游成本处理费</Label>
            <Input
              id="dp-cost"
              className="mt-1.5 font-mono"
              value={form.channel_cost_fee}
              onChange={(e) => setForm({ ...form, channel_cost_fee: e.target.value })}
            />
          </div>
          <div>
            <Label htmlFor="dp-rcode">Reason Code</Label>
            <Input
              id="dp-rcode"
              className="mt-1.5 font-mono"
              value={form.reason_code}
              onChange={(e) => setForm({ ...form, reason_code: e.target.value })}
            />
          </div>
          <div>
            <Label htmlFor="dp-due">举证截止时间（UTC RFC3339，可选）</Label>
            <Input
              id="dp-due"
              className="mt-1.5 font-mono"
              value={form.evidence_due_at}
              onChange={(e) => setForm({ ...form, evidence_due_at: e.target.value })}
              placeholder="2026-12-20T00:00:00Z"
            />
          </div>
          <div className="md:col-span-2 flex items-center gap-2">
            <label className="inline-flex items-center gap-2 text-xs text-apple-ink cursor-pointer">
              <input
                type="checkbox"
                checked={form.support_evidence}
                onChange={(e) => setForm({ ...form, support_evidence: e.target.checked })}
              />
              支持举证抗辩（开启后进入「待提交证据」流程）
            </label>
          </div>
          <div className="md:col-span-2">
            <Label htmlFor="dp-desc">原因描述</Label>
            <Textarea
              id="dp-desc"
              rows={2}
              className="mt-1.5"
              value={form.reason_desc}
              onChange={(e) => setForm({ ...form, reason_desc: e.target.value })}
            />
          </div>
        </div>
      </Modal>

      <BatchImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title="批量导入正式拒付案件"
        subtitle="支持上游银行/卡组拒付报表 CSV 上传或粘贴，单批最多 500 行，自动启用退款转争议防重复扣本金校验"
        templateFilename="payin_disputes_template.csv"
        templateCsv={DISPUTE_CSV_TEMPLATE}
        validateRow={validateImportRow}
        onSubmitRows={(rows) =>
          tradeApi.batchImportPayinDisputes(
            rows.map((r) => ({
              channel_code: r.channel_code,
              upstream_case_no: r.upstream_case_no,
              order_no: r.order_no,
              merchant_order_no: r.merchant_order_no,
              channel_order_no: r.channel_order_no,
              card_scheme: r.card_scheme,
              currency: r.currency,
              dispute_amount: r.dispute_amount,
              reason_code: r.reason_code,
              reason_desc: r.reason_desc,
              channel_cost_fee: r.channel_cost_fee,
              support_evidence: r.support_evidence !== 'false' && r.support_evidence !== '0',
              evidence_due_at: r.evidence_due_at,
            })),
          )
        }
        onImported={() => void loadList()}
      />
    </div>
  );
}
