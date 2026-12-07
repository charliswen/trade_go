import { useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  ArrowDownToLine,
  ArrowRightLeft,
  ArrowUpFromLine,
  Landmark,
  ShieldAlert,
  SlidersHorizontal,
  Wallet,
} from 'lucide-react';
import { adminApi, type AdminProfile, type MerchantInfo } from '@/lib/api';
import { Badge, Button, PageHeader } from '@/components/ui';
import { cn } from '@/lib/cn';
import { FALLBACK_CURRENCIES } from '@/components/merchants/constants';
import { WithdrawOrdersPanel } from '@/components/finance/WithdrawOrdersPanel';
import { DepositOrdersPanel } from '@/components/finance/DepositOrdersPanel';
import { AdjustOrdersPanel } from '@/components/finance/AdjustOrdersPanel';
import { SpecialOpsPanel } from '@/components/finance/SpecialOpsPanel';
import { MerchantTransferPanel } from '@/components/finance/MerchantTransferPanel';

type OpsTab = 'withdraws' | 'deposits' | 'adjusts' | 'special' | 'transfer';

const VALID_TABS: readonly OpsTab[] = ['withdraws', 'deposits', 'adjusts', 'special', 'transfer'];

function parseOpsTab(raw: string | null): OpsTab {
  if (raw && (VALID_TABS as readonly string[]).includes(raw)) {
    return raw as OpsTab;
  }
  return 'withdraws';
}

export function FinanceOperationsPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();

  const [activeTab, setActiveTab] = useState<OpsTab>(() => parseOpsTab(searchParams.get('tab')));
  const [profile, setProfile] = useState<AdminProfile | null>(null);
  const [currencies, setCurrencies] = useState<string[]>(FALLBACK_CURRENCIES);
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);

  const initialMerchantId = (() => {
    const n = Number(searchParams.get('merchant_id') || 0);
    return Number.isFinite(n) && n > 0 ? n : undefined;
  })();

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

  const tabs: { id: OpsTab; label: string; icon: typeof Landmark }[] = [
    { id: 'withdraws', label: '提现审批与打款', icon: ArrowUpFromLine },
    { id: 'deposits', label: '内充单与双凭证核验', icon: ArrowDownToLine },
    { id: 'adjusts', label: '人工调账 (Maker-Checker)', icon: SlidersHorizontal },
    { id: 'special', label: '定额保 / 预支 / 人工冻结', icon: ShieldAlert },
    { id: 'transfer', label: '商户余额互转', icon: ArrowRightLeft },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow={
          <Badge tone="indigo">
            <Landmark className="h-3 w-3" />
            trade_ledger_ops · 资金运营中心
          </Badge>
        }
        title="提现、内充与资金运营"
        subtitle="统筹商户提现审核打款、跨币种内充入账、Maker-Checker 双人复核调账与专项保证金/预支/冻结操作"
        actions={
          <Button
            type="button"
            variant="secondary"
            onClick={() =>
              navigate(
                initialMerchantId
                  ? `/finance/accounts?owner_type=1&owner_id=${initialMerchantId}`
                  : '/finance/accounts',
              )
            }
          >
            <Wallet className="h-4 w-4" />
            返回托管账户与流水
          </Button>
        }
      />

      <div className="flex flex-wrap gap-1.5 rounded-xl border border-slate-200 bg-white p-1.5 shadow-2xs">
        {tabs.map((tab) => {
          const Icon = tab.icon;
          const isActive = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              onClick={() => setActiveTab(tab.id)}
              className={cn(
                'flex-1 min-w-[150px] inline-flex items-center justify-center gap-2 rounded-lg px-3.5 py-2 text-xs font-medium transition-all cursor-pointer',
                isActive
                  ? 'bg-slate-900 text-white shadow-xs'
                  : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
              )}
            >
              <Icon className="h-3.5 w-3.5" />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      {activeTab === 'withdraws' && (
        <WithdrawOrdersPanel
          profile={profile}
          merchants={merchants}
          currencies={currencies}
          initialMerchantId={initialMerchantId}
        />
      )}

      {activeTab === 'deposits' && (
        <DepositOrdersPanel
          profile={profile}
          merchants={merchants}
          currencies={currencies}
          initialMerchantId={initialMerchantId}
        />
      )}

      {activeTab === 'adjusts' && (
        <AdjustOrdersPanel
          profile={profile}
          currencies={currencies}
          initialOwnerId={initialMerchantId}
        />
      )}

      {activeTab === 'special' && (
        <SpecialOpsPanel profile={profile} initialOwnerId={initialMerchantId} />
      )}

      {activeTab === 'transfer' && (
        <MerchantTransferPanel
          profile={profile}
          merchants={merchants}
          currencies={currencies}
          initialMerchantId={initialMerchantId}
        />
      )}
    </div>
  );
}
