import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  CheckCircle2,
  Eye,
  FileSpreadsheet,
  Plus,
  RefreshCw,
  Search,
  XCircle,
} from 'lucide-react';
import { adminApi, type CurrencyInfo, type MerchantInfo } from '@/lib/api';
import {
  tradeApi,
  type PayoutBatchInfo,
  type PayoutBatchItemInput,
  type PayoutOrderInfo,
} from '@/lib/tradeApi';
import {
  formatMoney,
  formatUtcTime,
  getStatusMeta,
  PAYOUT_STATUS_MAP,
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

const BATCH_STATUS_MAP: Record<number, { label: string; tone: 'slate' | 'amber' | 'indigo' | 'green' | 'red' }> = {
  1: { label: '校验中', tone: 'slate' },
  2: { label: '待确认', tone: 'amber' },
  3: { label: '处理中', tone: 'indigo' },
  4: { label: '已完成', tone: 'green' },
  5: { label: '已驳回 / 失败', tone: 'red' },
};

const CSV_TEMPLATE = [
  'MPO_BATCH_001,BANK_TRANSFER,US,120.00,100020003000,Alice Johnson,CHASE,USER_1001',
  'MPO_BATCH_002,PIX,BR,250.50,bob@example.com,Bob Silva,PIX,USER_1002',
].join('\n');

function parseBatchCsvRows(raw: string): { items: PayoutBatchItemInput[]; errors: string[]; totalAmount: number } {
  const lines = raw
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter((l) => l && !l.startsWith('#'));
  const items: PayoutBatchItemInput[] = [];
  const errors: string[] = [];
  let totalAmount = 0;

  lines.forEach((line, idx) => {
    const cols = line.split(',').map((c) => c.trim());
    if (cols.length < 6) {
      errors.push(`第 ${idx + 1} 行列数不足（需至少 6 列：商户单号,方式,国家,金额,收款账号,收款人姓名[,银行码,用户号]）`);
      return;
    }
    const [merchant_order_no, method_code, country_code, apply_amount, account_no, account_name, bank_code, member_id] = cols;
    const amtNum = Number(apply_amount);
    if (!Number.isFinite(amtNum) || amtNum <= 0) {
      errors.push(`第 ${idx + 1} 行金额非法：${apply_amount}`);
      return;
    }
    if (!method_code || !account_no || !account_name) {
      errors.push(`第 ${idx + 1} 行缺少必填项（支付方式/收款账号/收款人姓名）`);
      return;
    }
    totalAmount += amtNum;
    items.push({
      merchant_order_no,
      method_code: method_code.toUpperCase(),
      country_code: (country_code || '').toUpperCase(),
      apply_amount,
      account_no,
      account_name,
      bank_code: bank_code || undefined,
      member_id: member_id || undefined,
    });
  });
  return { items, errors, totalAmount };
}

export function PayoutBatchesPage() {
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [items, setItems] = useState<PayoutBatchInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [loading, setLoading] = useState(false);
  const [notice, setNotice] = useState<{ tone: 'green' | 'amber' | 'red' | 'indigo'; text: string } | null>(null);

  // 独立筛选条件
  const [batchNoFilter, setBatchNoFilter] = useState('');
  const [merchantFilter, setMerchantFilter] = useState('');
  const [currencyFilter, setCurrencyFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');

  // 详情抽屉
  const [detailBatch, setDetailBatch] = useState<PayoutBatchInfo | null>(null);
  const [detailOrders, setDetailOrders] = useState<PayoutOrderInfo[]>([]);
  const [detailOrdersTotal, setDetailOrdersTotal] = useState(0);
  const [detailLoading, setDetailLoading] = useState(false);

  // 新建批量代付弹窗
  const [createOpen, setCreateOpen] = useState(false);
  const [createMerchantId, setCreateMerchantId] = useState('');
  const [createCurrency, setCreateCurrency] = useState('USD');
  const [createRemark, setCreateRemark] = useState('');
  const [createAutoExec, setCreateAutoExec] = useState(true);
  const [createCsvText, setCreateCsvText] = useState(CSV_TEMPLATE);
  const [creating, setCreating] = useState(false);

  // 批次审批 / 驳回弹窗
  const [opModal, setOpModal] = useState<{ batch: PayoutBatchInfo; action: 'approve' | 'reject' } | null>(null);
  const [opReason, setOpReason] = useState('');
  const [operating, setOperating] = useState(false);

  useEffect(() => {
    void Promise.all([
      adminApi.listMerchants({ page: 1, page_size: 200 }).then((r) => setMerchants(r.items ?? [])).catch(() => {}),
      adminApi.listCurrencies({ status: 1 }).then((r) => setCurrencies(r.items ?? [])).catch(() => {}),
    ]);
  }, []);

  const loadBatches = useCallback(async () => {
    setLoading(true);
    try {
      const res = await tradeApi.listPayoutBatches({
        page,
        page_size: pageSize,
        batch_no: batchNoFilter.trim() || undefined,
        merchant_id: merchantFilter ? Number(merchantFilter) : undefined,
        currency: currencyFilter || undefined,
        status: statusFilter ? Number(statusFilter) : undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '加载批量代付列表失败' });
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, batchNoFilter, merchantFilter, currencyFilter, statusFilter]);

  useEffect(() => {
    void loadBatches();
  }, [loadBatches]);

  const parsedPreview = useMemo(() => parseBatchCsvRows(createCsvText), [createCsvText]);

  const kpi = useMemo(() => {
    let activeCount = 0;
    let totalSuccessCnt = 0;
    let totalOrdersCnt = 0;
    for (const b of items) {
      if (b.status === 2 || b.status === 3) activeCount++;
      totalSuccessCnt += b.success_count ?? 0;
      totalOrdersCnt += b.total_count ?? 0;
    }
    return { activeCount, totalSuccessCnt, totalOrdersCnt };
  }, [items]);

  const openDetail = async (batch: PayoutBatchInfo) => {
    setDetailBatch(batch);
    setDetailOrders([]);
    setDetailOrdersTotal(0);
    setDetailLoading(true);
    try {
      const res = await tradeApi.getPayoutBatch(batch.batch_no, 1, 100);
      if (res.batch) setDetailBatch(res.batch);
      setDetailOrders(res.orders ?? []);
      setDetailOrdersTotal(res.orders_total ?? 0);
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '获取批次详情失败' });
    } finally {
      setDetailLoading(false);
    }
  };

  const handleRefreshStats = async (batch: PayoutBatchInfo) => {
    try {
      const res = await tradeApi.operatePayoutBatch(batch.batch_no, { action: 'refresh_stats' });
      setNotice({ tone: 'green', text: `批次 ${batch.batch_no} 统计已刷新` });
      if (detailBatch?.batch_no === batch.batch_no && res.batch) {
        setDetailBatch(res.batch);
      }
      await loadBatches();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '刷新批次统计失败' });
    }
  };

  const handleOperateConfirm = async () => {
    if (!opModal) return;
    setOperating(true);
    try {
      const res = await tradeApi.operatePayoutBatch(opModal.batch.batch_no, {
        action: opModal.action,
        reason: opReason.trim() || undefined,
      });
      setNotice({
        tone: 'green',
        text:
          opModal.action === 'approve'
            ? `批次 ${opModal.batch.batch_no} 已放行处理`
            : `批次 ${opModal.batch.batch_no} 已驳回并解冻待确认子单`,
      });
      if (detailBatch?.batch_no === opModal.batch.batch_no && res.batch) {
        setDetailBatch(res.batch);
      }
      setOpModal(null);
      setOpReason('');
      await loadBatches();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '批次操作失败' });
    } finally {
      setOperating(false);
    }
  };

  const handleCreateBatch = async () => {
    if (!createMerchantId) {
      setNotice({ tone: 'red', text: '请选择发起商户' });
      return;
    }
    if (parsedPreview.errors.length > 0 || parsedPreview.items.length === 0) {
      setNotice({ tone: 'red', text: parsedPreview.errors[0] || '请至少填写一条有效代付明细' });
      return;
    }
    setCreating(true);
    try {
      const res = await tradeApi.createPayoutBatch({
        merchant_id: Number(createMerchantId),
        currency: createCurrency,
        remark: createRemark.trim() || undefined,
        auto_execute: createAutoExec,
        items: parsedPreview.items,
      });
      setNotice({
        tone: (res.rejected_count ?? 0) > 0 ? 'amber' : 'green',
        text: `批次 ${res.batch?.batch_no ?? ''} 创建完成：受理 ${res.accepted_count ?? 0} 笔，预检拒绝 ${res.rejected_count ?? 0} 笔`,
      });
      setCreateOpen(false);
      await loadBatches();
    } catch (err) {
      setNotice({ tone: 'red', text: err instanceof Error ? err.message : '创建批量代付失败' });
    } finally {
      setCreating(false);
    }
  };

  return (
    <div className="space-y-5">
      <PageHeader
        title="批量代付管理 (Payout Batches)"
        subtitle="集中管理商户批量出款导入批次、逐笔派发进度追踪、批量审批放行与一键驳回解冻。"
        actions={
          <div className="flex items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => void loadBatches()}>
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={() => setCreateOpen(true)}>
              <Plus className="h-3.5 w-3.5" />
              新建批量代付
            </Button>
          </div>
        }
      />

      {notice && (
        <Alert tone={notice.tone}>
          {notice.text}
        </Alert>
      )}

      {/* 顶部 4 列 KPI */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5">
        <StatCard label="筛选命中批次数" value={String(total)} footer="t_payout_batch 总计" />
        <StatCard label="本页进行中 / 待确认" value={String(kpi.activeCount)} footer="状态 2/3" />
        <StatCard label="本页累计明细笔数" value={String(kpi.totalOrdersCnt)} footer="含已派发与拒单" />
        <StatCard label="本页已成功笔数" value={String(kpi.totalSuccessCnt)} footer="全额/部分成功子单" />
      </div>

      {/* 独立查询筛选区 */}
      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2.5">
          <Input
            value={batchNoFilter}
            onChange={(e) => setBatchNoFilter(e.target.value)}
            placeholder="批次号（PB...）"
          />
          <Select
            value={merchantFilter}
            onChange={(e) => {
              setMerchantFilter(e.target.value);
              setPage(1);
            }}
          >
            <option value="">商户：全部</option>
            {merchants.map((m) => (
              <option key={m.id} value={m.id}>
                {m.merchant_no} · {m.merchant_name}
              </option>
            ))}
          </Select>
          <Select
            value={currencyFilter}
            onChange={(e) => {
              setCurrencyFilter(e.target.value);
              setPage(1);
            }}
          >
            <option value="">币种：全部</option>
            {currencies.map((c) => (
              <option key={c.code} value={c.code}>
                {c.code}
              </option>
            ))}
          </Select>
          <Select
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(e.target.value);
              setPage(1);
            }}
          >
            <option value="">批次状态：全部</option>
            {Object.entries(BATCH_STATUS_MAP).map(([k, v]) => (
              <option key={k} value={k}>
                {v.label}
              </option>
            ))}
          </Select>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              size="sm"
              className="flex-1"
              onClick={() => {
                setPage(1);
                void loadBatches();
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
                setBatchNoFilter('');
                setMerchantFilter('');
                setCurrencyFilter('');
                setStatusFilter('');
                setPage(1);
              }}
            >
              重置
            </Button>
          </div>
        </div>
      </Card>

      {/* 批次列表 */}
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
              <tr>
                <th className="px-4 py-3 font-semibold">批次号 / 备注</th>
                <th className="px-4 py-3 font-semibold">商户</th>
                <th className="px-4 py-3 font-semibold text-right">总金额 / 成功金额</th>
                <th className="px-4 py-3 font-semibold">执行进度（成功 / 失败 / 总数）</th>
                <th className="px-4 py-3 font-semibold">状态</th>
                <th className="px-4 py-3 font-semibold">创建时间</th>
                <th className="px-4 py-3 font-semibold text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-apple-divider-soft">
              {loading ? (
                <tr>
                  <td colSpan={7} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    正在加载批量代付批次…
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-12 text-center text-apple-ink-muted-48">
                    暂无批量代付批次，点击右上角「新建批量代付」可快速导入明细发起。
                  </td>
                </tr>
              ) : (
                items.map((b) => {
                  const st = getStatusMeta(BATCH_STATUS_MAP, b.status);
                  const totalCnt = Math.max(b.total_count ?? 0, 1);
                  const succCnt = b.success_count ?? 0;
                  const failCnt = b.failed_count ?? 0;
                  const pct = Math.min(100, Math.round(((succCnt + failCnt) / totalCnt) * 100));
                  return (
                    <tr key={b.batch_no} className="hover:bg-apple-surface-pearl/70">
                      <td className="px-4 py-3">
                        <div className="font-mono font-semibold text-apple-ink">{b.batch_no}</div>
                        <div className="text-apple-ink-muted-48 truncate max-w-xs">{b.remark || '—'}</div>
                      </td>
                      <td className="px-4 py-3 font-medium text-apple-ink">
                        {b.merchant_no || `#${b.merchant_id ?? 0}`}
                      </td>
                      <td className="px-4 py-3 text-right font-mono tabular-nums">
                        <div className="font-semibold text-apple-ink">
                          {formatMoney(b.total_amount, b.currency)}
                        </div>
                        <div className="text-emerald-700">
                          成功：{formatMoney(b.success_amount, b.currency)}
                        </div>
                      </td>
                      <td className="px-4 py-3 min-w-44">
                        <div className="flex items-center justify-between font-mono text-apple-ink-muted-80 mb-1">
                          <span>
                            {succCnt} 成 / {failCnt} 败 / {b.total_count ?? 0} 总
                          </span>
                          <span>{pct}%</span>
                        </div>
                        <div className="h-1.5 w-full rounded-apple-full bg-apple-divider-soft overflow-hidden">
                          <div
                            className="h-full bg-apple-primary transition-all"
                            style={{ width: `${pct}%` }}
                          />
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <Badge tone={st.tone} dot>
                          {st.label}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 font-mono text-apple-ink-muted-48">
                        {formatUtcTime(b.created_at)}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <div className="inline-flex items-center gap-1.5">
                          <Button type="button" size="sm" variant="secondary" onClick={() => void openDetail(b)}>
                            <Eye className="h-3.5 w-3.5" />
                            明细
                          </Button>
                          <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            onClick={() => void handleRefreshStats(b)}
                          >
                            <RefreshCw className="h-3.5 w-3.5" />
                            刷新
                          </Button>
                          {(b.status === 2 || b.status === 3) && (
                            <>
                              <Button
                                type="button"
                                size="sm"
                                onClick={() => {
                                  setOpModal({ batch: b, action: 'approve' });
                                  setOpReason('');
                                }}
                              >
                                <CheckCircle2 className="h-3.5 w-3.5" />
                                放行
                              </Button>
                              <Button
                                type="button"
                                size="sm"
                                variant="danger"
                                onClick={() => {
                                  setOpModal({ batch: b, action: 'reject' });
                                  setOpReason('');
                                }}
                              >
                                <XCircle className="h-3.5 w-3.5" />
                                驳回
                              </Button>
                            </>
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

      {/* 新建批量代付弹窗 */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="新建批量代付批次"
        subtitle="按行粘贴 CSV 明细（单批最多 500 笔），逐笔复用代付幂等、防重、风控与冻结全链路"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button
              type="button"
              disabled={creating || !createMerchantId || parsedPreview.items.length === 0 || parsedPreview.errors.length > 0}
              onClick={() => void handleCreateBatch()}
            >
              <FileSpreadsheet className="h-3.5 w-3.5" />
              {creating ? '提交中…' : `确认提交（${parsedPreview.items.length} 笔）`}
            </Button>
          </>
        }
      >
        <div className="space-y-3.5">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label htmlFor="batch-merchant">发起商户 *</Label>
              <Select
                id="batch-merchant"
                className="mt-1"
                value={createMerchantId}
                onChange={(e) => setCreateMerchantId(e.target.value)}
              >
                <option value="">请选择商户</option>
                {merchants.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.merchant_no} · {m.merchant_name}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label htmlFor="batch-currency">代付币种 *</Label>
              <Select
                id="batch-currency"
                className="mt-1"
                value={createCurrency}
                onChange={(e) => setCreateCurrency(e.target.value)}
              >
                {(currencies.length > 0 ? currencies : [{ code: 'USD' }, { code: 'BRL' }, { code: 'EUR' }]).map((c) => (
                  <option key={c.code} value={c.code}>
                    {c.code}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label htmlFor="batch-exec">执行方式</Label>
              <Select
                id="batch-exec"
                className="mt-1"
                value={createAutoExec ? '1' : '0'}
                onChange={(e) => setCreateAutoExec(e.target.value === '1')}
              >
                <option value="1">校验通过直接逐笔派发</option>
                <option value="0">标记待确认状态（待复核）</option>
              </Select>
            </div>
          </div>

          <div>
            <Label htmlFor="batch-remark">批次备注</Label>
            <Input
              id="batch-remark"
              className="mt-1"
              value={createRemark}
              onChange={(e) => setCreateRemark(e.target.value)}
              placeholder="例如：2026-12 供应链周结算批量出款"
            />
          </div>

          <div>
            <Label htmlFor="batch-csv">
              代付明细 CSV（每行一笔：商户单号,支付方式,国家码,金额,收款账号,收款人姓名[,银行码,用户号]）
            </Label>
            <Textarea
              id="batch-csv"
              rows={7}
              className="mt-1 font-mono text-xs"
              value={createCsvText}
              onChange={(e) => setCreateCsvText(e.target.value)}
            />
          </div>

          {parsedPreview.errors.length > 0 ? (
            <Alert tone="red">{parsedPreview.errors.slice(0, 3).join('；')}</Alert>
          ) : (
            <Alert tone="indigo">
              预检通过：共 {parsedPreview.items.length} 笔，合计申请金额{' '}
              <span className="font-mono font-semibold">
                {parsedPreview.totalAmount.toFixed(2)} {createCurrency}
              </span>
            </Alert>
          )}
        </div>
      </Modal>

      {/* 批次审批 / 驳回弹窗 */}
      <Modal
        open={Boolean(opModal)}
        onClose={() => setOpModal(null)}
        title={opModal?.action === 'approve' ? '批量放行待确认子单' : '驳回批次并解冻子单'}
        subtitle={opModal ? `批次号：${opModal.batch.batch_no}` : ''}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setOpModal(null)}>
              取消
            </Button>
            <Button
              type="button"
              variant={opModal?.action === 'reject' ? 'danger' : 'primary'}
              disabled={operating || (opModal?.action === 'reject' && !opReason.trim())}
              onClick={() => void handleOperateConfirm()}
            >
              {operating ? '处理中…' : opModal?.action === 'approve' ? '确认放行' : '确认驳回'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Alert tone={opModal?.action === 'reject' ? 'amber' : 'indigo'}>
            {opModal?.action === 'approve'
              ? '将对该批次下所有处于「待二次确认」的子单依次放行派发，并刷新批次进度。'
              : '将取消该批次下所有尚未派发的待确认/排队中子单并安全解冻冻结资金，已派发子单不受影响。'}
          </Alert>
          <div>
            <Label htmlFor="batch-op-reason">
              {opModal?.action === 'reject' ? '驳回原因 *' : '操作备注'}
            </Label>
            <Textarea
              id="batch-op-reason"
              rows={3}
              className="mt-1"
              value={opReason}
              onChange={(e) => setOpReason(e.target.value)}
              placeholder="请输入审批备注或驳回原因"
            />
          </div>
        </div>
      </Modal>

      {/* 批次详情抽屉 */}
      <Drawer
        open={Boolean(detailBatch)}
        onClose={() => setDetailBatch(null)}
        title={detailBatch?.batch_no ?? ''}
        subtitle={
          detailBatch
            ? `商户 ${detailBatch.merchant_no || `#${detailBatch.merchant_id ?? 0}`} · 共 ${detailBatch.total_count ?? 0} 笔`
            : ''
        }
        badge={
          detailBatch ? (
            <Badge tone={getStatusMeta(BATCH_STATUS_MAP, detailBatch.status).tone} dot>
              {getStatusMeta(BATCH_STATUS_MAP, detailBatch.status).label}
            </Badge>
          ) : undefined
        }
        size="lg"
      >
        {detailBatch && (
          <div className="space-y-4">
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5 text-xs">
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2">
                <div className="text-apple-ink-muted-48">批次总额</div>
                <div className="mt-0.5 font-mono font-semibold text-apple-ink">
                  {formatMoney(detailBatch.total_amount, detailBatch.currency)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2">
                <div className="text-apple-ink-muted-48">成功金额</div>
                <div className="mt-0.5 font-mono font-semibold text-emerald-700">
                  {formatMoney(detailBatch.success_amount, detailBatch.currency)}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2">
                <div className="text-apple-ink-muted-48">成功 / 失败笔数</div>
                <div className="mt-0.5 font-mono font-semibold text-apple-ink">
                  {detailBatch.success_count ?? 0} / {detailBatch.failed_count ?? 0}
                </div>
              </div>
              <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3 py-2">
                <div className="text-apple-ink-muted-48">创建时间</div>
                <div className="mt-0.5 font-mono text-apple-ink">
                  {formatUtcTime(detailBatch.created_at)}
                </div>
              </div>
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs">
                <h4 className="font-semibold text-apple-ink">批次子订单明细（t_payout_order）</h4>
                <span className="font-mono text-apple-ink-muted-48">共 {detailOrdersTotal} 笔</span>
              </div>
              <div className="rounded-apple-md border border-apple-hairline overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="bg-apple-surface-pearl text-apple-ink-muted-48 border-b border-apple-hairline">
                    <tr>
                      <th className="px-3 py-2 font-semibold">平台单号 / 商户单号</th>
                      <th className="px-3 py-2 font-semibold">收款人 / 账号</th>
                      <th className="px-3 py-2 font-semibold text-right">申请金额</th>
                      <th className="px-3 py-2 font-semibold">状态</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-apple-divider-soft">
                    {detailLoading ? (
                      <tr>
                        <td colSpan={4} className="px-3 py-8 text-center text-apple-ink-muted-48">
                          正在加载批次子单…
                        </td>
                      </tr>
                    ) : detailOrders.length === 0 ? (
                      <tr>
                        <td colSpan={4} className="px-3 py-8 text-center text-apple-ink-muted-48">
                          暂无关联子订单
                        </td>
                      </tr>
                    ) : (
                      detailOrders.map((o) => {
                        const ost = getStatusMeta(PAYOUT_STATUS_MAP, o.status);
                        return (
                          <tr key={o.order_no}>
                            <td className="px-3 py-2 font-mono">
                              <div className="font-semibold text-apple-ink">{o.order_no}</div>
                              <div className="text-apple-ink-muted-48">{o.merchant_order_no}</div>
                            </td>
                            <td className="px-3 py-2">
                              <div className="text-apple-ink">{o.payee_name || '—'}</div>
                              <div className="font-mono text-apple-ink-muted-48">{o.payee_account || '—'}</div>
                            </td>
                            <td className="px-3 py-2 text-right font-mono tabular-nums">
                              {formatMoney(o.apply_amount, o.currency)}
                            </td>
                            <td className="px-3 py-2">
                              <Badge tone={ost.tone} dot>
                                {ost.label}
                              </Badge>
                            </td>
                          </tr>
                        );
                      })
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        )}
      </Drawer>
    </div>
  );
}
