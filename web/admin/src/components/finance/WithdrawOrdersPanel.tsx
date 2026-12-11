import { useCallback, useEffect, useMemo, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  CheckCircle2,
  Plus,
  RefreshCw,
  RotateCcw,
  Send,
} from 'lucide-react';
import {
  adminApi,
  type AdminProfile,
  type MerchantInfo,
  type WithdrawOrderInfo,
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
  PercentInput,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { isValidPercentInput, percentInputToDecimal } from '@/lib/percent';
import {
  FINANCE_PERMS,
  WITHDRAW_STATUS_META,
  formatMoneyCell,
  hasAdminPermission,
} from './constants';

export function WithdrawOrdersPanel({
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
  const canApprove = hasAdminPermission(profile, FINANCE_PERMS.WITHDRAW_APPROVE);

  const [merchantIdInput, setMerchantIdInput] = useState(
    initialMerchantId ? String(initialMerchantId) : '',
  );
  const [currency, setCurrency] = useState('');
  const [status, setStatus] = useState(0);
  const [withdrawNo, setWithdrawNo] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [items, setItems] = useState<WithdrawOrderInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  // 发起提现
  const [createOpen, setCreateOpen] = useState(false);
  const [cMerchantId, setCMerchantId] = useState(
    initialMerchantId ? String(initialMerchantId) : '',
  );
  const [cCurrency, setCCurrency] = useState(currencies[0] || 'BRL');
  const [cApplyAmount, setCApplyAmount] = useState('');
  const [cPayoutCurrency, setCPayoutCurrency] = useState('USDT');
  const [cBaseFxRate, setCBaseFxRate] = useState('');
  const [cFxMarkupRate, setCFxMarkupRate] = useState('');
  const [cFxRate, setCFxRate] = useState('');
  const [cFeeAmount, setCFeeAmount] = useState('');
  const [cWalletAddr, setCWalletAddr] = useState('');
  const [cWalletNet, setCWalletNet] = useState('TRC20');
  const [cFirstTest, setCFirstTest] = useState(false);
  const [cRemark, setCRemark] = useState('');
  const [creating, setCreating] = useState(false);
  const [createErr, setCreateErr] = useState('');

  // 一审弹窗
  const [reviewOrder, setReviewOrder] = useState<WithdrawOrderInfo | null>(null);
  const [rApproved, setRApproved] = useState(true);
  const [rFxRate, setRFxRate] = useState('');
  const [rFeeAmount, setRFeeAmount] = useState('');
  const [rRejectReason, setRRejectReason] = useState('');
  const [rRemark, setRRemark] = useState('');
  const [reviewing, setReviewing] = useState(false);
  const [reviewErr, setReviewErr] = useState('');

  // 打款核销弹窗
  const [completeOrder, setCompleteOrder] = useState<WithdrawOrderInfo | null>(null);
  const [pTxHash, setPTxHash] = useState('');
  const [pVoucher, setPVoucher] = useState('');
  const [pRemark, setPRemark] = useState('');
  const [completing, setCompleting] = useState(false);
  const [completeErr, setCompleteErr] = useState('');

  const merchantMap = useMemo(() => {
    const m = new Map<number, MerchantInfo>();
    for (const item of merchants) m.set(item.id, item);
    return m;
  }, [merchants]);

  const loadWithdraws = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listFinanceWithdraws({
        page,
        page_size: pageSize,
        merchant_id: Number(merchantIdInput) || undefined,
        currency: currency || undefined,
        status: status || undefined,
        withdraw_no: withdrawNo.trim() || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载提现单列表失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, merchantIdInput, currency, status, withdrawNo]);

  useEffect(() => {
    void loadWithdraws();
  }, [loadWithdraws]);

  const openCreateModal = () => {
    setCMerchantId(merchantIdInput || (merchants[0]?.id ? String(merchants[0].id) : ''));
    setCCurrency(currency || currencies[0] || 'BRL');
    setCApplyAmount('');
    setCPayoutCurrency('USDT');
    setCBaseFxRate('');
    setCFxMarkupRate('');
    setCFxRate('');
    setCFeeAmount('');
    setCWalletAddr('');
    setCWalletNet('TRC20');
    setCFirstTest(false);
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
    if (!cApplyAmount.trim() || !cWalletAddr.trim()) {
      setCreateErr('请填写申请金额与收款钱包地址');
      return;
    }
    if (!isValidPercentInput(cFxMarkupRate)) {
      setCreateErr('换汇加点率须为非负数字（如 0.5 表示 0.5%）');
      return;
    }
    setCreating(true);
    setCreateErr('');
    try {
      const m = merchantMap.get(mid);
      await adminApi.createFinanceWithdraw({
        merchant_id: mid,
        merchant_no: m?.merchant_no,
        currency: cCurrency.trim().toUpperCase(),
        apply_amount: cApplyAmount.trim(),
        payout_currency: cPayoutCurrency.trim().toUpperCase() || undefined,
        base_fx_rate: cBaseFxRate.trim() || undefined,
        fx_markup_rate: cFxMarkupRate.trim() ? percentInputToDecimal(cFxMarkupRate) : undefined,
        fx_rate: cFxRate.trim() || undefined,
        fee_amount: cFeeAmount.trim() || undefined,
        wallet_address: cWalletAddr.trim(),
        wallet_network: cWalletNet.trim() || undefined,
        is_first_test: cFirstTest,
        source_channel: 2,
        remark: cRemark.trim() || undefined,
      });
      setCreateOpen(false);
      setPage(1);
      await loadWithdraws();
    } catch (err) {
      setCreateErr(err instanceof Error ? err.message : '创建提现单失败');
    } finally {
      setCreating(false);
    }
  };

  const openReviewModal = (row: WithdrawOrderInfo) => {
    setReviewOrder(row);
    setRApproved(true);
    setRFxRate(row.fx_rate || '');
    setRFeeAmount(row.fee_amount || '');
    setRRejectReason('');
    setRRemark('');
    setReviewErr('');
  };

  const handleReview = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!reviewOrder) return;
    if (!rApproved && !rRejectReason.trim()) {
      setReviewErr('驳回提现时必须填写拒绝原因');
      return;
    }
    setReviewing(true);
    setReviewErr('');
    try {
      await adminApi.reviewFinanceWithdraw(reviewOrder.withdraw_no, {
        approved: rApproved,
        fx_rate: rApproved && rFxRate.trim() ? rFxRate.trim() : undefined,
        fee_amount: rApproved && rFeeAmount.trim() ? rFeeAmount.trim() : undefined,
        reject_reason: !rApproved ? rRejectReason.trim() : undefined,
        remark: rRemark.trim() || undefined,
      });
      setReviewOrder(null);
      await loadWithdraws();
    } catch (err) {
      setReviewErr(err instanceof Error ? err.message : '审核提现单失败');
    } finally {
      setReviewing(false);
    }
  };

  const openCompleteModal = (row: WithdrawOrderInfo) => {
    setCompleteOrder(row);
    setPTxHash('');
    setPVoucher('');
    setPRemark('');
    setCompleteErr('');
  };

  const handleComplete = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!completeOrder) return;
    if (!pTxHash.trim() && !pVoucher.trim()) {
      setCompleteErr('链上交易哈希 (tx_hash) 与打款凭证至少填写一项');
      return;
    }
    setCompleting(true);
    setCompleteErr('');
    try {
      await adminApi.completeFinanceWithdraw(completeOrder.withdraw_no, {
        tx_hash: pTxHash.trim() || undefined,
        transfer_voucher: pVoucher.trim() || undefined,
        remark: pRemark.trim() || undefined,
      });
      setCompleteOrder(null);
      await loadWithdraws();
    } catch (err) {
      setCompleteErr(err instanceof Error ? err.message : '提现打款核销失败');
    } finally {
      setCompleting(false);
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
            value={currency}
            onChange={(e) => {
              setCurrency(e.target.value);
              setPage(1);
            }}
          >
            <option value="">全部币种</option>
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
            <option value={1}>1 - 待审核</option>
            <option value={2}>2 - 审核通过待打款</option>
            <option value={3}>3 - 已完成</option>
            <option value={4}>4 - 已拒绝</option>
            <option value={5}>5 - 已取消</option>
          </Select>
          <Input
            value={withdrawNo}
            onChange={(e) => {
              setWithdrawNo(e.target.value);
              setPage(1);
            }}
            placeholder="提现单号"
          />
          <div className="flex items-center justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setMerchantIdInput('');
                setCurrency('');
                setStatus(0);
                setWithdrawNo('');
                setPage(1);
              }}
            >
              <RotateCcw className="h-3.5 w-3.5" />
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => void loadWithdraws()}
              disabled={loading}
            >
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
            </Button>
            {canApprove && (
              <Button type="button" size="sm" onClick={openCreateModal}>
                <Plus className="h-3.5 w-3.5" />
                代发起提现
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
                <th className="py-3 px-3.5 font-medium">提现单号 / 时间</th>
                <th className="py-3 px-3.5 font-medium">商户 / 币种</th>
                <th className="py-3 px-3.5 font-medium text-right">申请金额 / 手续费</th>
                <th className="py-3 px-3.5 font-medium text-right">汇价 / 实付金额</th>
                <th className="py-3 px-3.5 font-medium">收款钱包与网络</th>
                <th className="py-3 px-3.5 font-medium">状态</th>
                <th className="py-3 px-3.5 font-medium">核销 / 备注</th>
                <th className="py-3 px-3.5 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading && items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="py-12 text-center text-slate-500">
                    正在加载提现单...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="py-12 text-center text-slate-400">
                    暂无符合条件的提现记录
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const st = WITHDRAW_STATUS_META[row.status];
                  const merch = merchantMap.get(row.merchant_id);
                  return (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      <td className="py-3 px-3.5 font-mono">
                        <div className="font-semibold text-slate-900">{row.withdraw_no}</div>
                        <div className="text-[11px] text-slate-400">
                          {formatDateTime(row.created_at)}
                        </div>
                      </td>
                      <td className="py-3 px-3.5">
                        <div className="text-slate-800 font-medium">
                          {merch ? `${merch.merchant_no} (${merch.merchant_name})` : row.merchant_no || `商户 #${row.merchant_id}`}
                        </div>
                        <div className="mt-1 flex items-center gap-1">
                          <Badge tone="slate">{row.currency}</Badge>
                          {row.is_first_test && <Badge tone="indigo">首提测试</Badge>}
                        </div>
                      </td>
                      <td className="py-3 px-3.5 text-right font-mono">
                        <div className="font-semibold text-slate-900">
                          {formatMoneyCell(row.apply_amount)} {row.currency}
                        </div>
                        <div className="text-[11px] text-slate-400">
                          费 {formatMoneyCell(row.fee_amount)}
                        </div>
                      </td>
                      <td className="py-3 px-3.5 text-right font-mono">
                        <div className="font-semibold text-emerald-700">
                          {formatMoneyCell(row.payout_amount)} {row.payout_currency}
                        </div>
                        <div className="text-[11px] text-slate-400">
                          汇率 {row.fx_rate || '-'}
                        </div>
                      </td>
                      <td className="py-3 px-3.5 font-mono">
                        <div className="text-slate-700 max-w-[180px] truncate" title={row.wallet_address}>
                          {row.wallet_address}
                        </div>
                        <div className="text-[11px] text-slate-400">{row.wallet_network || '-'}</div>
                      </td>
                      <td className="py-3 px-3.5">
                        <Badge tone={st?.tone ?? 'slate'} dot>
                          {st?.label ?? `状态${row.status}`}
                        </Badge>
                      </td>
                      <td className="py-3 px-3.5 text-slate-600 max-w-[180px]">
                        {row.tx_hash && (
                          <div className="font-mono text-[11px] truncate" title={row.tx_hash}>
                            Hash: {row.tx_hash}
                          </div>
                        )}
                        {row.reject_reason && (
                          <div className="text-rose-600 truncate" title={row.reject_reason}>
                            拒绝: {row.reject_reason}
                          </div>
                        )}
                        {!row.tx_hash && !row.reject_reason && (
                          <span className="text-slate-400">{row.remark || '-'}</span>
                        )}
                      </td>
                      <td className="py-3 px-3.5 text-right whitespace-nowrap">
                        {row.status === 1 && canApprove && (
                          <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            onClick={() => openReviewModal(row)}
                          >
                            <CheckCircle2 className="h-3.5 w-3.5" />
                            审核
                          </Button>
                        )}
                        {row.status === 2 && canApprove && (
                          <Button type="button" size="sm" onClick={() => openCompleteModal(row)}>
                            <Send className="h-3.5 w-3.5" />
                            打款核销
                          </Button>
                        )}
                        {row.status !== 1 && row.status !== 2 && (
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
          unit="笔提现单"
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      </Card>

      {/* 创建提现弹窗 */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="发起商户提现申请"
        subtitle="提交后立即锁定商户可用余额并生成冻结记录，等待财务一审与打款核销"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)} disabled={creating}>
              取消
            </Button>
            <Button type="submit" form="create-withdraw-form" disabled={creating}>
              {creating ? '提交中...' : '确认提交'}
            </Button>
          </>
        }
      >
        <form id="create-withdraw-form" onSubmit={(e) => void handleCreate(e)} className="space-y-3.5">
          {createErr && <Alert tone="red">{createErr}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label>选择商户</Label>
              <Select
                value={merchants.some((m) => String(m.id) === cMerchantId) ? cMerchantId : ''}
                onChange={(e) => {
                  if (e.target.value) setCMerchantId(e.target.value);
                }}
              >
                <option value="">-- 选择或手填 ID --</option>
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
            <div>
              <Label required>账户币种</Label>
              <Select value={cCurrency} onChange={(e) => setCCurrency(e.target.value)}>
                {currencies.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label required>提现冻结金额</Label>
              <Input
                value={cApplyAmount}
                onChange={(e) => setCApplyAmount(e.target.value)}
                placeholder="例如：1000.00"
              />
            </div>
            <div>
              <Label>出款目标币种</Label>
              <Input
                value={cPayoutCurrency}
                onChange={(e) => setCPayoutCurrency(e.target.value)}
                placeholder="USDT"
              />
            </div>
            <div>
              <Label>手动指定手续费（选填，留空按策略计算）</Label>
              <Input
                value={cFeeAmount}
                onChange={(e) => setCFeeAmount(e.target.value)}
                placeholder="留空自动计算"
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label>基准汇率（选填）</Label>
              <Input
                value={cBaseFxRate}
                onChange={(e) => setCBaseFxRate(e.target.value)}
                placeholder="1"
              />
            </div>
            <div>
              <Label>换汇加点率（选填）</Label>
              <PercentInput
                value={cFxMarkupRate}
                onChange={(e) => setCFxMarkupRate(e.target.value)}
                placeholder="留空取策略，如 0.5"
              />
            </div>
            <div>
              <Label>最终结算汇率（选填，覆盖加点）</Label>
              <Input
                value={cFxRate}
                onChange={(e) => setCFxRate(e.target.value)}
                placeholder="例如：0.1800"
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div className="sm:col-span-2">
              <Label required>收款地址 / 账号</Label>
              <Input
                value={cWalletAddr}
                onChange={(e) => setCWalletAddr(e.target.value)}
                placeholder="TRC20 钱包地址或银行收款账号"
              />
            </div>
            <div>
              <Label>出款网络</Label>
              <Input
                value={cWalletNet}
                onChange={(e) => setCWalletNet(e.target.value)}
                placeholder="TRC20 / ERC20"
              />
            </div>
          </div>

          <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
            <input
              type="checkbox"
              checked={cFirstTest}
              onChange={(e) => setCFirstTest(e.target.checked)}
              className="rounded border-slate-300"
            />
            标记为首笔小额试提测试单
          </label>

          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              value={cRemark}
              onChange={(e) => setCRemark(e.target.value)}
              placeholder="后台代发起说明..."
            />
          </div>
        </form>
      </Modal>

      {/* 审核弹窗 */}
      <Modal
        open={reviewOrder !== null}
        onClose={() => setReviewOrder(null)}
        title="提现申请一审"
        subtitle={
          reviewOrder
            ? `${reviewOrder.withdraw_no} · 申请 ${formatMoneyCell(reviewOrder.apply_amount)} ${reviewOrder.currency} → ${reviewOrder.payout_currency}`
            : undefined
        }
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setReviewOrder(null)} disabled={reviewing}>
              取消
            </Button>
            <Button
              type="submit"
              form="review-withdraw-form"
              variant={rApproved ? 'primary' : 'danger'}
              disabled={reviewing}
            >
              {reviewing ? '处理中...' : rApproved ? '通过审核（待打款）' : '拒绝并全额解冻'}
            </Button>
          </>
        }
      >
        <form id="review-withdraw-form" onSubmit={(e) => void handleReview(e)} className="space-y-3.5">
          {reviewErr && <Alert tone="red">{reviewErr}</Alert>}
          <div className="flex gap-2">
            <Button
              type="button"
              size="sm"
              variant={rApproved ? 'primary' : 'secondary'}
              onClick={() => setRApproved(true)}
            >
              审核通过（进入待打款）
            </Button>
            <Button
              type="button"
              size="sm"
              variant={!rApproved ? 'danger' : 'secondary'}
              onClick={() => setRApproved(false)}
            >
              驳回申请（退回可用余额）
            </Button>
          </div>

          {rApproved ? (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <Label>确认最终汇率（可覆盖）</Label>
                <Input
                  value={rFxRate}
                  onChange={(e) => setRFxRate(e.target.value)}
                  placeholder="保持原汇率请留空或保留"
                />
              </div>
              <div>
                <Label>确认手续费（可覆盖）</Label>
                <Input
                  value={rFeeAmount}
                  onChange={(e) => setRFeeAmount(e.target.value)}
                  placeholder="保持原手续费请留空或保留"
                />
              </div>
            </div>
          ) : (
            <div>
              <Label required>拒绝原因</Label>
              <Textarea
                rows={2}
                value={rRejectReason}
                onChange={(e) => setRRejectReason(e.target.value)}
                placeholder="填写拒绝提现原因..."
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

      {/* 打款核销弹窗 */}
      <Modal
        open={completeOrder !== null}
        onClose={() => setCompleteOrder(null)}
        title="提现打款确认与账务核销"
        subtitle={
          completeOrder
            ? `${completeOrder.withdraw_no} · 实付 ${formatMoneyCell(completeOrder.payout_amount)} ${completeOrder.payout_currency}`
            : undefined
        }
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCompleteOrder(null)} disabled={completing}>
              取消
            </Button>
            <Button type="submit" form="complete-withdraw-form" disabled={completing}>
              {completing ? '核销中...' : '确认已打款并完成扣账'}
            </Button>
          </>
        }
      >
        <form id="complete-withdraw-form" onSubmit={(e) => void handleComplete(e)} className="space-y-3.5">
          {completeErr && <Alert tone="red">{completeErr}</Alert>}
          <Alert tone="cyan">
            核销提交后将把冻结资金正式扣减并归集至平台出款/手续费科目，同时完成冻结记录核销。
          </Alert>
          <div>
            <Label>链上交易哈希 (tx_hash)</Label>
            <Input
              value={pTxHash}
              onChange={(e) => setPTxHash(e.target.value)}
              placeholder="填写链上 TxID 或银行流水号"
            />
          </div>
          <div>
            <Label>打款凭证链接 / 文件路径</Label>
            <Input
              value={pVoucher}
              onChange={(e) => setPVoucher(e.target.value)}
              placeholder="https://... 或凭证编号"
            />
          </div>
          <div>
            <Label>核销备注</Label>
            <Textarea
              rows={2}
              value={pRemark}
              onChange={(e) => setPRemark(e.target.value)}
              placeholder="选填..."
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
