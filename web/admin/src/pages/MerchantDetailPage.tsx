import { useCallback, useEffect, useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { Activity, AppWindow, ArrowLeft, Building2, Check, Copy, KeyRound, RefreshCw, ShieldCheck, Users, Wallet } from 'lucide-react';
import { Alert, Badge, Button, Card, UnsavedConfirmDialog, type CurrencyOption } from '@/components/ui';
import { CredentialModal, type CredentialDisplayItem } from '@/components/merchants/CredentialModal';
import { MerchantAppsTab } from '@/components/merchants/MerchantAppsTab';
import { MerchantAuditLogsPanel } from '@/components/merchants/MerchantAuditLogsPanel';
import { MerchantDetailProfile } from '@/components/merchants/MerchantDetailProfile';
import { MerchantPortalIPTab } from '@/components/merchants/MerchantPortalIPTab';
import { MerchantSingleKYBTab } from '@/components/merchants/MerchantSingleKYBTab';
import { MerchantUsersTab } from '@/components/merchants/MerchantUsersTab';
import { copyToClipboard, FALLBACK_CURRENCIES, KYB_STATUS_META, MERCHANT_STATUS_META, MERCHANT_TYPE_META } from '@/components/merchants/constants';
import {
  detailCurrencies, errorMessage, listMerchantGroupOptions, loadMerchantFunds, unknownSettlementCurrencies, type MerchantFunds,
} from '@/components/merchants/merchantDetailData';
import { encodeSettlementCycle } from '@/components/merchants/merchantDetailView';
import { formatAmount } from '@/components/merchants/merchantOverviewView';
import { adminApi, type FinanceAccountInfo, type GetMerchantResp, type MerchantAppInfo, type MerchantGroupInfo, type MerchantKYBInfo } from '@/lib/api';
import { cn } from '@/lib/cn';
import { hasUnsavedChanges } from '@/lib/unsavedGuard';

const TABS = [
  { id: 'profile', icon: Building2, label: '基础档案与结算' },
  { id: 'users', icon: Users, label: '门户账号与 MFA' },
  { id: 'kyb', icon: ShieldCheck, label: 'KYB 合规审核' },
  { id: 'apps', icon: AppWindow, label: '应用与站点' },
  { id: 'logs', icon: Activity, label: '审计日志' },
] as const;
type DetailTab = typeof TABS[number]['id'];

const EMPTY_APPS: MerchantAppInfo[] = [];
const DEFAULT_CURRENCIES = FALLBACK_CURRENCIES.map((code) => ({ code }));
const POOLS = [
  { key: 'advance_balance', label: '预支', color: 'text-amber-800' },
  { key: 'pending_balance', label: '在途', color: 'text-sky-700' },
  { key: 'frozen_balance', label: '冻结', color: 'text-rose-700' },
  { key: 'rolling_reserve_balance', label: '循环保证金', color: 'text-indigo-700' },
  { key: 'fixed_reserve_balance', label: '固定保证金', color: 'text-indigo-700' },
] as const;

function MerchantBalanceCards({ accounts }: { accounts: FinanceAccountInfo[] | undefined }) {
  if (!accounts) return null;
  if (!accounts.length) {
    return <Card className="p-apple-sm text-apple-caption text-apple-ink-muted-80">该商户暂无已开立账务账户，保存分币种结算策略时将自动为已开通币种建户。</Card>;
  }

  return (
    <section aria-label="多币种六池余额快览" className="grid grid-cols-1 gap-apple-sm md:grid-cols-2 xl:grid-cols-3">
      {accounts.map((account) => (
        <Card key={account.id} className="min-w-0 space-y-apple-sm p-apple-md">
          <h2 className="flex items-center justify-between gap-apple-xs text-apple-caption-strong text-apple-ink-muted-80">
            <span>{account.currency} 可用余额</span>
            <Badge className="font-mono">{account.currency}{account.account_sub_type && account.account_sub_type !== 'MAIN' ? ` · ${account.account_sub_type}` : ''}</Badge>
          </h2>
          <p className="break-all font-mono text-apple-tagline tabular-nums text-emerald-700">{formatAmount(account.available_balance)} <span className="text-apple-caption">{account.currency}</span></p>
          <dl className="grid grid-cols-5 gap-apple-xxs border-t border-apple-divider-soft pt-apple-sm text-apple-fine-print leading-normal">
            {POOLS.map(({ key, label, color }) => (
              <div key={key} className="min-w-0">
                <dt className="text-apple-ink-muted-80">{label}</dt>
                <dd className={cn('break-all font-mono tabular-nums', color)}>{formatAmount(account[key])}</dd>
              </div>
            ))}
          </dl>
        </Card>
      ))}
    </section>
  );
}

export function MerchantDetailPage() {
  const { id } = useParams();
  const navigate = useNavigate();
  const merchantId = Number(id);
  if (!id || !/^\d+$/.test(id) || !Number.isSafeInteger(merchantId) || merchantId <= 0) {
    return <div className="space-y-apple-sm"><Button type="button" variant="secondary" onClick={() => navigate('/merchants')}>返回商户列表</Button><Alert>无效的商户 ID。</Alert></div>;
  }
  return <MerchantDetail key={merchantId} merchantId={merchantId} />;
}

function MerchantDetail({ merchantId }: { merchantId: number }) {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const tab = TABS.find(({ id }) => id === searchParams.get('tab'))?.id ?? 'profile';
  const [detail, setDetail] = useState<GetMerchantResp>();
  const [groups, setGroups] = useState<MerchantGroupInfo[]>([]);
  const [currencyOptions, setCurrencyOptions] = useState<CurrencyOption[]>(DEFAULT_CURRENCIES);
  const [funds, setFunds] = useState<MerchantFunds>({ policies: {} });
  const [kyb, setKyb] = useState<MerchantKYBInfo | null>();
  const [kybError, setKybError] = useState('');
  const [userCount, setUserCount] = useState<number>();
  const [apps, setApps] = useState(EMPTY_APPS);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [referenceNotice, setReferenceNotice] = useState('');
  const [message, setMessage] = useState<{ tone: 'green' | 'amber'; text: string; problems: string[] }>();
  const [profileVersion, setProfileVersion] = useState(0);
  const [relatedVersion, setRelatedVersion] = useState(0);
  const [refreshConfirm, setRefreshConfirm] = useState(false);
  const [copyState, setCopyState] = useState<'success' | 'error'>();
  const [credential, setCredential] = useState<{ title: string; subtitle?: string; items: CredentialDisplayItem[] } | null>(null);
  const merchant = detail?.merchant;

  const loadCore = useCallback(async () => {
    const response = await adminApi.getMerchant(merchantId);
    if (!response.merchant) throw new Error('未找到该商户。');
    const nextFunds = await loadMerchantFunds(response.merchant);
    setDetail(response);
    setFunds(nextFunds);
    return { detail: response, funds: nextFunds };
  }, [merchantId]);

  const loadUsers = useCallback(async () => {
    try {
      const response = await adminApi.listMerchantUsers(merchantId);
      setUserCount(response.items?.length ?? 0);
    } catch {
      setUserCount(undefined);
    }
  }, [merchantId]);

  const loadApps = useCallback(async () => {
    const response = await adminApi.listMerchantApps(merchantId);
    setApps(response.items ?? EMPTY_APPS);
  }, [merchantId]);

  const loadKYB = useCallback(async () => {
    try {
      const result = await adminApi.getMerchantKYB(merchantId);
      if (result.exists && !result.kyb) throw new Error('未读到已存在的 KYB 档案');
      setKyb(result.kyb ?? null);
      setKybError('');
    } catch (err) {
      setKybError(errorMessage(err, '加载 KYB 档案失败'));
    }
  }, [merchantId]);

  const refresh = useCallback(async () => {
    setLoading(true);
    setError('');
    setMessage(undefined);
    setReferenceNotice('');
    try {
      const [core, groupResult, dictionary, appsResult] = await Promise.allSettled([
        loadCore(), listMerchantGroupOptions(), adminApi.listCurrencies({ status: 1 }), loadApps(), loadUsers(), loadKYB(),
      ]);
      if (core.status === 'rejected') throw core.reason;
      if (groupResult.status === 'fulfilled') setGroups(groupResult.value);
      if (dictionary.status === 'fulfilled') {
        setCurrencyOptions(dictionary.value.items?.length ? dictionary.value.items : DEFAULT_CURRENCIES);
      }
      if (appsResult.status === 'rejected') setApps(core.value.detail.apps ?? EMPTY_APPS);
      setReferenceNotice([
        groupResult.status === 'rejected' ? '商户组字典暂不可用，仅显示已绑定的分组。' : '',
        dictionary.status === 'rejected' ? '系统币种字典暂不可用，显示本地常用币种与已开通币种。' : '',
      ].filter(Boolean).join(' '));
      setProfileVersion((previous) => previous + 1);
      setRelatedVersion((previous) => previous + 1);
    } catch (err) {
      setError(errorMessage(err, '加载商户详情失败'));
    } finally {
      setLoading(false);
    }
  }, [loadCore, loadApps, loadUsers, loadKYB]);

  useEffect(() => { void refresh(); }, [refresh]);

  useEffect(() => {
    if (!copyState) return;
    const timer = window.setTimeout(() => setCopyState(undefined), 1600);
    return () => window.clearTimeout(timer);
  }, [copyState]);

  async function profileSaved(problems: string[]) {
    const notices = [...problems];
    let reloaded = false;
    try {
      const result = await loadCore();
      reloaded = true;
      if (result.funds.notice && !notices.length) notices.push('档案与结算已提交，但部分账务数据未能重新读取。');
    } catch (err) {
      notices.push(`重新读取商户详情失败：${errorMessage(err, '请稍后刷新确认。')}`);
    }
    if (reloaded && !problems.length) setProfileVersion((previous) => previous + 1);
    setMessage({
      tone: notices.length ? 'amber' : 'green',
      text: problems.length ? '商户档案、分组与分币种业务权限已保存，以下配置未能更新。' :
        notices.length ? '商户基础配置已保存，请确认重新读取结果。' : '商户档案、分币种权限和结算策略已保存。',
      problems: notices,
    });
  }

  function changeTab(next: DetailTab) {
    if (next === tab) return;
    const updated = new URLSearchParams(searchParams);
    updated.set('tab', next);
    setSearchParams(updated);
  }

  function refreshMerchant() {
    if (hasUnsavedChanges()) setRefreshConfirm(true);
    else void refresh();
  }

  async function reloadMerchant() {
    try {
      const response = await adminApi.getMerchant(merchantId);
      if (response.merchant) setDetail(response);
      else throw new Error('未能读取更新后的商户档案');
    } catch (err) {
      setMessage({
        tone: 'amber',
        text: '登录白名单已保存，但暂未读回更新后的商户档案。',
        problems: [errorMessage(err, '请稍后刷新。')],
      });
    }
  }

  const currencies = detail ? detailCurrencies(detail) : [];
  const missing = unknownSettlementCurrencies(funds, currencies);
  const cycleSummary = currencies.map((code) => {
    const policy = funds.policies[code];
    return `${code}:${policy ? encodeSettlementCycle(policy) || '未配' : missing.includes(code) ? '未读取' : '未配'}`;
  }).join(' / ');
  const running = MERCHANT_STATUS_META[merchant?.status ?? 1] ?? { label: '未知', tone: 'slate' as const };
  const kybStatus = KYB_STATUS_META[kyb === undefined ? merchant?.kyb_status ?? 0 : kyb?.kyb_status ?? 0] ??
    { label: '未知', tone: 'slate' as const };
  const merchantType = merchant?.merchant_type === 1 ? '代理商' : merchant?.merchant_type === 2 || !merchant?.merchant_type
    ? '下游商户' : MERCHANT_TYPE_META[merchant.merchant_type]?.label || '商户';

  return (
    <div className="w-full min-w-0 space-y-apple-md">
      <Card className="sticky top-apple-xs z-40 flex flex-wrap items-center justify-between gap-apple-sm p-apple-sm">
        <div className="flex min-w-0 flex-wrap items-center gap-apple-sm">
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/merchants')}>
            <ArrowLeft className="size-apple-sm" aria-hidden="true" />返回商户列表
          </Button>
          <div className="min-w-0 space-y-apple-xxs">
            <div className="flex min-w-0 flex-wrap items-center gap-apple-xs">
              <h1 className="break-words text-apple-tagline">{merchant?.merchant_name || '商户基础配置'}</h1>
              {merchant && <>
                <Badge tone="indigo" className="font-mono">{merchant.merchant_no}</Badge>
                <Button type="button" size="sm" variant="ghost" aria-label="复制商户编号" title="复制商户编号"
                  onClick={async () => setCopyState(await copyToClipboard(merchant.merchant_no) ? 'success' : 'error')}>
                  {copyState === 'success' ? <Check className="size-apple-sm text-emerald-700" aria-hidden="true" /> : <Copy className="size-apple-sm" aria-hidden="true" />}
                </Button>
                <span role="status" className={copyState ? 'text-apple-fine-print text-apple-ink-muted-80' : 'sr-only'}>{copyState === 'success' ? '已复制' : copyState === 'error' ? '复制失败' : ''}</span>
                <Badge tone={running.tone} dot>{running.label}</Badge>
                <Badge tone={kybStatus.tone}>KYB {kybStatus.label}</Badge>
              </>}
            </div>
            {merchant && <p className="break-words text-apple-fine-print leading-normal text-apple-ink-muted-80">
              {merchantType} · {merchant.country_code || '-'} · {merchant.email || '-'} · 分币种结算 {cycleSummary || '—'}
            </p>}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-apple-xs">
          <Button type="button" size="sm" variant="secondary" onClick={refreshMerchant} disabled={loading || saving}>
            <RefreshCw aria-hidden="true" className={cn('size-apple-sm', loading && 'motion-safe:animate-spin')} />刷新
          </Button>
          {merchant && <>
            <Button type="button" size="sm" variant="secondary" onClick={() => navigate(`/finance/operations?merchant_id=${merchant.id}`)}>
              <Wallet className="size-apple-sm" aria-hidden="true" />资金调拨
            </Button>
            <Button type="button" size="sm" onClick={() => navigate(`/access?merchant_id=${merchant.id}`)}>
              <KeyRound className="size-apple-sm" aria-hidden="true" />收付配置与密钥
            </Button>
          </>}
        </div>
      </Card>
      {error && <Alert>{error}</Alert>}
      {loading && <p role="status" className="text-apple-caption text-apple-ink-muted-80">正在读取商户档案、账务账户与关联配置…</p>}
      {message && <Alert tone={message.tone}>
        <p>{message.text}</p>
        {message.problems.length > 0 && <ul className="mt-apple-xs list-disc space-y-apple-xxs pl-apple-md">
          {message.problems.map((problem, index) => <li key={index}>{problem}</li>)}
        </ul>}
      </Alert>}
      {merchant && detail && <>
        {funds.notice && <Alert tone="amber">{funds.notice}</Alert>}
        <MerchantBalanceCards accounts={funds.accounts} />
        <nav aria-label="商户配置栏目" className="flex flex-wrap items-center gap-apple-xxs rounded-apple-lg border border-apple-divider-soft bg-apple-surface-pearl p-apple-xxs">
          {TABS.map(({ id, icon: Icon, label }) => {
            const count = id === 'users' ? userCount ?? '—' : id === 'apps' ? apps.length : undefined;
            return (
              <Button key={id} type="button" variant={tab === id ? 'primary' : 'ghost'} aria-current={tab === id ? 'page' : undefined}
                onClick={() => changeTab(id)}>
                <Icon className="size-apple-sm" aria-hidden="true" />{label}{count !== undefined && ` (${count})`}
              </Button>
            );
          })}
        </nav>
        {!loading && referenceNotice && tab === 'profile' && <Alert tone="amber">{referenceNotice}</Alert>}
        <section hidden={tab !== 'profile'} aria-label="基础档案与结算">
          {!loading && <MerchantDetailProfile
            key={profileVersion} merchant={merchant} detail={detail} groups={groups} currencyOptions={currencyOptions} funds={funds}
            busy={saving} onBusy={(busy) => { setSaving(busy); if (busy) setMessage(undefined); }}
            onStatus={(status) => setDetail((previous) => previous?.merchant ? { ...previous, merchant: { ...previous.merchant, status } } : previous)}
            onSaved={profileSaved}
          />}
        </section>
        <section hidden={tab !== 'kyb'} aria-label="KYB 合规审核">
          {tab === 'kyb' && kybError && <Alert tone="amber">{kybError}</Alert>}
          {!loading && !kybError && kyb !== undefined && <MerchantSingleKYBTab key={relatedVersion} merchant={merchant} record={kyb} onChanged={setKyb} />}
        </section>
        {tab === 'users' && <section aria-label="门户账号与 MFA" className="space-y-apple-md" key={relatedVersion}>
          <div className="flex justify-end">
            <Button variant="secondary" type="button" onClick={() => changeTab('logs')}>查看该商户登录日志</Button>
          </div>
          <MerchantUsersTab merchant={merchant} onShowCredential={setCredential} onUsersChanged={loadUsers} />
          <Card className="space-y-apple-sm p-apple-md">
            <h2 className="text-apple-body font-semibold">门户后台登录 IP 白名单</h2>
            <MerchantPortalIPTab merchant={merchant} onSaved={reloadMerchant} />
          </Card>
        </section>}
        {tab === 'apps' && <section aria-label="应用与站点" className="space-y-apple-md">
          <MerchantAppsTab key={relatedVersion} merchant={merchant} initialApps={apps} onChanged={loadApps} onShowCredential={setCredential} />
        </section>}
        {tab === 'logs' && <MerchantAuditLogsPanel key={relatedVersion} merchantId={merchant.id} />}
      </>}
      {credential && <CredentialModal open onClose={() => setCredential(null)} {...credential} />}
      <UnsavedConfirmDialog open={refreshConfirm} title="刷新商户配置？" description="刷新会放弃当前未保存的编辑，重新读取商户档案与账务配置。"
        confirmLabel="放弃编辑并刷新" cancelLabel="继续编辑" onCancel={() => setRefreshConfirm(false)}
        onConfirm={() => { setRefreshConfirm(false); void refresh(); }} />
    </div>
  );
}
