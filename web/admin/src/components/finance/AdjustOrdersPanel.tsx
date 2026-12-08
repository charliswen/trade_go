import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  AlertTriangle,
  CheckCircle2,
  Plus,
  RefreshCw,
  RotateCcw,
  Undo2,
  XCircle,
} from 'lucide-react';
import {
  adminApi,
  type AdjustOrderInfo,
  type AdminProfile,
  type FinanceAccountInfo,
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
  ADJUST_STATUS_META,
  ADJUST_TYPE_META,
  FINANCE_PERMS,
  OWNER_TYPE_META,
  POOL_TYPE_META,
  formatMoneyCell,
  generateIdempotencyKey,
  hasAdminPermission,
} from './constants';

export function AdjustOrdersPanel({
  profile,
  currencies,
  initialOwnerId,
}: {
  profile: AdminProfile | null;
  currencies: string[];
  initialOwnerId?: number;
}) {
  const canCreate = hasAdminPermission(profile, FINANCE_PERMS.ADJUST_CREATE);
  const canApprove = hasAdminPermission(profile, FINANCE_PERMS.ADJUST_APPROVE);

  const [accountIdInput, setAccountIdInput] = useState('');
  const [ownerIdInput, setOwnerIdInput] = useState(
    initialOwnerId ? String(initialOwnerId) : '',
  );
  const [currency, setCurrency] = useState('');
  const [status, setStatus] = useState(0);
  const [adjustNo, setAdjustNo] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [items, setItems] = useState<AdjustOrderInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [accounts, setAccounts] = useState<FinanceAccountInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  // 发起人工调账弹窗
  const [createOpen, setCreateOpen] = useState(false);
  const [cAccountId, setCAccountId] = useState('');
  const [cPoolType, setCPoolType] = useState(1);
  const [cDirection, setCDirection] = useState(1);
  const [cAdjustType, setCAdjustType] = useState(2);
  const [cAmount, setCAmount] = useState('');
  const [cReason, setCReason] = useState('');
  const [cAttachments, setCAttachments] = useState('');
  const [cExtReqId, setCExtReqId] = useState('');
  const [creating, setCreating] = useState(false);
  const [createErr, setCreateErr] = useState('');

  // 复核弹窗（通过 / 驳回）
  const [reviewTarget, setReviewTarget] = useState<{
    order: AdjustOrderInfo;
    action: 1 | 2;
  } | null>(null);
  const [rRejectReason, setRRejectReason] = useState('');
  const [reviewing, setReviewing] = useState(false);
  const [reviewErr, setReviewErr] = useState('');

  useEffect(() => {
    adminApi
      .listFinanceAccounts({
        page: 1,
        page_size: 100,
        owner_id: initialOwnerId || undefined,
      })
      .then((res) => setAccounts(res.items ?? []))
      .catch(() => {});
  }, [initialOwnerId]);

  const loadAdjusts = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listFinanceAdjusts({
        page,
        page_size: pageSize,
        account_id: Number(accountIdInput) || undefined,
        owner_id: Number(ownerIdInput) || undefined,
        currency: currency || undefined,
        status: status || undefined,
        adjust_no: adjustNo.trim() || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载人工调账单失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, accountIdInput, ownerIdInput, currency, status, adjustNo]);

  useEffect(() => {
    void loadAdjusts();
  }, [loadAdjusts]);

  const openCreateModal = () => {
    setCAccountId(accountIdInput || (accounts[0]?.id ? String(accounts[0].id) : ''));
    setCPoolType(1);
    setCDirection(1);
    setCAdjustType(2);
    setCAmount('');
    setCReason('');
    setCAttachments('');
    setCExtReqId(generateIdempotencyKey('ADJ'));
    setCreateErr('');
    setCreateOpen(true);
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    const accId = Number(cAccountId.trim());
    if (!Number.isInteger(accId) || accId <= 0) {
      setCreateErr('请选择或输入有效的托管账户 ID');
      return;
    }
    if (!cAmount.trim() || !cReason.trim()) {
      setCreateErr('请填写调账金额与调账事由');
      return;
    }
    setCreating(true);
    setCreateErr('');
    try {
      await adminApi.createFinanceAdjust({
        account_id: accId,
        pool_type: cPoolType,
        direction: cDirection,
        adjust_type: cAdjustType,
        amount: cAmount.trim(),
        reason: cReason.trim(),
        attachments: cAttachments.trim() || undefined,
        source_channel: 1,
        ext_request_id: cExtReqId.trim() || undefined,
      });
      setCreateOpen(false);
      setPage(1);
      await loadAdjusts();
    } catch (err) {
      setCreateErr(err instanceof Error ? err.message : '发起人工调账失败');
    } finally {
      setCreating(false);
    }
  };

  const handleReviewSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!reviewTarget) return;
    if (reviewTarget.action === 2 && !rRejectReason.trim()) {
      setReviewErr('驳回人工调账时必须填写驳回原因');
      return;
    }
    setReviewing(true);
    setReviewErr('');
    try {
      await adminApi.reviewFinanceAdjust(reviewTarget.order.adjust_no, {
        action: reviewTarget.action,
        reject_reason: reviewTarget.action === 2 ? rRejectReason.trim() : undefined,
      });
      setReviewTarget(null);
      await loadAdjusts();
    } catch (err) {
      setReviewErr(err instanceof Error ? err.message : '复核调账单失败');
    } finally {
      setReviewing(false);
    }
  };

  const handleWithdrawPending = async (row: AdjustOrderInfo) => {
    setError('');
    try {
      await adminApi.reviewFinanceAdjust(row.adjust_no, { action: 3 });
      await loadAdjusts();
    } catch (err) {
      setError(err instanceof Error ? err.message : '撤回调账申请失败');
    }
  };

  return (
    <div className="space-y-4">
      <Alert tone="amber" className="flex items-start gap-2.5 text-xs">
        <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" />
        <div>
          <strong>Maker-Checker 双人不同账号铁律：</strong>
          任意人工调账单的「通过入账」与「驳回」均强校验 <code>reviewer_id != applicant_id</code>
          （当前登录账号 ID：<strong>#{profile?.account_id ?? '-'}</strong>）。本人发起的待审单仅允许本人「撤回」，必须由另一位持有{' '}
          <code>acquiring.finance.adjust_approve</code> 权限的复核账号完成审批。
        </div>
      </Alert>

      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3">
          <Input
            type="number"
            min={1}
            value={accountIdInput}
            onChange={(e) => {
              setAccountIdInput(e.target.value);
              setPage(1);
            }}
            placeholder="托管账户 ID"
          />
          <Input
            type="number"
            min={1}
            value={ownerIdInput}
            onChange={(e) => {
              setOwnerIdInput(e.target.value);
              setPage(1);
            }}
            placeholder="主体 / 商户 ID"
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
            <option value={1}>1 - 待复核</option>
            <option value={2}>2 - 已通过并入账</option>
            <option value={3}>3 - 已驳回</option>
            <option value={4}>4 - 已撤回</option>
          </Select>
          <Input
            value={adjustNo}
            onChange={(e) => {
              setAdjustNo(e.target.value);
              setPage(1);
            }}
            placeholder="调账单号"
          />
          <div className="flex items-center justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setAccountIdInput('');
                setOwnerIdInput('');
                setCurrency('');
                setStatus(0);
                setAdjustNo('');
                setPage(1);
              }}
            >
              <RotateCcw className="h-3.5 w-3.5" />
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => void loadAdjusts()}
              disabled={loading}
            >
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
            </Button>
            {canCreate && (
              <Button type="button" size="sm" onClick={openCreateModal}>
                <Plus className="h-3.5 w-3.5" />
                发起调账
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
                <th className="py-3 px-3.5 font-medium">调账单号 / 时间</th>
                <th className="py-3 px-3.5 font-medium">账户 / 主体 / 币种</th>
                <th className="py-3 px-3.5 font-medium">资金池 / 业务类型</th>
                <th className="py-3 px-3.5 font-medium text-right">方向与金额</th>
                <th className="py-3 px-3.5 font-medium">发起人 / 复核人</th>
                <th className="py-3 px-3.5 font-medium">状态</th>
                <th className="py-3 px-3.5 font-medium">事由 / 驳回原因</th>
                <th className="py-3 px-3.5 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading && items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="py-12 text-center text-slate-500">
                    正在加载人工调账单...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={8} className="py-12 text-center text-slate-400">
                    暂无人工调账记录
                  </td>
                </tr>
              ) : (
                items.map((row) => {
                  const st = ADJUST_STATUS_META[row.status];
                  const ot = OWNER_TYPE_META[row.owner_type];
                  const pt = POOL_TYPE_META[row.pool_type];
                  const isCredit = row.direction === 1;
                  const isSelf = Boolean(profile && profile.account_id === row.applicant_id);
                  return (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      <td className="py-3 px-3.5 font-mono">
                        <div className="font-semibold text-slate-900">{row.adjust_no}</div>
                        <div className="text-[11px] text-slate-400">
                          {formatDateTime(row.created_at)}
                        </div>
                      </td>
                      <td className="py-3 px-3.5">
                        <span className="font-mono text-slate-800 mr-1.5">#{row.account_id}</span>
                        <Badge tone={ot?.tone ?? 'slate'} className="mr-1">
                          {ot?.label ?? '主体'} {row.owner_id}
                        </Badge>
                        <Badge tone="slate">{row.currency}</Badge>
                      </td>
                      <td className="py-3 px-3.5">
                        <Badge tone={pt?.tone ?? 'slate'} className="mr-1.5">
                          {pt?.label ?? `池${row.pool_type}`}
                        </Badge>
                        <span className="text-slate-600">
                          {ADJUST_TYPE_META[row.adjust_type] ?? `类型${row.adjust_type}`}
                        </span>
                      </td>
                      <td className="py-3 px-3.5 text-right font-mono font-semibold">
                        <span className={isCredit ? 'text-emerald-700' : 'text-rose-700'}>
                          {isCredit ? '+' : '-'}
                          {formatMoneyCell(row.amount)} {row.currency}
                        </span>
                      </td>
                      <td className="py-3 px-3.5 font-mono text-slate-600">
                        <div>
                          发起 #{row.applicant_id}
                          {isSelf && (
                            <Badge tone="amber" className="ml-1.5">
                              本人发起
                            </Badge>
                          )}
                        </div>
                        <div className="text-[11px] text-slate-400">
                          复核 {row.reviewer_id > 0 ? `#${row.reviewer_id}` : '待复核'}
                        </div>
                      </td>
                      <td className="py-3 px-3.5">
                        <Badge tone={st?.tone ?? 'slate'} dot>
                          {st?.label ?? `状态${row.status}`}
                        </Badge>
                      </td>
                      <td className="py-3 px-3.5 max-w-[180px]">
                        <div className="text-slate-700 truncate" title={row.reason}>
                          {row.reason}
                        </div>
                        {row.reject_reason && (
                          <div className="text-rose-600 truncate" title={row.reject_reason}>
                            驳回: {row.reject_reason}
                          </div>
                        )}
                      </td>
                      <td className="py-3 px-3.5 text-right whitespace-nowrap">
                        {row.status === 1 ? (
                          <div className="inline-flex items-center gap-1.5">
                            {isSelf ? (
                              <>
                                <span
                                  className="text-[11px] text-amber-700 bg-amber-50 border border-amber-200 rounded px-2 py-1"
                                  title="Maker-Checker 禁止自申自批"
                                >
                                  不可自审
                                </span>
                                {canCreate && (
                                  <Button
                                    type="button"
                                    size="sm"
                                    variant="secondary"
                                    onClick={() => void handleWithdrawPending(row)}
                                  >
                                    <Undo2 className="h-3.5 w-3.5" />
                                    撤回
                                  </Button>
                                )}
                              </>
                            ) : canApprove ? (
                              <>
                                <Button
                                  type="button"
                                  size="sm"
                                  onClick={() => {
                                    setRRejectReason('');
                                    setReviewErr('');
                                    setReviewTarget({ order: row, action: 1 });
                                  }}
                                >
                                  <CheckCircle2 className="h-3.5 w-3.5" />
                                  通过入账
                                </Button>
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="danger"
                                  onClick={() => {
                                    setRRejectReason('');
                                    setReviewErr('');
                                    setReviewTarget({ order: row, action: 2 });
                                  }}
                                >
                                  <XCircle className="h-3.5 w-3.5" />
                                  驳回
                                </Button>
                              </>
                            ) : (
                              <span className="text-slate-400">待复核权限</span>
                            )}
                          </div>
                        ) : (
                          <span className="text-slate-400 font-mono text-[11px]">
                            {row.journal_no || '-'}
                          </span>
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
          unit="条调账单"
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      </Card>

      {/* 发起人工调账 */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="发起人工调账申请"
        subtitle="提交后进入待复核状态，需另一位管理员账号审批后才会实际生成账务分录"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setCreateOpen(false)} disabled={creating}>
              取消
            </Button>
            <Button type="submit" form="create-adjust-form" disabled={creating}>
              {creating ? '提交中...' : '提交复核队列'}
            </Button>
          </>
        }
      >
        <form id="create-adjust-form" onSubmit={(e) => void handleCreate(e)} className="space-y-3.5">
          {createErr && <Alert tone="red">{createErr}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label>快捷选择托管账户</Label>
              <Select
                value={accounts.some((a) => String(a.id) === cAccountId) ? cAccountId : ''}
                onChange={(e) => {
                  if (e.target.value) setCAccountId(e.target.value);
                }}
              >
                <option value="">-- 选择账户或手填 ID --</option>
                {accounts.map((a) => (
                  <option key={a.id} value={String(a.id)}>
                    #{a.id} · {a.account_no} ({a.currency} · 可用 {formatMoneyCell(a.available_balance)})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label required>托管账户 ID (account_id)</Label>
              <Input
                type="number"
                min={1}
                value={cAccountId}
                onChange={(e) => setCAccountId(e.target.value)}
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
            <div>
              <Label required>目标资金池</Label>
              <Select value={cPoolType} onChange={(e) => setCPoolType(Number(e.target.value))}>
                <option value={1}>1 - 可用余额</option>
                <option value={2}>2 - 待结算</option>
                <option value={3}>3 - 业务冻结</option>
                <option value={4}>4 - 滚动保证金</option>
                <option value={5}>5 - 定额保证金</option>
                <option value={6}>6 - 已预支</option>
              </Select>
            </div>
            <div>
              <Label required>调账方向</Label>
              <Select value={cDirection} onChange={(e) => setCDirection(Number(e.target.value))}>
                <option value={1}>1 - 调增 (+)</option>
                <option value={2}>2 - 调减 (-)</option>
              </Select>
            </div>
            <div>
              <Label required>调账业务类型</Label>
              <Select value={cAdjustType} onChange={(e) => setCAdjustType(Number(e.target.value))}>
                <option value={1}>1 - 线下充值</option>
                <option value={2}>2 - 差错调账</option>
                <option value={3}>3 - 定额保划转/释放</option>
                <option value={4}>4 - 预支发放/核销</option>
                <option value={5}>5 - 费用补扣/退费</option>
              </Select>
            </div>
            <div>
              <Label required>调账金额</Label>
              <Input
                value={cAmount}
                onChange={(e) => setCAmount(e.target.value)}
                placeholder="100.00"
              />
            </div>
          </div>

          <div>
            <Label required>调账原因说明</Label>
            <Textarea
              rows={2}
              value={cReason}
              onChange={(e) => setCReason(e.target.value)}
              placeholder="请详细说明调账依据、关联交易号或人工差错核对结果"
            />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label>凭证附件链接（选填）</Label>
              <Input
                value={cAttachments}
                onChange={(e) => setCAttachments(e.target.value)}
                placeholder="https://... 或 JSON"
              />
            </div>
            <div>
              <Label>防重幂等号 (ext_request_id)</Label>
              <Input value={cExtReqId} onChange={(e) => setCExtReqId(e.target.value)} />
            </div>
          </div>
        </form>
      </Modal>

      {/* 复核确认弹窗 */}
      <Modal
        open={reviewTarget !== null}
        onClose={() => setReviewTarget(null)}
        title={reviewTarget?.action === 1 ? '复核通过并执行动账' : '驳回人工调账申请'}
        subtitle={
          reviewTarget
            ? `${reviewTarget.order.adjust_no} · 账户 #${reviewTarget.order.account_id} · ${
                reviewTarget.order.direction === 1 ? '+' : '-'
              }${formatMoneyCell(reviewTarget.order.amount)} ${reviewTarget.order.currency}`
            : undefined
        }
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setReviewTarget(null)} disabled={reviewing}>
              取消
            </Button>
            <Button
              type="submit"
              form="review-adjust-form"
              variant={reviewTarget?.action === 2 ? 'danger' : 'primary'}
              disabled={reviewing}
            >
              {reviewing
                ? '提交中...'
                : reviewTarget?.action === 1
                  ? '确认入账'
                  : '确认驳回'}
            </Button>
          </>
        }
      >
        <form id="review-adjust-form" onSubmit={(e) => void handleReviewSubmit(e)} className="space-y-3.5">
          {reviewErr && <Alert tone="red">{reviewErr}</Alert>}
          <div className="rounded-lg bg-slate-50 border border-slate-200 p-3 text-xs text-slate-700 space-y-1">
            <div>发起人：#{reviewTarget?.order.applicant_id}</div>
            <div>事由：{reviewTarget?.order.reason}</div>
          </div>
          {reviewTarget?.action === 2 && (
            <div>
              <Label required>驳回原因</Label>
              <Textarea
                rows={3}
                value={rRejectReason}
                onChange={(e) => setRRejectReason(e.target.value)}
                placeholder="请说明驳回该笔调账的原因..."
              />
            </div>
          )}
        </form>
      </Modal>
    </div>
  );
}
