import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatDateTime } from '@trade/shared';
import {
  Building2,
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  FolderKanban,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldCheck,
  SlidersHorizontal,
} from 'lucide-react';
import {
  adminApi,
  type CreateMerchantResp,
  type MerchantGroupInfo,
  type MerchantInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  PageHeader,
  Select,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  copyToClipboard,
  FALLBACK_CURRENCIES,
  MERCHANT_STATUS_META,
  MERCHANT_TYPE_META,
} from '@/components/merchants/constants';
import {
  CredentialModal,
  type CredentialDisplayItem,
} from '@/components/merchants/CredentialModal';
import { CreateMerchantDrawer } from '@/components/merchants/CreateMerchantDrawer';
import { MerchantDetailDrawer } from '@/components/merchants/MerchantDetailDrawer';
import { MerchantGroupsDrawer } from '@/components/merchants/MerchantGroupsDrawer';

export function MerchantsPage() {
  const navigate = useNavigate();
  // 筛选与分页条件
  const [keywordInput, setKeywordInput] = useState('');
  const [debouncedKeyword, setDebouncedKeyword] = useState('');
  const [merchantType, setMerchantType] = useState<number>(0);
  const [statusFilter, setStatusFilter] = useState<number>(0);
  const [groupId, setGroupId] = useState<number>(0);
  const [currency, setCurrency] = useState<string>('');
  const [agentPathId, setAgentPathId] = useState<number>(0);
  const [page, setPage] = useState<number>(1);
  const [pageSize, setPageSize] = useState<number>(20);

  // 主列表状态
  const [items, setItems] = useState<MerchantInfo[]>([]);
  const [total, setTotal] = useState<number>(0);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string>('');
  const [copiedNo, setCopiedNo] = useState<string>('');

  // 引用字典数据（分组、代理线、介绍人、币种）
  const [groups, setGroups] = useState<MerchantGroupInfo[]>([]);
  const [agents, setAgents] = useState<MerchantInfo[]>([]);
  const [referrers, setReferrers] = useState<MerchantInfo[]>([]);
  const [currencyOptions, setCurrencyOptions] = useState<string[]>(FALLBACK_CURRENCIES);

  // 弹窗与抽屉状态
  const [showCreateDrawer, setShowCreateDrawer] = useState(false);
  const [showGroupsDrawer, setShowGroupsDrawer] = useState(false);
  const [selectedMerchantId, setSelectedMerchantId] = useState<number | null>(null);
  const [credentialModal, setCredentialModal] = useState<{
    open: boolean;
    title: string;
    subtitle?: string;
    items: CredentialDisplayItem[];
  }>({ open: false, title: '', items: [] });

  // 搜索防抖
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedKeyword(keywordInput.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(timer);
  }, [keywordInput]);

  const loadReferenceData = useCallback(async () => {
    const [groupRes, agentRes, refRes, curRes] = await Promise.allSettled([
      adminApi.listMerchantGroups({ page: 1, page_size: 100 }),
      adminApi.listMerchants({ merchant_type: 1, page: 1, page_size: 100 }),
      adminApi.listMerchants({ merchant_type: 3, page: 1, page_size: 100 }),
      adminApi.listCurrencies({ status: 1 }),
    ]);

    if (groupRes.status === 'fulfilled') {
      setGroups(groupRes.value.items ?? []);
    }
    if (agentRes.status === 'fulfilled') {
      setAgents(agentRes.value.items ?? []);
    }
    if (refRes.status === 'fulfilled') {
      setReferrers(refRes.value.items ?? []);
    }
    if (curRes.status === 'fulfilled') {
      const apiCodes = (curRes.value.items ?? []).map((c) => c.code).filter(Boolean);
      setCurrencyOptions(Array.from(new Set([...apiCodes, ...FALLBACK_CURRENCIES])));
    }
  }, []);

  const loadMerchants = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listMerchants({
        page,
        page_size: pageSize,
        merchant_type: merchantType || undefined,
        status: statusFilter || undefined,
        group_id: groupId || undefined,
        currency: currency || undefined,
        agent_path_id: agentPathId || undefined,
        keyword: debouncedKeyword || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载商户列表失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, merchantType, statusFilter, groupId, currency, agentPathId, debouncedKeyword]);

  useEffect(() => {
    void loadReferenceData();
  }, [loadReferenceData]);

  useEffect(() => {
    void loadMerchants();
  }, [loadMerchants]);

  const hasActiveFilters = Boolean(
    keywordInput.trim() || merchantType || statusFilter || groupId || currency || agentPathId,
  );

  const resetFilters = () => {
    setKeywordInput('');
    setDebouncedKeyword('');
    setMerchantType(0);
    setStatusFilter(0);
    setGroupId(0);
    setCurrency('');
    setAgentPathId(0);
    setPage(1);
  };

  const handleCopyNo = async (e: React.MouseEvent, no: string) => {
    e.stopPropagation();
    const ok = await copyToClipboard(no);
    if (ok) {
      setCopiedNo(no);
      window.setTimeout(() => {
        setCopiedNo((prev) => (prev === no ? '' : prev));
      }, 1500);
    }
  };

  const handleMerchantCreated = (resp: CreateMerchantResp) => {
    setShowCreateDrawer(false);
    void loadMerchants();
    void loadReferenceData();

    const m = resp.merchant;
    const init = resp.initial_user;
    if (init && (init.user_name || init.login_password || init.funds_password)) {
      setCredentialModal({
        open: true,
        title: '开户成功 · 默认主账号初始凭证',
        subtitle: m ? `${m.merchant_name} (${m.merchant_no})` : undefined,
        items: [
          ...(m ? [{ label: '商户编号', value: m.merchant_no }] : []),
          { label: '门户主账号用户名', value: init.user_name || '-' },
          { label: '初始登录密码（首次登录需强制修改）', value: init.login_password || '-' },
          { label: '初始资金密码', value: init.funds_password || '-' },
        ],
      });
    } else if (m) {
      setSelectedMerchantId(m.id);
    }
  };

  const totalPages = Math.max(1, Math.ceil(total / pageSize));

  return (
    <div className="space-y-5 py-6">
      <PageHeader
        eyebrow={
          <Badge tone="cyan" dot>
            Downstream Merchants · {total}
          </Badge>
        }
        title="下游商户 / 代理 / 介绍人"
        subtitle="管理商户主体入驻、代理层级、开通币种、商户分组及门户安全策略"
        actions={
          <>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => setShowGroupsDrawer(true)}
            >
              <FolderKanban className="h-3.5 w-3.5" />
              商户分组管理
              <Badge tone="slate" className="ml-0.5 px-1.5 py-0 text-[10px]">
                {groups.length}
              </Badge>
            </Button>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                void loadMerchants();
                void loadReferenceData();
              }}
              disabled={loading}
            >
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
              刷新
            </Button>
            <Button size="sm" onClick={() => setShowCreateDrawer(true)}>
              <Plus className="h-3.5 w-3.5" />
              新增商户 / 代理
            </Button>
          </>
        }
      />

      {error && <Alert tone="red">{error}</Alert>}

      {/* 组合筛选栏 */}
      <Card className="p-4">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-2.5">
          <div className="relative lg:col-span-2">
            <Search className="h-3.5 w-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
            <Input
              placeholder="搜索商户号 / 名称 / 邮箱..."
              value={keywordInput}
              onChange={(e) => setKeywordInput(e.target.value)}
              className="pl-8"
            />
          </div>

          <Select
            value={merchantType}
            onChange={(e) => {
              setMerchantType(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>主体类型：全部</option>
            <option value={2}>商户</option>
            <option value={1}>代理</option>
            <option value={3}>介绍人</option>
          </Select>

          <Select
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>状态：全部</option>
            <option value={1}>正常</option>
            <option value={2}>禁用</option>
            <option value={3}>冻结</option>
            <option value={5}>观察</option>
            <option value={6}>限流</option>
            <option value={4}>注销</option>
          </Select>

          <Select
            value={groupId}
            onChange={(e) => {
              setGroupId(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>分组：全部</option>
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.group_name} ({g.group_code})
              </option>
            ))}
          </Select>

          <Select
            value={currency}
            onChange={(e) => {
              setCurrency(e.target.value);
              setPage(1);
            }}
          >
            <option value="">币种：全部</option>
            {currencyOptions.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </Select>
        </div>

        {(agents.length > 0 || hasActiveFilters) && (
          <div className="mt-2.5 pt-2.5 border-t border-slate-100 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <span className="inline-flex items-center gap-1 text-xs text-slate-500">
                <SlidersHorizontal className="h-3.5 w-3.5" />
                代理线筛选：
              </span>
              <Select
                value={agentPathId}
                onChange={(e) => {
                  setAgentPathId(Number(e.target.value));
                  setPage(1);
                }}
                className="h-8 w-56 text-xs"
              >
                <option value={0}>全部代理层级</option>
                {agents.map((ag) => (
                  <option key={ag.id} value={ag.id}>
                    {ag.merchant_no} · {ag.merchant_name}
                  </option>
                ))}
              </Select>
            </div>

            {hasActiveFilters && (
              <Button variant="ghost" size="sm" onClick={resetFilters}>
                <RotateCcw className="h-3.5 w-3.5" />
                重置筛选
              </Button>
            )}
          </div>
        )}
      </Card>

      {/* 商户主表 */}
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">商户号 / 主体名称</th>
                <th className="px-4 py-3">类型 / 国家</th>
                <th className="px-4 py-3">上级代理</th>
                <th className="px-4 py-3">所属分组</th>
                <th className="px-4 py-3">开通币种</th>
                <th className="px-4 py-3">业务能力</th>
                <th className="px-4 py-3">状态</th>
                <th className="px-4 py-3">创建时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={9} className="px-4 py-12 text-center text-slate-500">
                    加载商户数据中...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={9} className="px-4 py-12 text-center text-slate-500">
                    <div className="flex flex-col items-center gap-2">
                      <Building2 className="h-7 w-7 text-slate-300" />
                      <span>暂无符合条件的商户数据</span>
                      {hasActiveFilters && (
                        <Button variant="secondary" size="sm" onClick={resetFilters}>
                          清空筛选条件
                        </Button>
                      )}
                    </div>
                  </td>
                </tr>
              ) : (
                items.map((m) => {
                  const mType = m.merchant_type ?? 2;
                  const typeMeta = MERCHANT_TYPE_META[mType] ?? {
                    label: `类型 ${mType}`,
                    tone: 'slate' as const,
                  };
                  const st = m.status ?? 1;
                  const stMeta = MERCHANT_STATUS_META[st] ?? {
                    label: `状态 ${st}`,
                    tone: 'slate' as const,
                  };
                  const mCurrencies = m.currencies ?? [];
                  const mGroups = m.groups ?? [];
                  const payin = Boolean(m.payin_enabled);
                  const payout = Boolean(m.payout_enabled);
                  const withdraw = Boolean(m.withdraw_enabled);

                  return (
                    <tr
                      key={m.id}
                      onClick={() => setSelectedMerchantId(m.id)}
                      className="hover:bg-slate-50/90 transition-colors cursor-pointer group"
                    >
                      <td className="px-4 py-3.5">
                        <div className="flex items-center gap-1.5">
                          <span className="font-mono text-xs font-semibold text-sky-700">
                            {m.merchant_no}
                          </span>
                          <button
                            type="button"
                            onClick={(e) => void handleCopyNo(e, m.merchant_no)}
                            title="复制商户号"
                            className="p-1 rounded text-slate-400 hover:text-slate-700 hover:bg-slate-100 opacity-0 group-hover:opacity-100 transition-opacity cursor-pointer"
                          >
                            {copiedNo === m.merchant_no ? (
                              <Check className="h-3 w-3 text-emerald-600" />
                            ) : (
                              <Copy className="h-3 w-3" />
                            )}
                          </button>
                        </div>
                        <div className="font-medium text-slate-900 mt-0.5 max-w-[200px] truncate">
                          {m.merchant_name}
                        </div>
                        {m.email && (
                          <div className="text-[11px] text-slate-400 truncate max-w-[200px]">
                            {m.email}
                          </div>
                        )}
                      </td>

                      <td className="px-4 py-3.5">
                        <div className="flex items-center gap-1.5 flex-wrap">
                          <Badge tone={typeMeta.tone}>{typeMeta.label}</Badge>
                          {m.country_code && <Badge tone="slate">{m.country_code}</Badge>}
                        </div>
                        {m.business_type && (
                          <div className="text-[11px] font-mono text-slate-400 mt-1">
                            {m.business_type}
                          </div>
                        )}
                      </td>

                      <td className="px-4 py-3.5 text-xs">
                        {m.agent_no ? (
                          <div>
                            <div className="font-mono text-slate-700">{m.agent_no}</div>
                            {m.agent_name && (
                              <div className="text-[11px] text-slate-400 truncate max-w-[140px]">
                                {m.agent_name}
                              </div>
                            )}
                          </div>
                        ) : (
                          <span className="text-slate-400">直属平台</span>
                        )}
                      </td>

                      <td className="px-4 py-3.5">
                        {mGroups.length === 0 ? (
                          <span className="text-xs text-slate-400">-</span>
                        ) : (
                          <div className="flex flex-wrap gap-1 max-w-[160px]">
                            {mGroups.slice(0, 2).map((g) => (
                              <Badge key={g.id} tone="indigo" className="text-[11px] px-2 py-0">
                                {g.group_name}
                              </Badge>
                            ))}
                            {mGroups.length > 2 && (
                              <Badge tone="slate" className="text-[11px] px-1.5 py-0">
                                +{mGroups.length - 2}
                              </Badge>
                            )}
                          </div>
                        )}
                      </td>

                      <td className="px-4 py-3.5">
                        {mCurrencies.length === 0 ? (
                          <span className="text-xs text-slate-400">-</span>
                        ) : (
                          <div className="flex flex-wrap gap-1 max-w-[150px]">
                            {mCurrencies.slice(0, 3).map((cur) => (
                              <span
                                key={cur}
                                className="inline-flex items-center rounded-md bg-slate-100 px-1.5 py-0.5 text-[11px] font-mono font-medium text-slate-700"
                              >
                                {cur}
                              </span>
                            ))}
                            {mCurrencies.length > 3 && (
                              <span className="inline-flex items-center rounded-md bg-slate-100 px-1.5 py-0.5 text-[11px] font-mono text-slate-500">
                                +{mCurrencies.length - 3}
                              </span>
                            )}
                          </div>
                        )}
                      </td>

                      <td className="px-4 py-3.5">
                        <div className="flex items-center gap-1 text-[11px] font-medium">
                          <span
                            title={payin ? '已开通代收' : '未开通代收'}
                            className={cn(
                              'px-1.5 py-0.5 rounded border',
                              payin
                                ? 'bg-emerald-50 text-emerald-700 border-emerald-200'
                                : 'bg-slate-50 text-slate-400 border-slate-200',
                            )}
                          >
                            收
                          </span>
                          <span
                            title={payout ? '已开通代付' : '未开通代付'}
                            className={cn(
                              'px-1.5 py-0.5 rounded border',
                              payout
                                ? 'bg-emerald-50 text-emerald-700 border-emerald-200'
                                : 'bg-slate-50 text-slate-400 border-slate-200',
                            )}
                          >
                            付
                          </span>
                          <span
                            title={withdraw ? '允许提现' : '禁止提现'}
                            className={cn(
                              'px-1.5 py-0.5 rounded border',
                              withdraw
                                ? 'bg-sky-50 text-sky-700 border-sky-200'
                                : 'bg-slate-50 text-slate-400 border-slate-200',
                            )}
                          >
                            提
                          </span>
                        </div>
                      </td>

                      <td className="px-4 py-3.5">
                        <div className="flex items-center gap-1.5">
                          <Badge tone={stMeta.tone} dot>
                            {stMeta.label}
                          </Badge>
                          {Boolean(m.enable_ip_whitelist) && (
                            <span title="已启用后台登录 IP 白名单">
                              <ShieldCheck className="h-3.5 w-3.5 text-indigo-600" />
                            </span>
                          )}
                        </div>
                      </td>

                      <td className="px-4 py-3.5 text-xs font-mono text-slate-500 whitespace-nowrap">
                        {formatDateTime(m.created_at)}
                      </td>

                      <td className="px-4 py-3.5 text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1.5">
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={(e) => {
                              e.stopPropagation();
                              navigate(`/access?merchant_id=${m.id}`);
                            }}
                          >
                            接入配置
                          </Button>
                          <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            onClick={(e) => {
                              e.stopPropagation();
                              setSelectedMerchantId(m.id);
                            }}
                          >
                            工作台
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {/* 底部分页栏 */}
        <div className="px-4 py-3 border-t border-slate-200 bg-slate-50/70 flex flex-wrap items-center justify-between gap-3 text-xs text-slate-600">
          <div className="flex items-center gap-2">
            <span>
              共 <strong className="font-mono text-slate-900">{total}</strong> 条记录
            </span>
            <span className="text-slate-300">|</span>
            <span>每页</span>
            <Select
              value={pageSize}
              onChange={(e) => {
                setPageSize(Number(e.target.value));
                setPage(1);
              }}
              className="h-7 w-20 text-xs"
            >
              <option value={20}>20</option>
              <option value={50}>50</option>
              <option value={100}>100</option>
            </Select>
          </div>

          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={page <= 1 || loading}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              <ChevronLeft className="h-3.5 w-3.5" />
              上一页
            </Button>
            <span className="font-mono px-2">
              {page} / {totalPages}
            </span>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={page >= totalPages || loading}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            >
              下一页
              <ChevronRight className="h-3.5 w-3.5" />
            </Button>
          </div>
        </div>
      </Card>

      {/* 商户详情多标签运维工作台 */}
      <MerchantDetailDrawer
        merchantId={selectedMerchantId}
        onClose={() => setSelectedMerchantId(null)}
        groups={groups}
        currencies={currencyOptions}
        referrers={referrers}
        onUpdated={() => {
          void loadMerchants();
          void loadReferenceData();
        }}
        onShowCredential={(payload) =>
          setCredentialModal({
            open: true,
            title: payload.title,
            subtitle: payload.subtitle,
            items: payload.items,
          })
        }
      />

      <CreateMerchantDrawer
        open={showCreateDrawer}
        onClose={() => setShowCreateDrawer(false)}
        groups={groups}
        agents={agents}
        currencies={currencyOptions}
        onCreated={handleMerchantCreated}
      />

      <MerchantGroupsDrawer
        open={showGroupsDrawer}
        onClose={() => setShowGroupsDrawer(false)}
        onChanged={() => {
          void loadReferenceData();
          void loadMerchants();
        }}
      />

      <CredentialModal
        open={credentialModal.open}
        onClose={() => setCredentialModal((prev) => ({ ...prev, open: false }))}
        title={credentialModal.title}
        subtitle={credentialModal.subtitle}
        items={credentialModal.items}
      />
    </div>
  );
}
