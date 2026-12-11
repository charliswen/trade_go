import { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeft, CheckCircle2, Eye, EyeOff, KeyRound, Layers, Pencil, Plus, Save, Settings2, ShieldCheck, Target, Trash2, X } from 'lucide-react';
import { trimDecimal } from '@trade/shared';
import {
  adminApi,
  type AccountSetupCostRuleItem,
  type AccountSetupProductItem,
  type AdapterMetadata,
  type ChannelAccountSetupResp,
  type ChannelInfo,
  type ConfigFieldSpec,
  type CurrencyInfo,
  type TradeWaySpec,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CountrySelect,
  type CurrencyOption,
  Input,
  Label,
  PercentInput,
  Select,
  Textarea,
} from '@/components/ui';
import { ChannelUpsertModal } from '@/components/channels/ChannelUpsertModal';
import { COST_FEE_SCENE_META } from '@/components/channels/opsConstants';
import {
  decimalToPercentInput,
  isValidPercentInput,
  percentInputToDecimal,
} from '@/lib/percent';
import { FALLBACK_CURRENCIES } from '@/components/merchants/constants';
import { cn } from '@/lib/cn';
import { clearAllUnsavedChanges } from '@/lib/unsavedGuard';

interface EditableCostRuleItem {
  _uid: string;
  fee_scene: number;
  calc_mode?: number;
  rate: string;
  fixed_fee: string;
  min_fee: string;
  max_fee: string;
  fee_currency?: string;
  rule_code?: string;
}

interface EditableProductRow extends Omit<AccountSetupProductItem, 'cost_rules'> {
  _uid: string;
  cost_rules: EditableCostRuleItem[];
}

const ALL_COST_SCENES = [1, 2, 3, 4, 5, 6, 7, 8] as const;

const GROUP_LABELS: Record<string, { title: string; hint: string }> = {
  common: { title: '通用 API 配置', hint: '适用于当前上游商户的全部业务' },
  payin: { title: '代收 API 配置（Payin）', hint: '仅当该商户开通了至少一项代收产品时强制必填' },
  payout: { title: '代付 API 配置（Payout）', hint: '仅当该商户开通了至少一项代付产品时强制必填' },
};

function makeUid() {
  return `${Date.now()}_${Math.random().toString(36).slice(2, 7)}`;
}

function normalizeSupportedCodes(primary?: string[], fallback?: string[]): string[] {
  const raw = (primary && primary.length > 0 ? primary : fallback) ?? [];
  const seen = new Set<string>();
  for (const item of raw) {
    const code = item.trim().toUpperCase();
    if (!code) continue;
    if (code === '*') return [];
    seen.add(code);
  }
  return Array.from(seen);
}

interface ScopedCodeResult {
  limited: boolean;
  codes: string[];
}

function intersectScopes(...rawScopes: readonly string[][]): ScopedCodeResult {
  const active = rawScopes.filter((s) => s.length > 0);
  if (active.length === 0) return { limited: false, codes: [] };
  let intersected = active[0];
  for (let i = 1; i < active.length; i += 1) {
    const nextSet = new Set(active[i]);
    intersected = intersected.filter((code) => nextSet.has(code));
  }
  return { limited: true, codes: intersected };
}

function formatScopeSummary(scope: ScopedCodeResult): string {
  if (!scope.limited) return '不限';
  return scope.codes.length > 0 ? scope.codes.join(', ') : '无交集';
}

function isValidNonNegativeDecimal(raw?: string): boolean {
  const s = (raw ?? '').trim();
  if (!s) return true;
  const n = Number(s);
  return Number.isFinite(n) && n >= 0;
}

function buildInitialCostRules(p: AccountSetupProductItem): EditableCostRuleItem[] {
  if (Array.isArray(p.cost_rules) && p.cost_rules.length > 0) {
    return [...p.cost_rules]
      .sort((a, b) => (a.fee_scene || 0) - (b.fee_scene || 0))
      .map((cr) => ({
        _uid: makeUid(),
        fee_scene: cr.fee_scene || 1,
        calc_mode: cr.calc_mode,
        rate: decimalToPercentInput(cr.rate, true) || '0',
        fixed_fee: trimDecimal(cr.fixed_fee) || '0',
        min_fee: trimDecimal(cr.min_fee) || '0',
        max_fee: trimDecimal(cr.max_fee) || '0',
        fee_currency: cr.fee_currency || '',
        rule_code: cr.rule_code || '',
      }));
  }

  // 兼容旧接口标量字段回显
  const synthesized: EditableCostRuleItem[] = [];
  const hasPrimary =
    Boolean(p.cost_calc_mode) ||
    Boolean((p.cost_rate || '').trim()) ||
    Boolean((p.cost_fixed_fee || '').trim()) ||
    Boolean((p.cost_min_fee || '').trim()) ||
    Boolean((p.cost_max_fee || '').trim());
  if (hasPrimary) {
    synthesized.push({
      _uid: makeUid(),
      fee_scene: 1,
      calc_mode: p.cost_calc_mode,
      rate: decimalToPercentInput(p.cost_rate, true) || '0',
      fixed_fee: trimDecimal(p.cost_fixed_fee) || '0',
      min_fee: trimDecimal(p.cost_min_fee) || '0',
      max_fee: trimDecimal(p.cost_max_fee) || '0',
      fee_currency: p.cost_fee_currency || '',
      rule_code: p.cost_rule_code || '',
    });
  }
  if (Number(p.fail_fixed_fee || 0) > 0) {
    synthesized.push({
      _uid: makeUid(),
      fee_scene: 2,
      calc_mode: 2,
      rate: '0',
      fixed_fee: trimDecimal(p.fail_fixed_fee) || '0',
      min_fee: '0',
      max_fee: '0',
    });
  }
  if (Number(p.rebate_rate || 0) > 0 || Number(p.rebate_fixed_fee || 0) > 0) {
    synthesized.push({
      _uid: makeUid(),
      fee_scene: 8,
      calc_mode: 3,
      rate: decimalToPercentInput(p.rebate_rate, true) || '0',
      fixed_fee: trimDecimal(p.rebate_fixed_fee) || '0',
      min_fee: '0',
      max_fee: '0',
    });
  }
  return synthesized;
}

function mapSetupProducts(list?: AccountSetupProductItem[]): EditableProductRow[] {
  return (list ?? []).map((p) => ({
    ...p,
    min_amount: trimDecimal(p.min_amount),
    max_amount: trimDecimal(p.max_amount),
    daily_limit: trimDecimal(p.daily_limit) || '0',
    fixed_amounts: p.fixed_amounts || '',
    priority: p.priority || 100,
    status: p.status || 1,
    cost_rate: decimalToPercentInput(p.cost_rate, true),
    cost_fixed_fee: trimDecimal(p.cost_fixed_fee),
    fail_fixed_fee: trimDecimal(p.fail_fixed_fee),
    rebate_rate: decimalToPercentInput(p.rebate_rate, false),
    rebate_fixed_fee: trimDecimal(p.rebate_fixed_fee),
    schedule_start_time: p.schedule_start_time || '00:00',
    schedule_end_time: p.schedule_end_time || '23:59',
    schedule_timezone: 'Local',
    cost_rules: buildInitialCostRules(p),
    _uid: makeUid(),
  }));
}

export function ChannelAccountSetupPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const navigate = useNavigate();

  const paramAccountCode = searchParams.get('account_code') || '';
  const paramChannelCode = searchParams.get('channel_code') || '';
  const paramTab = searchParams.get('tab');
  const activeTab: 'basic' | 'products' = paramAccountCode && paramTab === 'products' ? 'products' : 'basic';
  const preserveNoticeRef = useRef(false);

  const highlightProductId = Number(searchParams.get('highlight_product_id') || 0);
  const highlightProductCode = (searchParams.get('highlight_product_code') || '').trim();
  const highlightMethod = (searchParams.get('highlight_method') || '').trim().toUpperCase();
  const highlightBiz = Number(searchParams.get('highlight_biz') || 0);
  const highlightCurrency = (searchParams.get('highlight_currency') || '').trim().toUpperCase();
  const highlightScene = Number(searchParams.get('highlight_scene') || 0);
  const highlightKey = [
    paramAccountCode,
    highlightProductId || '',
    highlightProductCode,
    highlightMethod,
    highlightBiz || '',
    highlightCurrency,
    highlightScene || '',
  ].join('|');
  const hasHighlightTarget =
    activeTab === 'products' &&
    Boolean(highlightProductId > 0 || highlightProductCode || highlightMethod);

  const highlightedCardRef = useRef<HTMLDivElement | null>(null);
  const scrolledHighlightKeyRef = useRef('');

  const dismissHighlight = () => {
    scrolledHighlightKeyRef.current = '';
    const next = new URLSearchParams(searchParams);
    next.delete('highlight_product_id');
    next.delete('highlight_product_code');
    next.delete('highlight_method');
    next.delete('highlight_biz');
    next.delete('highlight_currency');
    next.delete('highlight_scene');
    setSearchParams(next, { replace: true });
  };

  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [adapters, setAdapters] = useState<AdapterMetadata[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [setup, setSetup] = useState<ChannelAccountSetupResp | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 快速新建 / 编辑上游通道弹窗
  const [quickChannelOpen, setQuickChannelOpen] = useState(false);
  const [quickMode, setQuickMode] = useState<'create' | 'edit'>('create');

  // 商户账户基础表单
  const [accountCode, setAccountCode] = useState('');
  const [channelCode, setChannelCode] = useState(paramChannelCode);
  const [accountName, setAccountName] = useState('');
  const [mid, setMid] = useState('');
  const [dailyLimit, setDailyLimit] = useState('0');
  const [monthlyLimit, setMonthlyLimit] = useState('0');
  const [limitCurrency, setLimitCurrency] = useState('USD');
  const [weight, setWeight] = useState(100);
  const [status, setStatus] = useState(1);
  const [egressProxy, setEgressProxy] = useState('');
  const [remark, setRemark] = useState('');
  const [syncOrderEnabled, setSyncOrderEnabled] = useState(true);
  const [syncOrderIntervalSec, setSyncOrderIntervalSec] = useState('0');
  const [syncBalanceEnabled, setSyncBalanceEnabled] = useState(true);
  const [syncBalanceIntervalSec, setSyncBalanceIntervalSec] = useState('0');
  const [disableUnlisted, setDisableUnlisted] = useState(true);

  // 分组 API 配置表单值、已保存敏感键集合与明文预览开关
  const [configValues, setConfigValues] = useState<Record<string, string>>({});
  const [configuredSecrets, setConfiguredSecrets] = useState<Set<string>>(new Set());
  const [revealedSecrets, setRevealedSecrets] = useState<Set<string>>(new Set());

  // 已勾选开放的代收/代付方式列表
  const [rows, setRows] = useState<EditableProductRow[]>([]);
  const [productBizTab, setProductBizTab] = useState<'payin' | 'payout'>('payin');
  const productCardRefs = useRef<Map<string, HTMLDivElement>>(new Map());
  const [pendingScrollUid, setPendingScrollUid] = useState('');
  const [newlyAddedUid, setNewlyAddedUid] = useState('');

  useEffect(() => {
    void Promise.allSettled([
      adminApi.listChannels({ page: 1, page_size: 100 }),
      adminApi.listAdapters(),
      adminApi.listCurrencies({ status: 1 }),
    ]).then(([channelsRes, adaptersRes, currenciesRes]) => {
      if (channelsRes.status === 'fulfilled') {
        const list = channelsRes.value.items ?? [];
        setChannels(list);
        if (!paramAccountCode && !paramChannelCode && list.length > 0) {
          setChannelCode(list[0].channel_code);
        }
      } else {
        setError(channelsRes.reason instanceof Error ? channelsRes.reason.message : '加载通道列表失败');
      }
      if (adaptersRes.status === 'fulfilled') {
        setAdapters(adaptersRes.value.items ?? []);
      }
      if (currenciesRes.status === 'fulfilled') {
        setCurrencies(currenciesRes.value.items ?? []);
      }
    });
  }, []);

  const currencyOptions = useMemo<CurrencyOption[]>(() => {
    if (currencies.length > 0) {
      return currencies
        .filter((c) => Boolean(c.code))
        .map((c) => ({ code: c.code, name: c.name, symbol: c.symbol }));
    }
    return FALLBACK_CURRENCIES.map((code) => ({ code }));
  }, [currencies]);

  const currencyNameByCode = useMemo(() => {
    const map = new Map<string, string>();
    for (const c of currencyOptions) {
      if (c.name) map.set(c.code, c.name);
    }
    return map;
  }, [currencyOptions]);

  const currentChannel = useMemo<ChannelInfo | null>(() => {
    const matched = channels.find((c) => c.channel_code === channelCode);
    if (matched) return matched;
    if (setup?.channel && setup.channel.channel_code === channelCode) {
      return setup.channel;
    }
    return null;
  }, [channels, setup?.channel, channelCode]);

  const channelSupportedCountries = useMemo<string[]>(() => {
    const setupCountries =
      setup?.channel?.channel_code === channelCode ? setup.channel.supported_countries : undefined;
    const listCountries = channels.find((c) => c.channel_code === channelCode)?.supported_countries;
    return normalizeSupportedCodes(setupCountries, listCountries);
  }, [setup?.channel, channels, channelCode]);

  const channelSupportedCurrencies = useMemo<string[]>(() => {
    const setupCcys =
      setup?.channel?.channel_code === channelCode ? setup.channel.supported_currencies : undefined;
    const listCcys = channels.find((c) => c.channel_code === channelCode)?.supported_currencies;
    return normalizeSupportedCodes(setupCcys, listCcys);
  }, [setup?.channel, channels, channelCode]);

  const currentAdapter = useMemo<AdapterMetadata | undefined>(() => {
    if (setup?.adapter && (!currentChannel?.adapter_code || setup.adapter.code === currentChannel.adapter_code)) {
      return setup.adapter;
    }
    return adapters.find((a) => a.code === currentChannel?.adapter_code) ?? setup?.adapter;
  }, [setup?.adapter, adapters, currentChannel?.adapter_code]);

  const adapterSupportedCountries = useMemo<string[]>(
    () => normalizeSupportedCodes(currentAdapter?.supported_countries),
    [currentAdapter],
  );

  const adapterSupportedCurrencies = useMemo<string[]>(
    () => normalizeSupportedCodes(currentAdapter?.supported_currencies),
    [currentAdapter],
  );

  const effectiveCountryScope = useMemo<ScopedCodeResult>(
    () => intersectScopes(channelSupportedCountries, adapterSupportedCountries),
    [channelSupportedCountries, adapterSupportedCountries],
  );

  const effectiveCurrencyScope = useMemo<ScopedCodeResult>(
    () => intersectScopes(channelSupportedCurrencies, adapterSupportedCurrencies),
    [channelSupportedCurrencies, adapterSupportedCurrencies],
  );

  useEffect(() => {
    if (!paramAccountCode && !channelCode) return;
    setLoading(true);
    setError('');
    if (preserveNoticeRef.current) {
      preserveNoticeRef.current = false;
    } else {
      setNotice('');
    }

    adminApi
      .getChannelAccountSetup(paramAccountCode ? { account_code: paramAccountCode } : { channel_code: channelCode })
      .then((res) => {
        setSetup(res);
        setConfiguredSecrets(new Set(res.configured_secret_keys ?? []));
        if (res.channel?.channel_code) {
          setChannelCode(res.channel.channel_code);
        }

        if (res.account) {
          setAccountCode(res.account.account_code);
          setAccountName(res.account.account_name);
          setMid(res.account.mid || '');
          setDailyLimit(trimDecimal(res.account.daily_limit) || '0');
          setMonthlyLimit(trimDecimal(res.account.monthly_limit) || '0');
          setLimitCurrency(res.account.limit_currency || 'USD');
          setWeight(res.account.weight || 100);
          setStatus(res.account.status || 1);
          setEgressProxy(res.account.egress_proxy || '');
          setRemark(res.account.remark || '');
          setSyncOrderEnabled(Boolean(res.account.sync_order_enabled));
          setSyncOrderIntervalSec(String(res.account.sync_order_interval_sec ?? 0));
          setSyncBalanceEnabled(Boolean(res.account.sync_balance_enabled));
          setSyncBalanceIntervalSec(String(res.account.sync_balance_interval_sec ?? 0));

          const nextCfg: Record<string, string> = {};
          if (res.account.extra_config_json) {
            try {
              const parsed = JSON.parse(res.account.extra_config_json) as Record<string, unknown>;
              for (const [k, v] of Object.entries(parsed)) {
                if (v !== null && v !== undefined) nextCfg[k] = String(v);
              }
            } catch {
              // ignore invalid extra json
            }
          }
          setConfigValues(nextCfg);
        } else {
          setAccountCode('');
          setAccountName('');
          setMid('');
          setDailyLimit('0');
          setMonthlyLimit('0');
          setLimitCurrency('USD');
          setWeight(100);
          setStatus(1);
          setEgressProxy('');
          setRemark('');
          setSyncOrderEnabled(true);
          setSyncOrderIntervalSec('0');
          setSyncBalanceEnabled(true);
          setSyncBalanceIntervalSec('0');
          setConfigValues({});
        }

        setRows(mapSetupProducts(res.products));
      })
      .catch((err) => setError(err instanceof Error ? err.message : '加载上游商户配置失败'))
      .finally(() => setLoading(false));
  }, [paramAccountCode, channelCode]);

  const activeBiz = useMemo(() => {
    let payin = false;
    let payout = false;
    for (const r of rows) {
      if ((r.status ?? 1) === 3) continue;
      if (r.biz_type === 1) payin = true;
      if (r.biz_type === 2) payout = true;
    }
    return { payin, payout };
  }, [rows]);

  const groupedSchema = useMemo(() => {
    const groups: Record<string, ConfigFieldSpec[]> = { common: [], payin: [], payout: [] };
    for (const field of setup?.adapter?.config_schema ?? []) {
      const g = field.group || 'common';
      if (!groups[g]) groups[g] = [];
      groups[g].push(field);
    }
    return Object.entries(groups).filter(([, list]) => list.length > 0);
  }, [setup]);

  const tradeWays = useMemo(() => setup?.adapter?.trade_ways ?? [], [setup]);
  const payinTradeWays = useMemo(() => tradeWays.filter((w) => w.biz_type === 1), [tradeWays]);
  const payoutTradeWays = useMemo(() => tradeWays.filter((w) => w.biz_type === 2), [tradeWays]);
  const payinRows = useMemo(() => rows.filter((r) => r.biz_type === 1), [rows]);
  const payoutRows = useMemo(() => rows.filter((r) => r.biz_type === 2), [rows]);
  const activeTradeWays = productBizTab === 'payin' ? payinTradeWays : payoutTradeWays;
  const activeRows = productBizTab === 'payin' ? payinRows : payoutRows;

  const highlightActive = hasHighlightTarget;

  const highlightedRowUid = useMemo(() => {
    if (!highlightActive || rows.length === 0) return '';
    if (highlightProductId > 0) {
      const byId = rows.find((r) => r.product_id === highlightProductId);
      if (byId) return byId._uid;
    }
    if (highlightProductCode) {
      const byCode = rows.find((r) => (r.product_code || '').trim() === highlightProductCode);
      if (byCode) return byCode._uid;
    }
    if (highlightMethod) {
      const byMethod = rows.find(
        (r) =>
          (r.method_code || '').trim().toUpperCase() === highlightMethod &&
          (!highlightBiz || r.biz_type === highlightBiz) &&
          (!highlightCurrency || (r.currency || '').trim().toUpperCase() === highlightCurrency),
      );
      if (byMethod) return byMethod._uid;
    }
    return '';
  }, [
    highlightActive,
    rows,
    highlightProductId,
    highlightProductCode,
    highlightMethod,
    highlightBiz,
    highlightCurrency,
  ]);

  const highlightedRow = useMemo(
    () => (highlightedRowUid ? rows.find((r) => r._uid === highlightedRowUid) ?? null : null),
    [rows, highlightedRowUid],
  );

  useEffect(() => {
    if (highlightedRow?.biz_type === 2 || (!highlightedRow && highlightActive && highlightBiz === 2)) {
      setProductBizTab('payout');
    } else if (
      highlightedRow?.biz_type === 1 ||
      (!highlightedRow && highlightActive && highlightBiz === 1)
    ) {
      setProductBizTab('payin');
    }
  }, [highlightedRow, highlightActive, highlightBiz]);

  useEffect(() => {
    if (
      !loading &&
      !highlightActive &&
      payinTradeWays.length === 0 &&
      payinRows.length === 0 &&
      (payoutTradeWays.length > 0 || payoutRows.length > 0)
    ) {
      setProductBizTab('payout');
    }
  }, [loading, highlightActive, payinTradeWays.length, payinRows.length, payoutTradeWays.length, payoutRows.length]);

  useEffect(() => {
    if (loading || !highlightedRowUid || !highlightedCardRef.current) return;
    if (scrolledHighlightKeyRef.current === highlightKey) return;
    scrolledHighlightKeyRef.current = highlightKey;
    highlightedCardRef.current.scrollIntoView({ behavior: 'smooth', block: 'center' });
  }, [loading, highlightedRowUid, highlightKey, productBizTab]);

  useEffect(() => {
    if (!pendingScrollUid) return;
    const rafId = requestAnimationFrame(() => {
      const el = productCardRefs.current.get(pendingScrollUid);
      if (el) {
        el.scrollIntoView({ behavior: 'smooth', block: 'center' });
        el.querySelector<HTMLElement>('select, input')?.focus({ preventScroll: true });
      }
      setPendingScrollUid('');
    });
    return () => cancelAnimationFrame(rafId);
  }, [pendingScrollUid, productBizTab, rows.length]);

  useEffect(() => {
    if (!newlyAddedUid) return;
    const timer = window.setTimeout(() => {
      setNewlyAddedUid((cur) => (cur === newlyAddedUid ? '' : cur));
    }, 3000);
    return () => window.clearTimeout(timer);
  }, [newlyAddedUid]);

  const highlightSceneMeta = highlightScene > 0 ? COST_FEE_SCENE_META[highlightScene] : undefined;
  const highlightGuidance =
    highlightScene > 0
      ? `请调整下方高亮卡片「通道费用明细」中的「${highlightScene}:${highlightSceneMeta?.label || `费用场景 ${highlightScene}`}」（如尚未添加请点击右上角「+ 增加费用」）`
      : '请调整下方高亮卡片「通道费用明细」中的对应费用项';

  const addTradeWayRow = (way: TradeWaySpec) => {
    const wayCurrencyScope = intersectScopes(
      channelSupportedCurrencies,
      adapterSupportedCurrencies,
      normalizeSupportedCodes(way.supported_currencies),
    );
    const defaultCcy =
      (wayCurrencyScope.limited ? wayCurrencyScope.codes[0] : currencyOptions[0]?.code) ||
      effectiveCurrencyScope.codes[0] ||
      currencyOptions[0]?.code ||
      'USD';
    const newUid = makeUid();
    setProductBizTab(way.biz_type === 2 ? 'payout' : 'payin');
    setRows((prev) => [
      ...prev,
      {
        _uid: newUid,
        biz_type: way.biz_type,
        method_code: way.method_code,
        product_name: way.display_name || way.name,
        country_code: '',
        currency: defaultCcy,
        min_amount: '1',
        max_amount: '5000',
        daily_limit: '0',
        fixed_amounts: '',
        settle_days: way.biz_type === 1 ? 1 : 0,
        priority: 100,
        status: 1,
        support_refund: way.biz_type === 1 && !!setup?.adapter?.capabilities?.supports_refund,
        cost_calc_mode: 3,
        cost_rate: '',
        cost_fixed_fee: '',
        fail_fixed_fee: '',
        rebate_rate: '',
        rebate_fixed_fee: '',
        schedule_start_time: '00:00',
        schedule_end_time: '23:59',
        schedule_timezone: 'Local',
        cost_rules: [
          {
            _uid: makeUid(),
            fee_scene: 1,
            calc_mode: 3,
            rate: '0',
            fixed_fee: '0',
            min_fee: '0',
            max_fee: '0',
          },
        ],
      },
    ]);
    setPendingScrollUid(newUid);
    setNewlyAddedUid(newUid);
  };

  const updateRow = (uid: string, patch: Partial<EditableProductRow>) => {
    setRows((prev) => prev.map((r) => (r._uid === uid ? { ...r, ...patch } : r)));
  };

  const removeRow = (uid: string) => {
    setRows((prev) => prev.filter((r) => r._uid !== uid));
    setPendingScrollUid((cur) => (cur === uid ? '' : cur));
    setNewlyAddedUid((cur) => (cur === uid ? '' : cur));
  };

  const addCostRuleRow = (productUid: string) => {
    setRows((prev) =>
      prev.map((r) => {
        if (r._uid !== productUid) return r;
        const used = new Set(r.cost_rules.map((c) => c.fee_scene));
        const nextScene = ALL_COST_SCENES.find((s) => !used.has(s));
        if (!nextScene) return r;
        return {
          ...r,
          cost_rules: [
            ...r.cost_rules,
            {
              _uid: makeUid(),
              fee_scene: nextScene,
              rate: '0',
              fixed_fee: '0',
              min_fee: '0',
              max_fee: '0',
            },
          ],
        };
      }),
    );
  };

  const updateCostRuleRow = (
    productUid: string,
    ruleUid: string,
    patch: Partial<EditableCostRuleItem>,
  ) => {
    setRows((prev) =>
      prev.map((r) =>
        r._uid === productUid
          ? {
              ...r,
              cost_rules: r.cost_rules.map((c) => (c._uid === ruleUid ? { ...c, ...patch } : c)),
            }
          : r,
      ),
    );
  };

  const removeCostRuleRow = (productUid: string, ruleUid: string) => {
    setRows((prev) =>
      prev.map((r) =>
        r._uid === productUid
          ? {
              ...r,
              cost_rules: r.cost_rules.filter((c) => c._uid !== ruleUid),
            }
          : r,
      ),
    );
  };

  const toggleReveal = (key: string) => {
    setRevealedSecrets((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const switchTab = (nextTab: 'basic' | 'products') => {
    if (!paramAccountCode || nextTab === activeTab) return;
    setError('');
    setNotice('');
    setSearchParams({ account_code: paramAccountCode, tab: nextTab });
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');

    if (activeTab === 'products') {
      for (const r of rows) {
        const failOnTab = r.biz_type === 2 ? 'payout' : 'payin';
        const seenScenes = new Set<number>();
        for (const cr of r.cost_rules) {
          if (seenScenes.has(cr.fee_scene)) {
            setProductBizTab(failOnTab);
            setError(
              `产品 ${r.method_code}（${r.currency}）存在重复的费用类型（${cr.fee_scene}:${COST_FEE_SCENE_META[cr.fee_scene]?.label || '未知'}），请合并或修改`,
            );
            return;
          }
          seenScenes.add(cr.fee_scene);
          if (!isValidPercentInput(cr.rate, { max: 100 })) {
            setProductBizTab(failOnTab);
            setError(
              `产品 ${r.method_code}（${r.currency}）的费用百分比无效，请填写 0~100 的数字（如 5 表示 5%）`,
            );
            return;
          }
          if (
            !isValidNonNegativeDecimal(cr.fixed_fee) ||
            !isValidNonNegativeDecimal(cr.min_fee) ||
            !isValidNonNegativeDecimal(cr.max_fee)
          ) {
            setProductBizTab(failOnTab);
            setError(`产品 ${r.method_code}（${r.currency}）的固定值/保底/封顶须为非负数字`);
            return;
          }
          const minV = Number(cr.min_fee || 0);
          const maxV = Number(cr.max_fee || 0);
          if (maxV > 0 && minV > maxV) {
            setProductBizTab(failOnTab);
            setError(
              `产品 ${r.method_code}（${r.currency}）的最小值/保底（${minV}）不能大于最大值/封顶（${maxV}）`,
            );
            return;
          }
        }
        const startT = (r.schedule_start_time || '').trim();
        const endT = (r.schedule_end_time || '').trim();
        if ((startT === '') !== (endT === '')) {
          setProductBizTab(failOnTab);
          setError(`产品 ${r.method_code}（${r.currency}）的每日启用时间需同时填写开始与结束时间，或全部留空`);
          return;
        }
      }
      if (!setup?.account) {
        setError('尚未加载到上游商户基础信息，请刷新后重试');
        return;
      }
    }

    setSaving(true);
    try {
      if (activeTab === 'basic') {
        const cleanConfig: Record<string, string> = {};
        for (const [k, v] of Object.entries(configValues)) {
          if (v.trim() !== '') cleanConfig[k] = v.trim();
        }
        const res = await adminApi.saveChannelAccountSetup({
          account_code: accountCode.trim(),
          channel_code: channelCode.trim(),
          account_name: accountName.trim(),
          mid: mid.trim(),
          config: cleanConfig,
          settlement_currency: setup?.account?.settlement_currency,
          daily_limit: dailyLimit.trim() || '0',
          monthly_limit: monthlyLimit.trim() || '0',
          limit_currency: limitCurrency.trim() || 'USD',
          limit_timezone: setup?.account?.limit_timezone,
          weight: Number(weight) || 100,
          status: Number(status) || 1,
          egress_proxy: egressProxy.trim(),
          remark: remark.trim(),
          sync_order_enabled: syncOrderEnabled,
          sync_order_interval_sec: Math.max(0, Math.floor(Number(syncOrderIntervalSec) || 0)),
          sync_balance_enabled: syncBalanceEnabled,
          sync_balance_interval_sec: Math.max(0, Math.floor(Number(syncBalanceIntervalSec) || 0)),
          disable_unlisted_products: false,
          products: [],
        });

        setConfiguredSecrets(new Set(res.configured_secret_keys ?? []));
        setSetup((prev) =>
          prev
            ? {
                ...prev,
                account: res.account ?? prev.account,
                products: res.products ?? prev.products,
              }
            : prev,
        );
        if (res.products) {
          setRows(mapSetupProducts(res.products));
        }
        clearAllUnsavedChanges();

        if (!paramAccountCode && res.account?.account_code) {
          preserveNoticeRef.current = true;
          setNotice(
            `基础配置保存成功：上游商户「${res.account.account_code}」已创建，全集群缓存已热更新。`,
          );
          setSearchParams({ account_code: res.account.account_code, tab: 'basic' });
        } else {
          setNotice('基础配置保存成功，全集群缓存已热更新。');
        }
      } else {
        const persistedAcc = setup!.account!;
        const res = await adminApi.saveChannelAccountSetup({
          account_code: persistedAcc.account_code,
          channel_code: persistedAcc.channel_code,
          account_name: persistedAcc.account_name,
          mid: persistedAcc.mid || '',
          config: {},
          settlement_currency: persistedAcc.settlement_currency,
          daily_limit: persistedAcc.daily_limit || '0',
          monthly_limit: persistedAcc.monthly_limit || '0',
          limit_currency: persistedAcc.limit_currency || 'USD',
          limit_timezone: persistedAcc.limit_timezone,
          weight: persistedAcc.weight || 100,
          status: persistedAcc.status || 1,
          egress_proxy: persistedAcc.egress_proxy || '',
          remark: persistedAcc.remark || '',
          sync_order_enabled: Boolean(persistedAcc.sync_order_enabled),
          sync_order_interval_sec: persistedAcc.sync_order_interval_sec ?? 0,
          sync_balance_enabled: Boolean(persistedAcc.sync_balance_enabled),
          sync_balance_interval_sec: persistedAcc.sync_balance_interval_sec ?? 0,
          disable_unlisted_products: disableUnlisted,
          products: rows.map(({ _uid: _, cost_rules, ...rest }) => {
            const startT = (rest.schedule_start_time || '').trim();
            const endT = (rest.schedule_end_time || '').trim();
            const isAllDay = (!startT && !endT) || (startT === '00:00' && endT === '23:59');
            const mappedCostRules: AccountSetupCostRuleItem[] = (cost_rules ?? []).map((cr) => {
              const rateDec = percentInputToDecimal(cr.rate, '0');
              const fixedVal = (cr.fixed_fee || '').trim() || '0';
              const minVal = (cr.min_fee || '').trim() || '0';
              const maxVal = (cr.max_fee || '').trim() || '0';
              const rNum = Number(rateDec || 0);
              const fNum = Number(fixedVal || 0);
              const inferredMode = rNum > 0 && fNum === 0 ? 1 : rNum === 0 && fNum > 0 ? 2 : 3;
              return {
                fee_scene: cr.fee_scene,
                calc_mode: inferredMode,
                rate: rateDec,
                fixed_fee: fixedVal,
                min_fee: minVal,
                max_fee: maxVal,
                fee_currency: cr.fee_currency || '',
                rule_code: cr.rule_code || '',
              };
            });
            const primaryRule = mappedCostRules.find((c) => c.fee_scene === 1);
            const failRule = mappedCostRules.find((c) => c.fee_scene === 2);
            const rebateRule = mappedCostRules.find((c) => c.fee_scene === 8);
            return {
              ...rest,
              daily_limit: (rest.daily_limit || '').trim() || '0',
              fixed_amounts: (rest.fixed_amounts || '').trim(),
              priority: Number(rest.priority) || 100,
              status: Number(rest.status) || 1,
              cost_calc_mode: primaryRule?.calc_mode ?? 0,
              cost_rate: primaryRule?.rate ?? '',
              cost_fixed_fee: primaryRule?.fixed_fee ?? '',
              cost_min_fee: primaryRule?.min_fee ?? '',
              cost_max_fee: primaryRule?.max_fee ?? '',
              fail_fixed_fee: failRule?.fixed_fee ?? '',
              rebate_rate: rebateRule?.rate ?? '',
              rebate_fixed_fee: rebateRule?.fixed_fee ?? '',
              schedule_start_time: isAllDay ? '' : startT,
              schedule_end_time: isAllDay ? '' : endT,
              schedule_timezone: 'Local',
              sync_cost_rules: true,
              cost_rules: mappedCostRules,
            };
          }),
        });

        setSetup((prev) =>
          prev
            ? {
                ...prev,
                products: res.products ?? prev.products,
              }
            : prev,
        );
        setRows(mapSetupProducts(res.products));
        clearAllUnsavedChanges();
        setNotice(
          `产品配置保存成功：已同步 ${res.products?.length ?? 0} 个通道产品` +
            (res.disabled_product_count ? `，已软停用 ${res.disabled_product_count} 个未列出产品` : '') +
            '，全集群缓存已热更新。',
        );
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSaving(false);
    }
  };

  const openQuickChannelModal = () => {
    setQuickMode('create');
    setQuickChannelOpen(true);
  };

  const openEditCurrentChannel = () => {
    if (!currentChannel) return;
    setQuickMode('edit');
    setQuickChannelOpen(true);
  };

  const handleQuickChannelSaved = async (saved: ChannelInfo, mode: 'create' | 'edit') => {
    const code = saved.channel_code;
    const name = saved.channel_name;
    const listRes = await adminApi.listChannels({ page: 1, page_size: 100 }).catch(() => null);
    if (listRes?.items) {
      setChannels(listRes.items);
    } else {
      setChannels((prev) =>
        prev.some((c) => c.channel_code === code)
          ? prev.map((c) => (c.channel_code === code ? { ...c, ...saved } : c))
          : [saved, ...prev],
      );
    }

    if (mode === 'edit') {
      setSetup((prev) =>
        prev?.channel && prev.channel.channel_code === code
          ? { ...prev, channel: { ...prev.channel, ...saved } }
          : prev,
      );
      setQuickChannelOpen(false);
      setNotice(`已更新上游通道「${name} (${code})」，下方通道产品与网关配置已同步。`);
    } else {
      setChannelCode(code);
      setQuickChannelOpen(false);
      setNotice(`已新建并选中上游通道「${name} (${code})」，可继续填写下方商户与开放方式。`);
    }
  };

  return (
    <>
      <form onSubmit={handleSave} className="space-y-6 pt-2 pb-12">
      {/* 吸顶浅色顶栏 */}
      <div className="sticky top-14 z-10 -mx-5 sm:-mx-8 lg:-mx-10 px-5 sm:px-8 lg:px-10 py-3.5 border-b border-apple-hairline bg-apple-canvas-parchment/80 backdrop-blur-xl flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3 min-w-0">
          <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels')}>
            <ArrowLeft className="h-3.5 w-3.5" />
            返回
          </Button>
          <div className="min-w-0">
            <h1 className="text-base sm:text-lg font-semibold text-apple-ink truncate">
              {!paramAccountCode
                ? '新建上游商户 · 基础配置'
                : activeTab === 'products'
                  ? `产品配置：${paramAccountCode}`
                  : `基础配置：${paramAccountCode}`}
            </h1>
            <p className="text-xs text-apple-ink-muted-48 truncate mt-0.5">
              {!paramAccountCode
                ? '填写上游商户基础信息、总限额、同步策略与加密 API 凭据'
                : activeTab === 'products'
                  ? '管理该上游商户开通的代收 / 代付通道产品、限额、成本费率与每日启用时间'
                  : '管理上游商户资料、总限额、同步策略与加密 API 密钥舱'}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2.5 shrink-0">
          {paramAccountCode && (
            <div className="inline-flex items-center gap-1 rounded-apple-pill border border-apple-hairline bg-apple-canvas p-1">
              <button
                type="button"
                onClick={() => switchTab('basic')}
                className={cn(
                  'inline-flex items-center gap-1.5 rounded-apple-pill px-3 py-1 text-xs font-semibold transition-colors cursor-pointer',
                  activeTab === 'basic'
                    ? 'bg-apple-ink text-apple-on-dark'
                    : 'text-apple-ink-muted-80 hover:bg-apple-canvas-parchment hover:text-apple-ink',
                )}
              >
                <Settings2 className="h-3.5 w-3.5" />
                基础配置
              </button>
              <button
                type="button"
                onClick={() => switchTab('products')}
                className={cn(
                  'inline-flex items-center gap-1.5 rounded-apple-pill px-3 py-1 text-xs font-semibold transition-colors cursor-pointer',
                  activeTab === 'products'
                    ? 'bg-apple-ink text-apple-on-dark'
                    : 'text-apple-ink-muted-80 hover:bg-apple-canvas-parchment hover:text-apple-ink',
                )}
              >
                <Layers className="h-3.5 w-3.5" />
                产品配置 ({rows.length})
              </button>
            </div>
          )}
          <Button type="submit" disabled={saving || loading}>
            <Save className="h-4 w-4" />
            {saving
              ? '保存中...'
              : activeTab === 'products'
                ? '保存产品配置'
                : paramAccountCode
                  ? '保存基础配置'
                  : '创建上游商户'}
          </Button>
        </div>
      </div>

      {error && <Alert tone="red">{error}</Alert>}
      {notice && (
        <Alert tone="green">
          <span className="inline-flex items-center gap-1.5">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            {notice}
          </span>
        </Alert>
      )}

      {/* 第 1 步：商户基本信息与限额 */}
      {activeTab === 'basic' && (
      <Card id="setup-step-1" className="p-5 sm:p-6 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-3.5">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">1. 商户基础信息与总限额</h2>
            <p className="text-xs text-slate-500 mt-0.5">对应你在上游（如 PayPlus）的单个商户账号 / MID</p>
          </div>
          {setup?.adapter && (
            <Badge tone="cyan" dot>
              适配器: {setup.adapter.name} ({setup.adapter.code})
            </Badge>
          )}
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <div>
            <div className="flex items-center justify-between gap-2">
              <Label required>所属上游通道</Label>
              <div className="flex items-center gap-2.5 mb-1">
                {currentChannel && (
                  <button
                    type="button"
                    onClick={openEditCurrentChannel}
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-slate-600 hover:text-slate-900 hover:underline cursor-pointer"
                  >
                    <Pencil className="h-3 w-3" />
                    编辑通道
                  </button>
                )}
                {!paramAccountCode && (
                  <button
                    type="button"
                    onClick={openQuickChannelModal}
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-sky-700 hover:text-sky-800 hover:underline cursor-pointer"
                  >
                    <Plus className="h-3 w-3" />
                    快速新建通道
                  </button>
                )}
              </div>
            </div>
            <Select
              value={channelCode}
              disabled={!!paramAccountCode}
              onChange={(e) => setChannelCode(e.target.value)}
            >
              {channels.length === 0 && <option value="">暂无通道，请点击右上角快速新建</option>}
              {channels.map((c) => (
                <option key={c.channel_code} value={c.channel_code}>
                  {c.channel_name} ({c.channel_code})
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label required>商户账号编码（account_code）</Label>
            <Input
              required
              disabled={!!paramAccountCode}
              placeholder="如 PAYPLUS_US_MID01"
              value={accountCode}
              onChange={(e) => setAccountCode(e.target.value)}
              className="font-mono"
            />
          </div>
          <div>
            <Label required>商户展示名称</Label>
            <Input
              required
              placeholder="如 PayPlus 美区主力户"
              value={accountName}
              onChange={(e) => setAccountName(e.target.value)}
            />
          </div>
          <div>
            <Label>上游 MID / 商户号</Label>
            <Input placeholder="可选" value={mid} onChange={(e) => setMid(e.target.value)} className="font-mono" />
          </div>
          <div>
            <Label>日累计限额（0 不限）</Label>
            <Input value={dailyLimit} onChange={(e) => setDailyLimit(e.target.value)} className="font-mono tabular-nums" />
          </div>
          <div>
            <Label>月累计限额（0 不限）</Label>
            <Input value={monthlyLimit} onChange={(e) => setMonthlyLimit(e.target.value)} className="font-mono tabular-nums" />
          </div>
          <div>
            <Label>单位</Label>
            <Select value={limitCurrency} onChange={(e) => setLimitCurrency(e.target.value)}>
              {limitCurrency && !currencyOptions.some((c) => c.code === limitCurrency) && (
                <option value={limitCurrency}>{limitCurrency}</option>
              )}
              {currencyOptions.map((c) => (
                <option key={c.code} value={c.code}>
                  {c.name ? `${c.code} - ${c.name}` : c.code}
                </option>
              ))}
            </Select>
          </div>
          <div>
            <Label>默认路由权重</Label>
            <Input
              type="number"
              value={weight}
              onChange={(e) => setWeight(Number(e.target.value))}
              className="font-mono tabular-nums"
            />
          </div>
          <div>
            <Label>状态</Label>
            <Select value={status} onChange={(e) => setStatus(Number(e.target.value))}>
              <option value={1}>启用</option>
              <option value={2}>熔断降级</option>
              <option value={3}>禁用</option>
            </Select>
          </div>
          <div>
            <Label>出口固定代理 (egress_proxy)</Label>
            <Input
              placeholder="留空表示直连（可选 socks5/http）"
              value={egressProxy}
              onChange={(e) => setEgressProxy(e.target.value)}
              className="font-mono"
            />
          </div>
          <div>
            <Label>运营备注</Label>
            <Input
              placeholder="例如：美区主力户，高转化收单"
              value={remark}
              onChange={(e) => setRemark(e.target.value)}
            />
          </div>
        </div>

        {/* 定时同步策略：订单状态同步 + 通道余额同步 */}
        <div className="pt-4 border-t border-slate-200 grid grid-cols-1 md:grid-cols-2 gap-4">
          {[
            {
              key: 'order',
              title: '定时同步订单状态',
              desc: '主动轮询未终态订单，兜底上游异步回调漏推或超时',
              enabled: syncOrderEnabled,
              setEnabled: setSyncOrderEnabled,
              secText: syncOrderIntervalSec,
              setSecText: setSyncOrderIntervalSec,
              offHint: '已关闭定时查单，仅依赖上游异步 Webhook 通知推进终态',
              onDefaultHint: '当前生效：按系统默认间隔执行（0 = 系统默认）',
              onCustomHint: (sec: number) => `当前生效：每 ${sec} 秒主动同步一次未终态订单`,
            },
            {
              key: 'balance',
              title: '定时同步通道余额',
              desc: '定时拉取上游真实可用/冻结余额，供通道列表与出款风控参考',
              enabled: syncBalanceEnabled,
              setEnabled: setSyncBalanceEnabled,
              secText: syncBalanceIntervalSec,
              setSecText: setSyncBalanceIntervalSec,
              offHint: '已关闭定时余额同步，仅支持手动刷新或由系统按需触发',
              onDefaultHint: '当前生效：按系统默认间隔执行（0 = 系统默认）',
              onCustomHint: (sec: number) => `当前生效：每 ${sec} 秒主动拉取一次上游余额`,
            },
          ].map((card) => {
            const parsedSec = Math.max(0, Math.floor(Number(card.secText) || 0));
            return (
              <div
                key={card.key}
                className={cn(
                  'rounded-apple-lg border p-4 space-y-3 transition-colors',
                  card.enabled
                    ? 'border-apple-hairline bg-apple-surface-pearl'
                    : 'border-apple-hairline bg-apple-canvas-parchment/60 opacity-75',
                )}
              >
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <div className="text-xs font-semibold text-apple-ink">{card.title}</div>
                    <div className="text-[11px] text-apple-ink-muted-48 mt-0.5">{card.desc}</div>
                  </div>
                  <label className="inline-flex items-center gap-2 cursor-pointer select-none shrink-0">
                    <button
                      type="button"
                      role="switch"
                      aria-checked={card.enabled}
                      onClick={() => card.setEnabled(!card.enabled)}
                      className={cn(
                        'relative inline-flex h-5 w-9 shrink-0 items-center rounded-apple-pill transition-colors cursor-pointer',
                        card.enabled ? 'bg-apple-primary' : 'bg-apple-surface-chip-translucent',
                      )}
                    >
                      <span
                        className={cn(
                          'inline-block h-4 w-4 rounded-apple-full bg-apple-canvas transition-transform',
                          card.enabled ? 'translate-x-4.5' : 'translate-x-0.5',
                        )}
                      />
                    </button>
                    <span
                      className={cn(
                        'text-xs font-semibold',
                        card.enabled ? 'text-apple-ink' : 'text-apple-ink-muted-48',
                      )}
                    >
                      {card.enabled ? '已开启' : '已关闭'}
                    </span>
                  </label>
                </div>

                <div>
                  <Label>同步间隔时间（填 0 表示按系统默认策略执行）</Label>
                  <div className="relative">
                    <Input
                      type="number"
                      min={0}
                      disabled={!card.enabled}
                      placeholder="0 = 按系统默认"
                      value={card.secText}
                      onChange={(e) => card.setSecText(e.target.value)}
                      className="font-mono tabular-nums pr-10"
                    />
                    <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs font-medium text-slate-500">
                      秒
                    </span>
                  </div>
                  <div
                    className={cn(
                      'mt-1.5 text-[11px]',
                      card.enabled ? 'text-sky-700' : 'text-slate-400',
                    )}
                  >
                    {!card.enabled
                      ? card.offHint
                      : parsedSec === 0
                        ? card.onDefaultHint
                        : card.onCustomHint(parsedSec)}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      </Card>
      )}

      {/* 独立视图：产品配置（代收 / 代付限额与成本） */}
      {activeTab === 'products' && (
        <>
          <Card className="px-5 py-3.5 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-x-5 gap-y-2 text-xs flex-1 min-w-0">
              <div className="flex items-center gap-1.5">
                <span className="text-apple-ink-muted-48">所属通道</span>
                <span className="font-mono font-semibold text-apple-ink">{channelCode || '-'}</span>
                {currentChannel?.channel_name && (
                  <span className="text-apple-ink-muted-80">({currentChannel.channel_name})</span>
                )}
              </div>
              {setup?.adapter && (
                <div className="flex items-center gap-1.5">
                  <span className="text-apple-ink-muted-48">适配器</span>
                  <Badge tone="cyan" dot>
                    {setup.adapter.name} ({setup.adapter.code})
                  </Badge>
                </div>
              )}
              <div className="flex items-center gap-1.5">
                <span className="text-apple-ink-muted-48">上游商户</span>
                <span className="font-medium text-apple-ink">{accountName || '-'}</span>
                {mid && <span className="font-mono text-apple-ink-muted-48">MID: {mid}</span>}
              </div>
              <div className="flex items-center gap-1.5">
                <span className="text-apple-ink-muted-48">支持国家</span>
                <span
                  className="font-mono font-medium text-apple-ink"
                  title={formatScopeSummary(effectiveCountryScope)}
                >
                  {formatScopeSummary(effectiveCountryScope)}
                </span>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="text-apple-ink-muted-48">支持币种</span>
                <span
                  className="font-mono font-medium text-apple-ink"
                  title={formatScopeSummary(effectiveCurrencyScope)}
                >
                  {formatScopeSummary(effectiveCurrencyScope)}
                </span>
              </div>
            </div>
            {currentChannel && (
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={openEditCurrentChannel}
                className="shrink-0 self-end sm:self-center"
              >
                <Pencil className="h-3.5 w-3.5" />
                编辑通道
              </Button>
            )}
          </Card>

          <Card id="setup-step-2" className="p-5 sm:p-6 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-apple-divider-soft pb-3.5">
              <div>
                <h2 className="text-sm font-semibold text-apple-ink">产品配置（代收 / 代付限额与成本）</h2>
                <p className="text-xs text-apple-ink-muted-48 mt-0.5">
                  点击下方按钮添加通道产品，同一支付方式可按不同国家、币种或限额档位添加多条
                </p>
              </div>
              <label className="inline-flex items-center gap-2 text-xs text-apple-ink-muted-80 cursor-pointer">
                <input
                  type="checkbox"
                  checked={disableUnlisted}
                  onChange={(e) => setDisableUnlisted(e.target.checked)}
                  className="rounded border-apple-hairline bg-apple-canvas accent-apple-ink"
                />
                保存时自动停用未列出的历史通道产品
              </label>
            </div>

            {highlightActive && !loading && (
              highlightedRow ? (
                <div className="rounded-xl border border-amber-300 bg-amber-50/85 px-4 py-3 text-xs text-amber-950 flex flex-wrap items-center justify-between gap-3">
                  <div className="flex items-start gap-2.5 min-w-0">
                    <Target className="h-4 w-4 text-amber-600 shrink-0 mt-0.5" />
                    <div className="space-y-0.5 min-w-0">
                      <div className="font-semibold flex flex-wrap items-center gap-1.5">
                        <span>已定位待改费率产品：</span>
                        <span className="font-mono">
                          {highlightedRow.biz_type === 2 ? '代付' : '代收'} · {highlightedRow.method_code} · {highlightedRow.currency}
                        </span>
                        {highlightedRow.product_code && (
                          <span className="font-mono text-[11px] font-normal text-amber-800/80">
                            ({highlightedRow.product_code})
                          </span>
                        )}
                      </div>
                      <p className="text-amber-900/90">{highlightGuidance}</p>
                    </div>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      onClick={() =>
                        highlightedCardRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' })
                      }
                    >
                      定位到该条
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={dismissHighlight}
                    >
                      <X className="h-3.5 w-3.5" />
                      知道了
                    </Button>
                  </div>
                </div>
              ) : (
                <div className="rounded-xl border border-amber-200 bg-amber-50/50 px-4 py-3 text-xs text-amber-900 flex flex-wrap items-center justify-between gap-3">
                  <div className="flex items-start gap-2.5 min-w-0">
                    <Target className="h-4 w-4 text-amber-600 shrink-0 mt-0.5" />
                    <div className="space-y-0.5 min-w-0">
                      <div className="font-semibold">
                        未在当前生效产品中找到目标记录（
                        <span className="font-mono">
                          {highlightProductCode || highlightMethod || `#${highlightProductId}`}
                        </span>
                        ）
                      </div>
                      <p className="text-amber-800/90">
                        该通道产品可能已被停用或删除；如需新增，可在下方点击对应支付方式重新添加，或前往「通道运维 → 成本规则」查看。
                      </p>
                    </div>
                  </div>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={dismissHighlight}
                  >
                    <X className="h-3.5 w-3.5" />
                    知道了
                  </Button>
                </div>
              )
            )}

        {/* 代收 / 代付分标签切换 */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div
            className="inline-flex items-center gap-1 rounded-apple-pill border border-apple-hairline bg-apple-canvas-parchment p-1"
            role="tablist"
            aria-label="产品业务方向"
          >
            <button
              type="button"
              role="tab"
              aria-selected={productBizTab === 'payin'}
              onClick={() => setProductBizTab('payin')}
              className={cn(
                'inline-flex items-center gap-1.5 rounded-apple-pill px-3.5 py-1 text-xs font-semibold transition-colors cursor-pointer whitespace-nowrap',
                productBizTab === 'payin'
                  ? 'bg-apple-ink text-apple-on-dark'
                  : 'text-apple-ink-muted-80 hover:bg-apple-canvas hover:text-apple-ink',
              )}
            >
              代收产品 PayIn ({payinRows.length})
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={productBizTab === 'payout'}
              onClick={() => setProductBizTab('payout')}
              className={cn(
                'inline-flex items-center gap-1.5 rounded-apple-pill px-3.5 py-1 text-xs font-semibold transition-colors cursor-pointer whitespace-nowrap',
                productBizTab === 'payout'
                  ? 'bg-apple-ink text-apple-on-dark'
                  : 'text-apple-ink-muted-80 hover:bg-apple-canvas hover:text-apple-ink',
              )}
            >
              代付产品 PayOut ({payoutRows.length})
            </button>
          </div>
          <span className="text-[11px] text-apple-ink-muted-48">
            切换代收 / 代付标签不丢失未保存配置，点击右上角保存将一并提交
          </span>
        </div>

        {/* 快速勾选添加芯片（仅展示当前业务方向） */}
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs font-medium text-apple-ink-muted-80 shrink-0">
            {productBizTab === 'payin' ? '添加代收产品：' : '添加代付产品：'}
          </span>
          {activeTradeWays.length === 0 ? (
            <span className="text-xs text-apple-ink-muted-48">
              当前适配器暂未开放{productBizTab === 'payin' ? '代收' : '代付'}方式
            </span>
          ) : (
            activeTradeWays.map((w) => (
              <button
                key={`${w.biz_type}_${w.method_code}`}
                type="button"
                onClick={() => addTradeWayRow(w)}
                className={cn(
                  'inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer',
                  productBizTab === 'payin'
                    ? 'border-sky-200 bg-sky-50 text-sky-800 hover:bg-sky-100 hover:border-sky-300'
                    : 'border-emerald-200 bg-emerald-50 text-emerald-800 hover:bg-emerald-100 hover:border-emerald-300',
                )}
              >
                <Plus className="h-3 w-3" />
                <span>{w.name}</span>
                <span className="text-[11px] opacity-75 font-mono">
                  ({(w.supported_currencies ?? []).join('/')})
                </span>
              </button>
            ))
          )}
        </div>

        {/* 已添加方式明细表（仅展示当前业务方向） */}
        {activeRows.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-300 bg-slate-50 py-8 text-center text-xs text-slate-500">
            {productBizTab === 'payin'
              ? '尚未添加代收产品，请点击上方代收方式按钮添加'
              : '尚未添加代付产品，请点击上方代付方式按钮添加'}
          </div>
        ) : (
          <div className="space-y-3">
            {activeRows.map((row) => {
              const wayMeta = tradeWays.find(
                (w) => w.biz_type === row.biz_type && w.method_code === row.method_code,
              );
              const rowCurrencyScope = intersectScopes(
                channelSupportedCurrencies,
                adapterSupportedCurrencies,
                normalizeSupportedCodes(wayMeta?.supported_currencies),
              );
              const rowCurrencyOptions: CurrencyOption[] = rowCurrencyScope.limited
                ? rowCurrencyScope.codes.map((code) => ({ code, name: currencyNameByCode.get(code) }))
                : currencyOptions;

              const rowCountryScope = intersectScopes(
                channelSupportedCountries,
                adapterSupportedCountries,
                normalizeSupportedCodes(wayMeta?.supported_countries),
              );

              const isHighlighted = Boolean(highlightedRowUid && row._uid === highlightedRowUid);
              const isNewlyAdded = Boolean(newlyAddedUid && row._uid === newlyAddedUid);
              const rowStatus = row.status || 1;
              const targetHighlightScene = highlightScene === 0 ? 1 : highlightScene;
              const usedScenes = new Set(row.cost_rules.map((c) => c.fee_scene));
              const canAddMoreCostRules = row.cost_rules.length < ALL_COST_SCENES.length;
              const costCurrencyLabel = row.currency || 'USD';

              return (
                <div
                  key={row._uid}
                  ref={(el) => {
                    if (el) {
                      productCardRefs.current.set(row._uid, el);
                    } else {
                      productCardRefs.current.delete(row._uid);
                    }
                    if (isHighlighted) {
                      highlightedCardRef.current = el;
                    }
                  }}
                  className={cn(
                    'rounded-xl border p-4 space-y-3 transition-all',
                    isHighlighted
                      ? 'border-amber-400 bg-amber-50/40 ring-2 ring-amber-300/60 shadow-sm'
                      : isNewlyAdded
                        ? row.biz_type === 2
                          ? 'border-emerald-400 bg-emerald-50/40 ring-2 ring-emerald-300/60 shadow-sm'
                          : 'border-sky-400 bg-sky-50/40 ring-2 ring-sky-300/60 shadow-sm'
                        : rowStatus === 3
                          ? 'border-apple-hairline bg-apple-canvas-parchment/80 opacity-75'
                          : rowStatus === 2
                            ? 'border-amber-200 bg-amber-50/25'
                            : 'border-slate-200 bg-slate-50/70',
                  )}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone={row.biz_type === 1 ? 'cyan' : 'green'} dot>
                        {row.biz_type === 1 ? '代收 PayIn' : '代付 PayOut'}
                      </Badge>
                      {isNewlyAdded && (
                        <Badge tone={row.biz_type === 1 ? 'cyan' : 'green'}>新添加</Badge>
                      )}
                      <span className="text-sm font-semibold font-mono text-slate-900">{row.method_code}</span>
                      {row.product_code && (
                        <span className="text-xs font-mono text-slate-500">{row.product_code}</span>
                      )}
                      {isHighlighted && (
                        <Badge tone="amber" dot>
                          {highlightSceneMeta?.label ? `待修改：${highlightSceneMeta.label}` : '待修改费率'}
                        </Badge>
                      )}
                    </div>
                    <div className="flex items-center gap-2 shrink-0">
                      <div
                        className="inline-flex items-center gap-0.5 rounded-apple-pill border border-apple-hairline bg-apple-canvas p-0.5"
                        role="group"
                        aria-label="产品状态"
                      >
                        {(
                          [
                            { value: 1, label: '启用', activeCls: 'bg-emerald-600 text-white' },
                            { value: 2, label: '维护暂停', activeCls: 'bg-amber-500 text-white' },
                            { value: 3, label: '禁用', activeCls: 'bg-rose-600 text-white' },
                          ] as const
                        ).map((opt) => (
                          <button
                            key={opt.value}
                            type="button"
                            onClick={() => updateRow(row._uid, { status: opt.value })}
                            className={cn(
                              'rounded-apple-pill px-2.5 py-0.5 text-[11px] font-medium transition-colors cursor-pointer whitespace-nowrap',
                              rowStatus === opt.value
                                ? opt.activeCls
                                : 'text-apple-ink-muted-80 hover:bg-apple-canvas-parchment hover:text-apple-ink',
                            )}
                          >
                            {opt.label}
                          </button>
                        ))}
                      </div>
                      <Button type="button" variant="ghost" size="sm" onClick={() => removeRow(row._uid)}>
                        <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                      </Button>
                    </div>
                  </div>

                  <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
                    <div>
                      <Label required>币种</Label>
                      <Select
                        value={row.currency}
                        onChange={(e) => updateRow(row._uid, { currency: e.target.value })}
                      >
                        {row.currency && !rowCurrencyOptions.some((c) => c.code === row.currency) && (
                          <option value={row.currency}>{row.currency}</option>
                        )}
                        {rowCurrencyOptions.map((c) => (
                          <option key={c.code} value={c.code}>
                            {c.name ? `${c.code} - ${c.name}` : c.code}
                          </option>
                        ))}
                      </Select>
                      {rowCurrencyScope.limited && rowCurrencyScope.codes.length === 0 && (
                        <p className="mt-1 text-[11px] text-amber-600">通道与该支付方式支持的币种无交集</p>
                      )}
                    </div>
                    <div>
                      <Label>国家（空=不限）</Label>
                      <CountrySelect
                        value={row.country_code || ''}
                        emptyLabel="不限"
                        allowedCodes={rowCountryScope.limited ? rowCountryScope.codes : undefined}
                        onChange={(v) => updateRow(row._uid, { country_code: v })}
                      />
                      {rowCountryScope.limited && rowCountryScope.codes.length === 0 && (
                        <p className="mt-1 text-[11px] text-amber-600">通道与该支付方式支持的国家无交集</p>
                      )}
                    </div>
                    <div>
                      <Label>结算周期</Label>
                      <Select
                        value={String(row.settle_days ?? (row.biz_type === 1 ? 1 : 0))}
                        onChange={(e) => updateRow(row._uid, { settle_days: Number(e.target.value) })}
                      >
                        {![0, 1, 2, 3, 7].includes(Number(row.settle_days ?? 1)) && (
                          <option value={String(row.settle_days)}>{`T+${row.settle_days}`}</option>
                        )}
                        <option value="0">D0（当日）</option>
                        <option value="1">T+1（次日）</option>
                        <option value="2">T+2</option>
                        <option value="3">T+3</option>
                        <option value="7">T+7</option>
                      </Select>
                    </div>
                    <div>
                      <Label>优先级（越小越优先）</Label>
                      <Input
                        type="number"
                        min={1}
                        value={row.priority ?? 100}
                        onChange={(e) => updateRow(row._uid, { priority: Number(e.target.value) })}
                        className="font-mono tabular-nums"
                      />
                    </div>

                    <div>
                      <Label>单笔最小金额</Label>
                      <Input
                        value={row.min_amount || ''}
                        placeholder="1.00"
                        onChange={(e) => updateRow(row._uid, { min_amount: e.target.value })}
                        className="font-mono tabular-nums"
                      />
                    </div>
                    <div>
                      <Label>单笔最大金额</Label>
                      <Input
                        value={row.max_amount || ''}
                        placeholder="0=不限"
                        onChange={(e) => updateRow(row._uid, { max_amount: e.target.value })}
                        className="font-mono tabular-nums"
                      />
                    </div>
                    <div>
                      <Label>产品每日限额（0=不限）</Label>
                      <Input
                        value={row.daily_limit ?? '0'}
                        placeholder="0=不限"
                        onChange={(e) => updateRow(row._uid, { daily_limit: e.target.value })}
                        className="font-mono tabular-nums"
                      />
                    </div>
                    <div>
                      <Label>固定金额档位</Label>
                      <Input
                        value={row.fixed_amounts || ''}
                        placeholder="如 10,50,100"
                        onChange={(e) => updateRow(row._uid, { fixed_amounts: e.target.value })}
                        className="font-mono tabular-nums"
                      />
                    </div>
                  </div>

                  <div className="rounded-apple-md border border-apple-hairline bg-apple-canvas p-3.5 space-y-2.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-2 min-w-0">
                        <span className="text-xs font-semibold text-apple-ink">通道费用明细</span>
                        <Badge tone="indigo">已配 {row.cost_rules.length} 项</Badge>
                        <span className="text-[11px] text-apple-ink-muted-48">
                          单笔费用 = 金额 × 百分比 + 固定值，并按最小值（保底）与最大值（封顶）裁剪；填 0 表示不限制
                        </span>
                      </div>
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        disabled={!canAddMoreCostRules}
                        onClick={() => addCostRuleRow(row._uid)}
                      >
                        <Plus className="h-3.5 w-3.5" />
                        增加费用
                      </Button>
                    </div>

                    {row.cost_rules.length === 0 ? (
                      <div className="rounded-apple-sm border border-dashed border-apple-hairline bg-apple-canvas-parchment/50 py-4 text-center text-xs text-apple-ink-muted-48">
                        暂未配置产品费用明细，可点击右上角「+ 增加费用」添加 1~8 类费用项
                      </div>
                    ) : (
                      <div className="space-y-2">
                        <div className="hidden md:grid md:grid-cols-[minmax(190px,1.25fr)_1fr_1fr_1fr_1fr_36px] gap-2.5 px-2.5 text-[11px] font-medium text-apple-ink-muted-48">
                          <span>费用类型</span>
                          <span>百分比（填 5 即 5%）</span>
                          <span>固定值 ({costCurrencyLabel})</span>
                          <span>最小值 / 保底 ({costCurrencyLabel})</span>
                          <span>最大值 / 封顶 ({costCurrencyLabel})</span>
                          <span className="text-center">删</span>
                        </div>
                        {row.cost_rules.map((cr) => {
                          const isSceneHighlighted = isHighlighted && cr.fee_scene === targetHighlightScene;
                          const isRebateRow = cr.fee_scene === 8;
                          return (
                            <div
                              key={cr._uid}
                              className={cn(
                                'grid grid-cols-1 md:grid-cols-[minmax(190px,1.25fr)_1fr_1fr_1fr_1fr_36px] gap-2.5 items-center rounded-apple-md border p-2 transition-colors',
                                isSceneHighlighted
                                  ? 'border-amber-400 bg-amber-50/70 ring-1 ring-amber-300'
                                  : isRebateRow
                                    ? 'border-emerald-200 bg-emerald-50/40'
                                    : 'border-apple-divider-soft bg-apple-canvas-parchment/40',
                              )}
                            >
                              <div>
                                <span className="md:hidden block text-[11px] text-apple-ink-muted-48 mb-1">
                                  费用类型
                                </span>
                                <Select
                                  value={cr.fee_scene}
                                  onChange={(e) =>
                                    updateCostRuleRow(row._uid, cr._uid, {
                                      fee_scene: Number(e.target.value),
                                    })
                                  }
                                >
                                  {ALL_COST_SCENES.map((sc) => {
                                    const takenElsewhere = usedScenes.has(sc) && cr.fee_scene !== sc;
                                    const label = COST_FEE_SCENE_META[sc]?.label || `场景 ${sc}`;
                                    return (
                                      <option key={sc} value={sc} disabled={takenElsewhere}>
                                        {sc}: {label}
                                        {takenElsewhere ? '（已添加）' : ''}
                                      </option>
                                    );
                                  })}
                                </Select>
                              </div>
                              <div>
                                <span className="md:hidden block text-[11px] text-apple-ink-muted-48 mb-1">
                                  百分比（填 5 即 5%）
                                </span>
                                <PercentInput
                                  value={cr.rate}
                                  placeholder="0"
                                  onChange={(e) =>
                                    updateCostRuleRow(row._uid, cr._uid, { rate: e.target.value })
                                  }
                                />
                              </div>
                              <div>
                                <span className="md:hidden block text-[11px] text-apple-ink-muted-48 mb-1">
                                  固定值 ({costCurrencyLabel})
                                </span>
                                <Input
                                  value={cr.fixed_fee}
                                  placeholder="0.00"
                                  onChange={(e) =>
                                    updateCostRuleRow(row._uid, cr._uid, { fixed_fee: e.target.value })
                                  }
                                  className="font-mono tabular-nums"
                                />
                              </div>
                              <div>
                                <span className="md:hidden block text-[11px] text-apple-ink-muted-48 mb-1">
                                  最小值 / 保底 ({costCurrencyLabel})
                                </span>
                                <Input
                                  value={cr.min_fee}
                                  placeholder="0"
                                  onChange={(e) =>
                                    updateCostRuleRow(row._uid, cr._uid, { min_fee: e.target.value })
                                  }
                                  className="font-mono tabular-nums"
                                />
                              </div>
                              <div>
                                <span className="md:hidden block text-[11px] text-apple-ink-muted-48 mb-1">
                                  最大值 / 封顶 ({costCurrencyLabel})
                                </span>
                                <Input
                                  value={cr.max_fee}
                                  placeholder="0"
                                  onChange={(e) =>
                                    updateCostRuleRow(row._uid, cr._uid, { max_fee: e.target.value })
                                  }
                                  className="font-mono tabular-nums"
                                />
                              </div>
                              <div className="flex justify-end md:justify-center">
                                <Button
                                  type="button"
                                  variant="ghost"
                                  size="sm"
                                  onClick={() => removeCostRuleRow(row._uid, cr._uid)}
                                  title="移除此费用项"
                                >
                                  <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                                </Button>
                              </div>
                            </div>
                          );
                        })}
                      </div>
                    )}
                  </div>

                  <div className="pt-2.5 border-t border-slate-200/80 flex flex-wrap items-center gap-2.5 text-xs">
                    <span className="font-medium text-slate-600 shrink-0">
                      每日启用时间（服务器时间，默认 00:00~23:59 全天）：
                    </span>
                    <div className="flex flex-wrap items-center gap-2">
                      <Input
                        type="time"
                        value={row.schedule_start_time || '00:00'}
                        onChange={(e) => updateRow(row._uid, { schedule_start_time: e.target.value })}
                        className="w-32 font-mono"
                      />
                      <span className="text-slate-400">~</span>
                      <Input
                        type="time"
                        value={row.schedule_end_time || '23:59'}
                        onChange={(e) => updateRow(row._uid, { schedule_end_time: e.target.value })}
                        className="w-32 font-mono"
                      />
                      {(row.schedule_start_time !== '00:00' || row.schedule_end_time !== '23:59') && (
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          onClick={() =>
                            updateRow(row._uid, { schedule_start_time: '00:00', schedule_end_time: '23:59' })
                          }
                        >
                          恢复全天
                        </Button>
                      )}
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </Card>
        </>
      )}

      {/* 2. 商户加密 API 密钥舱（按分组动态高亮必填） */}
      {activeTab === 'basic' && (
      <Card id="setup-step-3" className="p-5 sm:p-6 space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-apple-divider-soft pb-3.5">
          <div>
            <h2 className="text-sm font-semibold text-apple-ink flex items-center gap-2">
              <KeyRound className="h-4 w-4 text-apple-primary" />
              2. 商户加密 API 密钥舱
            </h2>
            <p className="text-xs text-slate-500 mt-0.5">
              敏感字段提交后经后端 AES-256-GCM 加密存储，编辑态留空将自动保留历史密钥
            </p>
          </div>
          <Badge tone="green" dot>
            <ShieldCheck className="h-3 w-3" />
            AES-256-GCM Vault
          </Badge>
        </div>

        {groupedSchema.length === 0 ? (
          <div className="text-xs text-slate-500">当前适配器无需填写额外 API 密钥（如内置沙盒通道）</div>
        ) : (
          <div className="space-y-4">
            {groupedSchema.map(([groupKey, fields]) => {
              const info = GROUP_LABELS[groupKey] || { title: groupKey, hint: '' };
              const isActive =
                groupKey === 'common' ||
                (groupKey === 'payin' && activeBiz.payin) ||
                (groupKey === 'payout' && activeBiz.payout);

              return (
                <div
                  key={groupKey}
                  className={cn(
                    'rounded-xl border p-4 sm:p-5 space-y-4 transition-colors',
                    isActive
                      ? 'border-sky-200 bg-sky-50/40'
                      : 'border-slate-200 bg-slate-50/60 opacity-75',
                  )}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <div className="text-sm font-semibold text-slate-900">{info.title}</div>
                      <div className="text-xs text-slate-500 mt-0.5">{info.hint}</div>
                    </div>
                    <Badge tone={isActive ? 'cyan' : 'slate'} dot>
                      {isActive ? '已激活（按规则校验必填）' : '未勾选此业务（可选）'}
                    </Badge>
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                    {fields.map((f) => {
                      const saved = configuredSecrets.has(f.key);
                      const isReq = Boolean(f.required && isActive && !saved);
                      const revealed = revealedSecrets.has(f.key);

                      return (
                        <div key={f.key} className={f.field_type === 'textarea' ? 'md:col-span-2' : ''}>
                          <div className="flex flex-wrap items-center justify-between gap-2 mb-1.5">
                            <Label required={isReq} className="mb-0">
                              {f.name}{' '}
                              <span className="font-mono text-[11px] text-slate-500">({f.key})</span>
                            </Label>
                            {f.secret && saved && (
                              <Badge tone="green" dot>
                                已加密保存（留空不改）
                              </Badge>
                            )}
                          </div>
                          {f.field_type === 'textarea' ? (
                            <Textarea
                              rows={3}
                              required={isReq}
                              placeholder={saved ? '已配置，留空保持不变；输入新值将覆盖' : f.description}
                              value={configValues[f.key] ?? ''}
                              onChange={(e) => setConfigValues({ ...configValues, [f.key]: e.target.value })}
                              className="font-mono text-xs"
                            />
                          ) : (
                            <div className="relative">
                              <Input
                                type={f.secret && !revealed ? 'password' : 'text'}
                                required={isReq}
                                placeholder={saved ? '已配置，留空保持不变' : f.description}
                                value={configValues[f.key] ?? ''}
                                onChange={(e) => setConfigValues({ ...configValues, [f.key]: e.target.value })}
                                className={cn('font-mono', f.secret && 'pr-9')}
                              />
                              {f.secret && (
                                <button
                                  type="button"
                                  onClick={() => toggleReveal(f.key)}
                                  aria-label={revealed ? '隐藏密钥' : '显示密钥'}
                                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-700 cursor-pointer"
                                >
                                  {revealed ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                                </button>
                              )}
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </Card>
      )}
    </form>

    <ChannelUpsertModal
      open={quickChannelOpen}
      editingChannel={quickMode === 'edit' ? (currentChannel ?? null) : null}
      adapters={adapters}
      currencyOptions={currencyOptions}
      titleOverride={
        quickMode === 'edit' && currentChannel
          ? `编辑上游通道：${currentChannel.channel_code}`
          : '快速新建上游通道'
      }
      subtitleOverride={
        quickMode === 'edit'
          ? '修改通道域名、超时、支持币种等配置后立即生效，不会清空当前正在填写的商户与产品'
          : '创建后将自动选中该通道并加载其适配器与可开放方式'
      }
      submitLabelOverride={quickMode === 'edit' ? '保存修改' : '保存并选中'}
      onClose={() => setQuickChannelOpen(false)}
      onSaved={handleQuickChannelSaved}
    />
  </>
  );
}
