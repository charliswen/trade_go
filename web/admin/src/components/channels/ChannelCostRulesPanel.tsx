import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { formatAmount, formatDateTime } from '@trade/shared';
import { Calculator, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react';
import {
  adminApi,
  type ChannelAccountInfo,
  type ChannelCostRuleInfo,
  type ChannelInfo,
  type ChannelProductInfo,
  type CurrencyInfo,
  type EstimateChannelCostResp,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Drawer,
  Input,
  Label,
  Modal,
  PaginationBar,
  PercentInput,
  Select,
  Textarea,
  useClientPagination,
} from '@/components/ui';
import {
  COST_CALC_MODE_META,
  COST_CARD_SCOPE_META,
  COST_COMMERCIAL_META,
  COST_FEE_SCENE_META,
  COST_TIER_TYPE_META,
  formatRatePercent,
  fromRFC3339ToLocalInput,
  toRFC3339OrEmpty,
} from '@/components/channels/opsConstants';
import {
  decimalToPercentInput,
  isValidPercentInput,
  percentInputToDecimal,
} from '@/lib/percent';

const EMPTY_FORM = {
  rule_code: '',
  channel_code: '',
  channel_account_id: '0',
  channel_product_id: '0',
  biz_type: 1,
  fee_scene: 1,
  card_scope: 0,
  is_commercial: -1,
  tier_type: 0,
  tier_min_amount: '0',
  tier_max_amount: '0',
  calc_mode: 1,
  rate: '2.5',
  fixed_fee: '0',
  min_fee: '0',
  max_fee: '0',
  fee_currency: '',
  priority: '100',
  effective_at: '',
  expired_at: '',
  status: 1,
  remark: '',
};

export function ChannelCostRulesPanel({
  channels,
  accounts,
  products,
  currencies,
}: {
  channels: ChannelInfo[];
  accounts: ChannelAccountInfo[];
  products: ChannelProductInfo[];
  currencies: CurrencyInfo[];
}) {
  const [rules, setRules] = useState<ChannelCostRuleInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 列表筛选
  const [filterChannel, setFilterChannel] = useState('');
  const [filterProductId, setFilterProductId] = useState('');
  const [filterBizType, setFilterBizType] = useState('');
  const [filterFeeScene, setFilterFeeScene] = useState('');
  const [filterStatus, setFilterStatus] = useState('');

  // 试算器
  const [estimatorOpen, setEstimatorOpen] = useState(false);
  const [estForm, setEstForm] = useState({
    channel_code: '',
    channel_account_id: '0',
    channel_product_id: '0',
    biz_type: 1,
    fee_scene: 1,
    card_scope: 0,
    is_commercial: -1,
    currency: 'USD',
    amount: '1000',
    daily_volume: '',
    monthly_volume: '',
  });
  const [estLoading, setEstLoading] = useState(false);
  const [estError, setEstError] = useState('');
  const [estResult, setEstResult] = useState<EstimateChannelCostResp | null>(null);

  // 新增/编辑抽屉
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editingRule, setEditingRule] = useState<ChannelCostRuleInfo | null>(null);
  const [form, setForm] = useState(EMPTY_FORM);
  const [saving, setSaving] = useState(false);
  const [drawerError, setDrawerError] = useState('');

  // 删除弹窗
  const [deleteTarget, setDeleteTarget] = useState<ChannelCostRuleInfo | null>(null);
  const [deleteReason, setDeleteReason] = useState('');
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState('');

  const loadRules = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listChannelCostRules({
        channel_code: filterChannel || undefined,
        channel_product_id: filterProductId ? Number(filterProductId) : undefined,
        biz_type: filterBizType ? Number(filterBizType) : undefined,
        fee_scene: filterFeeScene ? Number(filterFeeScene) : undefined,
        status: filterStatus ? Number(filterStatus) : undefined,
      });
      setRules(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载通道成本规则失败');
    } finally {
      setLoading(false);
    }
  }, [filterChannel, filterProductId, filterBizType, filterFeeScene, filterStatus]);

  useEffect(() => {
    void loadRules();
  }, [loadRules]);

  const { page, pageSize, total, pageItems, setPage, setPageSize, resetPage } = useClientPagination(rules, 20);

  useEffect(() => {
    resetPage();
  }, [filterChannel, filterProductId, filterBizType, filterFeeScene, filterStatus, resetPage]);

  const productMap = useMemo(() => {
    const m = new Map<number, ChannelProductInfo>();
    for (const p of products) {
      if (p.id) m.set(p.id, p);
    }
    return m;
  }, [products]);

  const accountMap = useMemo(() => {
    const m = new Map<number, ChannelAccountInfo>();
    for (const a of accounts) {
      if (a.id) m.set(a.id, a);
    }
    return m;
  }, [accounts]);

  const currencyCodes = useMemo(() => {
    const set = new Set<string>();
    currencies.forEach((c) => c.code && set.add(c.code));
    if (set.size === 0) {
      ['USD', 'EUR', 'GBP', 'BRL', 'THB', 'IDR', 'PHP', 'MYR'].forEach((c) => set.add(c));
    }
    return Array.from(set).sort();
  }, [currencies]);

  const openCreateDrawer = () => {
    setEditingRule(null);
    setForm({
      ...EMPTY_FORM,
      channel_code: filterChannel || channels[0]?.channel_code || '',
    });
    setDrawerError('');
    setDrawerOpen(true);
  };

  const openEditDrawer = (rule: ChannelCostRuleInfo) => {
    setEditingRule(rule);
    setForm({
      rule_code: rule.rule_code ?? '',
      channel_code: rule.channel_code ?? '',
      channel_account_id: String(rule.channel_account_id ?? 0),
      channel_product_id: String(rule.channel_product_id ?? 0),
      biz_type: rule.biz_type ?? 1,
      fee_scene: rule.fee_scene ?? 1,
      card_scope: rule.card_scope ?? 0,
      is_commercial: rule.is_commercial ?? -1,
      tier_type: rule.tier_type ?? 0,
      tier_min_amount: rule.tier_min_amount ?? '0',
      tier_max_amount: rule.tier_max_amount ?? '0',
      calc_mode: rule.calc_mode ?? 1,
      rate: decimalToPercentInput(rule.rate, true) || '0',
      fixed_fee: rule.fixed_fee ?? '0',
      min_fee: rule.min_fee ?? '0',
      max_fee: rule.max_fee ?? '0',
      fee_currency: rule.fee_currency ?? '',
      priority: String(rule.priority ?? 100),
      effective_at: fromRFC3339ToLocalInput(rule.effective_at),
      expired_at: fromRFC3339ToLocalInput(rule.expired_at),
      status: rule.status ?? 1,
      remark: rule.remark ?? '',
    });
    setDrawerError('');
    setDrawerOpen(true);
  };

  const handleSaveRule = async (e: FormEvent) => {
    e.preventDefault();
    if (!form.rule_code.trim()) {
      setDrawerError('请填写规则编码 (rule_code)');
      return;
    }
    if (!form.channel_code && Number(form.channel_product_id) <= 0) {
      setDrawerError('请至少选择上游通道或通道产品');
      return;
    }
    if (!isValidPercentInput(form.rate)) {
      setDrawerError('比例费率格式无效，请填写非负数字（如 5 表示 5%）');
      return;
    }
    setSaving(true);
    setDrawerError('');
    setNotice('');
    try {
      await adminApi.upsertChannelCostRule({
        rule_code: form.rule_code.trim(),
        channel_code: form.channel_code || undefined,
        channel_account_id: Number(form.channel_account_id) || 0,
        channel_product_id: Number(form.channel_product_id) || 0,
        biz_type: Number(form.biz_type),
        fee_scene: Number(form.fee_scene),
        card_scope: Number(form.card_scope),
        is_commercial: Number(form.is_commercial),
        tier_type: Number(form.tier_type),
        tier_min_amount: form.tier_min_amount.trim() || '0',
        tier_max_amount: form.tier_max_amount.trim() || '0',
        calc_mode: Number(form.calc_mode),
        rate: percentInputToDecimal(form.rate, '0'),
        fixed_fee: form.fixed_fee.trim() || '0',
        min_fee: form.min_fee.trim() || '0',
        max_fee: form.max_fee.trim() || '0',
        fee_currency: form.fee_currency.trim().toUpperCase() || undefined,
        priority: Number(form.priority) || 100,
        effective_at: toRFC3339OrEmpty(form.effective_at) || undefined,
        expired_at: toRFC3339OrEmpty(form.expired_at) || undefined,
        status: Number(form.status),
        remark: form.remark.trim() || undefined,
      });
      setDrawerOpen(false);
      setNotice(`成本规则 ${form.rule_code.trim()} 已保存并广播热更新`);
      await loadRules();
    } catch (err) {
      setDrawerError(err instanceof Error ? err.message : '保存通道成本规则失败');
    } finally {
      setSaving(false);
    }
  };

  const handleConfirmDelete = async (e: FormEvent) => {
    e.preventDefault();
    if (!deleteTarget?.rule_code) return;
    setDeleting(true);
    setDeleteError('');
    setNotice('');
    try {
      await adminApi.deleteChannelCostRule(deleteTarget.rule_code, deleteReason.trim() || undefined);
      setNotice(`已删除成本规则 ${deleteTarget.rule_code}`);
      setDeleteTarget(null);
      setDeleteReason('');
      await loadRules();
    } catch (err) {
      setDeleteError(err instanceof Error ? err.message : '删除成本规则失败');
    } finally {
      setDeleting(false);
    }
  };

  const handleEstimate = async (e: FormEvent) => {
    e.preventDefault();
    if (!estForm.channel_code && Number(estForm.channel_product_id) <= 0) {
      setEstError('试算需要至少选择通道或通道产品');
      return;
    }
    setEstLoading(true);
    setEstError('');
    setEstResult(null);
    try {
      const res = await adminApi.estimateChannelCost({
        channel_code: estForm.channel_code || undefined,
        channel_account_id: Number(estForm.channel_account_id) || undefined,
        channel_product_id: Number(estForm.channel_product_id) || undefined,
        biz_type: Number(estForm.biz_type),
        fee_scene: Number(estForm.fee_scene),
        card_scope: Number(estForm.card_scope),
        is_commercial: Number(estForm.is_commercial),
        currency: estForm.currency,
        amount: estForm.amount.trim(),
        daily_volume: estForm.daily_volume.trim() || undefined,
        monthly_volume: estForm.monthly_volume.trim() || undefined,
      });
      setEstResult(res);
    } catch (err) {
      setEstError(err instanceof Error ? err.message : '试算失败');
    } finally {
      setEstLoading(false);
    }
  };

  return (
    <div className="space-y-4">
      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      <Card className="p-4 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold text-slate-900">上游通道成本与阶梯返佣规则</h3>
            <p className="text-xs text-slate-500 mt-0.5">
              支持成功/失败/退款/拒付/3DS/预授权/渠道返佣 8 大费用场景与全链路 decimal 精确计费，保存即热更新。
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              variant={estimatorOpen ? 'primary' : 'secondary'}
              size="sm"
              onClick={() => setEstimatorOpen((v) => !v)}
            >
              <Calculator className="h-3.5 w-3.5" />
              {estimatorOpen ? '收起精确试算器' : '成本精确试算器'}
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={() => void loadRules()} disabled={loading}>
              <RefreshCw className={`h-3.5 w-3.5${loading ? ' animate-spin' : ''}`} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={openCreateDrawer}>
              <Plus className="h-3.5 w-3.5" />
              新增成本规则
            </Button>
          </div>
        </div>

        {estimatorOpen && (
          <form onSubmit={handleEstimate} className="rounded-xl border border-indigo-200 bg-indigo-50/40 p-4 space-y-3">
            <div className="flex items-center justify-between">
              <div className="text-xs font-semibold text-indigo-950">实时成本 / 返佣精确试算</div>
              <Badge tone="indigo">Zero-Float Decimal 核算</Badge>
            </div>
            {estError && <Alert tone="red">{estError}</Alert>}
            <div className="grid grid-cols-2 md:grid-cols-4 lg:grid-cols-6 gap-3">
              <div>
                <Label>通道</Label>
                <Select
                  value={estForm.channel_code}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, channel_code: e.target.value }))}
                >
                  <option value="">不限 / 由产品带出</option>
                  {channels.map((ch) => (
                    <option key={ch.channel_code} value={ch.channel_code}>
                      {ch.channel_name} ({ch.channel_code})
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label>MID 账户</Label>
                <Select
                  value={estForm.channel_account_id}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, channel_account_id: e.target.value }))}
                >
                  <option value="0">不限 MID</option>
                  {accounts
                    .filter((a) => !estForm.channel_code || a.channel_code === estForm.channel_code)
                    .map((a) => (
                      <option key={a.id} value={String(a.id)}>
                        {a.account_code}
                      </option>
                    ))}
                </Select>
              </div>
              <div>
                <Label>通道产品</Label>
                <Select
                  value={estForm.channel_product_id}
                  onChange={(e) => {
                    const pid = Number(e.target.value);
                    const prod = productMap.get(pid);
                    setEstForm((prev) => ({
                      ...prev,
                      channel_product_id: e.target.value,
                      channel_code: prod?.channel_code || prev.channel_code,
                      biz_type: prod?.biz_type || prev.biz_type,
                    }));
                  }}
                >
                  <option value="0">不限产品</option>
                  {products
                    .filter((p) => !estForm.channel_code || p.channel_code === estForm.channel_code)
                    .map((p) => (
                      <option key={p.id} value={String(p.id)}>
                        {p.product_name} ({p.product_code})
                      </option>
                    ))}
                </Select>
              </div>
              <div>
                <Label>业务类型</Label>
                <Select
                  value={estForm.biz_type}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, biz_type: Number(e.target.value) }))}
                >
                  <option value={1}>代收 (PayIn)</option>
                  <option value={2}>代付 (PayOut)</option>
                </Select>
              </div>
              <div>
                <Label>费用场景</Label>
                <Select
                  value={estForm.fee_scene}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, fee_scene: Number(e.target.value) }))}
                >
                  {Object.entries(COST_FEE_SCENE_META).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v.label}
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label>交易币种</Label>
                <Select
                  value={estForm.currency}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, currency: e.target.value }))}
                >
                  {currencyCodes.map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label required>试算交易金额</Label>
                <Input
                  value={estForm.amount}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, amount: e.target.value }))}
                  placeholder="1000"
                  required
                />
              </div>
              <div>
                <Label>卡区域</Label>
                <Select
                  value={estForm.card_scope}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, card_scope: Number(e.target.value) }))}
                >
                  {Object.entries(COST_CARD_SCOPE_META).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label>卡性质</Label>
                <Select
                  value={estForm.is_commercial}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, is_commercial: Number(e.target.value) }))}
                >
                  {Object.entries(COST_COMMERCIAL_META).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label>日累计量（可选）</Label>
                <Input
                  value={estForm.daily_volume}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, daily_volume: e.target.value }))}
                  placeholder="0"
                />
              </div>
              <div>
                <Label>月累计量（可选）</Label>
                <Input
                  value={estForm.monthly_volume}
                  onChange={(e) => setEstForm((prev) => ({ ...prev, monthly_volume: e.target.value }))}
                  placeholder="0"
                />
              </div>
              <div className="flex items-end">
                <Button type="submit" size="sm" className="w-full" disabled={estLoading}>
                  {estLoading ? '试算中...' : '执行试算'}
                </Button>
              </div>
            </div>

            {estResult && (
              <div className="rounded-lg border border-indigo-200 bg-white px-4 py-3 text-xs flex flex-wrap items-center justify-between gap-3">
                {!estResult.matched ? (
                  <span className="text-amber-700 font-medium">未命中任何有效通道成本规则（成本按 0 计）</span>
                ) : (
                  <>
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone={estResult.is_rebate ? 'green' : 'indigo'}>
                        {estResult.is_rebate ? '渠道返佣规则' : '通道成本规则'}
                      </Badge>
                      <span className="font-mono font-semibold text-slate-900">{estResult.rule_code}</span>
                      <span className="text-slate-500">
                        计费：{COST_CALC_MODE_META[estResult.calc_mode ?? 1]?.label ?? '-'}（比例{' '}
                        {formatRatePercent(estResult.rate)} + 固定 {formatAmount(estResult.fixed_fee ?? '0')}）
                      </span>
                    </div>
                    <div className="flex items-center gap-4 font-mono tabular-nums">
                      <span className="text-slate-500">原始费: {formatAmount(estResult.raw_fee ?? '0')}</span>
                      <span className="text-sm font-bold text-slate-900">
                        最终{estResult.is_rebate ? '返佣' : '成本'}: {formatAmount(estResult.fee_amount ?? '0')}{' '}
                        {estResult.fee_currency}
                      </span>
                    </div>
                  </>
                )}
              </div>
            )}
          </form>
        )}

        <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
          <div>
            <Label>筛选通道</Label>
            <Select value={filterChannel} onChange={(e) => setFilterChannel(e.target.value)}>
              <option value="">全部通道</option>
              {channels.map((c) => (
                <option key={c.channel_code} value={c.channel_code}>
                  {c.channel_name} ({c.channel_code})
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label>筛选通道产品</Label>
            <Select value={filterProductId} onChange={(e) => setFilterProductId(e.target.value)}>
              <option value="">全部产品</option>
              {products
                .filter((p) => !filterChannel || p.channel_code === filterChannel)
                .map((p) => (
                  <option key={p.id} value={String(p.id)}>
                    {p.product_name} ({p.product_code})
                  </option>
                ))}
            </Select>
          </div>
          <div>
            <Label>业务类型</Label>
            <Select value={filterBizType} onChange={(e) => setFilterBizType(e.target.value)}>
              <option value="">全部</option>
              <option value="1">代收 (PayIn)</option>
              <option value="2">代付 (PayOut)</option>
            </Select>
          </div>
          <div>
            <Label>费用场景</Label>
            <Select value={filterFeeScene} onChange={(e) => setFilterFeeScene(e.target.value)}>
              <option value="">全部场景</option>
              {Object.entries(COST_FEE_SCENE_META).map(([k, v]) => (
                <option key={k} value={k}>
                  {v.label}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label>状态</Label>
            <Select value={filterStatus} onChange={(e) => setFilterStatus(e.target.value)}>
              <option value="">全部状态</option>
              <option value="1">启用</option>
              <option value="2">禁用</option>
            </Select>
          </div>
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                <th className="py-3 px-4 font-medium">规则编码 / 版本</th>
                <th className="py-3 px-4 font-medium">适用范围</th>
                <th className="py-3 px-4 font-medium">业务 / 费用场景</th>
                <th className="py-3 px-4 font-medium">卡维 / 阶梯区间</th>
                <th className="py-3 px-4 font-medium">计费费率与保底封顶</th>
                <th className="py-3 px-4 font-medium">优先级 / 有效期</th>
                <th className="py-3 px-4 font-medium">状态</th>
                <th className="py-3 px-4 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {pageItems.length === 0 ? (
                <tr>
                  <td colSpan={8} className="py-10 text-center text-slate-400">
                    {loading ? '正在加载成本规则...' : '暂无通道成本规则'}
                  </td>
                </tr>
              ) : (
                pageItems.map((rule) => {
                  const sceneMeta = COST_FEE_SCENE_META[rule.fee_scene ?? 1] ?? {
                    label: `场景 ${rule.fee_scene}`,
                    tone: 'slate' as const,
                  };
                  const calcMeta = COST_CALC_MODE_META[rule.calc_mode ?? 1] ?? {
                    label: `模式 ${rule.calc_mode}`,
                    tone: 'slate' as const,
                  };
                  const prod = rule.channel_product_id ? productMap.get(rule.channel_product_id) : undefined;
                  const acc = rule.channel_account_id ? accountMap.get(rule.channel_account_id) : undefined;
                  return (
                    <tr key={rule.id ?? rule.rule_code} className="hover:bg-slate-50/70 transition-colors">
                      <td className="py-3 px-4">
                        <div className="font-mono font-medium text-slate-900">{rule.rule_code}</div>
                        <div className="text-[11px] text-slate-400">v{rule.version ?? 1}</div>
                      </td>
                      <td className="py-3 px-4">
                        <div className="font-medium text-slate-800">{rule.channel_code}</div>
                        <div className="text-[11px] text-slate-500">
                          {acc ? `MID: ${acc.account_code}` : '全 MID'} ·{' '}
                          {prod ? prod.product_code : '全产品'}
                        </div>
                      </td>
                      <td className="py-3 px-4 space-y-1">
                        <div>
                          <Badge tone={rule.biz_type === 2 ? 'amber' : 'indigo'}>
                            {rule.biz_type === 2 ? '代付' : '代收'}
                          </Badge>
                        </div>
                        <div>
                          <Badge tone={sceneMeta.tone}>{sceneMeta.label}</Badge>
                        </div>
                      </td>
                      <td className="py-3 px-4 text-slate-600">
                        <div>
                          {COST_CARD_SCOPE_META[rule.card_scope ?? 0] ?? '-'} /{' '}
                          {COST_COMMERCIAL_META[rule.is_commercial ?? -1] ?? '-'}
                        </div>
                        <div className="text-[11px] text-slate-400">
                          {COST_TIER_TYPE_META[rule.tier_type ?? 0] ?? '-'}
                          {(rule.tier_type ?? 0) > 0 &&
                            ` (${formatAmount(rule.tier_min_amount ?? '0')} ~ ${
                              Number(rule.tier_max_amount ?? '0') > 0
                                ? formatAmount(rule.tier_max_amount ?? '0')
                                : '∞'
                            })`}
                        </div>
                      </td>
                      <td className="py-3 px-4">
                        <div className="flex items-center gap-1.5">
                          <Badge tone={calcMeta.tone}>{calcMeta.label}</Badge>
                          <span className="font-mono font-semibold text-slate-900">
                            {formatRatePercent(rule.rate)} + {formatAmount(rule.fixed_fee ?? '0')}
                            {rule.fee_currency ? ` ${rule.fee_currency}` : ''}
                          </span>
                        </div>
                        <div className="text-[11px] text-slate-400 mt-0.5">
                          保底 {formatAmount(rule.min_fee ?? '0')} / 封顶{' '}
                          {Number(rule.max_fee ?? '0') > 0 ? formatAmount(rule.max_fee ?? '0') : '不限'}
                        </div>
                      </td>
                      <td className="py-3 px-4 text-slate-600">
                        <div className="font-mono">P{rule.priority ?? 100}</div>
                        <div className="text-[11px] text-slate-400">
                          {rule.effective_at ? formatDateTime(rule.effective_at) : '立即'} ~{' '}
                          {rule.expired_at ? formatDateTime(rule.expired_at) : '长期'}
                        </div>
                      </td>
                      <td className="py-3 px-4">
                        <Badge tone={rule.status === 1 ? 'green' : 'slate'}>
                          {rule.status === 1 ? '启用' : '禁用'}
                        </Badge>
                      </td>
                      <td className="py-3 px-4 text-right">
                        <div className="inline-flex items-center gap-1">
                          <Button type="button" variant="secondary" size="sm" onClick={() => openEditDrawer(rule)}>
                            <Pencil className="h-3 w-3" />
                            编辑
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => {
                              setDeleteTarget(rule);
                              setDeleteReason('');
                              setDeleteError('');
                            }}
                          >
                            <Trash2 className="h-3 w-3 text-rose-600" />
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
        <PaginationBar
          total={total}
          page={page}
          pageSize={pageSize}
          loading={loading}
          unit="条成本规则"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      <Drawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        title={editingRule ? `编辑成本规则 · ${editingRule.rule_code}` : '新增通道成本规则'}
        subtitle="每次更新自动递增版本号并淘汰成本规则缓存"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setDrawerOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="cost-rule-form" size="sm" disabled={saving}>
              {saving ? '保存中...' : '保存规则'}
            </Button>
          </>
        }
      >
        <form id="cost-rule-form" onSubmit={handleSaveRule} className="space-y-4">
          {drawerError && <Alert tone="red">{drawerError}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <Label required>规则编码 (rule_code)</Label>
              <Input
                value={form.rule_code}
                disabled={Boolean(editingRule)}
                onChange={(e) => setForm((prev) => ({ ...prev, rule_code: e.target.value }))}
                placeholder="例如 COST_PAYPLUS_USD_SUCCESS"
                required
              />
            </div>
            <div>
              <Label required>状态</Label>
              <Select
                value={form.status}
                onChange={(e) => setForm((prev) => ({ ...prev, status: Number(e.target.value) }))}
              >
                <option value={1}>启用</option>
                <option value={2}>禁用</option>
              </Select>
            </div>
            <div>
              <Label>上游通道</Label>
              <Select
                value={form.channel_code}
                onChange={(e) => setForm((prev) => ({ ...prev, channel_code: e.target.value }))}
              >
                <option value="">请选择或由通道产品带出</option>
                {channels.map((ch) => (
                  <option key={ch.channel_code} value={ch.channel_code}>
                    {ch.channel_name} ({ch.channel_code})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>关联通道产品（可选）</Label>
              <Select
                value={form.channel_product_id}
                onChange={(e) => {
                  const pid = Number(e.target.value);
                  const prod = productMap.get(pid);
                  setForm((prev) => ({
                    ...prev,
                    channel_product_id: e.target.value,
                    channel_code: prod?.channel_code || prev.channel_code,
                    channel_account_id: prod ? String(prod.channel_account_id) : prev.channel_account_id,
                    biz_type: prod?.biz_type || prev.biz_type,
                  }));
                }}
              >
                <option value="0">不限定（通道/MID 级通用）</option>
                {products
                  .filter((p) => !form.channel_code || p.channel_code === form.channel_code)
                  .map((p) => (
                    <option key={p.id} value={String(p.id)}>
                      {p.product_name} ({p.product_code})
                    </option>
                  ))}
              </Select>
            </div>
            <div>
              <Label>关联 MID 账户（可选）</Label>
              <Select
                value={form.channel_account_id}
                onChange={(e) => setForm((prev) => ({ ...prev, channel_account_id: e.target.value }))}
              >
                <option value="0">不限定 MID</option>
                {accounts
                  .filter((a) => !form.channel_code || a.channel_code === form.channel_code)
                  .map((a) => (
                    <option key={a.id} value={String(a.id)}>
                      {a.account_name} ({a.account_code})
                    </option>
                  ))}
              </Select>
            </div>
            <div>
              <Label required>业务类型</Label>
              <Select
                value={form.biz_type}
                onChange={(e) => setForm((prev) => ({ ...prev, biz_type: Number(e.target.value) }))}
              >
                <option value={1}>代收 (PayIn)</option>
                <option value={2}>代付 (PayOut)</option>
              </Select>
            </div>
            <div>
              <Label required>费用场景</Label>
              <Select
                value={form.fee_scene}
                onChange={(e) => setForm((prev) => ({ ...prev, fee_scene: Number(e.target.value) }))}
              >
                {Object.entries(COST_FEE_SCENE_META).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v.label}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label required>计费模式</Label>
              <Select
                value={form.calc_mode}
                onChange={(e) => setForm((prev) => ({ ...prev, calc_mode: Number(e.target.value) }))}
              >
                {Object.entries(COST_CALC_MODE_META).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v.label}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>比例费率</Label>
              <PercentInput
                value={form.rate}
                onChange={(e) => setForm((prev) => ({ ...prev, rate: e.target.value }))}
                placeholder="如 2.5"
              />
            </div>
            <div>
              <Label>固定费用</Label>
              <Input
                value={form.fixed_fee}
                onChange={(e) => setForm((prev) => ({ ...prev, fixed_fee: e.target.value }))}
                placeholder="0.30"
              />
            </div>
            <div>
              <Label>单笔保底手续费</Label>
              <Input
                value={form.min_fee}
                onChange={(e) => setForm((prev) => ({ ...prev, min_fee: e.target.value }))}
                placeholder="0"
              />
            </div>
            <div>
              <Label>单笔封顶手续费（0 不限）</Label>
              <Input
                value={form.max_fee}
                onChange={(e) => setForm((prev) => ({ ...prev, max_fee: e.target.value }))}
                placeholder="0"
              />
            </div>
            <div>
              <Label>计费币种（留空跟随交易币种）</Label>
              <Select
                value={form.fee_currency}
                onChange={(e) => setForm((prev) => ({ ...prev, fee_currency: e.target.value }))}
              >
                <option value="">跟随交易币种</option>
                {currencyCodes.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>匹配优先级（越大越优先）</Label>
              <Input
                type="number"
                value={form.priority}
                onChange={(e) => setForm((prev) => ({ ...prev, priority: e.target.value }))}
              />
            </div>
            <div>
              <Label>卡区域</Label>
              <Select
                value={form.card_scope}
                onChange={(e) => setForm((prev) => ({ ...prev, card_scope: Number(e.target.value) }))}
              >
                {Object.entries(COST_CARD_SCOPE_META).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>卡性质</Label>
              <Select
                value={form.is_commercial}
                onChange={(e) => setForm((prev) => ({ ...prev, is_commercial: Number(e.target.value) }))}
              >
                {Object.entries(COST_COMMERCIAL_META).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>阶梯类型</Label>
              <Select
                value={form.tier_type}
                onChange={(e) => setForm((prev) => ({ ...prev, tier_type: Number(e.target.value) }))}
              >
                {Object.entries(COST_TIER_TYPE_META).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <Label>阶梯下限（含）</Label>
                <Input
                  value={form.tier_min_amount}
                  onChange={(e) => setForm((prev) => ({ ...prev, tier_min_amount: e.target.value }))}
                />
              </div>
              <div>
                <Label>阶梯上限（0不限）</Label>
                <Input
                  value={form.tier_max_amount}
                  onChange={(e) => setForm((prev) => ({ ...prev, tier_max_amount: e.target.value }))}
                />
              </div>
            </div>
            <div>
              <Label>生效时间（留空立即生效）</Label>
              <Input
                type="datetime-local"
                value={form.effective_at}
                onChange={(e) => setForm((prev) => ({ ...prev, effective_at: e.target.value }))}
              />
            </div>
            <div>
              <Label>失效时间（留空长期有效）</Label>
              <Input
                type="datetime-local"
                value={form.expired_at}
                onChange={(e) => setForm((prev) => ({ ...prev, expired_at: e.target.value }))}
              />
            </div>
          </div>
          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              value={form.remark}
              onChange={(e) => setForm((prev) => ({ ...prev, remark: e.target.value }))}
              placeholder="补充费率协议说明或阶梯返佣备注"
            />
          </div>
        </form>
      </Drawer>

      <Modal
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        title={`确认删除成本规则 ${deleteTarget?.rule_code ?? ''}`}
        subtitle="删除操作不可撤销，并会写入通道变更审计日志"
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setDeleteTarget(null)}>
              取消
            </Button>
            <Button type="submit" form="delete-cost-rule-form" variant="danger" size="sm" disabled={deleting}>
              {deleting ? '删除中...' : '确认删除'}
            </Button>
          </>
        }
      >
        <form id="delete-cost-rule-form" onSubmit={handleConfirmDelete} className="space-y-3">
          {deleteError && <Alert tone="red">{deleteError}</Alert>}
          <div>
            <Label>删除原因（可选，建议填写）</Label>
            <Input
              value={deleteReason}
              onChange={(e) => setDeleteReason(e.target.value)}
              placeholder="例如 合同过期替换新规则"
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
