import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Building2, FolderKanban, Plus, RefreshCw, RotateCcw, ShieldCheck, Wallet } from 'lucide-react';
import { Alert, Badge, Button, Card, Input, PageHeader, PaginationBar, Select } from '@/components/ui';
import { MerchantAuditLogsPanel } from '@/components/merchants/MerchantAuditLogsPanel';
import { MerchantGroupsDrawer } from '@/components/merchants/MerchantGroupsDrawer';
import { MerchantOverviewStats } from '@/components/merchants/MerchantOverviewStats';
import { MerchantOverviewTable } from '@/components/merchants/MerchantOverviewTable';
import { MerchantStatusModal, MERCHANT_STATUS_ORDER } from '@/components/merchants/MerchantStatusModal';
import { FALLBACK_CURRENCIES, MERCHANT_STATUS_META } from '@/components/merchants/constants';
import { adminApi, type ListMerchantsOverviewResp, type MerchantGroupInfo, type MerchantInfo } from '@/lib/api';
import { cn } from '@/lib/cn';

const DEFAULT_FILTERS = {
  keyword: '',
  merchantType: 0,
  status: 0,
  groupId: 0,
  currency: '',
  agentPath: '',
};

const SOURCE_LABELS: Record<string, string> = {
  merchant_summary: '商户统计',
  ledger: '账务',
  payin: '代收',
  payout: '代付',
  channel: '通道',
};

const VIEWS = [
  { key: 'list', label: '商户档案列表', icon: Building2 },
  { key: 'logs', label: '全局操作审计日志', icon: ShieldCheck },
] as const;

export function MerchantsPage() {
  const navigate = useNavigate();
  const [view, setView] = useState<'list' | 'logs'>('list');
  const [keywordInput, setKeywordInput] = useState('');
  const [filters, setFilters] = useState(DEFAULT_FILTERS);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [overviewVersion, setOverviewVersion] = useState(0);
  const [referenceVersion, setReferenceVersion] = useState(0);

  const [overview, setOverview] = useState<ListMerchantsOverviewResp>();
  const [loading, setLoading] = useState(true);
  const [loadingReferences, setLoadingReferences] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [groups, setGroups] = useState<MerchantGroupInfo[]>([]);
  const [agents, setAgents] = useState<MerchantInfo[]>([]);
  const [currencyOptions, setCurrencyOptions] = useState(FALLBACK_CURRENCIES);

  const [showGroupsDrawer, setShowGroupsDrawer] = useState(false);
  const [statusMerchant, setStatusMerchant] = useState<MerchantInfo | null>(null);

  const setListFilters = (update: Partial<typeof DEFAULT_FILTERS>) => {
    setFilters((current) => ({ ...current, ...update }));
    setPage(1);
  };

  useEffect(() => {
    const keyword = keywordInput.trim();
    if (keyword === filters.keyword) return;
    const timer = window.setTimeout(() => {
      setFilters((current) => ({ ...current, keyword }));
      setPage(1);
    }, 300);
    return () => window.clearTimeout(timer);
  }, [keywordInput, filters.keyword]);

  useEffect(() => {
    let ignore = false;
    setLoadingReferences(true);
    void Promise.allSettled([
      adminApi.listMerchantGroups({ page: 1, page_size: 100 }),
      adminApi.listMerchants({ merchant_type: 1, page: 1, page_size: 100 }),
      adminApi.listCurrencies({ status: 1 }),
    ]).then(([groupResult, agentResult, currencyResult]) => {
      if (ignore) return;
      if (groupResult.status === 'fulfilled') setGroups(groupResult.value.items ?? []);
      if (agentResult.status === 'fulfilled') setAgents(agentResult.value.items ?? []);
      if (currencyResult.status === 'fulfilled') {
        const codes = (currencyResult.value.items ?? []).map(({ code }) => code).filter(Boolean);
        setCurrencyOptions(codes.length ? [...new Set(codes)] : FALLBACK_CURRENCIES);
      }
      setLoadingReferences(false);
    });
    return () => { ignore = true; };
  }, [referenceVersion]);

  useEffect(() => {
    let ignore = false;
    setLoading(true);
    setError('');
    const agentScope = filters.agentPath === 'DIRECT'
      ? { direct_only: true }
      : filters.agentPath ? { agent_path_id: Number(filters.agentPath) } : {};

    void adminApi.listMerchantsOverview({
      page,
      page_size: pageSize,
      merchant_type: filters.merchantType || undefined,
      status: filters.status || undefined,
      group_id: filters.groupId || undefined,
      currency: filters.currency || undefined,
      keyword: filters.keyword || undefined,
      ...agentScope,
    }).then((result) => {
      if (ignore) return;
      setOverview(result);
      const lastPage = Math.max(1, Math.ceil(result.total / pageSize));
      if (page > lastPage) setPage(lastPage);
    }).catch((err: unknown) => {
      if (ignore) return;
      setOverview(undefined);
      setError(err instanceof Error ? err.message : '加载商户列表失败');
    }).finally(() => {
      if (!ignore) setLoading(false);
    });

    return () => { ignore = true; };
  }, [page, pageSize, filters, overviewVersion]);

  const refreshAll = () => {
    setOverviewVersion((current) => current + 1);
    setReferenceVersion((current) => current + 1);
  };

  const resetFilters = () => {
    setKeywordInput('');
    setFilters(DEFAULT_FILTERS);
    setPage(1);
  };

  const items = overview?.items ?? [];
  const summary = overview?.summary;
  const degradedSources = overview?.degraded_sources ?? [];
  const summaryReady = Boolean(summary) && !degradedSources.includes('merchant_summary');
  const pendingKybId = summaryReady ? summary?.first_pending_kyb_merchant_id ?? 0 : 0;
  const refreshing = loading || loadingReferences;

  return (
    <div className="space-y-apple-lg py-apple-lg">
      <PageHeader
        eyebrow={<Badge tone="indigo" dot>DOWNSTREAM MERCHANTS &amp; AGENTS</Badge>}
        title="商户列表"
        subtitle="统一管理下游商户与代理入驻、账户余额、业务开关、KYB 合规审核、收付费率与 API 密钥；点击行打开商户全景工作台。"
        className="gap-apple-sm"
        actions={(
          <div className="flex flex-wrap items-center gap-apple-xs">
            <Button type="button" variant="secondary" size="sm" onClick={() => setShowGroupsDrawer(true)}>
              <FolderKanban className="size-apple-md" aria-hidden="true" />商户组管理 ({groups.length})
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/finance/operations')}>
              <Wallet className="size-apple-md" aria-hidden="true" />资金调拨
            </Button>
            <Button type="button" variant="secondary" size="sm" disabled={refreshing} onClick={refreshAll}>
              <RefreshCw className={cn('size-apple-md', refreshing && 'motion-safe:animate-spin')} aria-hidden="true" />刷新
            </Button>
            <Button type="button" size="sm" onClick={() => navigate('/merchants/new')}>
              <Plus className="size-apple-md" aria-hidden="true" />新增商户 / 代理
            </Button>
          </div>
        )}
      />

      {degradedSources.length > 0 && (
        <Alert tone="amber" className="px-apple-md py-apple-xs text-apple-fine-print">
          部分数据暂不可用或已回退（{degradedSources.map((source) => SOURCE_LABELS[source] ?? source).join('、')}），商户档案仍可查看。
        </Alert>
      )}
      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      <MerchantOverviewStats
        summary={summary}
        summaryReady={summaryReady}
        onFilterFrozen={() => {
          setView('list');
          setListFilters({ status: 3 });
        }}
        onReviewKyb={() => navigate(pendingKybId > 0 ? `/merchants/${pendingKybId}?tab=kyb` : '/merchants/templates?tab=kyb')}
      />

      <div
        role="group"
        aria-label="商户列表视图"
        className="inline-flex flex-wrap items-center gap-apple-xxs rounded-apple-pill bg-apple-canvas-parchment p-apple-xxs"
      >
        {VIEWS.map(({ key, label, icon: Icon }) => (
          <Button
            key={key}
            type="button"
            size="sm"
            variant={key === view ? 'primary' : 'ghost'}
            aria-pressed={key === view}
            onClick={() => setView(key)}
          >
            <Icon className="size-apple-md" aria-hidden="true" />{label}
          </Button>
        ))}
      </div>

      {view === 'logs' ? <MerchantAuditLogsPanel merchants={items.map(({ merchant }) => merchant)} /> : (
        <>
          <Card className="space-y-apple-xs p-apple-md">
            <div className="grid grid-cols-1 gap-apple-xs sm:grid-cols-2 lg:grid-cols-6">
              <Input
                type="search"
                aria-label="搜索商户号、名称或邮箱"
                placeholder="搜索商户号 / 名称 / 邮箱..."
                className="min-w-0 rounded-apple-pill px-apple-sm text-apple-caption"
                value={keywordInput}
                onChange={(event) => setKeywordInput(event.target.value)}
              />
              <Select
                aria-label="主体类型"
                value={filters.merchantType}
                onChange={(event) => setListFilters({ merchantType: Number(event.target.value) })}
              >
                <option value={0}>主体类型：全部</option>
                <option value={2}>普通商户</option>
                <option value={1}>代理商</option>
              </Select>
              <Select
                aria-label="商户状态"
                value={filters.status}
                onChange={(event) => setListFilters({ status: Number(event.target.value) })}
              >
                <option value={0}>状态：全部</option>
                {MERCHANT_STATUS_ORDER.map((value) => (
                  <option key={value} value={value}>{MERCHANT_STATUS_META[value].label}</option>
                ))}
              </Select>
              <Select
                aria-label="分组"
                value={filters.groupId}
                onChange={(event) => setListFilters({ groupId: Number(event.target.value) })}
              >
                <option value={0}>分组：全部</option>
                {groups.map((group) => <option key={group.id} value={group.id}>{group.group_name}</option>)}
              </Select>
              <Select
                aria-label="开通币种"
                value={filters.currency}
                onChange={(event) => setListFilters({ currency: event.target.value })}
              >
                <option value="">开通币种：全部</option>
                {currencyOptions.map((code) => <option key={code} value={code}>{code}</option>)}
              </Select>
              <Select
                aria-label="代理线"
                value={filters.agentPath}
                onChange={(event) => setListFilters({ agentPath: event.target.value })}
              >
                <option value="">代理线：全部</option>
                <option value="DIRECT">直属平台</option>
                {agents.map((agent) => (
                  <option key={agent.id} value={String(agent.id)}>{agent.merchant_no} · {agent.merchant_name}</option>
                ))}
              </Select>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-apple-xs text-apple-fine-print text-apple-ink-muted-48">
              <span>点击任意商户行，打开该商户的基础配置页</span>
              <Button type="button" variant="secondary" size="sm" onClick={resetFilters}>
                <RotateCcw className="size-apple-sm" aria-hidden="true" />重置筛选
              </Button>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <MerchantOverviewTable
              items={items}
              loading={loading}
              currency={filters.currency}
              error={Boolean(error)}
              onOpen={(id) => navigate(`/merchants/${id}`)}
              onConfigureAccess={(id) => navigate(`/access?merchant_id=${id}`)}
              onChangeStatus={(merchant) => {
                setNotice('');
                setStatusMerchant(merchant);
              }}
            />
            <PaginationBar
              total={overview?.total ?? 0}
              page={page}
              pageSize={pageSize}
              loading={loading}
              unit="条记录"
              onPageChange={setPage}
              onPageSizeChange={(nextSize) => {
                setPageSize(nextSize);
                setPage(1);
              }}
            />
          </Card>
        </>
      )}

      <MerchantGroupsDrawer open={showGroupsDrawer} onClose={() => setShowGroupsDrawer(false)} onChanged={refreshAll} />
      {statusMerchant && (
        <MerchantStatusModal
          merchant={statusMerchant}
          onClose={() => setStatusMerchant(null)}
          onSaved={(message) => {
            setStatusMerchant(null);
            setNotice(message);
            setOverviewVersion((current) => current + 1);
          }}
        />
      )}
    </div>
  );
}
