import { useCallback, useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  Building2,
  FileSpreadsheet,
  Layers,
  ShieldCheck,
} from 'lucide-react';
import { adminApi, type MerchantInfo } from '@/lib/api';
import { Badge, Button, PageHeader } from '@/components/ui';
import { cn } from '@/lib/cn';
import { MerchantKYBPanel } from '@/components/merchants/MerchantKYBPanel';
import { MerchantTemplatesPanel } from '@/components/merchants/MerchantTemplatesPanel';
import { MerchantBatchTasksPanel } from '@/components/merchants/MerchantBatchTasksPanel';

type GovernanceTab = 'kyb' | 'templates' | 'batch';

function parseTab(raw: string | null): GovernanceTab {
  if (raw === 'templates' || raw === 'batch') return raw;
  return 'kyb';
}

export function MerchantTemplatesPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<GovernanceTab>(() => parseTab(searchParams.get('tab')));
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);
  const initialMerchantId = Number(searchParams.get('merchant_id') || 0) || undefined;

  useEffect(() => {
    setActiveTab(parseTab(searchParams.get('tab')));
  }, [searchParams]);

  const loadMerchants = useCallback(async () => {
    try {
      const res = await adminApi.listMerchants({ page: 1, page_size: 200 });
      setMerchants(res.items ?? []);
    } catch {
      setMerchants([]);
    }
  }, []);

  useEffect(() => {
    void loadMerchants();
  }, [loadMerchants]);

  const handleSelectTab = (tab: GovernanceTab) => {
    setActiveTab(tab);
    const next = new URLSearchParams(searchParams);
    next.set('tab', tab);
    if (tab !== 'kyb') {
      next.delete('merchant_id');
    }
    setSearchParams(next, { replace: true });
  };

  const tabs: { id: GovernanceTab; label: string; icon: typeof ShieldCheck }[] = [
    { id: 'kyb', label: 'KYB 合规审核', icon: ShieldCheck },
    { id: 'templates', label: '商户配置模板库', icon: FileSpreadsheet },
    { id: 'batch', label: '代收 / 代付批量修改', icon: Layers },
  ];

  return (
    <div className="space-y-6 py-6">
      <PageHeader
        eyebrow={
          <Badge tone="cyan">
            <FileSpreadsheet className="h-3 w-3" />
            trade_merchant · 4C 商户治理中心
          </Badge>
        }
        title="KYB 资质审核、配置模板库与批量修改"
        subtitle="企业合规档案双审留痕、开户参数模板版本管理及引用保护、代收/代付严格隔离的 Maker-Checker 批量变更"
        actions={
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/merchants')}>
            <Building2 className="h-3.5 w-3.5" />
            返回商户列表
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
              onClick={() => handleSelectTab(tab.id)}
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

      {activeTab === 'kyb' && (
        <MerchantKYBPanel merchants={merchants} initialMerchantId={initialMerchantId} />
      )}
      {activeTab === 'templates' && <MerchantTemplatesPanel />}
      {activeTab === 'batch' && <MerchantBatchTasksPanel merchants={merchants} />}
    </div>
  );
}
