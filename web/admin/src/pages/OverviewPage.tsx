import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRight, Layers, Plug, SlidersHorizontal } from 'lucide-react';
import { adminApi, type AdapterMetadata, type ChannelInfo } from '@/lib/api';
import { Alert, Badge, Button, Card } from '@/components/ui';

export function OverviewPage() {
  const [adapters, setAdapters] = useState<AdapterMetadata[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    Promise.all([adminApi.listAdapters(), adminApi.listChannels({ page: 1, page_size: 20 })])
      .then(([aRes, cRes]) => {
        setAdapters(aRes.items ?? []);
        setChannels(cRes.items ?? []);
      })
      .catch((err) => setError(err instanceof Error ? err.message : '加载失败'));
  }, []);

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">运营总览</h1>
          <p className="text-sm text-slate-500 mt-0.5">跨境收单与代付通道、商户及路由控制台</p>
        </div>
        <Link to="/channels/setup">
          <Button>
            <SlidersHorizontal className="h-4 w-4" />
            新建上游商户配置
          </Button>
        </Link>
      </div>

      {error && (
        <Alert tone="amber">
          暂未连通后端 `admin_api`（{error}）。本地联调请运行 `make run-admin-api` 与 `channel_rpc`。
        </Alert>
      )}

      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <Card className="p-5">
          <div className="flex items-center justify-between text-slate-500 text-xs font-medium">
            <span>已注册通道适配器</span>
            <Plug className="h-4 w-4 text-indigo-600" />
          </div>
          <div className="text-2xl font-semibold text-slate-900 mt-2">{adapters.length}</div>
          <div className="mt-2 flex flex-wrap gap-1.5">
            {adapters.map((a) => (
              <Badge key={a.code} tone="indigo">
                {a.code}
              </Badge>
            ))}
          </div>
        </Card>

        <Card className="p-5">
          <div className="flex items-center justify-between text-slate-500 text-xs font-medium">
            <span>已配置上游通道</span>
            <Layers className="h-4 w-4 text-emerald-600" />
          </div>
          <div className="text-2xl font-semibold text-slate-900 mt-2">{channels.length}</div>
          <Link to="/channels" className="mt-2 inline-flex items-center gap-1 text-xs text-indigo-600 hover:text-indigo-700 font-medium">
            进入通道管理 <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        </Card>

        <Card className="p-5">
          <div className="flex items-center justify-between text-slate-500 text-xs font-medium">
            <span>快捷入口</span>
            <SlidersHorizontal className="h-4 w-4 text-slate-500" />
          </div>
          <p className="text-xs text-slate-500 mt-2 leading-relaxed">
            一页完成上游商户 API 凭据（分组动态校验）、勾选代收/代付方式、单笔限额与默认成本费率配置。
          </p>
          <Link to="/channels/setup" className="mt-2 inline-flex items-center gap-1 text-xs text-indigo-600 hover:text-indigo-700 font-medium">
            去配置商户 <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        </Card>
      </div>
    </div>
  );
}
