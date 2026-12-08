import { useCallback, useEffect, useMemo, useState } from 'react';
import { GitBranch, Plus, RefreshCw, Search, Trash2 } from 'lucide-react';
import {
  adminApi,
  type AccessScope,
  type ChannelPolicyInfo,
  type ChannelProductInfo,
  type MerchantAppInfo,
  type MerchantGroupInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Label, Modal, PaginationBar, Select, useClientPagination } from '@/components/ui';
import { cn } from '@/lib/cn';
import { CHANNEL_POLICY_TYPE_META, formatAppScopeLabel } from './constants';

export function AccessChannelPoliciesPanel({
  scope,
  merchantId,
  merchantLabel,
  apps,
  groups,
}: {
  scope: AccessScope;
  merchantId: number;
  merchantLabel: string;
  apps: MerchantAppInfo[];
  groups: MerchantGroupInfo[];
}) {
  const bizType = scope === 'payin' ? 1 : 2;
  const [targetType, setTargetType] = useState<1 | 2>(1);
  const [selectedGroupId, setSelectedGroupId] = useState<number>(() => groups[0]?.id ?? 0);

  const [policies, setPolicies] = useState<ChannelPolicyInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const {
    page,
    pageSize,
    total,
    pageItems: pagedPolicies,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(policies, 20);

  // 批量指派弹窗
  const [assignOpen, setAssignOpen] = useState(false);
  const [channelProducts, setChannelProducts] = useState<ChannelProductInfo[]>([]);
  const [loadingProducts, setLoadingProducts] = useState(false);
  const [productKeyword, setProductKeyword] = useState('');
  const [selectedProductIds, setSelectedProductIds] = useState<number[]>([]);
  const [assignAppId, setAssignAppId] = useState<number>(0);
  const [policyType, setPolicyType] = useState<number>(1);
  const [mode, setMode] = useState<'REPLACE' | 'APPEND'>('REPLACE');
  const [allowFailover, setAllowFailover] = useState(true);
  const [weightOverride, setWeightOverride] = useState('');
  const [dailyLimit, setDailyLimit] = useState('');
  const [monthlyLimit, setMonthlyLimit] = useState('');
  const [remark, setRemark] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState('');

  // 清空确认弹窗
  const [clearOpen, setClearOpen] = useState(false);
  const [clearing, setClearing] = useState(false);

  useEffect(() => {
    if (selectedGroupId === 0 && groups.length > 0) {
      setSelectedGroupId(groups[0].id);
    }
  }, [groups, selectedGroupId]);

  const effectiveTargetId = targetType === 1 ? merchantId : selectedGroupId;

  const loadPolicies = useCallback(async () => {
    if (!effectiveTargetId) {
      setPolicies([]);
      return;
    }
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listChannelPolicies({
        target_type: targetType,
        target_id: effectiveTargetId,
        biz_type: bizType,
      });
      setPolicies(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载通道策略失败');
    } finally {
      setLoading(false);
    }
  }, [targetType, effectiveTargetId, bizType]);

  useEffect(() => {
    resetPage();
  }, [targetType, effectiveTargetId, bizType, resetPage]);

  useEffect(() => {
    void loadPolicies();
  }, [loadPolicies]);

  const openAssignModal = async () => {
    setFormError('');
    setProductKeyword('');
    setSelectedProductIds([]);
    setAssignAppId(0);
    setPolicyType(1);
    setMode('REPLACE');
    setAllowFailover(true);
    setWeightOverride('');
    setDailyLimit('');
    setMonthlyLimit('');
    setRemark('');
    setAssignOpen(true);

    setLoadingProducts(true);
    try {
      const res = await adminApi.listChannelProducts({ biz_type: bizType, status: 1 });
      setChannelProducts(res.items ?? []);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '加载可用上游通道产品失败');
    } finally {
      setLoadingProducts(false);
    }
  };

  const filteredChannelProducts = useMemo(() => {
    const kw = productKeyword.trim().toLowerCase();
    if (!kw) return channelProducts;
    return channelProducts.filter((p) =>
      [p.product_code, p.product_name, p.channel_code, p.account_code, p.method_code, p.currency]
        .filter(Boolean)
        .some((v) => String(v).toLowerCase().includes(kw)),
    );
  }, [channelProducts, productKeyword]);

  const toggleProduct = (id: number) => {
    setSelectedProductIds((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id],
    );
  };

  const handleAssignSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!effectiveTargetId) {
      setFormError('请先选择有效的目标主体');
      return;
    }
    if (selectedProductIds.length === 0) {
      setFormError('请至少勾选一个上游通道产品');
      return;
    }
    setSubmitting(true);
    setFormError('');
    try {
      const parsedWeight = weightOverride.trim() === '' ? -1 : Number(weightOverride.trim());
      await adminApi.batchAssignChannelPolicies({
        target_type: targetType,
        target_ids: [effectiveTargetId],
        app_id: targetType === 1 ? assignAppId : 0,
        product_ids: selectedProductIds,
        policy_type: policyType,
        mode,
        allow_failover: allowFailover,
        weight_override: Number.isFinite(parsedWeight) ? parsedWeight : -1,
        daily_limit: dailyLimit.trim() || undefined,
        monthly_limit: monthlyLimit.trim() || undefined,
        remark: remark.trim() || undefined,
      });
      setAssignOpen(false);
      await loadPolicies();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '批量指派通道策略失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleClear = async () => {
    if (!effectiveTargetId) return;
    setClearing(true);
    setError('');
    try {
      await adminApi.clearChannelPolicies({
        target_type: targetType,
        target_ids: [effectiveTargetId],
        biz_type: bizType,
      });
      setClearOpen(false);
      await loadPolicies();
    } catch (err) {
      setError(err instanceof Error ? err.message : '清空通道策略失败');
    } finally {
      setClearing(false);
    }
  };

  const targetNameLabel =
    targetType === 1
      ? merchantLabel
      : (() => {
          const g = groups.find((x) => x.id === selectedGroupId);
          return g ? `分组: ${g.group_name} (${g.group_code})` : '未选择分组';
        })();

  return (
    <div className="space-y-4">
      <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-xs">
            <button
              type="button"
              onClick={() => setTargetType(1)}
              className={cn(
                'px-3 py-1.5 rounded-md font-medium cursor-pointer',
                targetType === 1 ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-600',
              )}
            >
              当前商户专属
            </button>
            <button
              type="button"
              onClick={() => setTargetType(2)}
              className={cn(
                'px-3 py-1.5 rounded-md font-medium cursor-pointer',
                targetType === 2 ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-600',
              )}
            >
              商户分组策略
            </button>
          </div>

          {targetType === 2 && (
            <Select
              value={selectedGroupId}
              onChange={(e) => setSelectedGroupId(Number(e.target.value))}
              className="h-8 w-52 text-xs"
            >
              {groups.length === 0 && <option value={0}>暂无分组</option>}
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.group_code} · {g.group_name}
                </option>
              ))}
            </Select>
          )}

          <Button type="button" variant="secondary" size="sm" onClick={() => void loadPolicies()} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
        </div>

        <div className="flex items-center gap-2">
          {policies.length > 0 && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => setClearOpen(true)}
              className="text-rose-600 hover:text-rose-700 hover:bg-rose-50"
            >
              <Trash2 className="h-3.5 w-3.5" />
              清空恢复继承
            </Button>
          )}
          <Button type="button" size="sm" disabled={!effectiveTargetId} onClick={() => void openAssignModal()}>
            <Plus className="h-3.5 w-3.5" />
            指派上游通道产品
          </Button>
        </div>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">通道产品 / 编码</th>
                <th className="px-4 py-3">通道 / 子商户 MID</th>
                <th className="px-4 py-3">方式 / 币种</th>
                <th className="px-4 py-3">应用维度</th>
                <th className="px-4 py-3">策略模式 / 容灾</th>
                <th className="px-4 py-3">权重 / 日月限额</th>
                <th className="px-4 py-3">备注</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={7} className="px-4 py-10 text-center text-slate-500">
                    加载通道策略中...
                  </td>
                </tr>
              ) : policies.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-12 text-center text-slate-500">
                    <div className="flex flex-col items-center gap-2">
                      <GitBranch className="h-6 w-6 text-slate-300" />
                      <span>暂无专属通道策略，默认按平台智能路由与分组/代理规则执行。</span>
                    </div>
                  </td>
                </tr>
              ) : (
                pagedPolicies.map((p) => {
                  const ptMeta = CHANNEL_POLICY_TYPE_META[p.policy_type ?? 1] ?? {
                    label: `类型 ${p.policy_type}`,
                    tone: 'slate' as const,
                  };
                  return (
                    <tr key={p.id} className="hover:bg-slate-50/80 transition-colors">
                      <td className="px-4 py-3">
                        <div className="text-xs font-medium text-slate-900">
                          {p.product_name || p.product_code || `产品 #${p.channel_product_id}`}
                        </div>
                        <div className="text-[11px] font-mono text-slate-500">{p.product_code || '-'}</div>
                      </td>
                      <td className="px-4 py-3 text-xs">
                        <div className="font-mono font-medium text-slate-800">{p.channel_code || '-'}</div>
                        <div className="font-mono text-slate-500">{p.account_code || '-'}</div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1">
                          <Badge tone="indigo">{p.method_code || '-'}</Badge>
                          <Badge tone="cyan">{p.currency || '-'}</Badge>
                        </div>
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-700">
                        {targetType === 1 ? formatAppScopeLabel(p.app_id, apps) : '分组全量生效'}
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5">
                          <Badge tone={ptMeta.tone}>{ptMeta.label}</Badge>
                          <Badge tone={Boolean(p.allow_failover) ? 'green' : 'slate'}>
                            {Boolean(p.allow_failover) ? '允许容灾切换' : '禁止切换'}
                          </Badge>
                        </div>
                      </td>
                      <td className="px-4 py-3 text-xs font-mono text-slate-700">
                        <div>权重: {(p.weight_override ?? -1) >= 0 ? p.weight_override : '默认'}</div>
                        <div className="text-[11px] text-slate-500">
                          日:{p.daily_limit || '不限'} / 月:{p.monthly_limit || '不限'}
                        </div>
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-500">{p.remark || '-'}</td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
        <PaginationBar
          total={total}
          page={page}
          pageSize={pageSize}
          loading={loading}
          unit="条通道策略"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      {/* 批量指派通道产品弹窗 */}
      <Modal
        open={assignOpen}
        onClose={() => !submitting && setAssignOpen(false)}
        size="lg"
        title={`指派${scope === 'payin' ? '代收' : '代付'}上游通道产品`}
        subtitle={targetNameLabel}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setAssignOpen(false)} disabled={submitting}>
              取消
            </Button>
            <Button type="submit" form="batch-assign-channel-policies-form" size="sm" disabled={submitting}>
              {submitting ? '提交中...' : `确认指派 (${selectedProductIds.length})`}
            </Button>
          </>
        }
      >
        <form id="batch-assign-channel-policies-form" onSubmit={handleAssignSubmit} className="space-y-4">
          {formError && <Alert tone="red">{formError}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label>策略类型</Label>
              <Select value={policyType} onChange={(e) => setPolicyType(Number(e.target.value))}>
                <option value={1}>白名单池（允许使用）</option>
                <option value={2}>黑名单（禁止路由）</option>
                <option value={3}>权重覆盖</option>
                <option value={4}>锁定通道禁切换</option>
              </Select>
            </div>
            <div>
              <Label>写入模式</Label>
              <Select value={mode} onChange={(e) => setMode(e.target.value as 'REPLACE' | 'APPEND')}>
                <option value="REPLACE">REPLACE（替换涉及方式+币种）</option>
                <option value="APPEND">APPEND（增量追加）</option>
              </Select>
            </div>
            {targetType === 1 && (
              <div>
                <Label>应用维度</Label>
                <Select value={assignAppId} onChange={(e) => setAssignAppId(Number(e.target.value))}>
                  <option value={0}>商户全局默认 (app_id=0)</option>
                  {apps.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.app_name} ({a.app_no})
                    </option>
                  ))}
                </Select>
              </div>
            )}
            <div>
              <Label>权重覆盖（留空不覆盖）</Label>
              <Input
                value={weightOverride}
                onChange={(e) => setWeightOverride(e.target.value)}
                placeholder="-1 / 留空"
                className="font-mono"
              />
            </div>
            <div>
              <Label>日限额（可选）</Label>
              <Input
                value={dailyLimit}
                onChange={(e) => setDailyLimit(e.target.value)}
                placeholder="0 不限"
                className="font-mono"
              />
            </div>
            <div>
              <Label>月限额（可选）</Label>
              <Input
                value={monthlyLimit}
                onChange={(e) => setMonthlyLimit(e.target.value)}
                placeholder="0 不限"
                className="font-mono"
              />
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3">
            <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
              <input
                type="checkbox"
                checked={allowFailover}
                onChange={(e) => setAllowFailover(e.target.checked)}
                className="h-4 w-4 accent-slate-900"
              />
              允许在白名单池内自动容灾切通道 (allow_failover)
            </label>
            <Input
              value={remark}
              onChange={(e) => setRemark(e.target.value)}
              placeholder="策略备注（可选）"
              className="w-64"
            />
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between gap-2">
              <Label required className="mb-0">
                勾选{scope === 'payin' ? '代收' : '代付'}上游通道产品（可多选不同限额档位）
              </Label>
              <div className="relative w-64">
                <Search className="h-3.5 w-3.5 text-slate-400 absolute left-2.5 top-2.5" />
                <Input
                  value={productKeyword}
                  onChange={(e) => setProductKeyword(e.target.value)}
                  placeholder="筛选产品/通道/方式/币种..."
                  className="pl-8 h-8 text-xs"
                />
              </div>
            </div>

            <div className="max-h-[42vh] min-h-[240px] overflow-y-auto rounded-xl border border-slate-200 divide-y divide-slate-100">
              {loadingProducts ? (
                <div className="p-6 text-center text-xs text-slate-500">正在加载启用通道产品...</div>
              ) : filteredChannelProducts.length === 0 ? (
                <div className="p-6 text-center text-xs text-slate-500">暂无匹配的上游通道产品</div>
              ) : (
                filteredChannelProducts.map((prod) => {
                  const checked = selectedProductIds.includes(prod.id);
                  return (
                    <label
                      key={prod.id}
                      className={cn(
                        'flex items-center justify-between gap-3 px-3.5 py-2.5 text-xs cursor-pointer transition-colors',
                        checked ? 'bg-sky-50/70' : 'hover:bg-slate-50',
                      )}
                    >
                      <div className="flex items-center gap-2.5 min-w-0">
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() => toggleProduct(prod.id)}
                          className="h-4 w-4 accent-slate-900"
                        />
                        <div className="min-w-0">
                          <div className="font-medium text-slate-900">
                            {prod.product_name || prod.product_code}{' '}
                            <span className="font-mono text-slate-500">({prod.product_code})</span>
                          </div>
                          <div className="text-[11px] text-slate-500 font-mono">
                            {prod.channel_code} / {prod.account_code} · 限额 {prod.min_amount || '0'} ~{' '}
                            {Number(prod.max_amount || 0) > 0 ? prod.max_amount : '不限'}
                          </div>
                        </div>
                      </div>
                      <div className="flex items-center gap-1 shrink-0">
                        <Badge tone="indigo">{prod.method_code}</Badge>
                        <Badge tone="cyan">{prod.currency}</Badge>
                      </div>
                    </label>
                  );
                })
              )}
            </div>
          </div>
        </form>
      </Modal>

      <Modal
        open={clearOpen}
        onClose={() => !clearing && setClearOpen(false)}
        size="md"
        title="确认清空专属通道策略？"
        subtitle={targetNameLabel}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setClearOpen(false)}>
              取消
            </Button>
            <Button type="button" variant="danger" size="sm" disabled={clearing} onClick={() => void handleClear()}>
              {clearing ? '清空中...' : '确认清空'}
            </Button>
          </>
        }
      >
        <p className="text-sm text-slate-600">
          清空后将删除该主体在【{scope === 'payin' ? '代收' : '代付'}】下的全部专属通道绑定，并立即恢复继承上级代理或平台默认智能路由规则。
        </p>
      </Modal>
    </div>
  );
}
