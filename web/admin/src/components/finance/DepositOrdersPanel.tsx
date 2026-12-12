import { useCallback, useEffect, useMemo, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  CheckCircle2,
  Plus,
  RefreshCw,
  RotateCcw,
} from 'lucide-react';
import {
  adminApi,
  type AdminProfile,
  type DepositOrderInfo,
  type MerchantInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Label,
  Modal,
  PaginationBar,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  DEPOSIT_STATUS_META,
  FINANCE_PERMS,
  formatMoneyCell,
  generateIdempotencyKey,
  hasAdminPermission,
} from './constants';

export function DepositOrdersPanel({
  profile,
  merchants,
  currencies,
  initialMerchantId,
}: {
  profile: AdminProfile | null;
  merchants: MerchantInfo[];
  currencies: string[];
  initialMerchantId?: number;
}) {
  const canApprove = hasAdminPermission(profile, FINANCE_PERMS.DEPOSIT_APPROVE);

  const [merchantIdInput, setMerchantIdInput] = useState(
    initialMerchantId ? String(initialMerchantId) : '',
  );
  const [targetCurrency, setTargetCurrency] = useState('');
  const [status, setStatus] = useState(0);
  const [depositNo, setDepositNo] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [items, setItems] = useState<DepositOrderInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  // 创建内充单
  const [createOpen, setCreateOpen] = useState(false);
  const [cMerchantId, setCMerchantId] = useState(
    initialMerchantId ? String(initialMerchantId) : '',
  );
  const [cOriginCurrency, setCOriginCurrency] = useState('USDT');
  const [cOriginAmount, setCOriginAmount] = useState('');
  const [cTargetCurrency, setCTargetCurrency] = useState(currencies[0] || 'BRL');
  const [cFxRate, setCFxRate] = useState('1');
  const [cMerchantVoucher, setCMerchantVoucher] = useState('');
  const [cExtReqId, setCExtReqId] = useState('');
  const [cRemark, setCRemark] = useState('');
  const [creating, setCreating] = useState(false);
  const [createErr, setCreateErr] = useState('');

  // 审核弹窗
  const [reviewOrder, setReviewOrder] = useState<DepositOrderInfo | null>(null);
  const [rAction, setRAction] = useState<1 | 2 | 3>(1);
  const [rPlatformVoucher, setRPlatformVoucher] = useState('');
  const [rRejectReason, setRRejectReason] = useState('');
  const [rRemark, setRRemark] = useState('');
  const [reviewing, setReviewing] = useState(false);
  const [reviewErr, setReviewErr] = useState('');

  const merchantMap = useMemo(() => {
    const m = new Map<number, MerchantInfo>();
    for (const item of merchants) m.set(item.id, item);
    return m;
  }, [merchants]);

  const loadDeposits = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listFinanceDeposits({
        page,
        page_size: pageSize,
        merchant_id: Number(merchantIdInput) || undefined,
        target_currency: targetCurrency || undefined,
        status: status || undefined,
        deposit_no: depositNo.trim() || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载内充单列表失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, merchantIdInput, targetCurrency, status, depositNo]);

  useEffect(() => {
    void loadDeposits();
  }, [loadDeposits]);

  const openCreate = () => {
    setCMerchantId(merchantIdInput || (merchants[0]?.id ? String(merchants[0].id) : ''));
    setCOriginCurrency('USDT');
    setCOriginAmount('');
    setCTargetCurrency(targetCurrency || currencies[0] || 'BRL');
    setCFxRate('1');
    setCMerchantVoucher('');
    setCExtReqId(generateIdempotencyKey('DEP'));
    setCRemark('');
    setCreateErr('');
    setCreateOpen(true);
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    const mid = Number(cMerchantId.trim());
    if (!Number.isInteger(mid) || mid <= 0) {
      setCreateErr('请选择或输入有效的商户 ID');
      return;
    }
    if (!cOriginCurrency.trim() || !cOriginAmount.trim() || !cTargetCurrency.trim()) {
      setCreateErr('请填写原币种、原金额与目标入账币种');
      return;
    }
    setCreating(true);
    setCreateErr('');
    try {
      const m = merchantMap.get(mid);
      await adminApi.createFinanceDeposit({
        merchant_id: mid,
        merchant_no: m?.merchant_no,
        origin_currency: cOriginCurrency.trim().toUpperCase(),
        origin_amount: cOriginAmount.trim(),
        target_currency: cTargetCurrency.trim().toUpperCase(),
        fx_rate: cFxRate.trim() || undefined,
        merchant_voucher: cMerchantVoucher.trim() || undefined,
        source_channel: 1,
        ext_request_id: cExtReqId.trim() || undefined,
        remark: cRemark.trim() || undefined,
      });
      setCreateOpen(false);
      setPage(1);
      await loadDeposits();
    } catch (err) {
      setCreateErr(err instanceof Error ? err.message : '创建内充单失败');
    } finally {
      setCreating(false);
    }
  };

  const openReview = (row: DepositOrderInfo) => {
    setReviewOrder(row);
    setRAction(1);
    setRPlatformVoucher('');
    setRRejectReason('');
    setRRemark('');
    setReviewErr('');
  };

  const handleReview = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!reviewOrder) return;
    if (rAction === 2 && !rRejectReason.trim()) {
      setReviewErr('驳回内充单时必须填写驳回原因');
      return;
    }
    setReviewing(true);
    setReviewErr('');
    try {
      await adminApi.reviewFinanceDeposit(reviewOrder.deposit_no, {
        action: rAction,
        platform_voucher: rAction === 1 ? rPlatformVoucher.trim() || undefined : undefined,
        reject_reason: rAction === 2 ? rRejectReason.trim() : undefined,
        remark: rRemark.trim() || undefined,
      });
      setReviewOrder(null);
      await loadDeposits();
    } catch (err) {
      setReviewErr(err instanceof Error ? err.message : '审核内充单失败');
    } finally {
      setReviewing(false);
    }
  };

  return (
    <div className="space-y-4">
      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
          <Select
            value={merchantIdInput && merchants.some((m) => String(m.id) === merchantIdInput) ? merchantIdInput : ''}
            onChange={(e) => {
              setMerchantIdInput(e.target.value);
              setPage(1);
            }}
          >
            <option value="">按商户筛选...</option>
            {merchants.map((m) => (
              <option key={m.id} value={String(m.id)}>
                #{m.id} · {m.merchant_no} ({m.merchant_name})
              </option>
            ))}
          </Select>
          <Input
            type="number"
            min={1}
            value={merchantIdInput}
            onChange={(e) => {
              setMerchantIdInput(e.target.value);
              setPage(1);
            }}
            placeholder="商户 ID"
          />
          <Select
            value={targetCurrency}
            onChange={(e) => {
              setTargetCurrency(e.target.value);
              setPage(1);
            }}
          >
            <option value="">全部入账币种</option>
            {currencies.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </Select>
          <Select
            value={status}
            onChange={(e) => {
              setStatus(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>全部状态</option>
            <option value={1}>1 - 待财务审核</option>
            <option value={2}>2 - 已入账</option>
            <option value={3}>3 - 已驳回</option>
            <option value={4}>4 - 已取消</option>
          </Select>
          <Input
            value={depositNo}
            onChange={(e) => {
              setDepositNo(e.target.value);
              setPage(1);
            }}
            placeholder="内充单号"
          />
          <div className="flex items-center justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setMerchantIdInput('');
                setTargetCurrency('');
                setStatus(0);
                setDepositNo('');
                setPage(1);
              }}
            >
              <RotateCcw className="h-3.5 w-3.5" />
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => void loadDeposits()}
              disabled={loading}
            >
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
            </Button>
            {canApprove && (
              <Button type="button" size="sm" onClick={openCreate}>
                <Plus className="h-3.5 w-3.5" />
                录入内充单
              </Button>
            )}
          </div>
        </div>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                <th className="py-3 px-3.5 font-medium">内充单号 / 时间</th>
                <th className="py-3 px-3.5 font-medium">商户</th>
                <th className="py-3 px-3.5 font-medium text-right">原始付款金额</th>
                <th className="py-3 px-3.5 font-medium text-right">汇率 → 入账金额</th>
                <th className="py-3 px-3.5 font-medium">双方凭证</th>
                <th className="py-3 px-3.5 font-medium">状态</th>
                <th className="py-3 px-3.5 font-medium">备注 / 驳回原因</th>
                <th className="py-3 px-3.5 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading && items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="py-12 text-center text-slate-500">
                    正在加载内充单...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="py-12 text-center text-slate-400">
                    暂无符合条件的内充单记录
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const st = DEPOSIT_STATUS_META[row.status];
                  const merch = merchantMap.get(row.merchant_id);
                  return (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      <td className="py-3 px-3.5 font-mono">
                        <div className="font-semibold text-slate-900">{row.deposit_no}</div>
                        <div className="text-[11px] text-slate-400">
                          {formatDateTime(row.created_at)}
                        </div>
                      </td>
                      <td className="py-3 px-3.5">
                        <div className="font-medium text-slate-800">
                          {merch ? `${merch.merchant_no} (${merch.merchant_name})` : row.merchant_no || `商户 #${row.merchant_id}`}
                        </div>
                        <div className="text-[11px] font-mono text-slate-400">账户 #{row.account_id}</div>
                      </td>
                      <td className="py-3 px-3.5 text-right font-mono text-slate-800">
                        {formatMoneyCell(row.origin_amount)} {row.origin_currency}
                      </td>
                      <td className="py-3 px-3.5 text-right font-mono">
                        <div className="font-semibold text-emerald-700">
                          +{formatMoneyCell(row.credit_amount)} {row.target_currency}
                        </div>
                        <div className="text-[11px] text-slate-400">汇率 {row.fx_rate}</div>
                      </td>
                      <td className="py-3 px-3.5 font-mono text-[11px] max-w-[200px]">
                        <div className="truncate text-slate-600" title={row.merchant_voucher}>
                          商户: {row.merchant_voucher || '-'}
                        </div>
                        <div className="truncate text-slate-500" title={row.platform_voucher}>
                          平台: {row.platform_voucher || '-'}
                        </div>
                      </td>
                      <td className="py-3 px-3.5">
                        <Badge tone={st?.tone ?? 'slate'} dot>
                          {st?.label ?? `状态${row.status}`}
                        </Badge>
                      </td>
                      <td className="py-3 px-3.5 max-w-[180px]">
                        {row.reject_reason ? (
                          <span className="text-rose-600">{row.reject_reason}</span>
                        ) : (
                          <span className="text-slate-500">{row.remark || '-'}</span>
                        )}
                      </td>
                      <td className="py-3 px-3.5 text-right whitespace-nowrap">
                        {row.status === 1 && canApprove ? (
                          <Button type="button" size="sm" onClick={() => openReview(row)}>
                            <CheckCircle2 className="h-3.5 w-3.5" />
                            审核处理
                          </Button>
                        ) : (
                          <span className="text-slate-400">-</span>
                        )}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        <PaginationBar
          total={total}
          page={page}
          pageSize={pageSize}
          loading={loading}
          unit="笔内充单"
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      </Card>

      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="录入商户内充单"
        subtitle="支持跨币种 USDT→法币 换汇折算或同币种线下充资，提交后需财务审核并核验双凭证方可入账"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)} disabled={creating}>
              取消
            </Button>
            <Button type="submit" form="create-deposit-form" disabled={creating}>
              {creating ? '提交中...' : '创建内充单'}
            </Button>
          </>
        }
      >
        <form id="create-deposit-form" onSubmit={(e) => void handleCreate(e)} className="space-y-3.5">
          {createErr && <Alert tone="red">{createErr}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label>选择商户</Label>
              <Select
                value={merchants.some((m) => String(m.id) === cMerchantId) ? cMerchantId : ''}
                onChange={(e) => {
                  if (e.target.value) setCMerchantId(e.target.value);
                }}
              >
                <option value="">-- 选择或手填商户 ID --</option>
                {merchants.map((m) => (
                  <option key={m.id} value={String(m.id)}>
                    #{m.id} · {m.merchant_no} ({m.merchant_name})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label required>商户 ID</Label>
              <Input
                type="number"
                min={1}
                value={cMerchantId}
                onChange={(e) => setCMerchantId(e.target.value)}
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
            <div>
              <Label required>付款原币种</Label>
              <Input
                value={cOriginCurrency}
                onChange={(e) => setCOriginCurrency(e.target.value)}
                placeholder="USDT"
              />
            </div>
            <div>
              <Label required>原币种金额</Label>
              <Input
                value={cOriginAmount}
                onChange={(e) => setCOriginAmount(e.target.value)}
                placeholder="1000.00"
              />
            </div>
            <div>
              <Label required>入账目标币种</Label>
              <Select
                value={cTargetCurrency}
                onChange={(e) => setCTargetCurrency(e.target.value)}
              >
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label required>折算汇率</Label>
              <Input
                value={cFxRate}
                onChange={(e) => setCFxRate(e.target.value)}
                placeholder="1"
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label>商户付款凭证 / TxHash</Label>
              <Input
                value={cMerchantVoucher}
                onChange={(e) => setCMerchantVoucher(e.target.value)}
                placeholder="https://... 或交易流水"
              />
            </div>
            <div>
              <Label>外部防重幂等号 (ext_request_id)</Label>
              <Input value={cExtReqId} onChange={(e) => setCExtReqId(e.target.value)} />
            </div>
          </div>

          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              value={cRemark}
              onChange={(e) => setCRemark(e.target.value)}
              placeholder="充资来源、沟通记录..."
            />
          </div>
        </form>
      </Modal>

      <Modal
        open={reviewOrder !== null}
        onClose={() => setReviewOrder(null)}
        title="审核商户内充单"
        subtitle={
          reviewOrder
            ? `${reviewOrder.deposit_no} · ${formatMoneyCell(reviewOrder.origin_amount)} ${reviewOrder.origin_currency} → 入账 ${formatMoneyCell(reviewOrder.credit_amount)} ${reviewOrder.target_currency}`
            : undefined
        }
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setReviewOrder(null)} disabled={reviewing}>
              关闭
            </Button>
            <Button
              type="submit"
              form="review-deposit-form"
              variant={rAction === 2 ? 'danger' : 'primary'}
              disabled={reviewing}
            >
              {reviewing
                ? '处理中...'
                : rAction === 1
                  ? '确认收款并入账'
                  : rAction === 2
                    ? '驳回内充单'
                    : '取消内充单'}
            </Button>
          </>
        }
      >
        <form id="review-deposit-form" onSubmit={(e) => void handleReview(e)} className="space-y-3.5">
          {reviewErr && <Alert tone="red">{reviewErr}</Alert>}
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              size="sm"
              variant={rAction === 1 ? 'primary' : 'secondary'}
              onClick={() => setRAction(1)}
            >
              1 - 核验通过并入账
            </Button>
            <Button
              type="button"
              size="sm"
              variant={rAction === 2 ? 'danger' : 'secondary'}
              onClick={() => setRAction(2)}
            >
              2 - 驳回
            </Button>
            <Button
              type="button"
              size="sm"
              variant={rAction === 3 ? 'primary' : 'secondary'}
              onClick={() => setRAction(3)}
            >
              3 - 取消
            </Button>
          </div>

          {rAction === 1 && (
            <div>
              <Label>平台收款核验凭证</Label>
              <Input
                value={rPlatformVoucher}
                onChange={(e) => setRPlatformVoucher(e.target.value)}
                placeholder="平台实收凭证链接 / 银行回单号"
              />
            </div>
          )}

          {rAction === 2 && (
            <div>
              <Label required>驳回原因</Label>
              <Textarea
                rows={2}
                value={rRejectReason}
                onChange={(e) => setRRejectReason(e.target.value)}
                placeholder="例如：未查询到该笔链上到账记录"
              />
            </div>
          )}

          <div>
            <Label>审核备注</Label>
            <Input
              value={rRemark}
              onChange={(e) => setRRemark(e.target.value)}
              placeholder="选填..."
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
