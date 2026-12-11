import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeft, Edit3, FolderKanban, GitBranch, Plus, Save, Trash2 } from 'lucide-react';
import { trimDecimal } from '@trade/shared';
import {
  adminApi,
  type ChannelAccountInfo,
  type ChannelProductInfo,
  type CurrencyInfo,
  type MerchantGroupInfo,
  type PaymentMethodInfo,
  type RoutePolicyBindingInfo,
  type RoutePolicyInfo,
  type RouteRuleInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Label, PercentInput, Select } from '@/components/ui';
import { cn } from '@/lib/cn';
import { decimalToPercentInput, isValidPercentInput, percentInputToDecimal } from '@/lib/percent';
import {
  deriveScopedMethods,
  distributeEqualWeights,
  getRouteStrategyOptions,
  makeRouteUid,
  reindexTargetSorts,
  reorderTargetsBySort,
  ROUTE_STRATEGY_MAP,
  validateWeightedTargets,
} from '@/lib/routing';

interface EditableGroupTarget {
  _uid: string;
  channel_product_id: string;
  weight: string;
  sort: string;
}

interface GroupRuleForm {
  rule_code: string;
  rule_name: string;
  method_code: string;
  min_amount: string;
  max_amount: string;
  strategy: number;
  enable_failover: boolean;
  custom_cb_rate_pct: string;
  consec_switch_cnt: string;
  targets: EditableGroupTarget[];
}

export function MerchantGroupRoutingPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const queryGroupId = Number(searchParams.get('group_id')) || 0;

  const [groups, setGroups] = useState<MerchantGroupInfo[]>([]);
  const [selectedGroupId, setSelectedGroupId] = useState<number>(queryGroupId);
  const [bizType, setBizType] = useState<number>(1);
  const [activeCurrency, setActiveCurrency] = useState<string>('USD');

  const [loading, setLoading] = useState(true);
  const [savingBinding, setSavingBinding] = useState(false);
  const [savingRule, setSavingRule] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [methods, setMethods] = useState<PaymentMethodInfo[]>([]);
  const [products, setProducts] = useState<ChannelProductInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [policies, setPolicies] = useState<RoutePolicyInfo[]>([]);
  const [bindings, setBindings] = useState<RoutePolicyBindingInfo[]>([]);
  const [groupRules, setGroupRules] = useState<RouteRuleInfo[]>([]);

  const [selectedPolicyId, setSelectedPolicyId] = useState<string>('0');
  const [ruleFormOpen, setRuleFormOpen] = useState(false);
  const [ruleForm, setRuleForm] = useState<GroupRuleForm | null>(null);

  useEffect(() => {
    if (queryGroupId > 0) {
      setSelectedGroupId(queryGroupId);
    }
  }, [queryGroupId]);

  const loadBase = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [grpRes, ccyRes, mtdRes, prodRes, accRes, polRes] = await Promise.all([
        adminApi.listMerchantGroups({ page: 1, page_size: 200 }),
        adminApi.listCurrencies({ status: 1 }),
        adminApi.listPaymentMethods({ status: 1 }),
        adminApi.listChannelProducts(),
        adminApi.listChannelAccounts(),
        adminApi.listRoutePolicies({ status: 1 }),
      ]);
      const grpList = grpRes.items ?? [];
      const ccyList = ccyRes.items ?? [];
      setGroups(grpList);
      setCurrencies(ccyList);
      setMethods(mtdRes.items ?? []);
      setProducts(prodRes.items ?? []);
      setAccounts(accRes.items ?? []);
      setPolicies(polRes.items ?? []);

      if (ccyList.length > 0) {
        setActiveCurrency((prev) => (ccyList.some((c) => c.code === prev) ? prev : ccyList[0].code));
      }
      if (queryGroupId === 0 && grpList.length > 0) {
        setSelectedGroupId((prev) => prev || grpList[0].id);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载基础配置失败');
    } finally {
      setLoading(false);
    }
  }, [queryGroupId]);

  const loadGroupRouting = useCallback(async (groupId: number) => {
    if (!groupId) return;
    setLoading(true);
    setError('');
    try {
      const [bindRes, ruleRes] = await Promise.all([
        adminApi.listRoutePolicyBindings({ group_id: groupId }),
        adminApi.listRouteRules({ target_type: 2, target_id: groupId }),
      ]);
      setBindings(bindRes.items ?? []);
      setGroupRules((ruleRes.items ?? []).filter((r) => !r.policy_id));
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载商户组路由配置失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadBase();
  }, [loadBase]);

  useEffect(() => {
    if (selectedGroupId > 0) {
      void loadGroupRouting(selectedGroupId);
    }
  }, [selectedGroupId, loadGroupRouting]);

  useEffect(() => {
    const matched = bindings.find(
      (b) => b.biz_type === bizType && b.currency.toUpperCase() === activeCurrency.toUpperCase() && b.status === 1,
    );
    setSelectedPolicyId(matched ? String(matched.policy_id) : '0');
  }, [bindings, bizType, activeCurrency]);

  const currentGroup = useMemo(
    () => groups.find((g) => g.id === selectedGroupId) ?? null,
    [groups, selectedGroupId],
  );
  const accountById = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);
  const productById = useMemo(() => new Map(products.map((p) => [p.id, p])), [products]);

  const currencyPolicies = useMemo(
    () =>
      policies.filter(
        (p) => p.biz_type === bizType && p.currency.toUpperCase() === activeCurrency.toUpperCase() && p.status === 1,
      ),
    [policies, bizType, activeCurrency],
  );

  const defaultPolicyForCurrency = useMemo(
    () => currencyPolicies.find((p) => p.is_default),
    [currencyPolicies],
  );

  const currentCurrencyRules = useMemo(
    () =>
      groupRules.filter(
        (r) =>
          r.biz_type === bizType &&
          (r.currency ?? '').toUpperCase() === activeCurrency.toUpperCase(),
      ),
    [groupRules, bizType, activeCurrency],
  );

  const scopedProducts = useMemo(
    () =>
      products.filter(
        (p) =>
          p.biz_type === bizType &&
          (p.currency ?? '').toUpperCase() === activeCurrency.toUpperCase() &&
          p.status !== 2,
      ),
    [products, bizType, activeCurrency],
  );

  // 严格按「当前业务方向 + 当前币种」实际已启用的通道产品推导可用支付方式
  const scopedMethods = useMemo(
    () => deriveScopedMethods(scopedProducts, methods),
    [scopedProducts, methods],
  );

  const getMethodCandidatePool = useCallback(
    (methodCode: string) => {
      const upper = methodCode.trim().toUpperCase();
      if (!upper) return [];
      return scopedProducts.filter((p) => (p.method_code ?? '').toUpperCase() === upper);
    },
    [scopedProducts],
  );

  const strategyOptions = useMemo(() => getRouteStrategyOptions(bizType), [bizType]);

  const handleGroupSwitch = (nextGroupId: number) => {
    setSelectedGroupId(nextGroupId);
    setRuleFormOpen(false);
    setRuleForm(null);
    setNotice('');
    const next = new URLSearchParams(searchParams);
    next.set('group_id', String(nextGroupId));
    setSearchParams(next, { replace: true });
  };

  const handleSaveBinding = async () => {
    if (!currentGroup) return;
    setSavingBinding(true);
    setError('');
    setNotice('');
    try {
      await adminApi.saveGroupRouteBindings({
        group_id: currentGroup.id,
        biz_type: bizType,
        currency: activeCurrency,
        policy_id: Number(selectedPolicyId) || 0,
        priority: 100,
      });
      setNotice(
        Number(selectedPolicyId) > 0
          ? `已将「${activeCurrency} ${bizType === 2 ? '代付' : '代收'}」兜底模板保存并下发`
          : `已切换为「跟随 ${activeCurrency} 全局默认模板」`,
      );
      await loadGroupRouting(currentGroup.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存分组兜底模板失败');
    } finally {
      setSavingBinding(false);
    }
  };

  const openNewGroupRule = () => {
    const firstMethod = scopedMethods[0]?.method_code || '';
    const pool = getMethodCandidatePool(firstMethod);
    const firstProd = pool[0];
    setRuleForm({
      rule_code: '',
      rule_name: '',
      method_code: firstMethod,
      min_amount: '',
      max_amount: '',
      strategy: bizType === 2 ? 8 : 2,
      enable_failover: true,
      custom_cb_rate_pct: '',
      consec_switch_cnt: '3',
      targets: firstProd
        ? [{ _uid: makeRouteUid(), channel_product_id: String(firstProd.id), weight: '100', sort: '1' }]
        : [],
    });
    setRuleFormOpen(true);
  };

  const openEditGroupRule = (r: RouteRuleInfo) => {
    setRuleForm({
      rule_code: r.rule_code,
      rule_name: r.rule_name,
      method_code: r.method_code ?? '',
      min_amount: Number(r.min_amount || 0) > 0 ? trimDecimal(r.min_amount) : '',
      max_amount: Number(r.max_amount || 0) > 0 ? trimDecimal(r.max_amount) : '',
      strategy: r.strategy || 1,
      enable_failover: r.enable_failover ?? true,
      custom_cb_rate_pct: decimalToPercentInput(r.custom_cb_rate),
      consec_switch_cnt: String(r.consec_switch_cnt && r.consec_switch_cnt > 0 ? r.consec_switch_cnt : 3),
      targets: (r.targets ?? []).map((t, idx) => ({
        _uid: makeRouteUid(),
        channel_product_id: String(t.channel_product_id),
        weight: String(t.weight ?? 100),
        sort: String(t.sort ?? idx + 1),
      })),
    });
    setRuleFormOpen(true);
  };

  const handleSaveGroupRule = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentGroup || !ruleForm) return;
    setError('');

    if (!ruleForm.method_code) {
      setError('请选择支付方式');
      return;
    }
    if (!isValidPercentInput(ruleForm.custom_cb_rate_pct, { min: 0, max: 100 })) {
      setError('独立熔断成功率需在 0~100% 之间');
      return;
    }
    if (ruleForm.targets.length === 0) {
      setError('至少选择 1 个候选上游通道产品');
      return;
    }
    if (ruleForm.strategy === 2) {
      const wCheck = validateWeightedTargets(ruleForm.targets);
      if (!wCheck.valid) {
        setError(wCheck.message ?? '加权分流权重配置不合法');
        return;
      }
    }
    const seenProd = new Set<number>();
    for (const t of ruleForm.targets) {
      const pid = Number(t.channel_product_id);
      if (!pid) {
        setError('存在未选择的候选通道产品');
        return;
      }
      if (seenProd.has(pid)) {
        setError('同一规则内每个通道产品只能添加一次');
        return;
      }
      seenProd.add(pid);
    }

    const code =
      ruleForm.rule_code.trim() ||
      `GRP_${currentGroup.id}_${bizType === 2 ? 'PO' : 'PI'}_${activeCurrency}_${Date.now() % 100000}`;
    const name =
      ruleForm.rule_name.trim() || `${currentGroup.group_name} · ${activeCurrency} ${ruleForm.method_code}`;

    setSavingRule(true);
    try {
      await adminApi.upsertRouteRule({
        rule_code: code,
        rule_name: name,
        policy_id: 0,
        biz_type: bizType,
        target_type: 2,
        target_id: currentGroup.id,
        method_code: ruleForm.method_code.trim().toUpperCase(),
        country_code: '',
        currency: activeCurrency,
        min_amount: ruleForm.min_amount.trim() || '0',
        max_amount: ruleForm.max_amount.trim() || '0',
        strategy: ruleForm.strategy,
        enable_failover: ruleForm.enable_failover,
        custom_cb_rate: percentInputToDecimal(ruleForm.custom_cb_rate_pct, '0'),
        consec_switch_cnt: Math.max(1, Math.floor(Number(ruleForm.consec_switch_cnt) || 3)),
        priority: 50,
        status: 1,
        targets: ruleForm.targets.map((t, idx) => {
          const prod = productById.get(Number(t.channel_product_id));
          return {
            channel_product_id: Number(t.channel_product_id),
            channel_account_id: prod?.channel_account_id ?? 0,
            channel_code: prod?.channel_code ?? '',
            weight:
              ruleForm.strategy === 2
                ? Math.floor(Number(t.weight))
                : Math.max(1, Math.floor(Number(t.weight) || 100)),
            sort: Math.max(1, Math.floor(Number(t.sort) || idx + 1)),
            status: 1,
          };
        }),
      });
      setRuleFormOpen(false);
      setRuleForm(null);
      setNotice(`已保存商户组专属路由规则「${name}」`);
      await loadGroupRouting(currentGroup.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存商户组专属路由失败');
    } finally {
      setSavingRule(false);
    }
  };

  const handleDeleteGroupRule = async (rule: RouteRuleInfo) => {
    if (!currentGroup || !window.confirm(`确认删除商户组专属路由「${rule.rule_name}」？`)) return;
    setError('');
    try {
      await adminApi.deleteRouteRule(rule.rule_code, '商户组路由配置移除');
      setNotice(`已删除专属路由「${rule.rule_name}」`);
      await loadGroupRouting(currentGroup.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除专属路由失败');
    }
  };

  const bizLabel = bizType === 2 ? '代付' : '代收';

  return (
    <div className="space-y-6 py-6">
      {/* 吸顶操作栏 */}
      <div className="sticky top-3 z-20 rounded-apple-lg border border-apple-hairline bg-apple-canvas/95 backdrop-blur px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/merchants')}>
            <ArrowLeft className="h-3.5 w-3.5" />
            返回商户管理
          </Button>
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-base font-semibold text-apple-ink">
                商户组收付路由配置{currentGroup ? ` · ${currentGroup.group_name}` : ''}
              </h1>
              {currentGroup && (
                <>
                  <Badge tone="indigo" className="font-mono">
                    {currentGroup.group_code}
                  </Badge>
                  <Badge tone={currentGroup.status === 1 ? 'green' : 'slate'} dot>
                    {currentGroup.status === 1 ? '启用中' : '已停用'}
                  </Badge>
                  <Badge tone="slate">{currentGroup.merchant_count ?? 0} 家商户</Badge>
                </>
              )}
            </div>
            <p className="text-xs text-apple-ink-muted-48 mt-0.5">
              按业务方向与币种分别绑定兜底策略模板，并可为指定支付方式配置优先级更高的分组专属路由
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Select
            value={selectedGroupId ? String(selectedGroupId) : ''}
            onChange={(e) => handleGroupSwitch(Number(e.target.value))}
            className="w-60 h-9 text-xs"
          >
            {groups.map((g) => (
              <option key={g.id} value={String(g.id)}>
                {g.group_name} ({g.group_code})
              </option>
            ))}
          </Select>
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels/routing')}>
            <GitBranch className="h-3.5 w-3.5" />
            管理策略模板
          </Button>
        </div>
      </div>

      {/* 优先级说明条 */}
      <Card className="px-4 py-3 bg-apple-surface-pearl flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <span className="font-semibold text-apple-ink">商户组路由裁决顺序：</span>
          <Badge tone="indigo">① 商户组专属产品路由（按币种）</Badge>
          <span className="text-apple-ink-muted-48">→</span>
          <Badge tone="cyan">② 本组在该币种绑定的策略模板</Badge>
          <span className="text-apple-ink-muted-48">→</span>
          <Badge tone="slate">③ 币种全局默认模板</Badge>
        </div>
        {loading && <span className="text-xs text-apple-ink-muted-48">同步配置中...</span>}
      </Card>

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      {!currentGroup && !loading ? (
        <Card className="p-10 text-center space-y-2">
          <FolderKanban className="h-7 w-7 text-apple-ink-muted-48 mx-auto" />
          <div className="text-sm font-semibold text-apple-ink">未找到商户分组</div>
          <p className="text-xs text-apple-ink-muted-48">请先在「商户与接入 → 商户列表 → 商户分组管理」创建商户分组。</p>
        </Card>
      ) : (
        <Card className="p-6 space-y-5">
          {/* 业务方向切换 */}
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-apple-divider-soft pb-4">
            <div className="inline-flex items-center gap-1 rounded-apple-md border border-apple-hairline bg-apple-canvas-parchment p-1">
              <button
                type="button"
                onClick={() => {
                  setBizType(1);
                  setRuleFormOpen(false);
                }}
                className={cn(
                  'rounded-apple-sm px-4 py-1.5 text-xs font-semibold transition-colors cursor-pointer',
                  bizType === 1 ? 'bg-apple-primary text-apple-on-primary' : 'text-apple-ink-muted-80 hover:text-apple-ink',
                )}
              >
                代收 PayIn 路由配置
              </button>
              <button
                type="button"
                onClick={() => {
                  setBizType(2);
                  setRuleFormOpen(false);
                }}
                className={cn(
                  'rounded-apple-sm px-4 py-1.5 text-xs font-semibold transition-colors cursor-pointer',
                  bizType === 2 ? 'bg-emerald-600 text-apple-on-primary' : 'text-apple-ink-muted-80 hover:text-apple-ink',
                )}
              >
                代付 PayOut 路由配置
              </button>
            </div>
            <span className="text-xs text-apple-ink-muted-48">
              当前仅展示并配置 <span className="font-mono font-semibold text-apple-ink">{activeCurrency}</span> 币种下的{bizLabel}策略
            </span>
          </div>

          {/* 切换配置币种 */}
          <div className="space-y-2">
            <Label>切换配置币种</Label>
            <div className="flex flex-wrap gap-1.5">
              {currencies.map((c) => {
                const ccy = c.code.toUpperCase();
                const hasBinding = bindings.some(
                  (b) => b.biz_type === bizType && b.currency.toUpperCase() === ccy && b.status === 1,
                );
                const ruleCnt = groupRules.filter(
                  (r) => r.biz_type === bizType && (r.currency ?? '').toUpperCase() === ccy,
                ).length;
                const badgeCount = (hasBinding ? 1 : 0) + ruleCnt;
                const active = activeCurrency.toUpperCase() === ccy;
                return (
                  <button
                    key={ccy}
                    type="button"
                    onClick={() => {
                      setActiveCurrency(ccy);
                      setRuleFormOpen(false);
                    }}
                    className={cn(
                      'inline-flex items-center gap-1.5 rounded-apple-pill border px-3 py-1.5 text-xs font-mono font-medium transition-colors cursor-pointer',
                      active
                        ? 'border-apple-ink bg-apple-ink text-apple-on-dark'
                        : 'border-apple-hairline bg-apple-canvas text-apple-ink-muted-80 hover:bg-apple-canvas-parchment',
                    )}
                  >
                    <span>{ccy}</span>
                    {badgeCount > 0 && (
                      <span
                        className={cn(
                          'rounded-apple-pill px-1.5 text-xs',
                          active ? 'bg-apple-primary text-apple-on-primary' : 'bg-apple-canvas-parchment text-apple-ink',
                        )}
                      >
                        {badgeCount}
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          </div>

          {/* 紧随币种切换下方：当前币种兜底策略模板 */}
          <Card className="p-4 bg-apple-surface-pearl space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <div className="text-sm font-semibold text-apple-ink">
                  {activeCurrency} {bizLabel}兜底策略模板
                </div>
                <div className="text-xs text-apple-ink-muted-48 mt-0.5">
                  当本组在 {activeCurrency} 下未配置专属产品路由时，自动按所选模板执行；选择「跟随全局默认」则会随全局默认模板动态切换
                </div>
              </div>
              <Badge tone="slate" className="font-mono">
                {currencyPolicies.length} 套可选模板
              </Badge>
            </div>

            <div className="flex flex-wrap items-center gap-3">
              <Select
                value={selectedPolicyId}
                onChange={(e) => setSelectedPolicyId(e.target.value)}
                className="flex-1 min-w-64 h-10 text-xs"
              >
                <option value="0">
                  跟随 {activeCurrency} 全局默认模板
                  {defaultPolicyForCurrency
                    ? `（当前默认：${defaultPolicyForCurrency.policy_name}）`
                    : '（尚未设置全局默认）'}
                </option>
                {currencyPolicies.map((p) => (
                  <option key={p.id} value={String(p.id)}>
                    {p.policy_name}
                    {p.is_default ? ' [全局默认]' : ''}
                  </option>
                ))}
              </Select>
              <Button type="button" size="sm" onClick={() => void handleSaveBinding()} disabled={savingBinding}>
                <Save className="h-3.5 w-3.5" />
                {savingBinding ? '保存中...' : '保存模板绑定'}
              </Button>
            </div>
          </Card>

          {/* 当前币种下的商户组专属产品路由 */}
          <div className="space-y-3 pt-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-sm font-semibold text-apple-ink">
                  {activeCurrency} {bizLabel}专属产品路由规则（高于上方模板）
                </h2>
                <p className="text-xs text-apple-ink-muted-48 mt-0.5">
                  仅针对特定支付方式/金额段做特殊通道指定时填写，未配置则自动走上方绑定的策略模板
                </p>
              </div>
              {!ruleFormOpen && (
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={openNewGroupRule}
                  disabled={scopedMethods.length === 0}
                >
                  <Plus className="h-3.5 w-3.5" />
                  新增 {activeCurrency} {bizLabel}专属规则
                </Button>
              )}
            </div>

            {ruleFormOpen && ruleForm && (
              <Card className="p-5 border-apple-primary-focus/40 bg-apple-canvas space-y-4">
                <form onSubmit={handleSaveGroupRule} className="space-y-4">
                  <div className="flex items-center justify-between border-b border-apple-divider-soft pb-2.5">
                    <span className="text-sm font-semibold text-apple-ink">
                      {ruleForm.rule_code
                        ? `编辑专属规则 · ${ruleForm.rule_code}`
                        : `新增 ${activeCurrency} ${bizLabel}专属规则`}
                    </span>
                    <Badge tone="indigo">高于策略模板</Badge>
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3">
                    <div>
                      <Label required>支付方式</Label>
                      <Select
                        value={ruleForm.method_code}
                        onChange={(e) => {
                          const nextMethod = e.target.value;
                          const nextPool = getMethodCandidatePool(nextMethod);
                          const nextPoolIds = new Set(nextPool.map((x) => String(x.id)));
                          setRuleForm((p) => {
                            if (!p) return p;
                            const kept = p.targets.filter((tg) => nextPoolIds.has(tg.channel_product_id));
                            return {
                              ...p,
                              method_code: nextMethod,
                              targets:
                                kept.length > 0
                                  ? reindexTargetSorts(kept)
                                  : nextPool[0]
                                    ? [
                                        {
                                          _uid: makeRouteUid(),
                                          channel_product_id: String(nextPool[0].id),
                                          weight: '100',
                                          sort: '1',
                                        },
                                      ]
                                    : [],
                            };
                          });
                        }}
                        className="h-9 text-xs"
                      >
                        <option value="">
                          {scopedMethods.length === 0
                            ? `暂无可用方式（请先配置 ${activeCurrency} 产品）`
                            : '请选择支付方式'}
                        </option>
                        {ruleForm.method_code &&
                          !scopedMethods.some(
                            (m) => m.method_code.toUpperCase() === ruleForm.method_code.toUpperCase(),
                          ) && (
                            <option value={ruleForm.method_code}>
                              {ruleForm.method_code}（当前暂无可用通道产品）
                            </option>
                          )}
                        {scopedMethods.map((m) => (
                          <option key={m.method_code} value={m.method_code}>
                            {m.name && m.name !== m.method_code ? `${m.name} (${m.method_code})` : m.method_code}
                          </option>
                        ))}
                      </Select>
                    </div>
                    <div>
                      <Label required>调度策略</Label>
                      <Select
                        value={String(ruleForm.strategy)}
                        onChange={(e) => setRuleForm((p) => (p ? { ...p, strategy: Number(e.target.value) } : p))}
                        className="h-9 text-xs"
                      >
                        {strategyOptions.map((opt) => (
                          <option key={opt.value} value={String(opt.value)}>
                            {opt.label}
                          </option>
                        ))}
                      </Select>
                    </div>
                    <div>
                      <Label>金额分段（留空不限）</Label>
                      <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-1.5">
                        <Input
                          value={ruleForm.min_amount}
                          onChange={(e) => setRuleForm((p) => (p ? { ...p, min_amount: e.target.value } : p))}
                          placeholder="最小"
                          className="h-9 text-xs font-mono"
                        />
                        <span className="text-xs text-apple-ink-muted-48">~</span>
                        <Input
                          value={ruleForm.max_amount}
                          onChange={(e) => setRuleForm((p) => (p ? { ...p, max_amount: e.target.value } : p))}
                          placeholder="最大"
                          className="h-9 text-xs font-mono"
                        />
                      </div>
                    </div>
                    <div>
                      <Label>{ruleForm.strategy === 7 ? '连败切换阈值（笔）' : '独立熔断成功率（可选）'}</Label>
                      {ruleForm.strategy === 7 ? (
                        <Input
                          type="number"
                          min={1}
                          value={ruleForm.consec_switch_cnt}
                          onChange={(e) => setRuleForm((p) => (p ? { ...p, consec_switch_cnt: e.target.value } : p))}
                          className="h-9 text-xs font-mono"
                        />
                      ) : (
                        <PercentInput
                          value={ruleForm.custom_cb_rate_pct}
                          onChange={(e) => setRuleForm((p) => (p ? { ...p, custom_cb_rate_pct: e.target.value } : p))}
                          placeholder="留空走全局（如 85）"
                          className="h-9 text-xs"
                        />
                      )}
                    </div>
                  </div>

                  {/* 候选通道产品池 */}
                  {(() => {
                    const methodCandidatePool = getMethodCandidatePool(ruleForm.method_code);
                    const usedProductIds = new Set(
                      ruleForm.targets.map((tg) => Number(tg.channel_product_id)).filter(Boolean),
                    );
                    const hasRemainingCandidate = methodCandidatePool.some((p) => !usedProductIds.has(p.id));
                    const weightCheck = ruleForm.strategy === 2 ? validateWeightedTargets(ruleForm.targets) : null;
                    return (
                      <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-3.5 space-y-2.5">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-xs font-semibold text-apple-ink flex items-center gap-1.5">
                              <GitBranch className="h-3.5 w-3.5 text-apple-primary" />
                              候选上游通道产品
                            </span>
                            {weightCheck && (
                              <Badge tone={weightCheck.valid ? 'green' : 'red'} className="font-mono">
                                {weightCheck.valid
                                  ? '权重合计 100 / 100'
                                  : `权重合计 ${weightCheck.total} / 100（需等于 100）`}
                              </Badge>
                            )}
                          </div>
                          <div className="flex items-center gap-1.5">
                            {ruleForm.strategy === 2 && ruleForm.targets.length > 0 && (
                              <Button
                                type="button"
                                variant="secondary"
                                size="sm"
                                onClick={() =>
                                  setRuleForm((p) =>
                                    p ? { ...p, targets: distributeEqualWeights(p.targets) } : p,
                                  )
                                }
                              >
                                均分权重
                              </Button>
                            )}
                            <Button
                              type="button"
                              variant="secondary"
                              size="sm"
                              disabled={!hasRemainingCandidate}
                              title={hasRemainingCandidate ? undefined : '当前可用通道产品已全部添加'}
                              onClick={() =>
                                setRuleForm((p) => {
                                  if (!p) return p;
                                  const pool = getMethodCandidatePool(p.method_code);
                                  const used = new Set(p.targets.map((t) => Number(t.channel_product_id)));
                                  const next = pool.find((x) => !used.has(x.id));
                                  if (!next) return p;
                                  return {
                                    ...p,
                                    targets: reindexTargetSorts([
                                      ...p.targets,
                                      {
                                        _uid: makeRouteUid(),
                                        channel_product_id: String(next.id),
                                        weight: '50',
                                        sort: String(p.targets.length + 1),
                                      },
                                    ]),
                                  };
                                })
                              }
                            >
                              <Plus className="h-3 w-3" />
                              追加通道
                            </Button>
                          </div>
                        </div>

                        {methodCandidatePool.length === 0 ? (
                          <div className="text-xs text-amber-700 py-1">
                            {ruleForm.method_code
                              ? `当前 ${activeCurrency} ${bizLabel} · ${ruleForm.method_code} 暂无已启用的通道产品`
                              : '请先选择支付方式'}
                          </div>
                        ) : (
                          <div className="space-y-2">
                            {ruleForm.targets.map((t, idx) => {
                              const takenByOthers = new Set(
                                ruleForm.targets
                                  .filter((tg) => tg._uid !== t._uid)
                                  .map((tg) => Number(tg.channel_product_id))
                                  .filter(Boolean),
                              );
                              const fallbackProd =
                                t.channel_product_id &&
                                !methodCandidatePool.some((x) => String(x.id) === t.channel_product_id)
                                  ? productById.get(Number(t.channel_product_id))
                                  : undefined;
                              return (
                                <div key={t._uid} className="grid grid-cols-1 sm:grid-cols-[1fr_8rem_auto] gap-2 items-center">
                                  <Select
                                    value={t.channel_product_id}
                                    onChange={(e) =>
                                      setRuleForm((p) =>
                                        p
                                          ? {
                                              ...p,
                                              targets: p.targets.map((tg) =>
                                                tg._uid === t._uid ? { ...tg, channel_product_id: e.target.value } : tg,
                                              ),
                                            }
                                          : p,
                                      )
                                    }
                                    className="h-9 text-xs"
                                  >
                                    <option value="">请选择通道产品</option>
                                    {t.channel_product_id &&
                                      !methodCandidatePool.some((x) => String(x.id) === t.channel_product_id) && (
                                        <option value={t.channel_product_id}>
                                          {fallbackProd
                                            ? `${fallbackProd.channel_code ?? ''} · ${fallbackProd.method_code ?? ''}（已停用或不匹配）`
                                            : `产品 #${t.channel_product_id}（不可用）`}
                                        </option>
                                      )}
                                    {methodCandidatePool.map((p) => {
                                      const acc = p.channel_account_id ? accountById.get(p.channel_account_id) : undefined;
                                      const disabled = takenByOthers.has(p.id);
                                      return (
                                        <option key={p.id} value={String(p.id)} disabled={disabled}>
                                          {p.channel_code ?? ''} · {acc?.account_name || p.account_code || ''} ·{' '}
                                          {p.method_code ?? ''}
                                          {disabled ? '（已添加）' : ''}
                                        </option>
                                      );
                                    })}
                                  </Select>
                                  <Input
                                    type="number"
                                    min={1}
                                    max={ruleForm.strategy === 2 ? 100 : undefined}
                                    step={1}
                                    value={ruleForm.strategy === 2 ? t.weight : t.sort}
                                    onChange={(e) => {
                                      const v = e.target.value;
                                      setRuleForm((p) =>
                                        p
                                          ? {
                                              ...p,
                                              targets: p.targets.map((tg) =>
                                                tg._uid === t._uid
                                                  ? ruleForm.strategy === 2
                                                    ? { ...tg, weight: v }
                                                    : { ...tg, sort: v }
                                                  : tg,
                                              ),
                                            }
                                          : p,
                                      );
                                    }}
                                    onBlur={() => {
                                      if (ruleForm.strategy === 2) return;
                                      setRuleForm((p) =>
                                        p ? { ...p, targets: reorderTargetsBySort(p.targets) } : p,
                                      );
                                    }}
                                    placeholder={ruleForm.strategy === 2 ? '权重' : `P${idx + 1}`}
                                    className="h-9 text-xs font-mono"
                                  />
                                  <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    disabled={ruleForm.targets.length <= 1}
                                    onClick={() =>
                                      setRuleForm((p) => {
                                        if (!p) return p;
                                        const nextTargets = reindexTargetSorts(p.targets.filter((tg) => tg._uid !== t._uid));
                                        if (p.strategy === 2 && nextTargets.length === 1) {
                                          nextTargets[0] = { ...nextTargets[0], weight: '100' };
                                        }
                                        return { ...p, targets: nextTargets };
                                      })
                                    }
                                  >
                                    <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                                  </Button>
                                </div>
                              );
                            })}
                          </div>
                        )}
                      </div>
                    );
                  })()}

                  <div className="flex justify-end gap-2">
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      onClick={() => {
                        setRuleFormOpen(false);
                        setRuleForm(null);
                      }}
                    >
                      取消
                    </Button>
                    <Button type="submit" size="sm" disabled={savingRule}>
                      {savingRule ? '保存中...' : '保存专属规则'}
                    </Button>
                  </div>
                </form>
              </Card>
            )}

            {currentCurrencyRules.length === 0 ? (
              <div className="rounded-apple-md border border-dashed border-apple-hairline bg-apple-surface-pearl p-8 text-center text-xs text-apple-ink-muted-48">
                当前币种 {activeCurrency} 未配置分组专属{bizLabel}产品路由，所有 {activeCurrency} {bizLabel}
                订单将按上方「{bizLabel}兜底策略模板」执行。
              </div>
            ) : (
              <div className="space-y-2.5">
                {currentCurrencyRules.map((rl) => {
                  const stMeta = ROUTE_STRATEGY_MAP[rl.strategy] ?? ROUTE_STRATEGY_MAP[1];
                  const hasMin = Number(rl.min_amount || 0) > 0;
                  const hasMax = Number(rl.max_amount || 0) > 0;
                  return (
                    <Card key={rl.rule_code} className="p-4 flex flex-wrap items-center justify-between gap-3">
                      <div className="space-y-1 min-w-0">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <Badge tone={bizType === 2 ? 'green' : 'indigo'}>{bizLabel}</Badge>
                          <span className="font-mono text-xs font-semibold text-apple-ink">{rl.method_code}</span>
                          <Badge tone="slate" className="font-mono">
                            {activeCurrency}
                          </Badge>
                          {(hasMin || hasMax) && (
                            <Badge tone="cyan" className="font-mono">
                              {hasMin ? trimDecimal(rl.min_amount) : '0'}~{hasMax ? trimDecimal(rl.max_amount) : '∞'}
                            </Badge>
                          )}
                          <Badge tone={stMeta.tone}>{stMeta.shortLabel}</Badge>
                        </div>
                        <div className="text-xs text-apple-ink-muted-80">
                          {(rl.targets ?? [])
                            .map((t) => {
                              const prod = productById.get(t.channel_product_id);
                              const acc = prod?.channel_account_id ? accountById.get(prod.channel_account_id) : undefined;
                              const label = acc?.account_name || prod?.account_code || t.channel_code;
                              return `${label}(${rl.strategy === 2 ? `${t.weight ?? 100}权` : `P${t.sort ?? 1}`})`;
                            })
                            .join(' / ')}
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        <Button type="button" variant="secondary" size="sm" onClick={() => openEditGroupRule(rl)}>
                          <Edit3 className="h-3 w-3" />
                          编辑
                        </Button>
                        <Button type="button" variant="ghost" size="sm" onClick={() => void handleDeleteGroupRule(rl)}>
                          <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                        </Button>
                      </div>
                    </Card>
                  );
                })}
              </div>
            )}
          </div>
        </Card>
      )}
    </div>
  );
}
