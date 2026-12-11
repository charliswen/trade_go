import { useCallback, useEffect, useState } from 'react';
import {
  AlertTriangle,
  Clock,
  FileCheck2,
  Plus,
  RefreshCw,
  Search,
  ShieldAlert,
  Upload,
} from 'lucide-react';
import { tradeApi, type PayinDisputeInfo } from '@/lib/tradeApi';
import {
  DEDUCT_STATUS_MAP,
  DISPUTE_STATUS_MAP,
  EVIDENCE_STATUS_MAP,
  formatUtcTime,
  getStatusMeta,
  MATCH_STATUS_MAP,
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

const DISPUTE_IMPORT_TEMPLATE = [
  'order_no,channel_code,upstream_case_no,upstream_event_id,dispute_amount,currency,card_scheme,reason_code,reason_desc,support_evidence,evidence_due_at',
  'PI261211000001,SANDBOX,CB-CASE-001,EVT-CB-001,50.00,USD,VISA,10.4,Other Fraud - Card Absent Environment,true,2026-12-20',
].join('\n');

export function PayinDisputesPage() {
  const [items, setItems] = useState<PayinDisputeInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busyNo, setBusyNo] = useState('');

  // 筛选条件
  const [filterDisputeNo, setFilterDisputeNo] = useState('');
  const [filterOrderNo, setFilterOrderNo] = useState('');
  const [filterMerchantId, setFilterMerchantId] = useState('');
  const [filterChannel, setFilterChannel] = useState('');
  const [filterStatus, setFilterStatus] = useState('');
  const [filterAfterRefund, setFilterAfterRefund] = useState('-1');

  // 手工登记正式拒付弹窗
  const [createOpen, setCreateOpen] = useState(false);
  const [formOrderNo, setFormOrderNo] = useState('');
  const [formChannelCode, setFormChannelCode] = useState('');
  const [formCaseNo, setFormCaseNo] = useState('');
  const [formAmount, setFormAmount] = useState('');
  const [formCurrency, setFormCurrency] = useState('');
  const [formCardScheme, setFormCardScheme] = useState('VISA');
  const [formReasonCode, setFormReasonCode] = useState('');
  const [formReasonDesc, setFormReasonDesc] = useState('');
  const [formSupportEvidence, setFormSupportEvidence] = useState(true);
  const [formEvidenceDueAt, setFormEvidenceDueAt] = useState('');
  const [submitting, setSubmitting] = useState(false);

  // 提交抗辩证据弹窗
  const [evidenceTarget, setEvidenceTarget] = useState<PayinDisputeInfo | null>(null);
  const [evidenceFiles, setEvidenceFiles] = useState('');
  const [evidenceRemark, setEvidenceRemark] = useState('');

  // 人工匹配原单弹窗
  const [matchTarget, setMatchTarget] = useState<PayinDisputeInfo | null>(null);
  const [matchOrderNo, setMatchOrderNo] = useState('');

  // 批量导入与时间轴
  const [importOpen, setImportOpen] = useState(false);
  const [timelineTarget, setTimelineTarget] = useState<PayinDisputeInfo | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await tradeApi.listPayinDisputes({
        page,
        page_size: pageSize,
        dispute_no: filterDisputeNo.trim() || undefined,
        order_no: filterOrderNo.trim() || undefined,
        merchant_id: Number(filterMerchantId) > 0 ? Number(filterMerchantId) : undefined,
        channel_code: filterChannel.trim() || undefined,
        status: Number(filterStatus) > 0 ? Number(filterStatus) : undefined,
        is_after_refund: Number(filterAfterRefund),
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载正式拒付列表失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, filterDisputeNo, filterOrderNo, filterMerchantId, filterChannel, filterStatus, filterAfterRefund]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleCreate = async () => {
    setSubmitting(true);
    setError('');
    setNotice('');
    try {
      const res = await tradeApi.createPayinDispute({
        order_no: formOrderNo.trim() || undefined,
        channel_code: formChannelCode.trim() || undefined,
        upstream_case_no: formCaseNo.trim() || undefined,
        dispute_amount: formAmount.trim() || undefined,
        currency: formCurrency.trim().toUpperCase() || undefined,
        card_scheme: formCardScheme.trim() || undefined,
        reason_code: formReasonCode.trim() || undefined,
        reason_desc: formReasonDesc.trim() || undefined,
        support_evidence: formSupportEvidence,
        evidence_due_at: formEvidenceDueAt.trim() || undefined,
      });
      setNotice(
        `正式拒付单 ${res.item?.dispute_no || ''} 已登记${res.item?.is_after_refund ? '（已自动识别为退款后转争议，防重复扣本金）' : ''}。`,
      );
      setCreateOpen(false);
      setFormOrderNo('');
      setFormChannelCode('');
      setFormCaseNo('');
      setFormAmount('');
      setFormReasonCode('');
      setFormReasonDesc('');
      setFormEvidenceDueAt('');
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : '登记正式拒付失败');
    } finally {
      setSubmitting(false);
    }
  };

  const runAction = async (
    item: PayinDisputeInfo,
    action: string,
    extra?: { order_no?: string; evidence_files?: string; remark?: string },
  ) => {
    setBusyNo(item.dispute_no);
    setError('');
    setNotice('');
    try {
      await tradeApi.handlePayinDispute(item.dispute_no, {
        action,
        order_no: extra?.order_no,
        evidence_files: extra?.evidence_files,
        remark: extra?.remark,
      });
      setNotice(`正式拒付单 ${item.dispute_no} 执行动作 ${action} 成功。`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : '处置正式拒付失败');
    } finally {
      setBusyNo('');
    }
  };

  const afterRefundCount = items.filter((i) => i.is_after_refund).length;
  const representingCount = items.filter((i) => i.status === 2).length;

  return (
    <div className="space-y-6 pb-8">
      <PageHeader
        eyebrow={
          <Badge tone="red" dot>
            Chargeback · 正式拒付治理中心
          </Badge>
        }
        title="正式拒付管理"
        subtitle="案件状态与商户扣款状态分离管理；自动识别「退款转争议」防重复扣本金，支持抗辩举证与批量导入"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => setImportOpen(true)}>
              <Upload className="h-3.5 w-3.5" />
              批量导入拒付
            </Button>
            <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="h-3.5 w-3.5" />
              手工登记拒付
            </Button>
            <Button type="button" variant="secondary" size="sm" disabled={loading} onClick={() => void load()}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
          </div>
        }
      />

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatCard label="正式拒付案件总数" value={total} icon={<ShieldAlert className="h-4 w-4" />} />
        <StatCard
          label="当前页退款转争议"
          value={afterRefundCount}
          footer="已退本金默认不再重复扣除"
          icon={<AlertTriangle className="h-4 w-4" />}
          badge={<Badge tone={afterRefundCount > 0 ? 'red' : 'slate'}>AFTER REFUND</Badge>}
        />
        <StatCard
          label="当前页举证抗辩中"
          value={representingCount}
          footer="已提交证据待卡组织仲裁"
          badge={<Badge tone="indigo">REPRESENTING</Badge>}
        />
      </div>

      {notice && <Alert tone="green">{notice}</Alert>}
      {error && <Alert tone="red">{error}</Alert>}

      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
          <div>
            <Label>正式拒付单号</Label>
            <Input
              placeholder="CB..."
              value={filterDisputeNo}
              onChange={(e) => setFilterDisputeNo(e.target.value)}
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
              {Object.entries(DISPUTE_STATUS_MAP).map(([k, v]) => (
                <option key={k} value={k}>
                  {v.label}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label>退款转争议</Label>
            <Select value={filterAfterRefund} onChange={(e) => setFilterAfterRefund(e.target.value)}>
              <option value="-1">全部</option>
              <option value="1">仅看退款转争议</option>
              <option value="0">普通正式拒付</option>
            </Select>
          </div>
        </div>
        <div className="mt-3 flex justify-end gap-2">
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => {
              setFilterDisputeNo('');
              setFilterOrderNo('');
              setFilterMerchantId('');
              setFilterChannel('');
              setFilterStatus('');
              setFilterAfterRefund('-1');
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
                <th className="px-4 py-3 font-medium">拒付单号 / 上游案件号</th>
                <th className="px-4 py-3 font-medium">原单号 / 匹配与来源</th>
                <th className="px-4 py-3 font-medium">争议额 / 本金扣款 / 处理费</th>
                <th className="px-4 py-3 font-medium">原因码 / 举证截止</th>
                <th className="px-4 py-3 font-medium">案件状态 / 扣款状态</th>
                <th className="px-4 py-3 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    {loading ? '加载正式拒付案件中…' : '暂无正式拒付案件'}
                  </td>
                </tr>
              ) : (
                items.map((d) => {
                  const st = getStatusMeta(DISPUTE_STATUS_MAP, d.status);
                  const dst = getStatusMeta(DEDUCT_STATUS_MAP, d.deduct_status);
                  const est = getStatusMeta(EVIDENCE_STATUS_MAP, d.evidence_status);
                  const mst = getStatusMeta(MATCH_STATUS_MAP, d.match_status);
                  const isBusy = busyNo === d.dispute_no;
                  const openCase = d.status === 1 || d.status === 2;
                  return (
                    <tr key={d.dispute_no} className="hover:bg-apple-surface-pearl/70">
                      <td className="px-4 py-3 font-mono">
                        <div className="font-semibold text-apple-ink">{d.dispute_no}</div>
                        <div className="text-apple-ink-muted-48 mt-0.5">
                          {d.channel_code} · {d.upstream_case_no || d.upstream_event_id || '—'}
                        </div>
                        {d.is_after_refund && (
                          <div className="mt-1">
                            <Badge tone="red">退款转争议 · 原退 {d.refunded_amount_snapshot || '0'}</Badge>
                          </div>
                        )}
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-mono text-apple-ink">{d.order_no || '未匹配原单'}</div>
                        <div className="mt-1 flex flex-wrap items-center gap-1.5">
                          <Badge tone={mst.tone}>{mst.label}</Badge>
                          {d.source_pre_dispute_no && (
                            <Badge tone="amber">源自 {d.source_pre_dispute_no}</Badge>
                          )}
                        </div>
                      </td>
                      <td className="px-4 py-3 font-mono">
                        <div className="font-semibold text-apple-ink">
                          争议 {d.dispute_amount || '0'} {d.currency}
                        </div>
                        <div className="text-apple-ink-muted-48 mt-0.5">
                          本金扣 {d.dispute_principal_deduct || '0'} · 费 {d.dispute_fee || '0'}
                        </div>
                        {d.pending_deduct_no && (
                          <div className="text-amber-700 mt-0.5">待补扣：{d.pending_deduct_no}</div>
                        )}
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-mono text-apple-ink">
                          {d.card_scheme || 'CARD'} · {d.reason_code || '—'}
                        </div>
                        <div className="mt-1 flex flex-wrap items-center gap-1.5">
                          <Badge tone={est.tone}>{est.label}</Badge>
                          {d.evidence_due_at && (
                            <span className="font-mono text-apple-ink-muted-48">
                              截止 {formatUtcTime(d.evidence_due_at)}
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex flex-col items-start gap-1">
                          <Badge tone={st.tone} dot>
                            {st.label}
                          </Badge>
                          <Badge tone={dst.tone}>{dst.label}</Badge>
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex flex-wrap items-center justify-end gap-1.5">
                          {d.match_status === 2 && (
                            <Button
                              type="button"
                              size="sm"
                              variant="secondary"
                              onClick={() => {
                                setMatchTarget(d);
                                setMatchOrderNo(d.order_no || '');
                              }}
                            >
                              匹配原单
                            </Button>
                          )}
                          {openCase && (
                            <>
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={isBusy}
                                onClick={() => {
                                  setEvidenceTarget(d);
                                  setEvidenceFiles(d.evidence_files || '');
                                  setEvidenceRemark('');
                                }}
                              >
                                <FileCheck2 className="h-3.5 w-3.5" />
                                提交举证
                              </Button>
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={isBusy}
                                onClick={() => void runAction(d, 'mark_won')}
                              >
                                胜诉
                              </Button>
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={isBusy}
                                onClick={() => void runAction(d, 'mark_lost')}
                              >
                                败诉
                              </Button>
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={isBusy}
                                onClick={() => void runAction(d, 'accept')}
                              >
                                接受
                              </Button>
                              <Button
                                type="button"
                                size="sm"
                                variant="secondary"
                                disabled={isBusy}
                                onClick={() => void runAction(d, 'withdraw')}
                              >
                                撤销
                              </Button>
                            </>
                          )}
                          {(d.deduct_status === 1 || d.deduct_status === 4) && (
                            <Button
                              type="button"
                              size="sm"
                              variant="secondary"
                              disabled={isBusy}
                              onClick={() => void runAction(d, 'retry_deduct')}
                            >
                              重试扣款
                            </Button>
                          )}
                          <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            onClick={() => setTimelineTarget(d)}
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

      {/* 手工登记正式拒付弹窗 */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="手工登记正式拒付案件 (Chargeback)"
        subtitle="自动检测原单已退金额防重复扣本金，并联动账务扣款与商户通知"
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
            <Label htmlFor="cb-order-no">原平台代收订单号</Label>
            <Input
              id="cb-order-no"
              className="font-mono"
              placeholder="PI..."
              value={formOrderNo}
              onChange={(e) => setFormOrderNo(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="cb-channel">上游通道编码（未填原单时必填）</Label>
            <Input
              id="cb-channel"
              placeholder="PAYPLUS / SANDBOX"
              value={formChannelCode}
              onChange={(e) => setFormChannelCode(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="cb-case-no">上游拒付案件号</Label>
            <Input
              id="cb-case-no"
              className="font-mono"
              value={formCaseNo}
              onChange={(e) => setFormCaseNo(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="cb-amount">争议金额（留空默认原单金额）</Label>
            <Input
              id="cb-amount"
              className="font-mono"
              value={formAmount}
              onChange={(e) => setFormAmount(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="cb-currency">币种</Label>
            <Input
              id="cb-currency"
              placeholder="USD"
              value={formCurrency}
              onChange={(e) => setFormCurrency(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="cb-scheme">卡组织</Label>
            <Select id="cb-scheme" value={formCardScheme} onChange={(e) => setFormCardScheme(e.target.value)}>
              <option value="VISA">VISA</option>
              <option value="MASTERCARD">MASTERCARD</option>
              <option value="AMEX">AMEX</option>
              <option value="OTHER">OTHER</option>
            </Select>
          </div>
          <div>
            <Label htmlFor="cb-reason-code">拒付原因码</Label>
            <Input
              id="cb-reason-code"
              placeholder="如 10.4 / 4837"
              value={formReasonCode}
              onChange={(e) => setFormReasonCode(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="cb-due">举证截止日期（YYYY-MM-DD）</Label>
            <Input
              id="cb-due"
              className="font-mono"
              placeholder="2026-12-20"
              value={formEvidenceDueAt}
              onChange={(e) => setFormEvidenceDueAt(e.target.value)}
            />
          </div>
          <div className="sm:col-span-2">
            <label className="inline-flex items-center gap-2 text-xs font-medium text-apple-ink cursor-pointer">
              <input
                type="checkbox"
                checked={formSupportEvidence}
                onChange={(e) => setFormSupportEvidence(e.target.checked)}
              />
              上游支持提交抗辩证据
            </label>
          </div>
          <div className="sm:col-span-2">
            <Label htmlFor="cb-desc">原因描述</Label>
            <Textarea
              id="cb-desc"
              rows={2}
              value={formReasonDesc}
              onChange={(e) => setFormReasonDesc(e.target.value)}
            />
          </div>
        </div>
      </Modal>

      {/* 提交抗辩证据弹窗 */}
      <Modal
        open={Boolean(evidenceTarget)}
        onClose={() => setEvidenceTarget(null)}
        title="提交正式拒付抗辩证据"
        subtitle={evidenceTarget ? `案件号：${evidenceTarget.dispute_no}` : undefined}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setEvidenceTarget(null)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={!evidenceTarget || (!evidenceFiles.trim() && !evidenceRemark.trim())}
              onClick={async () => {
                if (!evidenceTarget) return;
                await runAction(evidenceTarget, 'submit_evidence', {
                  evidence_files: evidenceFiles.trim(),
                  remark: evidenceRemark.trim(),
                });
                setEvidenceTarget(null);
              }}
            >
              提交证据
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div>
            <Label htmlFor="ev-files">证据文件索引（JSON 数组或对象存储路径）</Label>
            <Textarea
              id="ev-files"
              rows={3}
              className="font-mono text-xs"
              placeholder='["s3://evidence/invoice.pdf", "s3://evidence/delivery.png"]'
              value={evidenceFiles}
              onChange={(e) => setEvidenceFiles(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="ev-remark">抗辩说明</Label>
            <Textarea
              id="ev-remark"
              rows={2}
              value={evidenceRemark}
              onChange={(e) => setEvidenceRemark(e.target.value)}
            />
          </div>
        </div>
      </Modal>

      {/* 人工匹配原单弹窗 */}
      <Modal
        open={Boolean(matchTarget)}
        onClose={() => setMatchTarget(null)}
        title="人工匹配原代收订单"
        subtitle={matchTarget ? `正式拒付单：${matchTarget.dispute_no}` : undefined}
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
              确认匹配并扣款
            </Button>
          </>
        }
      >
        <div>
          <Label htmlFor="match-cb-order">原平台代收订单号 *</Label>
          <Input
            id="match-cb-order"
            className="font-mono"
            placeholder="PI..."
            value={matchOrderNo}
            onChange={(e) => setMatchOrderNo(e.target.value)}
          />
        </div>
      </Modal>

      {/* 批量导入正式拒付弹窗 */}
      <BatchImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title="批量导入正式拒付订单 (Chargeback)"
        subtitle="按 (channel_code, upstream_event_id) 幂等导入，自动识别退款转争议并触发账务追扣"
        templateFilename="payin_disputes_template.csv"
        templateCsv={DISPUTE_IMPORT_TEMPLATE}
        onSubmitRows={(rows) =>
          tradeApi.batchImportPayinDisputes(
            rows.map((r) => ({
              order_no: r.order_no || undefined,
              channel_code: r.channel_code || undefined,
              upstream_case_no: r.upstream_case_no || undefined,
              upstream_event_id: r.upstream_event_id || undefined,
              dispute_amount: r.dispute_amount || undefined,
              currency: r.currency || undefined,
              card_scheme: r.card_scheme || undefined,
              reason_code: r.reason_code || undefined,
              reason_desc: r.reason_desc || undefined,
              support_evidence: r.support_evidence === 'true' || r.support_evidence === '1',
              evidence_due_at: r.evidence_due_at || undefined,
            })),
          )
        }
        onImported={() => void load()}
      />

      {/* 正式拒付时间轴抽屉 */}
      <CaseTimelineDrawer
        open={Boolean(timelineTarget)}
        onClose={() => setTimelineTarget(null)}
        caseType={3}
        caseNo={timelineTarget?.dispute_no ?? ''}
        orderNo={timelineTarget?.order_no}
      />
    </div>
  );
}
