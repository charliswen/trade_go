import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatDateTime } from '@trade/shared';
import {
  Activity,
  AppWindow,
  Building2,
  Check,
  Copy,
  FileText,
  KeyRound,
  Landmark,
  RefreshCw,
  ShieldCheck,
  Users,
  Wallet,
} from 'lucide-react';
import {
  adminApi,
  type FinanceAccountInfo,
  type GetMerchantResp,
  type MerchantGroupInfo,
  type MerchantInfo,
  type MerchantKYBInfo,
} from '@/lib/api';
import { formatMoneyCell, ACCOUNT_STATUS_META } from '@/components/finance/constants';
import {
  Alert,
  Badge,
  Button,
  Drawer,
  Label,
  Modal,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  copyToClipboard,
  KYB_STATUS_META,
  MERCHANT_STATUS_META,
  MERCHANT_TYPE_META,
} from './constants';
import type { CredentialDisplayItem } from './CredentialModal';
import { MerchantAppsTab } from './MerchantAppsTab';
import { MerchantPortalIPTab } from './MerchantPortalIPTab';
import { MerchantProfileTab } from './MerchantProfileTab';
import { MerchantUsersTab } from './MerchantUsersTab';
import { MerchantAuditLogsPanel } from './MerchantAuditLogsPanel';

type WorkbenchTab = 'profile' | 'security' | 'users' | 'apps' | 'logs';

export function MerchantDetailDrawer({
  merchantId,
  onClose,
  groups,
  currencies,
  onUpdated,
  onShowCredential,
}: {
  merchantId: number | null;
  onClose: () => void;
  groups: MerchantGroupInfo[];
  currencies: string[];
  onUpdated: () => void;
  onShowCredential: (payload: {
    title: string;
    subtitle?: string;
    items: CredentialDisplayItem[];
  }) => void;
}) {
  const navigate = useNavigate();
  const [activeTab, setActiveTab] = useState<WorkbenchTab>('profile');
  const [detail, setDetail] = useState<GetMerchantResp | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [copiedNo, setCopiedNo] = useState(false);
  const [financeAccounts, setFinanceAccounts] = useState<FinanceAccountInfo[]>([]);
  const [financeLoading, setFinanceLoading] = useState(false);
  const [financeNotice, setFinanceNotice] = useState('');
  const [kybInfo, setKybInfo] = useState<MerchantKYBInfo | null>(null);

  // 状态变更弹窗
  const [statusModalOpen, setStatusModalOpen] = useState(false);
  const [targetStatus, setTargetStatus] = useState<number>(1);
  const [statusReason, setStatusReason] = useState('');
  const [updatingStatus, setUpdatingStatus] = useState(false);
  const [statusError, setStatusError] = useState('');

  const loadDetail = useCallback(async () => {
    if (!merchantId) return;
    setLoading(true);
    setError('');
    setFinanceLoading(true);
    setFinanceNotice('');
    try {
      const [res, finRes, kybRes] = await Promise.all([
        adminApi.getMerchant(merchantId),
        adminApi
          .listFinanceAccounts({
            page: 1,
            page_size: 20,
            owner_type: 1,
            owner_id: merchantId,
          })
          .catch(() => null),
        adminApi.getMerchantKYB(merchantId).catch(() => null),
      ]);
      setDetail(res);
      setKybInfo(kybRes?.exists && kybRes.kyb ? kybRes.kyb : null);
      if (finRes) {
        setFinanceAccounts(finRes.items ?? []);
      } else {
        setFinanceAccounts([]);
        setFinanceNotice('暂无资金账户查询权限或账务服务未就绪');
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载商户详情失败');
    } finally {
      setLoading(false);
      setFinanceLoading(false);
    }
  }, [merchantId]);

  useEffect(() => {
    if (!merchantId) {
      setDetail(null);
      setError('');
      setFinanceAccounts([]);
      setFinanceNotice('');
      setKybInfo(null);
      setStatusModalOpen(false);
      return;
    }
    setActiveTab('profile');
    void loadDetail();
  }, [merchantId, loadDetail]);

  const merchant = detail?.merchant;
  const currentStatus = merchant?.status ?? 1;
  const currentStatusMeta = MERCHANT_STATUS_META[currentStatus] ?? {
    label: `状态 ${currentStatus}`,
    tone: 'slate' as const,
  };
  const kybStatusMeta = kybInfo
    ? (KYB_STATUS_META[kybInfo.kyb_status ?? 0] ?? { label: 'KYB 未知', tone: 'slate' as const })
    : { label: 'KYB 未提交', tone: 'slate' as const };
  const typeMeta = MERCHANT_TYPE_META[merchant?.merchant_type ?? 2] ?? {
    label: '主体',
    tone: 'slate' as const,
  };

  const handleOpenStatusModal = () => {
    if (!merchant) return;
    setTargetStatus(currentStatus === 1 ? 3 : 1);
    setStatusReason('');
    setStatusError('');
    setStatusModalOpen(true);
  };

  const handleConfirmStatusChange = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!merchant) return;
    if (targetStatus === currentStatus) {
      setStatusError('目标状态与当前状态相同，无需重复变更');
      return;
    }
    setUpdatingStatus(true);
    setStatusError('');
    try {
      await adminApi.updateMerchantStatus(merchant.id, {
        target_status: targetStatus,
        reason: statusReason.trim() || undefined,
      });
      setStatusModalOpen(false);
      await loadDetail();
      onUpdated();
    } catch (err) {
      setStatusError(err instanceof Error ? err.message : '变更商户状态失败');
    } finally {
      setUpdatingStatus(false);
    }
  };

  const handleCopyNo = async () => {
    if (!merchant?.merchant_no) return;
    const ok = await copyToClipboard(merchant.merchant_no);
    if (ok) {
      setCopiedNo(true);
      window.setTimeout(() => setCopiedNo(false), 1500);
    }
  };

  const handleChildMutated = async () => {
    await loadDetail();
    onUpdated();
  };

  const tabs: {
    id: WorkbenchTab;
    label: string;
    icon: typeof FileText;
    badge?: string;
    badgeTone?: 'indigo' | 'slate';
  }[] = [
    { id: 'profile', label: '档案与分组', icon: FileText },
    {
      id: 'security',
      label: '门户登录安全',
      icon: ShieldCheck,
      badge: merchant?.enable_ip_whitelist ? '白名单已启用' : undefined,
      badgeTone: 'indigo',
    },
    { id: 'users', label: '子账号与凭证', icon: Users },
    {
      id: 'apps',
      label: '应用与站点',
      icon: AppWindow,
      badge: String((detail?.apps ?? []).length),
      badgeTone: 'slate',
    },
    {
      id: 'logs',
      label: '审计日志',
      icon: Activity,
    },
  ];

  return (
    <>
      <Drawer
        open={merchantId !== null}
        onClose={onClose}
        size="xl"
        title={merchant?.merchant_name || '商户运维工作台'}
        subtitle={
          merchant
            ? `${merchant.merchant_no} · 内部 ID #${merchant.id}`
            : '正在加载商户信息...'
        }
        badge={
          merchant && (
            <div className="flex items-center gap-1.5">
              <Badge tone={typeMeta.tone}>{typeMeta.label}</Badge>
              <Badge tone={currentStatusMeta.tone} dot>
                {currentStatusMeta.label}
              </Badge>
              <Badge tone={kybStatusMeta.tone}>KYB: {kybStatusMeta.label}</Badge>
            </div>
          )
        }
        footer={
          <div className="w-full flex items-center justify-between gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => void loadDetail()}
              disabled={loading}
            >
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
              刷新档案
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={onClose}>
              关闭工作台
            </Button>
          </div>
        }
      >
        {loading && !detail ? (
          <div className="py-16 text-center text-xs text-slate-500">正在加载商户运维工作台...</div>
        ) : error && !detail ? (
          <Alert tone="red">{error}</Alert>
        ) : (
          merchant &&
          detail && (
            <div className="space-y-4">
              {error && <Alert tone="red">{error}</Alert>}

              {/* 常驻顶部摘要条 */}
              <div className="rounded-xl border border-slate-200 bg-slate-50/90 p-3.5 flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-center gap-3 min-w-0">
                  <div className="h-10 w-10 rounded-xl border border-sky-200 bg-sky-50 text-sky-700 flex items-center justify-center shrink-0">
                    <Building2 className="h-5 w-5" />
                  </div>
                  <div className="min-w-0 space-y-0.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-mono text-sm font-semibold text-slate-900">
                        {merchant.merchant_no}
                      </span>
                      <button
                        type="button"
                        onClick={() => void handleCopyNo()}
                        title="复制商户号"
                        className="p-1 rounded text-slate-400 hover:text-slate-800 hover:bg-white cursor-pointer"
                      >
                        {copiedNo ? (
                          <Check className="h-3.5 w-3.5 text-emerald-600" />
                        ) : (
                          <Copy className="h-3.5 w-3.5" />
                        )}
                      </button>
                      <span className="text-xs text-slate-500">
                        上级代理：
                        <strong className="text-slate-700 font-medium">
                          {merchant.agent_no
                            ? `${merchant.agent_no} (${merchant.agent_name || '-'})`
                            : '直属平台'}
                        </strong>
                      </span>
                    </div>
                    <div className="text-[11px] font-mono text-slate-400">
                      创建于 {formatDateTime(merchant.created_at)} · 更新于{' '}
                      {formatDateTime(merchant.updated_at)}
                    </div>
                  </div>
                </div>

                <div className="flex items-center gap-2">
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      onClose();
                      navigate(`/merchants/templates?tab=kyb&merchant_id=${merchant.id}`);
                    }}
                  >
                    <ShieldCheck className="h-3.5 w-3.5" />
                    KYB 资质审核
                  </Button>
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      onClose();
                      navigate(`/access?merchant_id=${merchant.id}`);
                    }}
                  >
                    <KeyRound className="h-3.5 w-3.5" />
                    接入与收费
                  </Button>
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={handleOpenStatusModal}
                  >
                    <Activity className="h-3.5 w-3.5" />
                    变更商户状态
                  </Button>
                </div>
              </div>

              {/* 多币种六池余额概览卡片 */}
              <div className="rounded-xl border border-slate-200 bg-white p-3.5 space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <Wallet className="h-4 w-4 text-indigo-600" />
                    <span className="text-xs font-semibold text-slate-900">
                      多币种六池资金概览
                    </span>
                    <Badge tone="indigo">{financeAccounts.length} 个币种账户</Badge>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        onClose();
                        navigate(`/finance/accounts?owner_type=1&owner_id=${merchant.id}`);
                      }}
                    >
                      <Wallet className="h-3.5 w-3.5" />
                      账户与流水
                    </Button>
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      onClick={() => {
                        onClose();
                        navigate(`/finance/operations?merchant_id=${merchant.id}`);
                      }}
                    >
                      <Landmark className="h-3.5 w-3.5" />
                      提现 / 内充 / 调账
                    </Button>
                  </div>
                </div>

                {financeLoading && financeAccounts.length === 0 ? (
                  <div className="text-xs text-slate-400 py-2">正在加载账户余额...</div>
                ) : financeNotice ? (
                  <div className="text-xs text-slate-400 py-1">{financeNotice}</div>
                ) : financeAccounts.length === 0 ? (
                  <div className="text-xs text-slate-400 py-1">
                    暂未开立资金账户，可在「账户与流水」中开户或等待首笔交易入账自动创建。
                  </div>
                ) : (
                  <div className="space-y-2">
                    {financeAccounts.map((acc) => {
                      const accSt = ACCOUNT_STATUS_META[acc.status];
                      return (
                        <div
                          key={acc.id}
                          className="rounded-lg border border-slate-200/80 bg-slate-50/70 px-3 py-2 flex flex-wrap items-center justify-between gap-3 text-xs"
                        >
                          <div className="flex items-center gap-2 min-w-[140px]">
                            <Badge tone="slate">{acc.currency}</Badge>
                            <Badge tone={accSt?.tone ?? 'slate'}>
                              {accSt?.label ?? `状态${acc.status}`}
                            </Badge>
                            <span className="font-mono text-[11px] text-slate-400">
                              #{acc.id}
                            </span>
                          </div>
                          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 font-mono">
                            <span>
                              <span className="text-slate-400 mr-1">可用</span>
                              <strong className="text-emerald-700">
                                {formatMoneyCell(acc.available_balance)}
                              </strong>
                            </span>
                            <span>
                              <span className="text-slate-400 mr-1">待结</span>
                              <span className="text-sky-700">
                                {formatMoneyCell(acc.pending_balance)}
                              </span>
                            </span>
                            <span>
                              <span className="text-slate-400 mr-1">冻结</span>
                              <span className="text-amber-700">
                                {formatMoneyCell(acc.frozen_balance)}
                              </span>
                            </span>
                            <span>
                              <span className="text-slate-400 mr-1">滚保</span>
                              <span className="text-indigo-700">
                                {formatMoneyCell(acc.rolling_reserve_balance)}
                              </span>
                            </span>
                            <span>
                              <span className="text-slate-400 mr-1">定额保</span>
                              <span className="text-indigo-700">
                                {formatMoneyCell(acc.fixed_reserve_balance)}
                              </span>
                            </span>
                            <span>
                              <span className="text-slate-400 mr-1">预支</span>
                              <span className="text-rose-700">
                                {formatMoneyCell(acc.advance_balance)}
                              </span>
                            </span>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>

              {/* 4 标签切换栏 */}
              <div className="flex flex-wrap gap-1.5 rounded-xl border border-slate-200 bg-slate-50 p-1">
                {tabs.map((tab) => {
                  const Icon = tab.icon;
                  const isActive = activeTab === tab.id;
                  return (
                    <button
                      key={tab.id}
                      type="button"
                      onClick={() => setActiveTab(tab.id)}
                      className={cn(
                        'flex-1 min-w-[130px] inline-flex items-center justify-center gap-1.5 rounded-lg px-3 py-2 text-xs font-medium transition-all cursor-pointer',
                        isActive
                          ? 'bg-white text-slate-900 shadow-xs border border-slate-200/80'
                          : 'text-slate-600 hover:text-slate-900 hover:bg-white/50',
                      )}
                    >
                      <Icon className={cn('h-3.5 w-3.5', isActive ? 'text-slate-900' : 'text-slate-400')} />
                      <span>{tab.label}</span>
                      {tab.badge && (
                        <Badge tone={tab.badgeTone ?? 'slate'} className="px-1.5 py-0 text-[10px]">
                          {tab.badge}
                        </Badge>
                      )}
                    </button>
                  );
                })}
              </div>

              {/* 标签内容面板 */}
              {activeTab === 'profile' && (
                <MerchantProfileTab
                  detail={detail}
                  groups={groups}
                  currencies={currencies}
                  onSaved={handleChildMutated}
                />
              )}

              {activeTab === 'security' && (
                <MerchantPortalIPTab
                  merchant={merchant}
                  onSaved={handleChildMutated}
                />
              )}

              {activeTab === 'users' && (
                <MerchantUsersTab
                  merchant={merchant}
                  onShowCredential={onShowCredential}
                />
              )}

              {activeTab === 'apps' && (
                <MerchantAppsTab
                  merchant={merchant}
                  initialApps={detail.apps ?? []}
                  onChanged={handleChildMutated}
                />
              )}

              {activeTab === 'logs' && <MerchantAuditLogsPanel merchantId={merchant.id} />}
            </div>
          )
        )}
      </Drawer>

      {/* 变更商户状态弹窗 */}
      <Modal
        open={statusModalOpen}
        onClose={() => !updatingStatus && setStatusModalOpen(false)}
        size="sm"
        title="变更商户状态"
        subtitle={merchant ? `${merchant.merchant_name} (${merchant.merchant_no})` : undefined}
        badge={
          <Badge tone={currentStatusMeta.tone} dot>
            当前：{currentStatusMeta.label}
          </Badge>
        }
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => setStatusModalOpen(false)}
              disabled={updatingStatus}
            >
              取消
            </Button>
            <Button
              type="submit"
              form="merchant-status-form"
              variant={targetStatus === 3 || targetStatus === 4 ? 'danger' : 'primary'}
              size="sm"
              disabled={updatingStatus || targetStatus === currentStatus}
            >
              {updatingStatus ? '提交中...' : '确认变更'}
            </Button>
          </>
        }
      >
        <form id="merchant-status-form" onSubmit={handleConfirmStatusChange} className="space-y-3.5">
          {statusError && <Alert tone="red">{statusError}</Alert>}
          <div>
            <Label required>目标状态</Label>
            <Select
              value={targetStatus}
              onChange={(e) => setTargetStatus(Number(e.target.value))}
            >
              <option value={1}>1 · 正常（Normal）</option>
              <option value={2}>2 · 禁用（Disabled）</option>
              <option value={3}>3 · 冻结（Frozen）</option>
              <option value={5}>5 · 观察（Watch）</option>
              <option value={6}>6 · 限流（Rate Limited）</option>
              <option value={4}>4 · 注销（Closed）</option>
            </Select>
            {targetStatus === currentStatus && (
              <p className="mt-1 text-[11px] text-amber-700">请选择与当前不同的目标状态</p>
            )}
          </div>
          <div>
            <Label>变更原因（写入 t_merchant_status_log 审计流水）</Label>
            <Textarea
              rows={3}
              placeholder="请填写冻结、观察或恢复原因..."
              value={statusReason}
              onChange={(e) => setStatusReason(e.target.value)}
            />
          </div>
        </form>
      </Modal>
    </>
  );
}
