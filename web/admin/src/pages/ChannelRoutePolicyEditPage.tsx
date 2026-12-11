import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeft, GitBranch, Plus, Save, ShieldCheck, Trash2 } from 'lucide-react';
import { trimDecimal } from '@trade/shared';
import {
  adminApi,
  type ChannelAccountInfo,
  type ChannelProductInfo,
  type CurrencyInfo,
  type PaymentMethodInfo,
  type RoutePolicyInfo,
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
  validateWeightedTargets,
} from '@/lib/routing';

interface EditableTarget {
  _uid: string;
  channel_product_id: string;
  weight: string;
  sort: string;
}

interface EditablePolicyRule {
  _uid: string;
  rule_code: string;
  method_code: string;
  min_amount: string;
  max_amount: string;
  strategy: number;
  custom_cb_rate_pct: string;
  consec_switch_cnt: string;
  status: number;
  targets: EditableTarget[];
}

function AppleToggle({
  checked,
  onChange,
  disabled,
  label,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
  label: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        'relative inline-flex h-5 w-9 shrink-0 items-center rounded-apple-pill border transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed',
        checked ? 'bg-apple-primary border-apple-primary' : 'bg-apple-surface-chip-translucent border-apple-hairline',
      )}
    >
      <span
        className={cn(
          'inline-block h-4 w-4 rounded-apple-full bg-apple-canvas transition-transform',
          checked ? 'translate-x-4' : 'translate-x-0.5',
        )}
      />
    </button>
  );
}

export function ChannelRoutePolicyEditPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const editCode = (searchParams.get('code') ?? '').trim();
  const initBiz = Number(searchParams.get('biz')) === 2 ? 2 : 1;
  const initCcy = (searchParams.get('currency') ?? 'USD').trim().toUpperCase();

  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [methods, setMethods] = useState<PaymentMethodInfo[]>([]);
  const [products, setProducts] = useState<ChannelProductInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);

  const [policyCode, setPolicyCode] = useState('');
  const [policyName, setPolicyName] = useState('');
  const [bizType, setBizType] = useState<number>(initBiz);
  const [currency, setCurrency] = useState<string>(initCcy);
  const [status, setStatus] = useState<number>(1);
  const [isDefault, setIsDefault] = useState<boolean>(false);
  const [description, setDescription] = useState('');

  const [checkProductScope, setCheckProductScope] = useState(true);
  const [skipOpenCB, setSkipOpenCB] = useState(true);
  const [skipLimitExceeded, setSkipLimitExceeded] = useState(true);
  const [skipOffHours, setSkipOffHours] = useState(true);
  const [skipLowBalance, setSkipLowBalance] = useState(true);
  const [preferDrainPayout, setPreferDrainPayout] = useState(true);
  const [autoFailover, setAutoFailover] = useState(true);
  const [maxFailoverRetries, setMaxFailoverRetries] = useState('2');

  const [rules, setRules] = useState<EditablePolicyRule[]>([]);

  const accountById = useMemo(() => {
    const map = new Map<number, ChannelAccountInfo>();
    accounts.forEach((a) => map.set(a.id, a));
    return map;
  }, [accounts]);

  const hydrateFromPolicy = useCallback((p: RoutePolicyInfo) => {
    setPolicyCode(p.policy_code);
    setPolicyName(p.policy_name);
    setBizType(p.biz_type === 2 ? 2 : 1);
    setCurrency(p.currency || 'USD');
    setStatus(p.status === 2 ? 2 : 1);
    setIsDefault(Boolean(p.is_default));
    setDescription(p.description ?? '');
    setCheckProductScope(p.check_product_scope ?? true);
    setSkipOpenCB(Boolean(p.skip_open_cb));
    setSkipLimitExceeded(Boolean(p.skip_limit_exceeded));
    setSkipOffHours(Boolean(p.skip_off_hours));
    setSkipLowBalance(Boolean(p.skip_low_balance));
    setPreferDrainPayout(p.prefer_drain_payout ?? true);
    setAutoFailover(Boolean(p.auto_failover));
    setMaxFailoverRetries(String(p.max_failover_retries ?? 2));
    setRules(
      (p.rules ?? []).map((r) => ({
        _uid: makeRouteUid(),
        rule_code: r.rule_code,
        method_code: r.method_code ?? '',
        min_amount: Number(r.min_amount || 0) > 0 ? trimDecimal(r.min_amount) : '',
        max_amount: Number(r.max_amount || 0) > 0 ? trimDecimal(r.max_amount) : '',
        strategy: r.strategy || 1,
        custom_cb_rate_pct: decimalToPercentInput(r.custom_cb_rate),
        consec_switch_cnt: String(r.consec_switch_cnt && r.consec_switch_cnt > 0 ? r.consec_switch_cnt : 3),
        status: r.status ?? 1,
        targets: (r.targets ?? []).map((t, idx) => ({
          _uid: makeRouteUid(),
          channel_product_id: String(t.channel_product_id),
          weight: String(t.weight ?? 100),
          sort: String(t.sort ?? idx + 1),
        })),
      })),
    );
  }, []);

  useEffect(() => {
    let active = true;
    const load = async () => {
      setLoading(true);
      setError('');
      try {
        const [ccyRes, mtdRes, prodRes, accRes, polRes] = await Promise.all([
          adminApi.listCurrencies({ status: 1 }),
          adminApi.listPaymentMethods({ status: 1 }),
          adminApi.listChannelProducts(),
          adminApi.listChannelAccounts(),
          editCode ? adminApi.listRoutePolicies() : Promise.resolve({ items: [] as RoutePolicyInfo[] }),
        ]);
        if (!active) return;

        const ccyList = ccyRes.items ?? [];
        setCurrencies(ccyList);
        setMethods(mtdRes.items ?? []);
        setProducts(prodRes.items ?? []);
        setAccounts(accRes.items ?? []);

        if (editCode) {
          const found = (polRes.items ?? []).find((x) => x.policy_code === editCode);
          if (!found) {
            setError(`未找到策略模板 ${editCode}`);
          } else {
            hydrateFromPolicy(found);
          }
        } else if (!ccyList.some((c) => c.code === initCcy) && ccyList.length > 0) {
          setCurrency(ccyList[0].code);
        }
      } catch (err) {
        if (!active) return;
        setError(err instanceof Error ? err.message : '加载策略模板编辑数据失败');
      } finally {
        if (active) setLoading(false);
      }
    };
    void load();
    return () => {
      active = false;
    };
  }, [editCode, hydrateFromPolicy, initCcy]);

  useEffect(() => {
    if (!editCode) {
      setBizType(initBiz);
      setSkipLowBalance(initBiz === 2);
    }
  }, [editCode, initBiz]);

  // 当前业务方向 & 币种下已启用的通道产品池
  const scopedProducts = useMemo(() => {
    return products.filter(
      (p) =>
        p.biz_type === bizType &&
        (p.currency ?? '').toUpperCase() === currency.toUpperCase() &&
        p.status !== 2,
    );
  }, [products, bizType, currency]);

  // 严格按「当前业务方向 + 当前币种」实际已配置的通道产品推导可用支付方式
  const scopedMethods = useMemo(
    () => deriveScopedMethods(scopedProducts, methods),
    [scopedProducts, methods],
  );

  const productById = useMemo(() => {
    const map = new Map<number, ChannelProductInfo>();
    products.forEach((p) => map.set(p.id, p));
    return map;
  }, [products]);

  const strategyOptions = useMemo(() => getRouteStrategyOptions(bizType), [bizType]);

  const formatProductOptionLabel = (p: ChannelProductInfo) => {
    const acc = p.channel_account_id ? accountById.get(p.channel_account_id) : undefined;
    const minStr = Number(p.min_amount || 0) > 0 ? trimDecimal(p.min_amount) : '0';
    const maxStr = Number(p.max_amount || 0) > 0 ? trimDecimal(p.max_amount) : '∞';
    return `${p.channel_code ?? ''} · ${acc?.account_name || p.account_code || ''} · ${p.method_code ?? ''} (${minStr}~${maxStr} ${p.currency ?? ''})`;
  };

  const getCandidatePoolForMethod = (methodCode: string) => {
    const upper = methodCode.trim().toUpperCase();
    if (!upper) return [];
    return scopedProducts.filter((p) => (p.method_code ?? '').toUpperCase() === upper);
  };

  const handleCurrencyChange = (nextCcy: string) => {
    setCurrency(nextCcy);
    const nextProducts = products.filter(
      (p) =>
        p.biz_type === bizType &&
        (p.currency ?? '').toUpperCase() === nextCcy.toUpperCase() &&
        p.status !== 2,
    );
    const nextMethodSet = new Set(
      deriveScopedMethods(nextProducts, methods).map((m) => m.method_code.toUpperCase()),
    );
    setRules((prev) =>
      prev.map((rule) => {
        const upperMethod = rule.method_code.trim().toUpperCase();
        if (!upperMethod || !nextMethodSet.has(upperMethod)) {
          return { ...rule, method_code: '', targets: [] };
        }
        const nextPool = nextProducts.filter((p) => (p.method_code ?? '').toUpperCase() === upperMethod);
        const nextPoolIds = new Set(nextPool.map((p) => String(p.id)));
        const keptTargets = rule.targets.filter((t) => nextPoolIds.has(t.channel_product_id));
        if (keptTargets.length > 0) {
          return { ...rule, targets: reindexTargetSorts(keptTargets) };
        }
        return {
          ...rule,
          targets: nextPool[0]
            ? [{ _uid: makeRouteUid(), channel_product_id: String(nextPool[0].id), weight: '100', sort: '1' }]
            : [],
        };
      }),
    );
  };

  const handleAddRule = () => {
    const usedMethods = new Set(rules.map((r) => r.method_code.toUpperCase()));
    const preferredMethod =
      scopedMethods.find((m) => !usedMethods.has(m.method_code.toUpperCase()))?.method_code ||
      scopedMethods[0]?.method_code ||
      '';
    const pool = getCandidatePoolForMethod(preferredMethod);
    const defaultProd = pool[0];

    setRules((prev) => [
      ...prev,
      {
        _uid: makeRouteUid(),
        rule_code: '',
        method_code: preferredMethod,
        min_amount: '',
        max_amount: '',
        strategy: bizType === 2 ? 8 : 2,
        custom_cb_rate_pct: '',
        consec_switch_cnt: '3',
        status: 1,
        targets: defaultProd
          ? [{ _uid: makeRouteUid(), channel_product_id: String(defaultProd.id), weight: '100', sort: '1' }]
          : [],
      },
    ]);
  };

  const handleAddTarget = (ruleUid: string, methodCode: string) => {
    setRules((prev) =>
      prev.map((r) => {
        if (r._uid !== ruleUid) return r;
        const pool = getCandidatePoolForMethod(methodCode);
        const usedIds = new Set(r.targets.map((t) => Number(t.channel_product_id)));
        const nextProd = pool.find((p) => !usedIds.has(p.id));
        if (!nextProd) return r;
        return {
          ...r,
          targets: reindexTargetSorts([
            ...r.targets,
            {
              _uid: makeRouteUid(),
              channel_product_id: String(nextProd.id),
              weight: '50',
              sort: String(r.targets.length + 1),
            },
          ]),
        };
      }),
    );
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    const name = policyName.trim();
    if (!name) {
      setError('请填写策略模板名称');
      return;
    }
    if (!currency.trim()) {
      setError('请选择所属币种');
      return;
    }
    if (isDefault && status !== 1) {
      setError('默认兜底模板必须保持启用状态');
      return;
    }

    for (let i = 0; i < rules.length; i++) {
      const r = rules[i];
      if (!r.method_code.trim()) {
        setError(`第 ${i + 1} 条规则请选择支付方式`);
        return;
      }
      if (!isValidPercentInput(r.custom_cb_rate_pct, { min: 0, max: 100 })) {
        setError(`第 ${i + 1} 条规则的独立熔断成功率需在 0~100% 之间`);
        return;
      }
      if (r.targets.length === 0) {
        setError(`第 ${i + 1} 条规则 (${r.method_code}) 至少需要配置 1 个候选上游通道产品`);
        return;
      }
      if (r.strategy === 2) {
        const wCheck = validateWeightedTargets(r.targets);
        if (!wCheck.valid) {
          setError(`第 ${i + 1} 条规则 (${r.method_code})：${wCheck.message}`);
          return;
        }
      }
      const seenProd = new Set<number>();
      for (const t of r.targets) {
        const pid = Number(t.channel_product_id);
        if (!pid) {
          setError(`第 ${i + 1} 条规则存在未选择的候选通道产品`);
          return;
        }
        if (seenProd.has(pid)) {
          setError(`第 ${i + 1} 条规则存在重复的候选通道产品`);
          return;
        }
        seenProd.add(pid);
      }
    }

    setSaving(true);
    try {
      await adminApi.upsertRoutePolicy({
        policy_code: policyCode || undefined,
        policy_name: name,
        biz_type: bizType,
        currency: currency.trim().toUpperCase(),
        is_default: isDefault,
        check_product_scope: checkProductScope,
        skip_open_cb: skipOpenCB,
        skip_limit_exceeded: skipLimitExceeded,
        skip_off_hours: skipOffHours,
        skip_low_balance: skipLowBalance,
        prefer_drain_payout: preferDrainPayout,
        auto_failover: autoFailover,
        max_failover_retries: autoFailover ? Math.max(1, Math.floor(Number(maxFailoverRetries) || 2)) : 0,
        status,
        description: description.trim(),
        rules: rules.map((r, idx) => ({
          rule_code: r.rule_code || undefined,
          rule_name: `${name} · ${r.method_code}`,
          method_code: r.method_code.trim().toUpperCase(),
          min_amount: r.min_amount.trim() || '0',
          max_amount: r.max_amount.trim() || '0',
          strategy: r.strategy,
          custom_cb_rate: percentInputToDecimal(r.custom_cb_rate_pct, '0'),
          consec_switch_cnt: Math.max(1, Math.floor(Number(r.consec_switch_cnt) || 3)),
          priority: (idx + 1) * 10,
          status: r.status,
          targets: r.targets.map((t, tIdx) => ({
            channel_product_id: Number(t.channel_product_id),
            weight: r.strategy === 2 ? Math.floor(Number(t.weight)) : Math.max(1, Math.floor(Number(t.weight) || 100)),
            sort: Math.max(1, Math.floor(Number(t.sort) || tIdx + 1)),
            status: 1,
          })),
        })),
      });
      navigate(`/channels/routing?biz=${bizType}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存策略模板失败');
    } finally {
      setSaving(false);
    }
  };

  const bizLabel = bizType === 2 ? '代付' : '代收';

  return (
    <form onSubmit={handleSave} className="space-y-6 py-6">
      {/* 吸顶操作栏 */}
      <div className="sticky top-3 z-20 rounded-apple-lg border border-apple-hairline bg-apple-canvas/95 backdrop-blur px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate(`/channels/routing?biz=${bizType}`)}>
            <ArrowLeft className="h-3.5 w-3.5" />
            返回通道路由策略
          </Button>
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-base font-semibold text-apple-ink">
                {editCode ? `配置策略模板 · ${policyName || editCode}` : `新增${bizLabel}策略模板`}
              </h1>
              <Badge tone={bizType === 2 ? 'green' : 'indigo'}>{bizType === 2 ? '代付 PayOut' : '代收 PayIn'}</Badge>
              <Badge tone="slate" className="font-mono">
                {currency}
              </Badge>
            </div>
            <p className="text-xs text-apple-ink-muted-48 mt-0.5">
              代收与代付策略分开独立配置，每套模板归属单一业务方向与币种（优先级低于商户 / 商户组专属产品路由）
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate(`/channels/routing?biz=${bizType}`)}>
            取消
          </Button>
          <Button type="submit" size="sm" disabled={saving || loading}>
            <Save className="h-3.5 w-3.5" />
            {saving ? '保存中...' : '保存策略模板'}
          </Button>
        </div>
      </div>

      {error && <Alert tone="red">{error}</Alert>}

      {/* 1. 策略模板基础信息 */}
      <Card className="p-6 space-y-5">
        <div className="border-b border-apple-divider-soft pb-3">
          <h2 className="text-sm font-semibold text-apple-ink">1. 策略模板基础信息（按业务方向与币种归属）</h2>
          <p className="text-xs text-apple-ink-muted-48 mt-0.5">
            代收与代付策略分开管理；每个「业务方向 × 币种」可各自指定 1 套默认兜底模板，未指定模板的商户组自动走默认模板
          </p>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <Label required>业务方向</Label>
            <div className="h-10 rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3.5 flex items-center justify-between gap-2">
              <span className="text-sm font-medium text-apple-ink">
                {bizType === 2 ? '代付策略 (PayOut)' : '代收策略 (PayIn)'}
              </span>
              <Badge tone={bizType === 2 ? 'green' : 'indigo'}>{bizType === 2 ? 'PayOut' : 'PayIn'}</Badge>
            </div>
          </div>
          <div>
            <Label required>所属币种</Label>
            <Select
              value={currency}
              disabled={Boolean(editCode)}
              onChange={(e) => handleCurrencyChange(e.target.value)}
              className="font-mono"
            >
              {currencies.map((c) => (
                <option key={c.code} value={c.code}>
                  {c.code} · {c.name}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label required>策略模板名称</Label>
            <Input
              required
              value={policyName}
              onChange={(e) => setPolicyName(e.target.value)}
              placeholder={`如 ${currency} · 主力${bizLabel}策略模板`}
            />
          </div>
          <div>
            <Label>状态</Label>
            <Select value={String(status)} onChange={(e) => setStatus(Number(e.target.value))}>
              <option value="1">启用</option>
              <option value="2">停用</option>
            </Select>
          </div>
          <div>
            <Label>默认兜底设置</Label>
            <div className="h-10 rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-3.5 flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-apple-ink">
                设为 {currency} {bizLabel}默认兜底
              </span>
              <AppleToggle checked={isDefault} onChange={setIsDefault} label="设为默认兜底" />
            </div>
          </div>
          <div>
            <Label>模板说明</Label>
            <Input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="简述该策略模板的适用场景、成本目标或隔离目的"
            />
          </div>
        </div>
      </Card>

      {/* 2. 产品准入过滤与自动容灾 */}
      <Card className="p-6 space-y-4">
        <div className="border-b border-apple-divider-soft pb-3 flex items-center gap-2">
          <ShieldCheck className="h-4 w-4 text-apple-primary" />
          <div>
            <h2 className="text-sm font-semibold text-apple-ink">2. 产品准入过滤与自动容灾（Failover）</h2>
            <p className="text-xs text-apple-ink-muted-48 mt-0.5">
              派单前先筛掉不健康的通道；如果首选通道返回上游明确错误，按下列开关决定是否自动换备选通道
            </p>
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
          <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3.5 flex items-center justify-between gap-3">
            <div>
              <div className="text-xs font-semibold text-apple-ink">校验三方能力交集</div>
              <div className="text-xs text-apple-ink-muted-48 mt-0.5">校验通道 ∩ 适配器 ∩ 支付方式的国家与币种支持范围</div>
            </div>
            <AppleToggle checked={checkProductScope} onChange={setCheckProductScope} label="校验三方能力交集" />
          </div>

          <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3.5 flex items-center justify-between gap-3">
            <div>
              <div className="text-xs font-semibold text-apple-ink">跳过熔断通道</div>
              <div className="text-xs text-apple-ink-muted-48 mt-0.5">自动剔除 OPEN 熔断通道并生效熔断降权</div>
            </div>
            <AppleToggle checked={skipOpenCB} onChange={setSkipOpenCB} label="跳过熔断通道" />
          </div>

          <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3.5 flex items-center justify-between gap-3">
            <div>
              <div className="text-xs font-semibold text-apple-ink">校验金额与日限额</div>
              <div className="text-xs text-apple-ink-muted-48 mt-0.5">校验单笔区间、固定面额与账号/产品日、月限额</div>
            </div>
            <AppleToggle checked={skipLimitExceeded} onChange={setSkipLimitExceeded} label="校验金额与日限额" />
          </div>

          <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3.5 flex items-center justify-between gap-3">
            <div>
              <div className="text-xs font-semibold text-apple-ink">校验营业时间与维护切量窗口</div>
              <div className="text-xs text-apple-ink-muted-48 mt-0.5">命中定时维护停用、切量降权或非营业窗口时自动避让</div>
            </div>
            <AppleToggle checked={skipOffHours} onChange={setSkipOffHours} label="校验营业时间与维护切量窗口" />
          </div>

          <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3.5 flex items-center justify-between gap-3">
            <div>
              <div className="text-xs font-semibold text-apple-ink">
                {bizType === 2 ? '校验通道实时余额与水位' : '校验余额水位轮循'}
              </div>
              <div className="text-xs text-apple-ink-muted-48 mt-0.5">
                {bizType === 2
                  ? '代付自动跳过可用余额不足或未达水位的通道'
                  : '代收超出高水位轮循上限时自动暂停收单'}
              </div>
            </div>
            <AppleToggle
              checked={skipLowBalance}
              onChange={setSkipLowBalance}
              label={bizType === 2 ? '校验通道实时余额与水位' : '校验余额水位轮循'}
            />
          </div>

          {bizType === 2 && (
            <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3.5 flex items-center justify-between gap-3">
              <div>
                <div className="text-xs font-semibold text-apple-ink">高水位优先消水调度</div>
                <div className="text-xs text-apple-ink-muted-48 mt-0.5">关联代收账号命中高水位/强消水时优先调度该代付通道消水</div>
              </div>
              <AppleToggle checked={preferDrainPayout} onChange={setPreferDrainPayout} label="高水位优先消水调度" />
            </div>
          )}

          <div
            className={cn(
              'rounded-apple-md border border-apple-hairline bg-apple-surface-pearl p-3.5 flex items-center justify-between gap-3 sm:col-span-2',
              bizType === 2 ? 'lg:col-span-3' : 'lg:col-span-1',
            )}
          >
            <div className="space-y-1">
              <div className="text-xs font-semibold text-apple-ink">下单失败自动重试（Failover）</div>
              <div className="flex flex-wrap items-center gap-1.5 text-xs text-apple-ink-muted-48">
                <span>仅上游明确终态失败时切备，最多切备</span>
                <Input
                  type="number"
                  min={0}
                  max={10}
                  disabled={!autoFailover}
                  value={maxFailoverRetries}
                  onChange={(e) => setMaxFailoverRetries(e.target.value)}
                  className="w-16 h-7 px-2 text-xs font-mono inline-block"
                />
                <span>次</span>
              </div>
            </div>
            <AppleToggle checked={autoFailover} onChange={setAutoFailover} label="下单失败自动重试" />
          </div>
        </div>
      </Card>

      {/* 3. 产品路由规则明细 */}
      <Card className="p-6 space-y-4">
        <div className="border-b border-apple-divider-soft pb-3 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-sm font-semibold text-apple-ink">
              3. <span className="font-mono">{currency}</span> {bizLabel}产品路由规则
            </h2>
            <p className="text-xs text-apple-ink-muted-48 mt-0.5">
              规则自动继承模板的业务方向与币种；可按支付方式或金额分段配多条，独立熔断成功率留空则走全网默认
            </p>
          </div>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={handleAddRule}
            disabled={scopedMethods.length === 0}
          >
            <Plus className="h-3.5 w-3.5" />
            添加{bizLabel}规则
          </Button>
        </div>

        {rules.length === 0 ? (
          <div className="rounded-apple-md border border-dashed border-apple-hairline bg-apple-surface-pearl p-8 text-center text-xs text-apple-ink-muted-48">
            {scopedMethods.length === 0
              ? `当前 ${currency} ${bizLabel} 暂无已启用的通道产品，请先在「通道列表 → 产品配置」中添加对应产品后再配置路由规则`
              : `暂无产品路由规则，请点击右上角「添加${bizLabel}规则」开始配置`}
          </div>
        ) : (
          <div className="space-y-4">
            {rules.map((rule, rIdx) => {
              const candidatePool = getCandidatePoolForMethod(rule.method_code);
              const usedProductIds = new Set(rule.targets.map((tg) => Number(tg.channel_product_id)).filter(Boolean));
              const hasRemainingCandidate = candidatePool.some((p) => !usedProductIds.has(p.id));
              const isSeqMode = rule.strategy === 1 || rule.strategy === 7;
              const isConsecMode = rule.strategy === 7;
              const hasAmtRange = Boolean(rule.min_amount || rule.max_amount);

              return (
                <div
                  key={rule._uid}
                  className={cn(
                    'rounded-apple-lg border p-4 space-y-3 transition-colors',
                    rule.status === 1
                      ? 'border-apple-hairline bg-apple-canvas'
                      : 'border-dashed border-apple-hairline bg-apple-canvas-parchment opacity-75',
                  )}
                >
                  {/* 规则顶栏 */}
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <AppleToggle
                        checked={rule.status === 1}
                        onChange={(checked) =>
                          setRules((prev) =>
                            prev.map((item) => (item._uid === rule._uid ? { ...item, status: checked ? 1 : 2 } : item)),
                          )
                        }
                        label={`启用规则 ${rIdx + 1}`}
                      />
                      <Badge tone={bizType === 2 ? 'green' : 'indigo'}>{bizType === 2 ? '代付 PayOut' : '代收 PayIn'}</Badge>
                      <span className="text-sm font-semibold text-apple-ink font-mono">{rule.method_code || '未选方式'}</span>
                      <Badge tone="slate" className="font-mono">
                        {currency}
                      </Badge>
                      <Badge tone={hasAmtRange ? 'cyan' : 'slate'} className="font-mono">
                        {hasAmtRange ? `金额 ${rule.min_amount || '0'} ~ ${rule.max_amount || '∞'}` : '全金额生效'}
                      </Badge>
                    </div>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => setRules((prev) => prev.filter((item) => item._uid !== rule._uid))}
                    >
                      <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                    </Button>
                  </div>

                  {/* 规则四列参数 */}
                  <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3">
                    <div>
                      <Label>{bizLabel}方式（{currency} 可用）</Label>
                      <Select
                        value={rule.method_code}
                        onChange={(e) => {
                          const nextMethod = e.target.value;
                          const nextPool = getCandidatePoolForMethod(nextMethod);
                          const nextPoolIds = new Set(nextPool.map((p) => String(p.id)));
                          setRules((prev) =>
                            prev.map((item) => {
                              if (item._uid !== rule._uid) return item;
                              const keptTargets = item.targets.filter((t) => nextPoolIds.has(t.channel_product_id));
                              return {
                                ...item,
                                method_code: nextMethod,
                                targets:
                                  keptTargets.length > 0
                                    ? reindexTargetSorts(keptTargets)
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
                            }),
                          );
                        }}
                        className="h-9 text-xs"
                      >
                        <option value="">
                          {scopedMethods.length === 0 ? `暂无可用方式（请先配置 ${currency} 产品）` : '请选择方式'}
                        </option>
                        {rule.method_code &&
                          !scopedMethods.some((m) => m.method_code.toUpperCase() === rule.method_code.toUpperCase()) && (
                            <option value={rule.method_code}>
                              {rule.method_code}（当前暂无可用通道产品）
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
                      <Label>调度与切换策略</Label>
                      <Select
                        value={String(rule.strategy)}
                        onChange={(e) => {
                          const nextStrat = Number(e.target.value);
                          setRules((prev) =>
                            prev.map((item) => (item._uid === rule._uid ? { ...item, strategy: nextStrat } : item)),
                          );
                        }}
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
                          value={rule.min_amount}
                          onChange={(e) =>
                            setRules((prev) =>
                              prev.map((item) =>
                                item._uid === rule._uid ? { ...item, min_amount: e.target.value } : item,
                              ),
                            )
                          }
                          placeholder="最小"
                          className="h-9 text-xs font-mono"
                        />
                        <span className="text-xs text-apple-ink-muted-48">~</span>
                        <Input
                          value={rule.max_amount}
                          onChange={(e) =>
                            setRules((prev) =>
                              prev.map((item) =>
                                item._uid === rule._uid ? { ...item, max_amount: e.target.value } : item,
                              ),
                            )
                          }
                          placeholder="最大"
                          className="h-9 text-xs font-mono"
                        />
                      </div>
                    </div>

                    <div>
                      <Label>{isConsecMode ? '连败切换阈值（笔）' : '独立熔断成功率'}</Label>
                      {isConsecMode ? (
                        <Input
                          type="number"
                          min={1}
                          max={50}
                          value={rule.consec_switch_cnt}
                          onChange={(e) =>
                            setRules((prev) =>
                              prev.map((item) =>
                                item._uid === rule._uid ? { ...item, consec_switch_cnt: e.target.value } : item,
                              ),
                            )
                          }
                          className="h-9 text-xs font-mono"
                        />
                      ) : (
                        <PercentInput
                          value={rule.custom_cb_rate_pct}
                          onChange={(e) =>
                            setRules((prev) =>
                              prev.map((item) =>
                                item._uid === rule._uid ? { ...item, custom_cb_rate_pct: e.target.value } : item,
                              ),
                            )
                          }
                          placeholder="留空走全局（如 85）"
                          className="h-9 text-xs"
                        />
                      )}
                    </div>
                  </div>

                  {/* 候选上游通道产品列表 */}
                  {(() => {
                    const weightCheck = rule.strategy === 2 ? validateWeightedTargets(rule.targets) : null;
                    return (
                  <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-3 space-y-2">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-xs font-semibold text-apple-ink flex items-center gap-1.5">
                          <GitBranch className="h-3.5 w-3.5 text-apple-primary" />
                          候选上游通道产品（共 {rule.targets.length} 条）
                        </span>
                        {weightCheck && (
                          <Badge tone={weightCheck.valid ? 'green' : 'red'} className="font-mono">
                            {weightCheck.valid ? '权重合计 100 / 100' : `权重合计 ${weightCheck.total} / 100（需等于 100）`}
                          </Badge>
                        )}
                      </div>
                      <div className="flex items-center gap-1.5">
                        {rule.strategy === 2 && rule.targets.length > 0 && (
                          <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            onClick={() =>
                              setRules((prev) =>
                                prev.map((item) =>
                                  item._uid === rule._uid ? { ...item, targets: distributeEqualWeights(item.targets) } : item,
                                ),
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
                          onClick={() => handleAddTarget(rule._uid, rule.method_code)}
                          disabled={!hasRemainingCandidate}
                          title={hasRemainingCandidate ? undefined : '当前可用通道产品已全部添加'}
                        >
                          <Plus className="h-3 w-3" />
                          添加候选通道
                        </Button>
                      </div>
                    </div>

                    {candidatePool.length === 0 ? (
                      <div className="text-xs text-amber-700 py-2">
                        {rule.method_code
                          ? `当前 ${currency} ${bizLabel} · ${rule.method_code} 暂无已启用的通道产品，请先在「通道列表 → 产品配置」中添加对应产品。`
                          : '请先选择支付方式。'}
                      </div>
                    ) : (
                      <div className="space-y-2">
                        {rule.targets.map((t, tIdx) => {
                          const takenByOthers = new Set(
                            rule.targets
                              .filter((tg) => tg._uid !== t._uid)
                              .map((tg) => Number(tg.channel_product_id))
                              .filter(Boolean),
                          );
                          const fallbackProd =
                            t.channel_product_id && !candidatePool.some((p) => String(p.id) === t.channel_product_id)
                              ? productById.get(Number(t.channel_product_id))
                              : undefined;
                          return (
                            <div
                              key={t._uid}
                              className="grid grid-cols-1 md:grid-cols-[auto_1fr_9rem_auto] gap-2 items-center"
                            >
                              <Badge tone="indigo" className="font-mono justify-center w-9">
                                {isSeqMode ? `P${tIdx + 1}` : tIdx + 1}
                              </Badge>
                              <Select
                                value={t.channel_product_id}
                                onChange={(e) =>
                                  setRules((prev) =>
                                    prev.map((item) =>
                                      item._uid === rule._uid
                                        ? {
                                            ...item,
                                            targets: item.targets.map((tg) =>
                                              tg._uid === t._uid ? { ...tg, channel_product_id: e.target.value } : tg,
                                            ),
                                          }
                                        : item,
                                    ),
                                  )
                                }
                                className="h-9 text-xs"
                              >
                                <option value="">请选择上游通道产品</option>
                                {t.channel_product_id &&
                                  !candidatePool.some((p) => String(p.id) === t.channel_product_id) && (
                                    <option value={t.channel_product_id}>
                                      {fallbackProd
                                        ? `${formatProductOptionLabel(fallbackProd)}（已停用或不匹配）`
                                        : `产品 #${t.channel_product_id}（不可用）`}
                                    </option>
                                  )}
                                {candidatePool.map((p) => {
                                  const disabled = takenByOthers.has(p.id);
                                  return (
                                    <option key={p.id} value={String(p.id)} disabled={disabled}>
                                      {formatProductOptionLabel(p)}
                                      {disabled ? '（已添加）' : ''}
                                    </option>
                                  );
                                })}
                              </Select>
                            <div className="flex items-center gap-1.5">
                              <Input
                                type="number"
                                min={1}
                                max={rule.strategy === 2 ? 100 : undefined}
                                step={1}
                                value={rule.strategy === 2 ? t.weight : t.sort}
                                onChange={(e) => {
                                  const v = e.target.value;
                                  setRules((prev) =>
                                    prev.map((item) =>
                                      item._uid === rule._uid
                                        ? {
                                            ...item,
                                            targets: item.targets.map((tg) =>
                                              tg._uid === t._uid
                                                ? rule.strategy === 2
                                                  ? { ...tg, weight: v }
                                                  : { ...tg, sort: v }
                                                : tg,
                                            ),
                                          }
                                        : item,
                                    ),
                                  );
                                }}
                                onBlur={() => {
                                  if (rule.strategy === 2) return;
                                  setRules((prev) =>
                                    prev.map((item) =>
                                      item._uid === rule._uid
                                        ? { ...item, targets: reorderTargetsBySort(item.targets) }
                                        : item,
                                    ),
                                  );
                                }}
                                className="h-9 text-xs font-mono"
                              />
                              <span className="text-xs text-apple-ink-muted-48 shrink-0 w-7">
                                {rule.strategy === 2 ? '权重' : '顺序'}
                              </span>
                            </div>
                            <Button
                              type="button"
                              variant="ghost"
                              size="sm"
                              disabled={rule.targets.length <= 1}
                              onClick={() =>
                                setRules((prev) =>
                                  prev.map((item) => {
                                    if (item._uid !== rule._uid) return item;
                                    const nextTargets = reindexTargetSorts(item.targets.filter((tg) => tg._uid !== t._uid));
                                    if (item.strategy === 2 && nextTargets.length === 1) {
                                      nextTargets[0] = { ...nextTargets[0], weight: '100' };
                                    }
                                    return { ...item, targets: nextTargets };
                                  }),
                                )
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
                </div>
              );
            })}
          </div>
        )}
      </Card>
    </form>
  );
}
