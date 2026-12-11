import { useCallback, useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  Activity,
  Calculator,
  Globe,
  Landmark,
  Layers,
  ServerCog,
  Settings2,
  Wallet,
} from 'lucide-react';
import {
  adminApi,
  type ChannelAccountInfo,
  type ChannelInfo,
  type ChannelProductInfo,
  type CurrencyInfo,
} from '@/lib/api';
import { Badge, Button, PageHeader } from '@/components/ui';
import { cn } from '@/lib/cn';
import { ChannelBalancesPanel } from '@/components/channels/ChannelBalancesPanel';
import { ChannelCostRulesPanel } from '@/components/channels/ChannelCostRulesPanel';
import { ChannelNetworkPoolPanel } from '@/components/channels/ChannelNetworkPoolPanel';
import { ChannelDictMappingsPanel } from '@/components/channels/ChannelDictMappingsPanel';
import { ChannelLogsAuditPanel } from '@/components/channels/ChannelLogsAuditPanel';

type OpsTab = 'balances' | 'cost' | 'network' | 'mappings' | 'logs';

function parseTab(raw: string | null): OpsTab {
  if (raw === 'cost' || raw === 'network' || raw === 'mappings' || raw === 'logs') return raw;
  return 'balances';
}

export function ChannelOpsPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<OpsTab>(() => parseTab(searchParams.get('tab')));

  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [products, setProducts] = useState<ChannelProductInfo[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);

  useEffect(() => {
    setActiveTab(parseTab(searchParams.get('tab')));
  }, [searchParams]);

  const loadRefs = useCallback(async () => {
    const [chRes, accRes, prodRes, ccyRes] = await Promise.allSettled([
      adminApi.listChannels({ page: 1, page_size: 200 }),
      adminApi.listChannelAccounts(),
      adminApi.listChannelProducts(),
      adminApi.listCurrencies({ status: 1 }),
    ]);
    if (chRes.status === 'fulfilled') setChannels(chRes.value.items ?? []);
    if (accRes.status === 'fulfilled') setAccounts(accRes.value.items ?? []);
    if (prodRes.status === 'fulfilled') setProducts(prodRes.value.items ?? []);
    if (ccyRes.status === 'fulfilled') setCurrencies(ccyRes.value.items ?? []);
  }, []);

  useEffect(() => {
    void loadRefs();
  }, [loadRefs]);

  const handleSelectTab = (tab: OpsTab) => {
    setActiveTab(tab);
    const next = new URLSearchParams(searchParams);
    next.set('tab', tab);
    setSearchParams(next, { replace: true });
  };

  const tabs: { id: OpsTab; label: string; icon: typeof Wallet }[] = [
    { id: 'balances', label: '通道余额与低水位预警', icon: Wallet },
    { id: 'cost', label: '通道成本规则与试算', icon: Calculator },
    { id: 'network', label: '域名池与出口代理', icon: Globe },
    { id: 'mappings', label: '银行与错误码映射', icon: Landmark },
    { id: 'logs', label: '报文耗时与变更审计', icon: Activity },
  ];

  return (
    <div className="space-y-6 py-6">
      <PageHeader
        eyebrow={
          <Badge tone="indigo">
            <ServerCog className="h-3 w-3" />
            trade_channel · 渠道余额、成本与治理中心
          </Badge>
        }
        title="余额、成本与治理"
        subtitle="集中管理上游渠道余额水位与预警、8 场景成本试算、全集群热更新域名/代理/银行/错误码字典及 T1~T4 报文与变更审计"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels/setup')}>
              <Settings2 className="h-3.5 w-3.5" />
              一页式 MID 配置
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels')}>
              <Layers className="h-3.5 w-3.5" />
              通道列表
            </Button>
          </div>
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
              onClick={() => handleSelectTab(tab.id)}
              className={cn(
                'flex-1 min-w-[165px] inline-flex items-center justify-center gap-2 rounded-lg px-3.5 py-2 text-xs font-medium transition-all cursor-pointer',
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

      {activeTab === 'balances' && (
        <ChannelBalancesPanel channels={channels} accounts={accounts} currencies={currencies} />
      )}
      {activeTab === 'cost' && (
        <ChannelCostRulesPanel
          channels={channels}
          accounts={accounts}
          products={products}
          currencies={currencies}
        />
      )}
      {activeTab === 'network' && <ChannelNetworkPoolPanel />}
      {activeTab === 'mappings' && <ChannelDictMappingsPanel channels={channels} />}
      {activeTab === 'logs' && <ChannelLogsAuditPanel channels={channels} accounts={accounts} />}
    </div>
  );
}
