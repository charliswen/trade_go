import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  ArrowRightLeft,
  FileSpreadsheet,
  Layers,
  Plus,
  RefreshCw,
  RotateCcw,
  ShieldAlert,
  SlidersHorizontal,
  Wallet,
} from 'lucide-react';
import {
  adminApi,
  type AdminProfile,
  type FinanceAccountInfo,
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
  PageHeader,
  PaginationBar,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { FALLBACK_CURRENCIES } from '@/components/merchants/constants';
import {
  ACCOUNT_STATUS_META,
  FINANCE_PERMS,
  OWNER_TYPE_META,
  formatMoneyCell,
  hasAdminPermission,
} from '@/components/finance/constants';
import { EnsureAccountModal } from '@/components/finance/EnsureAccountModal';
import { AccountPolicyDrawer } from '@/components/finance/AccountPolicyDrawer';
import { LedgerEntriesPanel } from '@/components/finance/LedgerEntriesPanel';
import { LedgerSubTablesPanel } from '@/components/finance/LedgerSubTablesPanel';

type WorkspaceTab = 'accounts' | 'entries' | 'subtables';

function parseTab(raw: string | null): WorkspaceTab {
  if (raw === 'entries' || raw === 'subtables') return raw;
  return 'accounts';
}

export function FinanceAccountsPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();

  const [activeTab, setActiveTab] = useState<WorkspaceTab>(() =>
    parseTab(searchParams.get('tab')),
  );
  const [profile, setProfile] = useState<AdminProfile | null>(null);
  const [currencies, setCurrencies] = useState<string[]>(FALLBACK_CURRENCIES);
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);

  // 账户筛选与分页
  const [ownerType, setOwnerType] = useState<number>(() => {
    const n = Number(searchParams.get('owner_type') || 0);
    return Number.isFinite(n) && n > 0 ? n : 0;
  });
  const [ownerIdInput, setOwnerIdInput] = useState<string>(() => {
    const raw = searchParams.get('owner_id') || '';
    return Number(raw) > 0 ? raw : '';
  });
  const [currency, setCurrency] = useState<string>(() => searchParams.get('currency') || '');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  // 子面板联动聚焦
  const [focusedAccountId, setFocusedAccountId] = useState<number>(() => {
    const n = Number(searchParams.get('account_id') || 0);
    return Number.isFinite(n) && n > 0 ? n : 0;
  });
  const [focusedOwnerId, setFocusedOwnerId] = useState<number>(() => {
    const n = Number(searchParams.get('owner_id') || 0);
    return Number.isFinite(n) && n > 0 ? n : 0;
  });

  // 账户列表
  const [accounts, setAccounts] = useState<FinanceAccountInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  // 开户 / 策略 / 状态管控交互
  const [ensureOpen, setEnsureOpen] = useState(false);
  const [policyAccount, setPolicyAccount] = useState<FinanceAccountInfo | null>(null);
  const [statusAccount, setStatusAccount] = useState<FinanceAccountInfo | null>(null);
  const [targetStatus, setTargetStatus] = useState<number>(1);
  const [statusRemark, setStatusRemark] = useState('');
  const [updatingStatus, setUpdatingStatus] = useState(false);
  const [statusError, setStatusError] = useState('');

  useEffect(() => {
    Promise.all([
      adminApi.getMe().catch(() => null),
      adminApi.listCurrencies({ status: 1 }).catch(() => ({ items: [] })),
      adminApi.listMerchants({ page: 1, page_size: 200 }).catch(() => ({ items: [] })),
    ]).then(([me, ccyRes, merchRes]) => {
      if (me) setProfile(me);
      const activeCodes = (ccyRes.items ?? []).map((c) => c.code).filter(Boolean);
      if (activeCodes.length > 0) setCurrencies(activeCodes);
      setMerchants(merchRes.items ?? []);
    });
  }, []);

  const merchantMap = useMemo(() => {
    const m = new Map<number, MerchantInfo>();
    for (const item of merchants) m.set(item.id, item);
    return m;
  }, [merchants]);

  const loadAccounts = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listFinanceAccounts({
        page,
        page_size: pageSize,
        owner_type: ownerType || undefined,
        owner_id: Number(ownerIdInput) || undefined,
        currency: currency || undefined,
      });
      setAccounts(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载托管账户列表失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, ownerType, ownerIdInput, currency]);

  useEffect(() => {
    void loadAccounts();
  }, [loadAccounts]);

  const canEditPolicy = hasAdminPermission(profile, FINANCE_PERMS.POLICY_EDIT);

  const openStatusModal = (acc: FinanceAccountInfo) => {
    setStatusAccount(acc);
    setTargetStatus(acc.status === 1 ? 2 : 1);
    setStatusRemark('');
    setStatusError('');
  };

  const handleConfirmStatus = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!statusAccount) return;
    if (targetStatus === statusAccount.status) {
      setStatusError('目标状态与当前状态一致');
      return;
    }
    setUpdatingStatus(true);
    setStatusError('');
    try {
      await adminApi.updateFinanceAccountStatus(statusAccount.id, {
        status: targetStatus,
        remark: statusRemark.trim() || undefined,
      });
      setStatusAccount(null);
      await loadAccounts();
    } catch (err) {
      setStatusError(err instanceof Error ? err.message : '更新账户状态失败');
    } finally {
      setUpdatingStatus(false);
    }
  };

  const jumpToEntries = (acc: FinanceAccountInfo) => {
    setFocusedAccountId(acc.id);
    setFocusedOwnerId(acc.owner_id);
    setActiveTab('entries');
  };

  const jumpToSubTables = (acc: FinanceAccountInfo) => {
    setFocusedAccountId(acc.id);
    setFocusedOwnerId(acc.owner_id);
    setActiveTab('subtables');
  };

  const renderOwnerLabel = (acc: FinanceAccountInfo) => {
    if (acc.owner_type === 3) return '平台自有账户';
    const m = merchantMap.get(acc.owner_id);
    if (m) return `${m.merchant_no} (${m.merchant_name})`;
    return `主体 #${acc.owner_id}`;
  };

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow={
          <Badge tone="indigo">
            <Wallet className="h-3 w-3" />
            trade_ledger · 账务与清结算域
          </Badge>
        }
        title="托管账户与资金台账"
        subtitle="实时查看商户/代理/介绍人/平台多币种六池余额、结算保证金策略、复式分录流水与五类专项台账"
        actions={
          <>
            <Button
              type="button"
              variant="secondary"
              onClick={() => navigate('/finance/operations')}
            >
              <ArrowRightLeft className="h-4 w-4" />
              提现 / 内充与调账
            </Button>
            {canEditPolicy && (
              <Button type="button" onClick={() => setEnsureOpen(true)}>
                <Plus className="h-4 w-4" />
                开立托管账户
              </Button>
            )}
          </>
        }
      />

      {/* 顶部工作区切换 */}
      <div className="flex flex-wrap gap-1.5 rounded-xl border border-slate-200 bg-white p-1.5 shadow-2xs">
        <button
          type="button"
          onClick={() => setActiveTab('accounts')}
          className={cn(
            'flex-1 min-w-[160px] inline-flex items-center justify-center gap-2 rounded-lg px-4 py-2 text-xs font-medium transition-all cursor-pointer',
            activeTab === 'accounts'
              ? 'bg-slate-900 text-white shadow-xs'
              : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
          )}
        >
          <Wallet className="h-3.5 w-3.5" />
          托管账户（六池余额）
        </button>
        <button
          type="button"
          onClick={() => setActiveTab('entries')}
          className={cn(
            'flex-1 min-w-[160px] inline-flex items-center justify-center gap-2 rounded-lg px-4 py-2 text-xs font-medium transition-all cursor-pointer',
            activeTab === 'entries'
              ? 'bg-slate-900 text-white shadow-xs'
              : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
          )}
        >
          <FileSpreadsheet className="h-3.5 w-3.5" />
          复式分录明细流水
        </button>
        <button
          type="button"
          onClick={() => setActiveTab('subtables')}
          className={cn(
            'flex-1 min-w-[160px] inline-flex items-center justify-center gap-2 rounded-lg px-4 py-2 text-xs font-medium transition-all cursor-pointer',
            activeTab === 'subtables'
              ? 'bg-slate-900 text-white shadow-xs'
              : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
          )}
        >
          <Layers className="h-3.5 w-3.5" />
          五类专项资金台账
        </button>
      </div>

      {activeTab === 'accounts' && (
        <div className="space-y-4">
          <Card className="p-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
              <Select
                value={ownerType}
                onChange={(e) => {
                  setOwnerType(Number(e.target.value));
                  setPage(1);
                }}
              >
                <option value={0}>全部主体类型</option>
                <option value={1}>1 - 商户</option>
                <option value={2}>2 - 代理</option>
                <option value={3}>3 - 平台</option>
                <option value={4}>4 - 介绍人</option>
              </Select>

              <Select
                value={ownerIdInput && merchants.some((m) => String(m.id) === ownerIdInput) ? ownerIdInput : ''}
                onChange={(e) => {
                  setOwnerIdInput(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">按商户/代理快捷筛选...</option>
                {merchants.map((m) => (
                  <option key={m.id} value={String(m.id)}>
                    #{m.id} · {m.merchant_no} ({m.merchant_name})
                  </option>
                ))}
              </Select>

              <Input
                type="number"
                min={1}
                value={ownerIdInput}
                onChange={(e) => {
                  setOwnerIdInput(e.target.value);
                  setPage(1);
                }}
                placeholder="主体 ID (owner_id)"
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

              <div className="flex items-center justify-end gap-2">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setOwnerType(0);
                    setOwnerIdInput('');
                    setCurrency('');
                    setPage(1);
                  }}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                  重置
                </Button>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => void loadAccounts()}
                  disabled={loading}
                >
                  <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
                  刷新
                </Button>
              </div>
            </div>
          </Card>

          {error && <Alert tone="red">{error}</Alert>}

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/90 text-slate-500">
                    <th className="py-3 px-3.5 font-medium">账户编号 / 主体</th>
                    <th className="py-3 px-3.5 font-medium">币种</th>
                    <th className="py-3 px-3.5 font-medium text-right">可用余额</th>
                    <th className="py-3 px-3.5 font-medium text-right">待结算</th>
                    <th className="py-3 px-3.5 font-medium text-right">业务冻结</th>
                    <th className="py-3 px-3.5 font-medium text-right">滚动保证金</th>
                    <th className="py-3 px-3.5 font-medium text-right">定额保证金</th>
                    <th className="py-3 px-3.5 font-medium text-right">已预支</th>
                    <th className="py-3 px-3.5 font-medium">状态</th>
                    <th className="py-3 px-3.5 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {loading && accounts.length === 0 ? (
                    <tr>
                      <td colSpan={10} className="py-16 text-center text-slate-500">
                        正在加载托管账户...
                      </td>
                    </tr>
                  ) : accounts.length === 0 ? (
                    <tr>
                      <td colSpan={10} className="py-16 text-center text-slate-400">
                        暂无托管账户；可通过右上角「开立托管账户」或首笔入账自动开户
                      </td>
                    </tr>
                  ) : (
                    accounts.map((acc) => {
                      const ot = OWNER_TYPE_META[acc.owner_type];
                      const st = ACCOUNT_STATUS_META[acc.status];
                      return (
                        <tr key={acc.id} className="hover:bg-slate-50/70">
                          <td className="py-3 px-3.5">
                            <div className="flex items-center gap-1.5">
                              <span className="font-mono font-semibold text-slate-900">
                                {acc.account_no}
                              </span>
                              <span className="font-mono text-[11px] text-slate-400">#{acc.id}</span>
                            </div>
                            <div className="mt-1 flex flex-wrap items-center gap-1.5">
                              <Badge tone={ot?.tone ?? 'slate'}>{ot?.label ?? '主体'}</Badge>
                              <span className="text-slate-700">{renderOwnerLabel(acc)}</span>
                              <span className="font-mono text-[11px] text-slate-400">
                                {acc.account_sub_type}
                              </span>
                            </div>
                          </td>
                          <td className="py-3 px-3.5">
                            <Badge tone="slate">{acc.currency}</Badge>
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono font-semibold text-emerald-700">
                            {formatMoneyCell(acc.available_balance)}
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono text-sky-700">
                            {formatMoneyCell(acc.pending_balance)}
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono text-amber-700">
                            {formatMoneyCell(acc.frozen_balance)}
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono text-indigo-700">
                            {formatMoneyCell(acc.rolling_reserve_balance)}
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono text-indigo-700">
                            {formatMoneyCell(acc.fixed_reserve_balance)}
                          </td>
                          <td className="py-3 px-3.5 text-right font-mono text-rose-700">
                            {formatMoneyCell(acc.advance_balance)}
                          </td>
                          <td className="py-3 px-3.5">
                            <Badge tone={st?.tone ?? 'slate'} dot>
                              {st?.label ?? `状态${acc.status}`}
                            </Badge>
                          </td>
                          <td className="py-3 px-3.5 text-right whitespace-nowrap">
                            <div className="inline-flex items-center gap-1">
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={() => setPolicyAccount(acc)}
                              >
                                <SlidersHorizontal className="h-3.5 w-3.5" />
                                策略
                              </Button>
                              {canEditPolicy && (
                                <Button
                                  type="button"
                                  variant="ghost"
                                  size="sm"
                                  onClick={() => openStatusModal(acc)}
                                >
                                  <ShieldAlert className="h-3.5 w-3.5" />
                                  状态
                                </Button>
                              )}
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={() => jumpToEntries(acc)}
                              >
                                流水
                              </Button>
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={() => jumpToSubTables(acc)}
                              >
                                台账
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

            <PaginationBar
              total={total}
              page={page}
              pageSize={pageSize}
              loading={loading}
              unit="个托管账户"
              onPageChange={setPage}
              onPageSizeChange={(nextSize) => {
                setPageSize(nextSize);
                setPage(1);
              }}
            />
          </Card>
        </div>
      )}

      {activeTab === 'entries' && (
        <LedgerEntriesPanel
          currencies={currencies}
          initialAccountId={focusedAccountId || undefined}
          initialOwnerType={ownerType || undefined}
          initialOwnerId={focusedOwnerId || (Number(ownerIdInput) || undefined)}
          initialCurrency={currency || undefined}
        />
      )}

      {activeTab === 'subtables' && (
        <LedgerSubTablesPanel
          currencies={currencies}
          initialAccountId={focusedAccountId || undefined}
          initialOwnerId={focusedOwnerId || (Number(ownerIdInput) || undefined)}
          initialCurrency={currency || undefined}
        />
      )}

      <EnsureAccountModal
        open={ensureOpen}
        onClose={() => setEnsureOpen(false)}
        currencies={currencies}
        merchants={merchants}
        defaultOwnerType={ownerType || 1}
        defaultOwnerId={Number(ownerIdInput) || undefined}
        defaultCurrency={currency || undefined}
        onEnsured={() => void loadAccounts()}
      />

      <AccountPolicyDrawer
        account={policyAccount}
        canEdit={canEditPolicy}
        onClose={() => setPolicyAccount(null)}
        onSaved={() => void loadAccounts()}
      />

      <Modal
        open={statusAccount !== null}
        onClose={() => setStatusAccount(null)}
        title="调整托管账户风控状态"
        subtitle={
          statusAccount
            ? `${statusAccount.account_no} · 账户 #${statusAccount.id} · ${statusAccount.currency}`
            : undefined
        }
        size="sm"
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              onClick={() => setStatusAccount(null)}
              disabled={updatingStatus}
            >
              取消
            </Button>
            <Button type="submit" form="account-status-form" disabled={updatingStatus}>
              {updatingStatus ? '提交中...' : '确认变更'}
            </Button>
          </>
        }
      >
        <form
          id="account-status-form"
          onSubmit={(e) => void handleConfirmStatus(e)}
          className="space-y-4"
        >
          {statusError && <Alert tone="red">{statusError}</Alert>}
          <div>
            <Label required>目标状态</Label>
            <Select
              value={targetStatus}
              onChange={(e) => setTargetStatus(Number(e.target.value))}
            >
              <option value={1}>1 - 正常（允许收付提现）</option>
              <option value={2}>2 - 冻结出金 / 只进不出</option>
              <option value={3}>3 - 全冻结（禁止收支与动账）</option>
              <option value={4}>4 - 已销户（不可恢复，需所有池余额归零）</option>
            </Select>
          </div>
          <div>
            <Label>变更原因备注</Label>
            <Textarea
              rows={3}
              value={statusRemark}
              onChange={(e) => setStatusRemark(e.target.value)}
              placeholder="例如：风控冻结出款核查 / 商户清算销户"
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
