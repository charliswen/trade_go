import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRight,
  KeyRound,
  Layers,
  Plug,
  ShieldCheck,
  SlidersHorizontal,
} from 'lucide-react';
import { adminApi, type AdapterMetadata, type ChannelAccountInfo, type ChannelInfo } from '@/lib/api';
import { Alert, Badge, Button, Card, PageHeader, StatCard } from '@/components/ui';

export function OverviewPage() {
  const [adapters, setAdapters] = useState<AdapterMetadata[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    Promise.all([
      adminApi.listAdapters(),
      adminApi.listChannels({ page: 1, page_size: 20 }),
      adminApi.listChannelAccounts(),
    ])
      .then(([aRes, cRes, accRes]) => {
        setAdapters(aRes.items ?? []);
        setChannels(cRes.items ?? []);
        setAccounts(accRes.items ?? []);
      })
      .catch((err) => setError(err instanceof Error ? err.message : '加载失败'));
  }, []);

  const channelSummary = useMemo(() => {
    let prod = 0;
    let sbx = 0;
    for (const c of channels) {
      if (c.env === 2) prod++;
      else sbx++;
    }
    return { prod, sbx };
  }, [channels]);

  const encryptedCount = useMemo(() => accounts.filter((a) => a.has_credentials).length, [accounts]);

  const topologyTargets = useMemo(() => {
    if (channels.length > 0) {
      return channels.slice(0, 4).map((c) => ({
        code: c.channel_code,
        sub: `${c.adapter_code} · ${c.env === 2 ? 'PROD' : 'SANDBOX'}`,
        active: c.status === 1,
      }));
    }
    if (adapters.length > 0) {
      return adapters.slice(0, 4).map((a) => ({
        code: a.code.toUpperCase(),
        sub: `${a.name} · 适配器就绪`,
        active: true,
      }));
    }
    return [
      { code: 'PAYPLUS_SANDBOX', sub: 'payplus · 待联调', active: true },
      { code: 'CHANNEL_ROUTER', sub: '多通道智能容灾', active: true },
    ];
  }, [channels, adapters]);

  return (
    <div className="space-y-6 pb-8">
      <PageHeader
        eyebrow={
          <Badge tone="cyan" dot>
            GLOBAL ACQUIRING ENGINE · LIVE CONSOLE
          </Badge>
        }
        title="收单运营总览"
        subtitle="实时查看已注册通道适配器、上游通道、加密商户凭据（MID）与智能路由拓扑"
        actions={
          <>
            <Link to="/channels">
              <Button variant="secondary" size="sm">
                <Layers className="h-3.5 w-3.5" />
                进入通道与商户
              </Button>
            </Link>
            <Link to="/channels/setup">
              <Button size="sm">
                新建上游商户配置
                <ArrowRight className="h-3.5 w-3.5" />
              </Button>
            </Link>
          </>
        }
      />

      <section className="space-y-6">
        {error && (
          <Alert tone="amber">
            暂未连通后端 <code className="font-mono text-xs px-1 py-0.5 rounded bg-amber-100">admin_api</code>（{error}）。本地联调请运行{' '}
            <code className="font-mono text-xs px-1 py-0.5 rounded bg-amber-100">make run-admin-api</code> 与{' '}
            <code className="font-mono text-xs px-1 py-0.5 rounded bg-amber-100">channel_rpc</code>。
          </Alert>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
          <StatCard
            label="已注册通道适配器"
            value={adapters.length}
            icon={<Plug className="h-4 w-4" />}
            footer={
              <div className="flex flex-wrap gap-1.5">
                {adapters.length > 0 ? (
                  adapters.map((a) => (
                    <Badge key={a.code} tone="cyan">
                      {a.code}
                    </Badge>
                  ))
                ) : (
                  <span className="text-slate-400">等待适配器加载</span>
                )}
              </div>
            }
          />

          <StatCard
            label="已配置上游通道"
            value={channels.length}
            icon={<Layers className="h-4 w-4" />}
            badge={
              <Badge tone="green" dot>
                PROD {channelSummary.prod}
              </Badge>
            }
            footer={
              <div className="flex items-center justify-between text-slate-500">
                <span>沙盒环境: {channelSummary.sbx} 个</span>
                <Link to="/channels" className="inline-flex items-center gap-1 text-apple-primary hover:text-apple-primary-focus font-medium">
                  管理通道 <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
            }
          />

          <StatCard
            label="已接入上游商户 MID"
            value={accounts.length}
            icon={<KeyRound className="h-4 w-4" />}
            badge={
              <Badge tone="indigo">
                <ShieldCheck className="h-3 w-3" />
                AES-256
              </Badge>
            }
            footer={
              <div className="flex items-center justify-between text-slate-500">
                <span>已加密凭据: {encryptedCount} 户</span>
                <Link to="/channels" className="inline-flex items-center gap-1 text-apple-primary hover:text-apple-primary-focus font-medium">
                  查看 MID <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
            }
          />

          <StatCard
            label="上游商户配置"
            value="3 步闭环"
            icon={<SlidersHorizontal className="h-4 w-4" />}
            footer={
              <div className="flex items-center justify-between text-slate-500">
                <span>凭据 · 方式 · 成本原子保存</span>
                <Link to="/channels/setup" className="inline-flex items-center gap-1 text-apple-primary hover:text-apple-primary-focus font-medium">
                  去配置 <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </div>
            }
          />
        </div>

        <Card className="p-5 sm:p-6 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-base font-semibold text-slate-900">收单与代付路由拓扑</h2>
              <p className="text-xs text-slate-500 mt-0.5">
                下游商户支付/出款请求经 TradeGo 智能路由引擎分发至已启用的上游通道与 MID 账号
              </p>
            </div>
            <Badge tone="cyan" dot>
              实时链路视图
            </Badge>
          </div>

          <div className="overflow-x-auto">
            <RoutingTopologySvg targets={topologyTargets} />
          </div>
        </Card>
      </section>
    </div>
  );
}

function RoutingTopologySvg({
  targets,
}: {
  targets: { code: string; sub: string; active: boolean }[];
}) {
  const height = Math.max(200, targets.length * 58 + 30);
  const cy = height / 2;
  const leftNodes = [
    { y: cy - 36, title: '代收网关 (PayIn)', sub: 'Card / Apple Pay / Hosted' },
    { y: cy + 36, title: '代付引擎 (PayOut)', sub: 'SEPA / Local Wire / Bank' },
  ];

  return (
    <svg viewBox={`0 0 720 ${height}`} className="w-full min-w-[600px] h-auto max-h-[340px]" role="img" aria-label="TradeGo 收单路由拓扑">
      {leftNodes.map((n, i) => {
        const d = `M 188 ${n.y} C 250 ${n.y}, 260 ${cy}, 306 ${cy}`;
        return (
          <g key={n.title}>
            <path d={d} fill="none" stroke="var(--color-apple-hairline)" strokeWidth="1.5" />
            <path d={d} fill="none" stroke="var(--color-apple-primary)" strokeOpacity="0.65" strokeWidth="1.6" className="dash-flow" />
            <circle r="3" fill="var(--color-apple-primary)">
              <animateMotion dur={`${2.1 + i * 0.4}s`} repeatCount="indefinite" path={d} />
            </circle>
          </g>
        );
      })}

      {targets.map((t, idx) => {
        const y = ((idx + 1) * height) / (targets.length + 1);
        const d = `M 414 ${cy} C 460 ${cy}, 470 ${y}, 524 ${y}`;
        return (
          <g key={t.code}>
            <path d={d} fill="none" stroke="var(--color-apple-hairline)" strokeWidth="1.5" />
            <path
              d={d}
              fill="none"
              stroke={t.active ? 'var(--color-apple-primary)' : 'var(--color-apple-surface-chip-translucent)'}
              strokeOpacity={t.active ? '0.65' : '0.6'}
              strokeWidth="1.6"
              className={t.active ? 'dash-flow' : undefined}
            />
            {t.active && (
              <circle r="3" fill="var(--color-apple-primary-focus)">
                <animateMotion dur={`${1.8 + idx * 0.3}s`} repeatCount="indefinite" path={d} />
              </circle>
            )}
          </g>
        );
      })}

      {leftNodes.map((n) => (
        <g key={n.title} transform={`translate(10, ${n.y - 24})`}>
          <rect width="178" height="48" rx="12" fill="var(--color-apple-canvas)" stroke="var(--color-apple-hairline)" strokeWidth="1.2" />
          <circle cx="16" cy="24" r="3.5" fill="var(--color-apple-primary)" />
          <text x="28" y="21" fill="var(--color-apple-ink)" fontSize="12" fontWeight="600">
            {n.title}
          </text>
          <text x="28" y="37" fill="var(--color-apple-ink-muted-48)" fontSize="11">
            {n.sub}
          </text>
        </g>
      ))}

      <g transform={`translate(360, ${cy})`}>
        <circle r="54" fill="var(--color-apple-canvas)" stroke="var(--color-apple-ink)" strokeWidth="1.6" />
        <text x="0" y="-10" textAnchor="middle" fill="var(--color-apple-primary)" fontSize="10.5" fontWeight="600">
          SMART ROUTER
        </text>
        <text x="0" y="9" textAnchor="middle" fill="var(--color-apple-ink)" fontSize="13" fontWeight="700">
          TradeGo 核心
        </text>
        <text x="0" y="26" textAnchor="middle" fill="var(--color-apple-ink-muted-48)" fontSize="11">
          权重 · 限额 · 熔断
        </text>
      </g>

      {targets.map((t, idx) => {
        const y = ((idx + 1) * height) / (targets.length + 1);
        return (
          <g key={t.code} transform={`translate(524, ${y - 22})`}>
            <rect
              width="186"
              height="44"
              rx="12"
              fill="var(--color-apple-canvas)"
              stroke={t.active ? 'var(--color-apple-primary)' : 'var(--color-apple-hairline)'}
              strokeOpacity={t.active ? '0.35' : '1'}
              strokeWidth="1.2"
            />
            <text x="14" y="19" fill="var(--color-apple-ink)" fontSize="12" fontWeight="600">
              {t.code}
            </text>
            <text x="14" y="34" fill="var(--color-apple-ink-muted-48)" fontSize="11">
              {t.sub}
            </text>
          </g>
        );
      })}
    </svg>
  );
}
