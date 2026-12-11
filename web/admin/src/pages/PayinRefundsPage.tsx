import { useCallback, useEffect, useState } from 'react';
import { Clock, Plus, RefreshCw, RotateCcw, Search, Upload } from 'lucide-react';
import { tradeApi, type PayinRefundInfo } from '@/lib/tradeApi';
import {
  DEDUCT_STATUS_MAP,
  formatUtcTime,
  getStatusMeta,
  REFUND_REASON_OPTIONS,
  REFUND_STATUS_MAP,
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

const REFUND_IMPORT_TEMPLATE = [
  'order_no,refund_amount,reason_type,reason_detail,merchant_refund_no,idempotent_key',
  'PI261211000001,10.00,3,客户申请部分退款,MRF-001,',
].join('\n');

export function PayinRefundsPage() {
  const [items, setItems] = useState<PayinRefundInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 筛选条件
  const [filterRefundNo, setFilterRefundNo] = useState('');
  const [filterOrderNo, setFilterOrderNo] = useState('');
  const [filterMerchantId, setFilterMerchantId] = useState('');
  const [filterStatus, setFilterStatus] = useState('');

  // 新建单笔退款弹窗
  const [createOpen, setCreateOpen] = useState(false);
  const [orderNo, setOrderNo] = useState('');
  const [refundAmount, setRefundAmount] = useState('');
  const [reasonType, setReasonType] = useState(3);
  const [reasonDetail, setReasonDetail] = useState('');
  const [merchantRefundNo, setMerchantRefundNo] = useState('');
  const [submitting, setSubmitting] = useState(false);

  // 批量导入与时间轴
  const [importOpen, setImportOpen] = useState(false);
  const [timelineTarget, setTimelineTarget] = useState<PayinRefundInfo | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await tradeApi.listPayinRefunds({
        page,
        page_size: pageSize,
        refund_no: filterRefundNo.trim() || undefined,
        order_no: filterOrderNo.trim() || undefined,
        merchant_id: Number(filterMerchantId) > 0 ? Number(filterMerchantId) : undefined,
        status: Number(filterStatus) > 0 ? Number(filterStatus) : undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载退款列表失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, filterRefundNo, filterOrderNo, filterMerchantId, filterStatus]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleCreate = async () => {
    if (!orderNo.trim() || !refundAmount.trim()) {
      setError('请填写原平台订单号与退款本金金额。');
      return;
    }
    setSubmitting(true);
    setError('');
    setNotice('');
    try {
      const res = await tradeApi.createPayinRefund({
        idempotent_key: `ADMIN-RF-${orderNo.trim()}-${Date.now()}`,
        order_no: orderNo.trim(),
        refund_amount: refundAmount.trim(),
        reason_type: reasonType,
        reason_detail: reasonDetail.trim(),
        merchant_refund_no: merchantRefundNo.trim() || undefined,
      });
      setNotice(
        `退款单 ${res.refund_no || ''} 已创建（手续费 ${res.refund_fee || '0'}，凭证 ${res.ledger_journal_no || res.pending_deduct_no || '处理中'}）。`,
      );
      setCreateOpen(false);
      setOrderNo('');
      setRefundAmount('');
      setReasonDetail('');
      setMerchantRefundNo('');
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : '发起退款失败');
    } finally {
      setSubmitting(false);
    }
  };

  const successCount = items.filter((i) => i.status === 3).length;
  const pendingMakeupCount = items.filter((i) => i.deduct_status === 5).length;

  return (
    <div className="space-y-6 pb-8">
      <PageHeader
        eyebrow={
          <Badge tone="cyan" dot>
            trade_payin · 独立退款工作台
          </Badge>
        }
        title="退款管理"
        subtitle="管理代收全额与部分退款单、防并发超退校验、余额不足待补扣队列及 CSV 批量退款导入"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => setImportOpen(true)}>
              <Upload className="h-3.5 w-3.5" />
              批量导入退款
            </Button>
            <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="h-3.5 w-3.5" />
              发起单笔退款
            </Button>
            <Button type="button" variant="secondary" size="sm" disabled={loading} onClick={() => void load()}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
          </div>
        }
      />

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatCard label="退款单总数" value={total} icon={<RotateCcw className="h-4 w-4" />} />
        <StatCard label="当前页退款成功" value={successCount} badge={<Badge tone="green">SUCCESS</Badge>} />
        <StatCard
          label="当前页余额不足待补扣"
          value={pendingMakeupCount}
          footer="已自动转入账务待补扣队列"
          badge={<Badge tone={pendingMakeupCount > 0 ? 'amber' : 'slate'}>PENDING DEDUCT</Badge>}
        />
      </div>

      {notice && <Alert tone="green">{notice}</Alert>}
      {error && <Alert tone="red">{error}</Alert>}

      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
          <div>
            <Label>平台退款单号</Label>
            <Input
              placeholder="RF..."
              value={filterRefundNo}
              onChange={(e) => setFilterRefundNo(e.target.value)}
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
            <Label>退款状态</Label>
            <Select value={filterStatus} onChange={(e) => setFilterStatus(e.target.value)}>
              <option value="">全部状态</option>
              {Object.entries(REFUND_STATUS_MAP).map(([k, v]) => (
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
              setFilterRefundNo('');
              setFilterOrderNo('');
              setFilterMerchantId('');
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
                <th className="px-4 py-3 font-medium">退款单号 / 原单号</th>
                <th className="px-4 py-3 font-medium">商户 / 通道</th>
                <th className="px-4 py-3 font-medium">退款本金 / 处理费 / 应扣</th>
                <th className="px-4 py-3 font-medium">退款原因</th>
                <th className="px-4 py-3 font-medium">退款状态 / 扣款状态</th>
                <th className="px-4 py-3 font-medium">账务凭证 / 待补扣单</th>
                <th className="px-4 py-3 font-medium">创建时间</th>
                <th className="px-4 py-3 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    {loading ? '加载退款记录中…' : '暂无退款记录'}
                  </td>
                </tr>
              ) : (
                items.map((r) => {
                  const st = getStatusMeta(REFUND_STATUS_MAP, r.status);
                  const dst = getStatusMeta(DEDUCT_STATUS_MAP, r.deduct_status);
                  return (
                    <tr key={r.refund_no} className="hover:bg-apple-surface-pearl/70">
                      <td className="px-4 py-3 font-mono">
                        <div className="font-semibold text-apple-ink">{r.refund_no}</div>
                        <div className="text-apple-ink-muted-48 mt-0.5">{r.order_no}</div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="font-medium text-apple-ink">商户 #{r.merchant_id ?? 0}</div>
                        <div className="font-mono text-apple-ink-muted-48 mt-0.5">{r.channel_code || '—'}</div>
                      </td>
                      <td className="px-4 py-3 font-mono">
                        <div className="font-semibold text-apple-ink">
                          {r.refund_amount || '0'} {r.currency}
                        </div>
                        <div className="text-apple-ink-muted-48 mt-0.5">
                          费用 {r.refund_fee || '0'} · 应扣 {r.merchant_deduct_amount || '0'}
                        </div>
                      </td>
                      <td className="px-4 py-3 max-w-xs">
                        <div className="text-apple-ink">原因码 {r.reason_code ?? '—'}</div>
                        <div className="text-apple-ink-muted-48 mt-0.5 break-all">
                          {r.reason_detail || r.fail_reason || '—'}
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
                      <td className="px-4 py-3 font-mono text-apple-ink-muted-80">
                        <div>{r.ledger_journal_no || '—'}</div>
                        {r.pending_deduct_no && (
                          <div className="text-amber-700 mt-0.5">待补扣：{r.pending_deduct_no}</div>
                        )}
                      </td>
                      <td className="px-4 py-3 font-mono text-apple-ink-muted-80">
                        {formatUtcTime(r.created_at)}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <Button
                          type="button"
                          size="sm"
                          variant="secondary"
                          onClick={() => setTimelineTarget(r)}
                        >
                          <Clock className="h-3.5 w-3.5" />
                          时间轴
                        </Button>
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

      {/* 发起单笔退款弹窗 */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="发起单笔代收退款"
        subtitle="行锁防并发超退，自动核算退款处理费并联动账务扣款"
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button type="button" disabled={submitting} onClick={() => void handleCreate()}>
              {submitting ? '提交中…' : '确认发起退款'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div>
            <Label htmlFor="rf-order-no">原平台代收订单号 *</Label>
            <Input
              id="rf-order-no"
              className="font-mono"
              placeholder="PI..."
              value={orderNo}
              onChange={(e) => setOrderNo(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="rf-amount">退款本金金额 *</Label>
            <Input
              id="rf-amount"
              className="font-mono"
              placeholder="如 10.00"
              value={refundAmount}
              onChange={(e) => setRefundAmount(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="rf-reason-type">退款原因</Label>
            <Select
              id="rf-reason-type"
              value={String(reasonType)}
              onChange={(e) => setReasonType(Number(e.target.value))}
            >
              {REFUND_REASON_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label htmlFor="rf-merchant-no">商户退款单号（可选）</Label>
            <Input
              id="rf-merchant-no"
              className="font-mono"
              value={merchantRefundNo}
              onChange={(e) => setMerchantRefundNo(e.target.value)}
            />
          </div>
          <div>
            <Label htmlFor="rf-detail">原因说明</Label>
            <Textarea
              id="rf-detail"
              rows={3}
              value={reasonDetail}
              onChange={(e) => setReasonDetail(e.target.value)}
            />
          </div>
        </div>
      </Modal>

      {/* 批量导入退款弹窗 */}
      <BatchImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title="批量导入代收退款单"
        subtitle="支持 CSV 批量发起全额或部分退款，逐行执行防超退校验与幂等落库"
        templateFilename="payin_refunds_template.csv"
        templateCsv={REFUND_IMPORT_TEMPLATE}
        onSubmitRows={(rows) =>
          tradeApi.batchImportPayinRefunds(
            rows.map((r) => ({
              order_no: r.order_no || '',
              refund_amount: r.refund_amount || '',
              reason_type: Number(r.reason_type || 3) || 3,
              reason_detail: r.reason_detail || '',
              merchant_refund_no: r.merchant_refund_no || '',
              idempotent_key: r.idempotent_key || '',
            })),
          )
        }
        onImported={() => void load()}
      />

      {/* 退款时间轴抽屉 */}
      <CaseTimelineDrawer
        open={Boolean(timelineTarget)}
        onClose={() => setTimelineTarget(null)}
        caseType={1}
        caseNo={timelineTarget?.refund_no ?? ''}
        orderNo={timelineTarget?.order_no}
      />
    </div>
  );
}
