import { useCallback, useEffect, useState } from 'react';
import {
  ArrowRightLeft,
  CheckCircle2,
  Clock,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldAlert,
  Upload,
} from 'lucide-react';
import { tradeApi, type PayinPreDisputeInfo } from '@/lib/tradeApi';
import {
  DEDUCT_STATUS_MAP,
  formatUtcTime,
  getStatusMeta,
  MATCH_STATUS_MAP,
  PRE_DISPUTE_STATUS_MAP,
} from '@/components/trades/tradeMeta';
import { BatchImportModal } from '@/components/trades/BatchImportModal';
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

const PRE_DISPUTE_IMPORT_TEMPLATE = [
  'order_no,channel_code,upstream_case_no,upstream_event_id,pre_dispute_amount,currency,card_scheme,reason_code,reason_desc,auto_refund',
  'PI261211000001,SANDBOX,RDR-CASE-001,EVT-RDR-001,25.00,USD,VISA,10.4,RDR 预警自动拦截,true',
].join('\n');

export function PayinPreDisputesPage() {
  const [items, setItems] = useState<PayinPreDisputeInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busyNo, setBusyNo] = useState('');

  // 筛选条件
  const [filterPreNo, setFilterPreNo] = useState('');
  const [filterOrderNo, setFilterOrderNo] = useState('');
  const [filterMerchantId, setFilterMerchantId] = useState('');
  const [filterChannel, setFilterChannel] = useState('');
  const [filterStatus, setFilterStatus] = useState('');

  // 手工登记弹窗
  const [createOpen, setCreateOpen] = useState(false);
  const [formOrderNo, setFormOrderNo] = useState('');
  const [formChannelCode, setFormChannelCode] = useState('');
  const [formCaseNo, setFormCaseNo] = useState('');
  const [formAmount, setFormAmount] = useState('');
  const [formCurrency, setFormCurrency] = useState('');
  const [formCardScheme, setFormCardScheme] = useState('VISA');
  const [formReasonCode, setFormReasonCode] = useState('');
  const [formReasonDesc, setFormReasonDesc] = useState('');
  const [formAutoRefund, setFormAutoRefund] = useState(true);
  const [submitting, setSubmitting] = useState(false);

  // 人工匹配原单弹窗
  const [matchTarget, setMatchTarget] = useState<PayinPreDisputeInfo | null>(null);
  const [matchOrderNo, setMatchOrderNo] = useState('');

  // 批量导入与时间轴
  const [importOpen, setImportOpen] = useState(false);
  const [timelineTarget, setTimelineTarget] = useState<PayinPreDisputeInfo | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await tradeApi.listPayinPreDisputes({
        page,
        page_size: pageSize,
        pre_dispute_no: filterPreNo.trim() || undefined,
        order_no: filterOrderNo.trim() || undefined,
        merchant_id: Number(filterMerchantId) > 0 ? Number(filterMerchantId) : undefined,
        channel_code: filterChannel.trim() || undefined,
        status: Number(filterStatus) > 0 ? Number(filterStatus) : undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载预拒付列表失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, filterPreNo, filterOrderNo, filterMerchantId, filterChannel, filterStatus]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleCreate = async () => {
    setSubmitting(true);
    setError('');
    setNotice('');
    try {
      const res = await tradeApi.createPayinPreDispute({
        order_no: formOrderNo.trim() || undefined,
        channel_code: formChannelCode.trim() || undefined,
        upstream_case_no: formCaseNo.trim() || undefined,
        pre_dispute_amount: formAmount.trim() || undefined,
        currency: formCurrency.trim().toUpperCase() || undefined,
        card_scheme: formCardScheme.trim() || undefined,
        reason_code: formReasonCode.trim() || undefined,
        reason_desc: formReasonDesc.trim() || undefined,
        auto_refund: formAutoRefund,
      });
      setNotice(
        `预拒付单 ${res.item?.pre_dispute_no || ''} 已登记${res.deduplicated ? '（幂等复用已有案件）' : ''}。`,
      );
      setCreateOpen(false);
      setFormOrderNo('');
      setFormChannelCode('');
      setFormCaseNo('');
      setFormAmount('');
      setFormReasonCode('');
      setFormReasonDesc('');
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : '登记预拒付失败');
    } finally {
      setSubmitting(false);
    }
  };

  const runAction = async (
    item: PayinPreDisputeInfo,
    action: string,
    extra?: { order_no?: string; remark?: string },
  ) => {
    setBusyNo(item.pre_dispute_no);
    setError('');
    setNotice('');
    try {
      const res = await tradeApi.handlePayinPreDispute(item.pre_dispute_no, {
        action,
        order_no: extra?.order_no,
        remark: extra?.remark,
      });
      if (action === 'convert_dispute' && res.converted_dispute_no) {
        setNotice(`预拒付单 ${item.pre_dispute_no} 已转为正式拒付单 ${res.converted_dispute_no}。`);
      } else {
        setNotice(`预拒付单 ${item.pre_dispute_no} 执行动作 ${action} 成功。`);
      }
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : '处置预拒付失败');
    } finally {
      setBusyNo('');
    }
  };

  const resolvedCount = items.filter((i) => i.status === 4).length;
  const needFollowCount = items.filter((i) => i.status === 1 || i.status === 3).length;

  return (
    <div className="space-y-6 pb-8">
      <PageHeader
        eyebrow={
          <Badge tone="amber" dot>
            RDR / Ethoca · 预拒付拦截中心
          </Badge>
        }
        title="预拒付管理"
        subtitle="在升级为正式 Chargeback 前通过 RDR / Ethoca 自动退款拦截，不计入卡组织月度拒付率红线，支持批量导入"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => setImportOpen(true)}>
              <Upload className="h-3.5 w-3.5" />
              批量导入预拒付
            </Button>
            <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="h-3.5 w-3.5" />
              手工登记预拒付
            </Button>
            <Button type="button" variant="secondary" size="sm" disabled={loading} onClick={() => void load()}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
          </div>
        }
      />

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatCard label="预拒付案件总数" value={total} icon={<ShieldAlert className="h-4 w-4" />} />
        <StatCard
          label="当前页已成功拦截"
          value={resolvedCount}
          footer="已解决且不计入正式拒付率"
          badge={<Badge tone="green">DEFLECTED</Badge>}
        />
        <StatCard
          label="当前页待跟进 / 退款失败"
          value={needFollowCount}
          footer="退款失败绝不自动关单，需人工介入"
          badge={<Badge tone={needFollowCount > 0 ? 'amber' : 'slate'}>ACTION NEEDED</Badge>}
        />
      </div>

      {notice && <Alert tone="green">{notice}</Alert>}
      {error && <Alert tone="red">{error}</Alert>}

      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
          <div>
            <Label>预拒付单号</Label>
            <Input
              placeholder="PD..."
              value={filterPreNo}
              onChange={(e) => setFilterPreNo(e.target.value)}
            />
          </div>
          <div>
            <Label>原代收订单号</Label>
            <Input
              placeholder="PI..."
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
          <div>
            <Label>上游通道</Label>
            <Input
              placeholder="通道编码"
              value={filterChannel}
              onChange={(e) => setFilterChannel(e.target.value)}
            />
          </div>
          <div>
            <Label>案件状态</Label>
            <Select value={filterStatus} onChange={(e) => setFilterStatus(e.target.value)}>
              <option value="">全部状态</option>
              {Object.entries(PRE_DISPUTE_STATUS_MAP).map(([k, v]) => (
                <option key={k} value={k}>
                  {v.label}
                </option>
              ))}
            </Select>
          </div>
        </div>
        <div className="mt-3 flex justify-end gap-2">
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => {
              setFilterPreNo('');
              setFilterOrderNo('');
              setFilterMerchantId('');
              setFilterChannel('');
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
              void load();
            }}
          >
            <Search className="h-3.5 w-3.5" />
            查询
          </Button>
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
              <tr>
                <th className="px-4 py-3 font-medium">预拒付单号 / 上游案件号</th>
                <th className="px-4 py-3 font-medium">原单号 / 匹配状态</th>
                <th className="px-4 py-3 font-medium">金额 / 处理费</th>
                <th className="px-4 py-3 font-medium">联动退款 / 转化单</th>
                <th className="px-4 py-3 font-medium">案件状态 / 扣款状态</th>
                <th className="px-4 py-3 font-medium">通知时间</th>
                <th className="px-4 py-3 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    {loading ? '加载预拒付案件中…' : '暂无预拒付案件'}
                  </td>
                </tr>
              ) : (
                items.map((p) => {
                  const st = getStatusMeta(PRE_DISPUTE_STATUS_MAP, p.status);
                  const dst = getStatusMeta(DEDUCT_STATUS_MAP, p.deduct_status);
                  const mst = getStatusMeta(MATCH_STATUS_MAP, p.match_status);
                  const isBusy = busyNo === p.pre_dispute_no;
                  const canOperate = p.status !== 4 && p.status !== 5 && p.status !== 6;
                  return (
                    <tr key={p.pre_dispute_no} className="hover:bg-apple-surface-pearl/70">
                      <td className="px-4 py-3 font-mono">
                        <div className="font-semibold text-apple-ink">{p.pre_dispute_no}</div>
                        <div className="text-apple-ink-muted-48 mt-0.5">
                          {p.channel_code} · {p.upstream_case_no || p.upstream_event_id || '—'}
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-mono text-apple-ink">{p.order_no || '未匹配原单'}</div>
                        <div className="mt-1 flex items-center gap-1.5">
                          <Badge tone={mst.tone}>{mst.label}</Badge>
                          {p.merchant_no && <span className="text-apple-ink-muted-48">{p.merchant_no}</span>}
                        </div>
                      </td>
                      <td className="px-4 py-3 font-mono">
                        <div className="font-semibold text-apple-ink">
                          {p.pre_dispute_amount || '0'} {p.currency}
                        </div>
                        <div className="text-apple-ink-muted-48 mt-0.5">
                          处理费 {p.pre_dispute_fee || '0'} · {p.reason_code || '—'}
                        </div>
                      </td>
                      <td className="px-4 py-3 font-mono">
                        <div>{p.refund_no ? `退款 ${p.refund_no}` : '未触发退款'}</div>
                        {p.converted_dispute_no && (
                          <div className="text-rose-700 mt-0.5">已转 {p.converted_dispute_no}</div>
                        )}
                        {p.refund_fail_reason && (
                          <div className="text-rose-700 mt-0.5 max-w-xs break-all">{p.refund_fail_reason}</div>
                        )}
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex flex-col items-start gap-1">
                          <Badge tone={st.tone} dot>
                            {st.label}
                          </Badge>
                          <Badge tone={dst.tone}>{dst.label}</Badge>
                        </div>
                      </td>
                      <td className="px-4 py-3 font-mono text-apple-ink-muted-80">
                        {formatUtcTime(p.notified_at || p.created_at)}
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex flex-wrap items-center justify-end gap-1.5">
                          {p.match_status === 2 && (
                            <Button
                              type="button"
                              size="sm"
                              variant="secondary"
                              onClick={() => {
                                setMatchTarget(p);
                                setMatchOrderNo(p.order_no || '');
                              }}
                            >
                              匹配原单
                            </Button>
                          )}
                          {canOperate && p.order_no && (
                            <Button
                              type="button"
                              size="sm"
                              variant="secondary"
                              disabled={isBusy}
                              onClick={() => void runAction(p, 'auto_refund')}
                            >
                              <RotateCcw className="h-3.5 w-3.5" />
                              退款拦截
                            </Button>
                          )}
                          {canOperate && (
                            <>
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={isBusy}
                                onClick={() => void runAction(p, 'resolve')}
                              >
                                <CheckCircle2 className="h-3.5 w-3.5" />
                                已解决
                              </Button>
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={isBusy}
                                onClick={() => void runAction(p, 'convert_dispute')}
                              >
                                <ArrowRightLeft className="h-3.5 w-3.5" />
                                转拒付
                              </Button>
                            </>
                          )}
                          {(p.deduct_status === 1 || p.deduct_status === 4) && (
                            <Button
                              type="button"
                              size="sm"
                              variant="secondary"
                              disabled={isBusy}
                              onClick={() => void runAction(p, 'retry_deduct')}
                            >
                              重试扣费
                            </Button>
                          )}
                          <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            onClick={() => setTimelineTarget(p)}
                          >
                            <Clock className="h-3.5 w-3.5" />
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
        <div className="border-t border-apple-hairline px-4 py-3">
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
        title="手工登记预拒付案件 (RDR / Ethoca)"
        subtitle="自动按原单补全商户与通道，并按规则核算预拒付处理费"
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button type="button" disabled={submitting} onClick={() => void handleCreate()}>
              {submitting ? '提交中…' : '确认登记'}
            </Button>
          </>
        }
      >
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <Label htmlFor="pd-order-no">原平台代收订单号</Label>
            <Input
              id="pd-order-no"
              className="font-mono"
              placeholder="PI...（自动补齐商户与通道）"
              value={formOrderNo}
              onChange={(e) => setFormOrderNo(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="pd-channel">上游通道编码（未填原单时必填）</Label>
            <Input
              id="pd-channel"
              placeholder="如 PAYPLUS / SANDBOX"
              value={formChannelCode}
              onChange={(e) => setFormChannelCode(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="pd-case-no">上游案件号 (Case ID)</Label>
            <Input
              id="pd-case-no"
              className="font-mono"
              value={formCaseNo}
              onChange={(e) => setFormCaseNo(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="pd-amount">预拒付金额（留空默认原单全额）</Label>
            <Input
              id="pd-amount"
              className="font-mono"
              placeholder="如 25.00"
              value={formAmount}
              onChange={(e) => setFormAmount(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="pd-currency">币种（留空取原单）</Label>
            <Input
              id="pd-currency"
              placeholder="USD"
              value={formCurrency}
              onChange={(e) => setFormCurrency(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="pd-scheme">卡组织</Label>
            <Select id="pd-scheme" value={formCardScheme} onChange={(e) => setFormCardScheme(e.target.value)}>
              <option value="VISA">VISA</option>
              <option value="MASTERCARD">MASTERCARD</option>
              <option value="AMEX">AMEX</option>
              <option value="OTHER">OTHER</option>
            </Select>
          </div>
          <div>
            <Label htmlFor="pd-reason-code">原因码</Label>
            <Input
              id="pd-reason-code"
              placeholder="如 10.4 / 4837"
              value={formReasonCode}
              onChange={(e) => setFormReasonCode(e.target.value)}
            />
          </div>
          <div className="flex items-end pb-2">
            <label className="inline-flex items-center gap-2 text-xs font-medium text-apple-ink cursor-pointer">
              <input
                type="checkbox"
                checked={formAutoRefund}
                onChange={(e) => setFormAutoRefund(e.target.checked)}
              />
              登记后立即触发自动退款拦截
            </label>
          </div>
          <div className="sm:col-span-2">
            <Label htmlFor="pd-reason-desc">原因描述</Label>
            <Textarea
              id="pd-reason-desc"
              rows={2}
              value={formReasonDesc}
              onChange={(e) => setFormReasonDesc(e.target.value)}
            />
          </div>
        </div>
      </Modal>

      {/* 人工匹配原单弹窗 */}
      <Modal
        open={Boolean(matchTarget)}
        onClose={() => setMatchTarget(null)}
        title="人工匹配原代收订单"
        subtitle={matchTarget ? `预拒付单：${matchTarget.pre_dispute_no}` : undefined}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setMatchTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={!matchTarget || !matchOrderNo.trim()}
              onClick={async () => {
                if (!matchTarget) return;
                await runAction(matchTarget, 'match_order', { order_no: matchOrderNo.trim() });
                setMatchTarget(null);
              }}
            >
              确认匹配并核费
            </Button>
          </>
        }
      >
        <div>
          <Label htmlFor="match-pd-order">原平台代收订单号 *</Label>
          <Input
            id="match-pd-order"
            className="font-mono"
            placeholder="PI..."
            value={matchOrderNo}
            onChange={(e) => setMatchOrderNo(e.target.value)}
          />
        </div>
      </Modal>

      {/* 批量导入预拒付弹窗 */}
      <BatchImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title="批量导入预拒付订单"
        subtitle="支持批量导入 RDR / Ethoca 预拒付清单，按 (channel_code, upstream_event_id) 幂等防重"
        templateFilename="payin_pre_disputes_template.csv"
        templateCsv={PRE_DISPUTE_IMPORT_TEMPLATE}
        onSubmitRows={(rows) =>
          tradeApi.batchImportPayinPreDisputes(
            rows.map((r) => ({
              order_no: r.order_no || undefined,
              channel_code: r.channel_code || undefined,
              upstream_case_no: r.upstream_case_no || undefined,
              upstream_event_id: r.upstream_event_id || undefined,
              pre_dispute_amount: r.pre_dispute_amount || undefined,
              currency: r.currency || undefined,
              card_scheme: r.card_scheme || undefined,
              reason_code: r.reason_code || undefined,
              reason_desc: r.reason_desc || undefined,
              auto_refund: r.auto_refund === 'true' || r.auto_refund === '1',
            })),
          )
        }
        onImported={() => void load()}
      />

      {/* 预拒付时间轴抽屉 */}
      <CaseTimelineDrawer
        open={Boolean(timelineTarget)}
        onClose={() => setTimelineTarget(null)}
        caseType={2}
        caseNo={timelineTarget?.pre_dispute_no ?? ''}
        orderNo={timelineTarget?.order_no}
      />
    </div>
  );
}
