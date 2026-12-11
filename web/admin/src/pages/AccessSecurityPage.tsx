import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  ArrowDownLeft,
  ArrowUpRight,
  Building2,
  GitBranch,
  KeyRound,
  Layers,
  Network,
  Percent,
  ShieldAlert,
  ShieldCheck,
  Webhook,
} from 'lucide-react';
import {
  adminApi,
  type AccessScope,
  type MerchantAppInfo,
  type MerchantGroupInfo,
  type MerchantInfo,
  type PaymentMethodInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, PageHeader, Select } from '@/components/ui';
import { cn } from '@/lib/cn';
import { CredentialModal, type CredentialDisplayItem } from '@/components/merchants/CredentialModal';
import {
  FALLBACK_CURRENCIES,
  MERCHANT_STATUS_META,
  MERCHANT_TYPE_META,
} from '@/components/merchants/constants';
import { AccessKeysPanel } from '@/components/access/AccessKeysPanel';
import { AccessIPsPanel } from '@/components/access/AccessIPsPanel';
import { AccessWebhooksPanel } from '@/components/access/AccessWebhooksPanel';
import { AccessProductsPanel } from '@/components/access/AccessProductsPanel';
import { AccessChannelPoliciesPanel } from '@/components/access/AccessChannelPoliciesPanel';
import { AccessFeeRulesPanel } from '@/components/access/AccessFeeRulesPanel';
import { PayoutPolicyPanel } from '@/components/access/PayoutPolicyPanel';

type AccessSubTab = 'keys' | 'ips' | 'webhooks' | 'products' | 'channels' | 'fees' | 'policy';

const VALID_TABS: readonly AccessSubTab[] = [
  'keys',
  'ips',
  'webhooks',
  'products',
  'channels',
  'fees',
  'policy',
];

function parseTabParam(raw: string | null, currentScope: AccessScope): AccessSubTab {
  if (raw && (VALID_TABS as readonly string[]).includes(raw)) {
    if (raw === 'policy' && currentScope === 'payin') return 'keys';
    return raw as AccessSubTab;
  }
  return 'keys';
}

export function AccessSecurityPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();

  const initialScope: AccessScope =
    searchParams.get('scope') === 'payout' ? 'payout' : 'payin';
  const [scope, setScope] = useState<AccessScope>(initialScope);
  const [subTab, setSubTab] = useState<AccessSubTab>(() =>
    parseTabParam(searchParams.get('tab'), initialScope),
  );

  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);
  const [loadingMerchants, setLoadingMerchants] = useState(true);
  const [merchantError, setMerchantError] = useState('');

  const [currencies, setCurrencies] = useState<string[]>(FALLBACK_CURRENCIES);
  const [paymentMethods, setPaymentMethods] = useState<PaymentMethodInfo[]>([]);
  const [groups, setGroups] = useState<MerchantGroupInfo[]>([]);

  const [selectedMerchantId, setSelectedMerchantId] = useState<number>(() => {
    const raw = Number(searchParams.get('merchant_id') || 0);
    return Number.isFinite(raw) && raw > 0 ? raw : 0;
  });
  const [apps, setApps] = useState<MerchantAppInfo[]>([]);
  const [merchantCurrencies, setMerchantCurrencies] = useState<string[] | null>(null);
  const [merchantGroupIds, setMerchantGroupIds] = useState<number[] | null>(null);
  const detailReqSeqRef = useRef(0);

  const [credModal, setCredModal] = useState<{
    open: boolean;
    title: string;
    subtitle?: string;
    items: CredentialDisplayItem[];
  }>({ open: false, title: '', items: [] });

  const loadBootstrap = useCallback(async () => {
    setLoadingMerchants(true);
    setMerchantError('');
    try {
      const [merchRes, ccyRes, methodRes, groupRes] = await Promise.all([
        adminApi.listMerchants({ page: 1, page_size: 200 }),
        adminApi.listCurrencies({ status: 1 }).catch(() => ({ items: [] })),
        adminApi.listPaymentMethods({ status: 1 }).catch(() => ({ items: [] })),
        adminApi.listMerchantGroups({ page: 1, page_size: 200 }).catch(() => ({ items: [] })),
      ]);

      const list = merchRes.items ?? [];
      setMerchants(list);
      setSelectedMerchantId((prev) => {
        if (prev > 0 && list.some((m) => m.id === prev)) return prev;
        return list[0]?.id ?? 0;
      });

      const activeCodes = (ccyRes.items ?? []).map((c) => c.code).filter(Boolean);
      if (activeCodes.length > 0) setCurrencies(activeCodes);
      setPaymentMethods(methodRes.items ?? []);
      setGroups(groupRes.items ?? []);
    } catch (err) {
      setMerchantError(err instanceof Error ? err.message : '加载商户列表失败');
    } finally {
      setLoadingMerchants(false);
    }
  }, []);

  useEffect(() => {
    void loadBootstrap();
  }, [loadBootstrap]);

  useEffect(() => {
    const paramMid = Number(searchParams.get('merchant_id') || 0);
    if (paramMid > 0 && paramMid !== selectedMerchantId) {
      setSelectedMerchantId(paramMid);
    }
    const paramScope = searchParams.get('scope');
    if (paramScope === 'payin' || paramScope === 'payout') {
      setScope(paramScope);
    }
    const paramTab = searchParams.get('tab');
    if (paramTab) {
      setSubTab(parseTabParam(paramTab, paramScope === 'payout' ? 'payout' : scope));
    }
  }, [searchParams, selectedMerchantId, scope]);

  const refreshMerchantDetail = useCallback(async () => {
    const mid = selectedMerchantId;
    if (!mid) {
      setApps([]);
      setMerchantCurrencies(null);
      setMerchantGroupIds(null);
      return;
    }
    const seq = ++detailReqSeqRef.current;
    const [appsRes, detailRes] = await Promise.allSettled([
      adminApi.listMerchantApps(mid),
      adminApi.getMerchant(mid),
    ]);
    if (seq !== detailReqSeqRef.current) return;
    if (appsRes.status === 'fulfilled') {
      setApps(appsRes.value.items ?? []);
    }
    if (detailRes.status === 'fulfilled') {
      const raw = detailRes.value.currencies?.length
        ? detailRes.value.currencies
        : (detailRes.value.merchant?.currencies ?? []);
      const normalized = Array.from(
        new Set(raw.map((c) => c.trim().toUpperCase()).filter(Boolean)),
      );
      setMerchantCurrencies(normalized);

      const rawGroupIds = detailRes.value.group_ids?.length
        ? detailRes.value.group_ids
        : (detailRes.value.groups ?? detailRes.value.merchant?.groups ?? []).map((g) => g.id);
      setMerchantGroupIds(
        Array.from(new Set(rawGroupIds.filter((id) => Number.isFinite(id) && id > 0))),
      );
    }
  }, [selectedMerchantId]);

  useEffect(() => {
    if (!selectedMerchantId) {
      setApps([]);
      setMerchantCurrencies(null);
      setMerchantGroupIds(null);
      return;
    }
    setMerchantCurrencies(null);
    setMerchantGroupIds(null);
    void refreshMerchantDetail();
  }, [selectedMerchantId, refreshMerchantDetail]);

  useEffect(() => {
    if (!selectedMerchantId) return;
    const handleFocusOrVisible = () => {
      if (document.visibilityState === 'hidden') return;
      void refreshMerchantDetail();
    };
    window.addEventListener('focus', handleFocusOrVisible);
    document.addEventListener('visibilitychange', handleFocusOrVisible);
    return () => {
      window.removeEventListener('focus', handleFocusOrVisible);
      document.removeEventListener('visibilitychange', handleFocusOrVisible);
    };
  }, [selectedMerchantId, refreshMerchantDetail]);

  const handleSelectMerchant = (mid: number) => {
    setSelectedMerchantId(mid);
    const next = new URLSearchParams(searchParams);
    if (mid > 0) next.set('merchant_id', String(mid));
    else next.delete('merchant_id');
    setSearchParams(next, { replace: true });
  };

  const handleSelectScope = (nextScope: AccessScope) => {
    setScope(nextScope);
    let nextTab = subTab;
    if (nextScope === 'payin' && subTab === 'policy') {
      nextTab = 'keys';
      setSubTab('keys');
    }
    const next = new URLSearchParams(searchParams);
    next.set('scope', nextScope);
    next.set('tab', nextTab);
    setSearchParams(next, { replace: true });
  };

  const handleSelectTab = (tab: AccessSubTab) => {
    setSubTab(tab);
    const next = new URLSearchParams(searchParams);
    next.set('tab', tab);
    setSearchParams(next, { replace: true });
  };

  const currentMerchant = useMemo(
    () => merchants.find((m) => m.id === selectedMerchantId) ?? null,
    [merchants, selectedMerchantId],
  );
  const effectiveMerchantCurrencies = useMemo(() => {
    const source = merchantCurrencies !== null ? merchantCurrencies : (currentMerchant?.currencies ?? []);
    return Array.from(new Set(source.map((c) => c.trim().toUpperCase()).filter(Boolean)));
  }, [merchantCurrencies, currentMerchant]);
  const effectiveMerchantGroupIds = useMemo(() => {
    const source =
      merchantGroupIds !== null
        ? merchantGroupIds
        : (currentMerchant?.groups ?? []).map((g) => g.id);
    return Array.from(new Set(source.filter((id) => Number.isFinite(id) && id > 0)));
  }, [merchantGroupIds, currentMerchant]);
  const merchantLabel = currentMerchant
    ? `${currentMerchant.merchant_no} · ${currentMerchant.merchant_name}`
    : '全局配置模式';

  const statusMeta = currentMerchant
    ? MERCHANT_STATUS_META[currentMerchant.status ?? 1] ?? {
        label: `状态 ${currentMerchant.status}`,
        tone: 'slate' as const,
      }
    : null;
  const typeMeta = currentMerchant
    ? MERCHANT_TYPE_META[currentMerchant.merchant_type ?? 2] ?? {
        label: '主体',
        tone: 'slate' as const,
      }
    : null;

  const isPayin = scope === 'payin';

  const tabs: { id: AccessSubTab; label: string; icon: typeof KeyRound }[] = [
    { id: 'keys', label: 'API 密钥（RSA2 / HMAC）', icon: KeyRound },
    { id: 'ips', label: 'API IP 白名单', icon: Network },
    { id: 'webhooks', label: 'Webhook 回调', icon: Webhook },
    { id: 'channels', label: '通道策略', icon: GitBranch },
    { id: 'products', label: '产品与限额', icon: Layers },
    { id: 'fees', label: '收费与处理费', icon: Percent },
    ...(isPayin ? [] : [{ id: 'policy' as const, label: '代付风控策略', icon: ShieldAlert }]),
  ];

  return (
    <div className="space-y-5">
      <PageHeader
        eyebrow={
          <Badge tone={isPayin ? 'cyan' : 'indigo'} dot>
            Access & Pricing · {isPayin ? 'PayIn 隔离域' : 'PayOut 隔离域'}
          </Badge>
        }
        title="接入安全与收费工作台"
        subtitle="代收与代付采用物理隔离的 OpenAPI 密钥、API IP 白名单、回调配置、产品限额、商户通道策略及多场景收费/处理费规则。"
        actions={
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/merchants')}>
            <Building2 className="h-3.5 w-3.5" />
            返回商户列表
          </Button>
        }
      />

      {merchantError && <Alert tone="red">{merchantError}</Alert>}

      {/* 顶部商户上下文 + PayIn/PayOut 物理隔离切换栏 */}
      <Card className="p-4 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex flex-wrap items-center gap-3 min-w-0">
            <span className="text-xs font-medium text-slate-600 shrink-0">当前配置商户：</span>
            <Select
              value={selectedMerchantId}
              disabled={loadingMerchants || merchants.length === 0}
              onChange={(e) => handleSelectMerchant(Number(e.target.value))}
              className="h-9 w-72 sm:w-80 text-sm font-medium"
            >
              {merchants.length === 0 && <option value={0}>暂无可选商户（可维护全局收费规则）</option>}
              {merchants.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.merchant_no} · {m.merchant_name}
                </option>
              ))}
            </Select>

            {currentMerchant && typeMeta && statusMeta && (
              <div className="flex items-center gap-1.5">
                <Badge tone={typeMeta.tone}>{typeMeta.label}</Badge>
                <Badge tone={statusMeta.tone} dot>
                  {statusMeta.label}
                </Badge>
                <Badge tone={Boolean(currentMerchant.payin_enabled) ? 'green' : 'slate'}>
                  {Boolean(currentMerchant.payin_enabled) ? '收: 开' : '收: 关'}
                </Badge>
                <Badge tone={Boolean(currentMerchant.payout_enabled) ? 'green' : 'slate'}>
                  {Boolean(currentMerchant.payout_enabled) ? '付: 开' : '付: 关'}
                </Badge>
              </div>
            )}
          </div>

          {/* 代收 / 代付物理隔离域切换 */}
          <div className="inline-flex rounded-xl border border-slate-200 bg-slate-100/80 p-1 gap-1">
            <button
              type="button"
              onClick={() => handleSelectScope('payin')}
              className={cn(
                'inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-all cursor-pointer',
                isPayin
                  ? 'bg-sky-600 text-white shadow-xs'
                  : 'text-slate-600 hover:text-slate-900',
              )}
            >
              <ArrowDownLeft className="h-3.5 w-3.5" />
              代收安全域 (PayIn)
            </button>
            <button
              type="button"
              onClick={() => handleSelectScope('payout')}
              className={cn(
                'inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-xs font-semibold transition-all cursor-pointer',
                !isPayin
                  ? 'bg-indigo-600 text-white shadow-xs'
                  : 'text-slate-600 hover:text-slate-900',
              )}
            >
              <ArrowUpRight className="h-3.5 w-3.5" />
              代付安全域 (PayOut)
            </button>
          </div>
        </div>

        <div
          className={cn(
            'rounded-lg border px-3.5 py-2 text-xs flex flex-wrap items-center justify-between gap-2',
            isPayin
              ? 'border-sky-200 bg-sky-50/70 text-sky-900'
              : 'border-indigo-200 bg-indigo-50/70 text-indigo-900',
          )}
        >
          <span className="inline-flex items-center gap-1.5">
            <ShieldCheck className="h-4 w-4 shrink-0" />
            {isPayin
              ? '当前正在管理【代收 PayIn】隔离域：涵盖代收密钥/IP/回调、代收产品限额、代收通道绑定与交易/退款/拒付处理费规则。'
              : '当前正在管理【代付 PayOut】隔离域：涵盖代付密钥/IP/回调、代付产品限额、出款通道绑定、阶梯收费及外/内扣与突发二次确认策略。'}
          </span>
          <span className="font-mono text-[11px] opacity-80">应用数: {apps.length}</span>
        </div>

        {/* 二级功能 Tab */}
        <div className="flex flex-wrap gap-1.5 border-t border-slate-100 pt-3">
          {tabs.map((tab) => {
            const Icon = tab.icon;
            const active = subTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => handleSelectTab(tab.id)}
                className={cn(
                  'inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-xs font-medium border transition-all cursor-pointer',
                  active
                    ? 'bg-slate-900 text-white border-slate-900 shadow-xs'
                    : 'bg-white text-slate-600 border-slate-200 hover:bg-slate-50 hover:text-slate-900',
                )}
              >
                <Icon className="h-3.5 w-3.5" />
                {tab.label}
              </button>
            );
          })}
        </div>
      </Card>

      {subTab === 'fees' ? (
        <AccessFeeRulesPanel
          scope={scope}
          merchantId={selectedMerchantId}
          merchantLabel={merchantLabel}
          merchants={merchants}
          apps={apps}
          groups={groups}
          currencies={currencies}
          paymentMethods={paymentMethods}
        />
      ) : selectedMerchantId > 0 ? (
        <>
          {subTab === 'keys' && (
            <AccessKeysPanel
              scope={scope}
              merchantId={selectedMerchantId}
              merchantLabel={merchantLabel}
              apps={apps}
              onShowCredential={(payload) => setCredModal({ open: true, ...payload })}
            />
          )}
          {subTab === 'ips' && (
            <AccessIPsPanel
              scope={scope}
              merchantId={selectedMerchantId}
              merchantLabel={merchantLabel}
              apps={apps}
            />
          )}
          {subTab === 'webhooks' && (
            <AccessWebhooksPanel
              scope={scope}
              merchantId={selectedMerchantId}
              merchantLabel={merchantLabel}
              apps={apps}
            />
          )}
          {subTab === 'products' && (
            <AccessProductsPanel
              scope={scope}
              merchantId={selectedMerchantId}
              merchantLabel={merchantLabel}
              apps={apps}
              currencies={effectiveMerchantCurrencies}
              paymentMethods={paymentMethods}
              merchantGroupIds={effectiveMerchantGroupIds}
              onGoToChannels={() => handleSelectTab('channels')}
              onRefreshMerchant={refreshMerchantDetail}
            />
          )}
          {subTab === 'channels' && (
            <AccessChannelPoliciesPanel
              scope={scope}
              merchantId={selectedMerchantId}
              merchantLabel={merchantLabel}
              apps={apps}
              groups={groups}
            />
          )}
          {subTab === 'policy' && scope === 'payout' && (
            <PayoutPolicyPanel
              merchantId={selectedMerchantId}
              merchantLabel={merchantLabel}
              apps={apps}
              currencies={currencies}
            />
          )}
        </>
      ) : (
        <Card className="p-12 text-center text-sm text-slate-500">
          {loadingMerchants
            ? '正在加载商户列表...'
            : '请先创建或选择一名商户（或切至「收费与处理费」管理全局默认处理费）。'}
        </Card>
      )}

      <CredentialModal
        open={credModal.open}
        onClose={() => setCredModal((prev) => ({ ...prev, open: false }))}
        title={credModal.title}
        subtitle={credModal.subtitle}
        items={credModal.items}
      />
    </div>
  );
}
