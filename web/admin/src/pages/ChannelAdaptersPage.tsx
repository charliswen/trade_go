import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  Check,
  Eye,
  KeyRound,
  Layers,
  Plug,
  RefreshCw,
  Search,
  ShieldCheck,
  X,
} from 'lucide-react';
import { adminApi, type AdapterMetadata, type ChannelInfo } from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Modal,
  PageHeader,
  StatCard,
} from '@/components/ui';
import { cn } from '@/lib/cn';

type CapabilityKey = keyof NonNullable<AdapterMetadata['capabilities']>;

interface CapabilitySpec {
  key: CapabilityKey;
  label: string;
}

const CAPABILITY_SPECS: readonly CapabilitySpec[] = [
  { key: 'supports_payin', label: '代收 PayIn' },
  { key: 'supports_payout', label: '代付 PayOut' },
  { key: 'supports_refund', label: '原路退款' },
  { key: 'supports_balance', label: '上游查余额' },
  { key: 'supports_payout_receipt', label: '电子回执' },
  { key: 'supports_payout_cancel', label: '代付撤单' },
  { key: 'supports_preauth', label: '预授权' },
  { key: 'supports_reconcile', label: '自动对账' },
  { key: 'supports_partial_payin', label: '部分支付' },
  { key: 'supports_overpaid', label: '超额支付' },
  { key: 'supports_partial_payout', label: '部分代付' },
];

const FILTER_OPTIONS: readonly { key: 'all' | CapabilityKey; label: string }[] = [
  { key: 'all', label: '全部' },
  { key: 'supports_payin', label: '代收 PayIn' },
  { key: 'supports_payout', label: '代付 PayOut' },
  { key: 'supports_refund', label: '原路退款' },
  { key: 'supports_balance', label: '上游查余额' },
  { key: 'supports_payout_receipt', label: '电子回执' },
  { key: 'supports_reconcile', label: '自动对账' },
  { key: 'supports_preauth', label: '预授权' },
];

const CHANNEL_TYPE_LABELS: Record<string, string> = {
  CARD_ACQUIRER: '国际卡收单',
  LOCAL_PSP: '本地支付聚合',
  SANDBOX: '内置沙盒',
};

const GROUP_LABELS: Record<string, string> = {
  common: '通用',
  payin: '代收',
  payout: '代付',
};

function formatScopeList(items?: string[], emptyText = '未声明', wildcardLabel = '不限 (*)'): string {
  if (!items || items.length === 0) return emptyText;
  const formatted = items.map((item) => (item.trim() === '*' ? wildcardLabel : item.trim())).filter(Boolean);
  return formatted.length > 0 ? formatted.join(' / ') : emptyText;
}

function hasCapability(adapter: AdapterMetadata, key: CapabilityKey): boolean {
  return Boolean(adapter.capabilities?.[key]);
}

export function ChannelAdaptersPage() {
  const [adapters, setAdapters] = useState<AdapterMetadata[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [capFilter, setCapFilter] = useState<'all' | CapabilityKey>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [detailAdapter, setDetailAdapter] = useState<AdapterMetadata | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [adpRes, chRes] = await Promise.all([
        adminApi.listAdapters(),
        adminApi.listChannels({ page: 1, page_size: 200 }).catch(() => ({ items: [] as ChannelInfo[] })),
      ]);
      setAdapters(adpRes.items ?? []);
      setChannels(chRes.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载适配器列表失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const channelsByAdapter = useMemo(() => {
    const map = new Map<string, ChannelInfo[]>();
    for (const ch of channels) {
      const key = (ch.adapter_code || '').trim().toLowerCase();
      if (!key) continue;
      const list = map.get(key) ?? [];
      list.push(ch);
      map.set(key, list);
    }
    return map;
  }, [channels]);

  const stats = useMemo(() => {
    let payinCount = 0;
    let payoutCount = 0;
    let balanceCount = 0;
    let refundCount = 0;
    for (const a of adapters) {
      if (hasCapability(a, 'supports_payin')) payinCount++;
      if (hasCapability(a, 'supports_payout')) payoutCount++;
      if (hasCapability(a, 'supports_balance')) balanceCount++;
      if (hasCapability(a, 'supports_refund')) refundCount++;
    }
    return { payinCount, payoutCount, balanceCount, refundCount };
  }, [adapters]);

  const filteredAdapters = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return adapters.filter((a) => {
      if (capFilter !== 'all' && !hasCapability(a, capFilter)) {
        return false;
      }
      if (!q) return true;
      const haystacks = [
        a.code,
        a.name,
        a.description || '',
        a.channel_type || '',
        ...(a.supported_countries ?? []),
        ...(a.supported_currencies ?? []),
        ...(a.trade_ways ?? []).flatMap((w) => [w.method_code, w.name, w.display_name || '']),
      ];
      return haystacks.some((item) => item.toLowerCase().includes(q));
    });
  }, [adapters, capFilter, searchQuery]);

  const detailBoundChannels = detailAdapter
    ? channelsByAdapter.get(detailAdapter.code.trim().toLowerCase()) ?? []
    : [];

  return (
    <div className="space-y-6 pb-10">
      <PageHeader
        eyebrow={
          <Badge tone="cyan" dot>
            ADAPTER REGISTRY
          </Badge>
        }
        title="适配器列表"
        subtitle="展示后端 channel_rpc 自动注册的全部上游通道适配器元数据、原生能力矩阵与标准配置 Schema（只读参考）"
        actions={
          <>
            <Button type="button" variant="secondary" size="sm" disabled={loading} onClick={() => void load()}>
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
              刷新
            </Button>
            <Link to="/channels">
              <Button size="sm">
                <Layers className="h-3.5 w-3.5" />
                管理通道列表
              </Button>
            </Link>
          </>
        }
      />

      {error && <Alert tone="red">{error}</Alert>}

      {/* 汇总统计 */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        <StatCard
          label="已注册适配器"
          value={adapters.length}
          icon={<Plug className="h-4 w-4" />}
          footer={<span className="text-apple-ink-muted-48">随 channel_rpc 进程自动发现注册</span>}
        />
        <StatCard
          label="支持代收 / 代付"
          value={`${stats.payinCount} / ${stats.payoutCount}`}
          icon={<Check className="h-4 w-4" />}
          footer={<span className="text-apple-ink-muted-48">具备收单 / 出款处理能力的适配器数量</span>}
        />
        <StatCard
          label="支持查余额 / 退款"
          value={`${stats.balanceCount} / ${stats.refundCount}`}
          icon={<ShieldCheck className="h-4 w-4" />}
          footer={<span className="text-apple-ink-muted-48">支持实时余额巡检与原路退款接口</span>}
        />
        <StatCard
          label="已绑定上游通道"
          value={channels.length}
          icon={<Layers className="h-4 w-4" />}
          footer={
            <Link to="/channels" className="text-apple-primary hover:text-apple-primary-focus font-medium">
              查看全部上游通道 →
            </Link>
          }
        />
      </div>

      {/* 能力筛选 + 关键词搜索 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          {FILTER_OPTIONS.map((opt) => (
            <button
              key={opt.key}
              type="button"
              onClick={() => setCapFilter(opt.key)}
              className={cn(
                'px-3.5 py-1.5 rounded-apple-pill text-xs font-medium border transition-colors cursor-pointer',
                capFilter === opt.key
                  ? 'bg-apple-ink text-apple-on-dark border-apple-ink'
                  : 'bg-apple-canvas text-apple-ink-muted-80 border-apple-hairline hover:bg-apple-surface-pearl hover:text-apple-ink',
              )}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <div className="relative w-full sm:w-72">
          <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
          <Input
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="搜索适配器编码、名称、币种或方式..."
            className="h-9 pl-8 rounded-apple-pill"
          />
        </div>
      </div>

      {/* 适配器卡片网格 */}
      {filteredAdapters.length === 0 ? (
        <Card className="p-10 text-center text-xs text-apple-ink-muted-48">
          {loading ? '正在加载已注册适配器…' : '没有符合筛选条件的适配器'}
        </Card>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-2 2xl:grid-cols-3 gap-5">
          {filteredAdapters.map((adp) => {
            const boundChannels = channelsByAdapter.get(adp.code.trim().toLowerCase()) ?? [];
            const supportedCaps = CAPABILITY_SPECS.filter((c) => hasCapability(adp, c.key));
            const wayCount = adp.trade_ways?.length ?? 0;
            const schemaCount = adp.config_schema?.length ?? 0;
            const typeLabel = CHANNEL_TYPE_LABELS[adp.channel_type] || adp.channel_type;

            return (
              <Card key={adp.code} className="p-6 flex flex-col justify-between gap-4">
                <div className="space-y-4">
                  {/* 标题与编码 */}
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="text-base font-semibold text-apple-ink truncate">{adp.name}</h2>
                        {typeLabel && <Badge tone="slate">{typeLabel}</Badge>}
                      </div>
                      <p className="text-xs text-apple-ink-muted-48 leading-relaxed">
                        {adp.description || '已注册后端通道适配器'}
                      </p>
                    </div>
                    <span className="shrink-0 inline-flex items-center rounded-apple-pill border border-apple-primary/20 bg-apple-primary/8 px-2.5 py-0.5 font-mono text-xs font-semibold text-apple-primary">
                      {adp.code}
                    </span>
                  </div>

                  {/* 原生支持能力 */}
                  <div className="flex flex-wrap gap-1.5">
                    {supportedCaps.length === 0 ? (
                      <span className="text-xs text-apple-ink-muted-48">暂无已启用能力声明</span>
                    ) : (
                      supportedCaps.map((cap) => (
                        <span
                          key={cap.key}
                          className="inline-flex items-center gap-1 rounded-apple-pill border border-emerald-200/90 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-medium text-emerald-700"
                        >
                          <Check className="h-3 w-3 shrink-0" />
                          {cap.label}
                        </span>
                      ))
                    )}
                  </div>

                  {/* 支持范围与规格统计 */}
                  <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-3.5 space-y-2 text-xs">
                    <div className="flex items-start justify-between gap-3">
                      <span className="text-apple-ink-muted-48 shrink-0">支持国家</span>
                      <span className="font-mono text-apple-ink text-right break-words">
                        {formatScopeList(adp.supported_countries, '未限制', '全球不限 (*)')}
                      </span>
                    </div>
                    <div className="flex items-start justify-between gap-3">
                      <span className="text-apple-ink-muted-48 shrink-0">支持币种</span>
                      <span className="font-mono text-apple-ink text-right break-words">
                        {formatScopeList(adp.supported_currencies, '未限制', '全币种 (*)')}
                      </span>
                    </div>
                    <div className="pt-2 border-t border-apple-divider-soft flex flex-wrap items-center justify-between gap-2 text-[11px] text-apple-ink-muted-80 font-mono">
                      <span>内置方式: {wayCount} 种</span>
                      <span>Schema 字段: {schemaCount} 项</span>
                      <span>已绑定通道: {boundChannels.length} 个</span>
                    </div>
                  </div>
                </div>

                {/* 底部已绑定通道与查看明细 */}
                <div className="pt-3 border-t border-apple-divider-soft flex items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5 min-w-0">
                    {boundChannels.length === 0 ? (
                      <span className="text-xs text-apple-ink-muted-48">尚未绑定通道</span>
                    ) : (
                      <>
                        {boundChannels.slice(0, 2).map((ch) => (
                          <span
                            key={ch.channel_code}
                            className="inline-flex items-center rounded-apple-xs border border-apple-hairline bg-apple-canvas-parchment px-2 py-0.5 font-mono text-[11px] text-apple-ink-muted-80"
                          >
                            {ch.channel_code}
                          </span>
                        ))}
                        {boundChannels.length > 2 && (
                          <span className="text-[11px] font-mono text-apple-ink-muted-48">
                            +{boundChannels.length - 2}
                          </span>
                        )}
                      </>
                    )}
                  </div>

                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={() => setDetailAdapter(adp)}
                  >
                    <Eye className="h-3.5 w-3.5" />
                    查看明细
                  </Button>
                </div>
              </Card>
            );
          })}
        </div>
      )}

      {/* 适配器详情弹窗 */}
      <Modal
        open={!!detailAdapter}
        onClose={() => setDetailAdapter(null)}
        size="lg"
        title={detailAdapter?.name || detailAdapter?.code}
        subtitle={detailAdapter?.description || '适配器能力矩阵、内置交易方式与标准凭据 Schema'}
        badge={
          detailAdapter && (
            <Badge tone="cyan">{detailAdapter.code}</Badge>
          )
        }
        footer={
          detailAdapter && (
            <>
              <Button type="button" variant="secondary" size="sm" onClick={() => setDetailAdapter(null)}>
                关闭
              </Button>
              <Link to="/channels">
                <Button size="sm">
                  <Layers className="h-3.5 w-3.5" />
                  前往通道列表
                </Button>
              </Link>
            </>
          )
        }
      >
        {detailAdapter && (
          <div className="space-y-5">
            {/* 1. 11 项能力矩阵 */}
            <div className="space-y-2.5">
              <div className="text-xs font-semibold text-apple-ink">11 项原生能力矩阵</div>
              <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-2">
                {CAPABILITY_SPECS.map((cap) => {
                  const enabled = hasCapability(detailAdapter, cap.key);
                  return (
                    <div
                      key={cap.key}
                      className={cn(
                        'rounded-apple-md border px-3 py-2 flex items-center justify-between gap-2 text-xs',
                        enabled
                          ? 'border-emerald-200/90 bg-emerald-50/70 text-emerald-800'
                          : 'border-apple-divider-soft bg-apple-surface-pearl text-apple-ink-muted-48',
                      )}
                    >
                      <span className="font-medium truncate">{cap.label}</span>
                      {enabled ? (
                        <Check className="h-3.5 w-3.5 text-emerald-600 shrink-0" />
                      ) : (
                        <X className="h-3.5 w-3.5 text-apple-ink-muted-48 shrink-0" />
                      )}
                    </div>
                  );
                })}
              </div>
            </div>

            {/* 2. 内置交易方式清单 */}
            <div className="space-y-2.5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-apple-ink">
                  内置交易方式（TradeWays · {detailAdapter.trade_ways?.length ?? 0} 种）
                </span>
              </div>
              {!detailAdapter.trade_ways || detailAdapter.trade_ways.length === 0 ? (
                <div className="rounded-apple-md border border-dashed border-apple-hairline bg-apple-surface-pearl py-6 text-center text-xs text-apple-ink-muted-48">
                  该适配器未声明内置交易方式
                </div>
              ) : (
                <div className="overflow-x-auto rounded-apple-md border border-apple-divider-soft">
                  <table className="w-full text-left border-collapse text-xs">
                    <thead>
                      <tr className="border-b border-apple-divider-soft bg-apple-surface-pearl text-[11px] font-semibold text-apple-ink-muted-48">
                        <th className="px-3 py-2">业务域</th>
                        <th className="px-3 py-2">方式编码</th>
                        <th className="px-3 py-2">名称</th>
                        <th className="px-3 py-2">H5 领款链接</th>
                        <th className="px-3 py-2">支持国家</th>
                        <th className="px-3 py-2">支持币种</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-apple-divider-soft">
                      {detailAdapter.trade_ways.map((way) => (
                        <tr key={`${way.biz_type}_${way.method_code}`}>
                          <td className="px-3 py-2 whitespace-nowrap">
                            <Badge tone={way.biz_type === 2 ? 'green' : 'cyan'}>
                              {way.biz_type === 2 ? '代付 PayOut' : '代收 PayIn'}
                            </Badge>
                          </td>
                          <td className="px-3 py-2 font-mono font-semibold text-apple-ink whitespace-nowrap">
                            {way.method_code}
                          </td>
                          <td className="px-3 py-2 text-apple-ink-muted-80">
                            {way.display_name || way.name}
                          </td>
                          <td className="px-3 py-2 whitespace-nowrap text-apple-ink-muted-48">
                            {way.requires_claim_link ? '需要' : '不需要'}
                          </td>
                          <td className="px-3 py-2 font-mono text-apple-ink-muted-80">
                            {formatScopeList(way.supported_countries, '不限', '全球 (*)')}
                          </td>
                          <td className="px-3 py-2 font-mono text-apple-ink-muted-80">
                            {formatScopeList(way.supported_currencies, '不限', '全币种 (*)')}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>

            {/* 3. 标准配置表单 Schema */}
            <div className="space-y-2.5">
              <div className="flex items-center gap-1.5 text-xs font-semibold text-apple-ink">
                <KeyRound className="h-3.5 w-3.5 text-apple-primary" />
                标准 API 凭据 Schema（{detailAdapter.config_schema?.length ?? 0} 项）
              </div>
              {!detailAdapter.config_schema || detailAdapter.config_schema.length === 0 ? (
                <div className="rounded-apple-md border border-dashed border-apple-hairline bg-apple-surface-pearl py-6 text-center text-xs text-apple-ink-muted-48">
                  该适配器无需填写额外 API 凭据（如内置沙盒通道）
                </div>
              ) : (
                <div className="overflow-x-auto rounded-apple-md border border-apple-divider-soft">
                  <table className="w-full text-left border-collapse text-xs">
                    <thead>
                      <tr className="border-b border-apple-divider-soft bg-apple-surface-pearl text-[11px] font-semibold text-apple-ink-muted-48">
                        <th className="px-3 py-2">分组</th>
                        <th className="px-3 py-2">字段名称 / 键</th>
                        <th className="px-3 py-2">类型</th>
                        <th className="px-3 py-2">属性</th>
                        <th className="px-3 py-2">说明</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-apple-divider-soft">
                      {detailAdapter.config_schema.map((field) => (
                        <tr key={field.key}>
                          <td className="px-3 py-2 whitespace-nowrap">
                            <Badge tone="slate">
                              {GROUP_LABELS[field.group || 'common'] || field.group || '通用'}
                            </Badge>
                          </td>
                          <td className="px-3 py-2">
                            <div className="font-medium text-apple-ink">{field.name}</div>
                            <div className="font-mono text-[11px] text-apple-ink-muted-48">{field.key}</div>
                          </td>
                          <td className="px-3 py-2 font-mono text-apple-ink-muted-80 whitespace-nowrap">
                            {field.field_type || 'text'}
                          </td>
                          <td className="px-3 py-2 whitespace-nowrap">
                            <div className="flex flex-wrap gap-1">
                              {field.required && <Badge tone="amber">必填</Badge>}
                              {field.secret && <Badge tone="green">AES 加密</Badge>}
                              {!field.required && !field.secret && (
                                <span className="text-apple-ink-muted-48">可选</span>
                              )}
                            </div>
                          </td>
                          <td className="px-3 py-2 text-apple-ink-muted-80">
                            {field.description || '-'}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>

            {/* 4. 已绑定通道 */}
            <div className="space-y-2.5">
              <div className="text-xs font-semibold text-apple-ink">
                已绑定该适配器的上游通道（{detailBoundChannels.length} 个）
              </div>
              {detailBoundChannels.length === 0 ? (
                <div className="rounded-apple-md border border-dashed border-apple-hairline bg-apple-surface-pearl py-5 text-center text-xs text-apple-ink-muted-48">
                  暂无通道绑定此适配器，可在「通道列表」中新建通道并选择该适配器
                </div>
              ) : (
                <div className="overflow-x-auto rounded-apple-md border border-apple-divider-soft">
                  <table className="w-full text-left border-collapse text-xs">
                    <thead>
                      <tr className="border-b border-apple-divider-soft bg-apple-surface-pearl text-[11px] font-semibold text-apple-ink-muted-48">
                        <th className="px-3 py-2">通道编码</th>
                        <th className="px-3 py-2">通道名称</th>
                        <th className="px-3 py-2">环境</th>
                        <th className="px-3 py-2">状态</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-apple-divider-soft">
                      {detailBoundChannels.map((ch) => (
                        <tr key={ch.channel_code}>
                          <td className="px-3 py-2 font-mono font-semibold text-apple-ink">
                            {ch.channel_code}
                          </td>
                          <td className="px-3 py-2 text-apple-ink-muted-80">{ch.channel_name}</td>
                          <td className="px-3 py-2 whitespace-nowrap">
                            <Badge tone={ch.env === 2 ? 'green' : 'indigo'}>
                              {ch.env === 2 ? 'PROD' : 'SANDBOX'}
                            </Badge>
                          </td>
                          <td className="px-3 py-2 whitespace-nowrap">
                            <Badge tone={ch.status === 1 ? 'green' : ch.status === 2 ? 'amber' : 'slate'} dot>
                              {ch.status === 1 ? '启用' : ch.status === 2 ? '维护中' : '禁用'}
                            </Badge>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
