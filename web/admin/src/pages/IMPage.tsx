import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Bot,
  FileCode2,
  Megaphone,
  ShieldAlert,
  Users,
} from 'lucide-react';
import {
  adminApi,
  type IMBotInfo,
  type IMGroupInfo,
  type MerchantInfo,
} from '@/lib/api';
import { Badge, Button, PageHeader } from '@/components/ui';
import { cn } from '@/lib/cn';
import { IMBotsPanel } from '@/components/im/IMBotsPanel';
import { IMGroupsPanel } from '@/components/im/IMGroupsPanel';
import { IMBroadcastMessagesPanel } from '@/components/im/IMBroadcastMessagesPanel';
import { IMTemplatesCommandsPanel } from '@/components/im/IMTemplatesCommandsPanel';

type IMTab = 'broadcast' | 'groups' | 'bots' | 'templates';

export function IMPage() {
  const navigate = useNavigate();
  const [activeTab, setActiveTab] = useState<IMTab>('broadcast');
  const [bots, setBots] = useState<IMBotInfo[]>([]);
  const [groups, setGroups] = useState<IMGroupInfo[]>([]);
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);
  const [refreshKey, setRefreshKey] = useState(0);

  const loadRefs = useCallback(async () => {
    const [botRes, grpRes, merchRes] = await Promise.allSettled([
      adminApi.listIMBots(),
      adminApi.listIMGroups({ page: 1, page_size: 200 }),
      adminApi.listMerchants({ page: 1, page_size: 200 }),
    ]);
    if (botRes.status === 'fulfilled') setBots(botRes.value.items ?? []);
    if (grpRes.status === 'fulfilled') setGroups(grpRes.value.items ?? []);
    if (merchRes.status === 'fulfilled') setMerchants(merchRes.value.items ?? []);
  }, []);

  useEffect(() => {
    void loadRefs();
  }, [loadRefs]);

  const handleMutated = () => {
    void loadRefs();
    setRefreshKey((k) => k + 1);
  };

  const tabs: { id: IMTab; label: string; icon: typeof Megaphone }[] = [
    { id: 'broadcast', label: '商户群发与投递记录', icon: Megaphone },
    { id: 'groups', label: '告警与商户服务群', icon: Users },
    { id: 'bots', label: '机器人凭证与代理', icon: Bot },
    { id: 'templates', label: '消息模板与双向指令', icon: FileCode2 },
  ];

  return (
    <div className="space-y-6 py-6">
      <PageHeader
        eyebrow={
          <Badge tone="indigo">
            <Bot className="h-3 w-3" />
            trade_im · IM 群机器人与商户群发
          </Badge>
        }
        title="IM 机器人、告警群与商户群发通知"
        subtitle="管理 Telegram / 飞书 / Slack 机器人、告警与商户专属服务群，支持按国家多选商户批量群发（同群自动去重）与多语言模板维护"
        actions={
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/merchants')}>
            <ShieldAlert className="h-3.5 w-3.5" />
            返回商户管理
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

      {activeTab === 'broadcast' && (
        <IMBroadcastMessagesPanel groups={groups} merchants={merchants} refreshKey={refreshKey} />
      )}
      {activeTab === 'groups' && (
        <IMGroupsPanel bots={bots} merchants={merchants} onChanged={handleMutated} />
      )}
      {activeTab === 'bots' && <IMBotsPanel onChanged={handleMutated} />}
      {activeTab === 'templates' && <IMTemplatesCommandsPanel groups={groups} />}
    </div>
  );
}
