import { useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  Calendar,
  FileCheck2,
  Percent,
  Scale,
  Wallet,
} from 'lucide-react';
import { adminApi, type AdminProfile, type MerchantInfo } from '@/lib/api';
import { Badge, Button, PageHeader } from '@/components/ui';
import { cn } from '@/lib/cn';
import { FALLBACK_CURRENCIES } from '@/components/merchants/constants';
import { CommissionStatementsPanel } from '@/components/finance/CommissionStatementsPanel';
import { CommissionRulesPlansPanel } from '@/components/finance/CommissionRulesPlansPanel';
import { ReconcilePanel } from '@/components/finance/ReconcilePanel';
import { HolidayCalendarPanel } from '@/components/finance/HolidayCalendarPanel';

type SettlementTab = 'statements' | 'rules' | 'reconcile' | 'holidays';

const VALID_TABS: readonly SettlementTab[] = ['statements', 'rules', 'reconcile', 'holidays'];

function parseSettlementTab(raw: string | null): SettlementTab {
  if (raw && (VALID_TABS as readonly string[]).includes(raw)) {
    return raw as SettlementTab;
  }
  return 'statements';
}

export function FinanceSettlementPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();

  const [activeTab, setActiveTab] = useState<SettlementTab>(() =>
    parseSettlementTab(searchParams.get('tab')),
  );
  const [profile, setProfile] = useState<AdminProfile | null>(null);
  const [currencies, setCurrencies] = useState<string[]>(FALLBACK_CURRENCIES);
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);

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

  const tabs: { id: SettlementTab; label: string; icon: typeof Scale }[] = [
    { id: 'statements', label: '返佣周期结算单与分润', icon: FileCheck2 },
    { id: 'rules', label: '返佣费率规则与定时方案', icon: Percent },
    { id: 'reconcile', label: '三方对账与差错处置', icon: Scale },
    { id: 'holidays', label: '结算节假日与调休日历', icon: Calendar },
  ];

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow={
          <Badge tone="indigo">
            <Scale className="h-3 w-3" />
            trade_settlement · 清结算、返佣与对账闭环
          </Badge>
        }
        title="清结算、返佣与对账"
        subtitle="管理代理/介绍人双模式定时返佣、周期结算单审批发放、日终三方对账差错处置与多国节假日顺延日历"
        actions={
          <Button
            type="button"
            variant="secondary"
            onClick={() => navigate('/finance/accounts')}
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
                'flex-1 min-w-[160px] inline-flex items-center justify-center gap-2 rounded-lg px-3.5 py-2 text-xs font-medium transition-all cursor-pointer',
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

      {activeTab === 'statements' && (
        <CommissionStatementsPanel
          profile={profile}
          merchants={merchants}
          currencies={currencies}
        />
      )}

      {activeTab === 'rules' && (
        <CommissionRulesPlansPanel
          profile={profile}
          merchants={merchants}
          currencies={currencies}
        />
      )}

      {activeTab === 'reconcile' && (
        <ReconcilePanel profile={profile} currencies={currencies} />
      )}

      {activeTab === 'holidays' && <HolidayCalendarPanel profile={profile} />}
    </div>
  );
}
