import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  CalendarClock,
  Crown,
  Edit3,
  GitBranch,
  Layers,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  Trash2,
} from 'lucide-react';
import { trimDecimal } from '@trade/shared';
import {
  adminApi,
  type ChannelAccountInfo,
  type ChannelInfo,
  type ChannelProductInfo,
  type ChannelScheduleInfo,
  type CurrencyInfo,
  type MerchantInfo,
  type PaymentMethodInfo,
  type RoutePolicyInfo,
  type RouteRuleInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Label,
  Modal,
  PageHeader,
  PaginationBar,
  Select,
  StatCard,
  Textarea,
  useClientPagination,
  type BadgeTone,
} from '@/components/ui';
import { RouteSimulatorPanel } from '@/components/channels/RouteSimulatorPanel';
import { decimalToPercentInput } from '@/lib/percent';
import { ROUTE_STRATEGY_MAP } from '@/lib/routing';
import { cn } from '@/lib/cn';

type RoutingTab = 'policies' | 'simulator' | 'schedules';

function parseRoutingTab(raw: string | null): RoutingTab {
  if (raw === 'simulator') return 'simulator';
  if (raw === 'schedules') return 'schedules';
  return 'policies';
}

const SCHEDULE_SCOPE_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '通道主表', tone: 'indigo' },
  2: { label: 'MID 账户', tone: 'cyan' },
  3: { label: '通道产品', tone: 'green' },
  4: { label: '路由规则', tone: 'amber' },
};

const SCHEDULE_ACTION_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '窗口内停用跳过', tone: 'red' },
  2: { label: '窗口内降权', tone: 'amber' },
  3: { label: '仅窗口内生效', tone: 'green' },
};

const SCHEDULE_TYPE_LABEL: Record<number, string> = {
  1: '每日循环',
  2: '每周循环',
  3: '一次性窗口',
};

const WEEKDAY_ITEMS = [
  { value: '1', label: '周一' },
  { value: '2', label: '周二' },
  { value: '3', label: '周三' },
  { value: '4', label: '周四' },
  { value: '5', label: '周五' },
  { value: '6', label: '周六' },
  { value: '7', label: '周日' },
] as const;

interface ScheduleFormState {
  schedule_code: string;
  schedule_name: string;
  scope_type: number;
  scope_id: string;
  action_type: number;
  target_weight: string;
  schedule_type: number;
  timezone: string;
  weekdays: string[];
  start_time: string;
  end_time: string;
  start_at: string;
  end_at: string;
  status: number;
  remark: string;
}

function createEmptyScheduleForm(): ScheduleFormState {
  return {
    schedule_code: '',
    schedule_name: '',
    scope_type: 1,
    scope_id: '',
    action_type: 1,
    target_weight: '10',
    schedule_type: 1,
    timezone: 'Local',
    weekdays: ['1', '2', '3', '4', '5'],
    start_time: '02:00',
    end_time: '04:00',
    start_at: '',
    end_at: '',
    status: 1,
    remark: '',
  };
}

function isoToLocalDatetimeInput(iso?: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function localDatetimeInputToISO(localVal: string): string {
  const s = localVal.trim();
  if (!s) return '';
  const d = new Date(s);
  if (Number.isNaN(d.getTime())) return '';
  return d.toISOString();
}

export function ChannelRoutingPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<RoutingTab>(() => parseRoutingTab(searchParams.get('tab')));

  const [policies, setPolicies] = useState<RoutePolicyInfo[]>([]);
  const [rules, setRules] = useState<RouteRuleInfo[]>([]);
  const [schedules, setSchedules] = useState<ChannelScheduleInfo[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [products, setProducts] = useState<ChannelProductInfo[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [methods, setMethods] = useState<PaymentMethodInfo[]>([]);
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 策略模板列表筛选
  const [polBizFilter, setPolBizFilter] = useState<number>(() => (Number(searchParams.get('biz')) === 2 ? 2 : 1));
  const [polCcyFilter, setPolCcyFilter] = useState<string>('ALL');
  const [polSearch, setPolSearch] = useState('');
  const [polStatusFilter, setPolStatusFilter] = useState('all');

  // 切量计划筛选
  const [schedSearch, setSchedSearch] = useState('');
  const [schedScopeFilter, setSchedScopeFilter] = useState('all');
  const [schedStatusFilter, setSchedStatusFilter] = useState('all');

  // 切量计划弹窗
  const [schedModalOpen, setSchedModalOpen] = useState(false);
  const [editingSchedCode, setEditingSchedCode] = useState('');
  const [schedForm, setSchedForm] = useState<ScheduleFormState>(() => createEmptyScheduleForm());
  const [savingSched, setSavingSched] = useState(false);
  const [schedFormError, setSchedFormError] = useState('');

  const bizParam = searchParams.get('biz');

  useEffect(() => {
    setActiveTab(parseRoutingTab(searchParams.get('tab')));
  }, [searchParams]);

  useEffect(() => {
    if (bizParam === '1' || bizParam === '2') {
      setPolBizFilter(Number(bizParam));
    }
  }, [bizParam]);

  const handleTabChange = (nextTab: RoutingTab) => {
    setActiveTab(nextTab);
    const next = new URLSearchParams(searchParams);
    next.set('tab', nextTab);
    setSearchParams(next, { replace: true });
  };

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [polRes, ruleRes, schedRes, chRes, accRes, prodRes, ccyRes, mtdRes, mRes] = await Promise.allSettled([
        adminApi.listRoutePolicies(),
        adminApi.listRouteRules(),
        adminApi.listChannelSchedules(),
        adminApi.listChannels({ page: 1, page_size: 200 }),
        adminApi.listChannelAccounts(),
        adminApi.listChannelProducts(),
        adminApi.listCurrencies({ status: 1 }),
        adminApi.listPaymentMethods({ status: 1 }),
        adminApi.listMerchants({ page: 1, page_size: 200 }),
      ]);

      if (polRes.status === 'fulfilled') setPolicies(polRes.value.items ?? []);
      else throw polRes.reason;

      if (ruleRes.status === 'fulfilled') setRules(ruleRes.value.items ?? []);
      if (schedRes.status === 'fulfilled') setSchedules(schedRes.value.items ?? []);
      else throw schedRes.reason;

      if (chRes.status === 'fulfilled') setChannels(chRes.value.items ?? []);
      if (accRes.status === 'fulfilled') setAccounts(accRes.value.items ?? []);
      if (prodRes.status === 'fulfilled') setProducts(prodRes.value.items ?? []);
      if (ccyRes.status === 'fulfilled') setCurrencies(ccyRes.value.items ?? []);
      if (mtdRes.status === 'fulfilled') setMethods(mtdRes.value.items ?? []);
      if (mRes.status === 'fulfilled') setMerchants(mRes.value.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载通道路由策略数据失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  // 索引映射
  const productById = useMemo(() => new Map(products.map((p) => [p.id, p])), [products]);
  const channelById = useMemo(() => new Map(channels.map((c) => [c.id, c])), [channels]);
  const accountById = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);
  const ruleById = useMemo(() => new Map(rules.map((r) => [r.id, r])), [rules]);

  // KPI 统计
  const kpiStats = useMemo(() => {
    const enabledPolicies = policies.filter((p) => p.status === 1).length;
    const payinPolicies = policies.filter((p) => p.biz_type === 1).length;
    const payoutPolicies = policies.filter((p) => p.biz_type === 2).length;
    const inDefaultCcys = Array.from(
      new Set(policies.filter((p) => p.biz_type === 1 && p.status === 1 && p.is_default).map((p) => p.currency)),
    );
    const outDefaultCcys = Array.from(
      new Set(policies.filter((p) => p.biz_type === 2 && p.status === 1 && p.is_default).map((p) => p.currency)),
    );
    const totalPolicyRules = policies.reduce((sum, p) => sum + (p.rules?.length ?? 0), 0);
    const activeSchedules = schedules.filter((s) => s.status === 1).length;
    const openCircuits = accounts.filter((a) => a.status === 2).length;
    const halfOpenCircuits = 0;
    const abnormalCircuits = openCircuits + halfOpenCircuits;
    return {
      totalPolicies: policies.length,
      enabledPolicies,
      payinPolicies,
      payoutPolicies,
      inDefaultCcys,
      outDefaultCcys,
      totalPolicyRules,
      totalSchedules: schedules.length,
      activeSchedules,
      openCircuits,
      halfOpenCircuits,
      abnormalCircuits,
    };
  }, [policies, schedules, accounts]);

  // 策略列表币种胶囊
  const bizPolicies = useMemo(() => policies.filter((p) => p.biz_type === polBizFilter), [policies, polBizFilter]);
  const availablePolicyCurrencies = useMemo(() => {
    const set = new Set<string>();
    bizPolicies.forEach((p) => {
      if (p.currency) set.add(p.currency.toUpperCase());
    });
    return Array.from(set).sort();
  }, [bizPolicies]);

  const filteredPolicies = useMemo(() => {
    const kw = polSearch.trim().toLowerCase();
    return bizPolicies.filter((p) => {
      if (polCcyFilter !== 'ALL' && p.currency.toUpperCase() !== polCcyFilter) return false;
      if (polStatusFilter !== 'all' && String(p.status) !== polStatusFilter) return false;
      if (kw) {
        const ruleHay = (p.rules ?? [])
          .map(
            (r) =>
              `${r.method_code ?? ''} ${r.rule_name} ${(r.targets ?? [])
                .map((t) => {
                  const prod = productById.get(t.channel_product_id);
                  return `${t.channel_code ?? ''} ${prod?.product_name ?? ''} ${prod?.account_code ?? ''}`;
                })
                .join(' ')}`,
          )
          .join(' ');
        const hay = `${p.policy_name} ${p.policy_code} ${p.currency} ${p.description ?? ''} ${ruleHay}`.toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });
  }, [bizPolicies, polCcyFilter, polStatusFilter, polSearch, productById]);

  const policyPagination = useClientPagination(filteredPolicies, 10);

  const handleTogglePolicyStatus = async (p: RoutePolicyInfo) => {
    const nextStatus = p.status === 1 ? 2 : 1;
    setError('');
    try {
      await adminApi.toggleRoutePolicyStatus(p.policy_code, nextStatus);
      setNotice(`已${nextStatus === 1 ? '启用' : '停用'}策略模板「${p.policy_name}」`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : '切换模板状态失败');
    }
  };

  const handleSetDefaultPolicy = async (p: RoutePolicyInfo) => {
    setError('');
    try {
      await adminApi.setDefaultRoutePolicy(p.policy_code);
      setNotice(`已将「${p.policy_name}」设为 ${p.currency} ${p.biz_type === 2 ? '代付' : '代收'}默认兜底模板`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : '设置默认兜底模板失败');
    }
  };

  const handleDeletePolicy = async (p: RoutePolicyInfo) => {
    if (!window.confirm(`确认删除策略模板「${p.policy_name}」(${p.policy_code})？其旗下路由规则也将一并清理。`)) {
      return;
    }
    setError('');
    try {
      await adminApi.deleteRoutePolicy(p.policy_code, '管理后台手动删除');
      setNotice(`已删除策略模板「${p.policy_name}」`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除策略模板失败');
    }
  };

  // 切量计划过滤与弹窗
  const describeScheduleScopeObject = useCallback(
    (s: ChannelScheduleInfo): string => {
      if (s.scope_type === 1) {
        const ch = channelById.get(s.scope_id);
        return ch ? `${ch.channel_name} (${ch.channel_code})` : `通道 #${s.scope_id}`;
      }
      if (s.scope_type === 2) {
        const acc = accountById.get(s.scope_id);
        return acc ? `${acc.account_name} (${acc.account_code})` : `MID #${s.scope_id}`;
      }
      if (s.scope_type === 3) {
        const prod = productById.get(s.scope_id);
        return prod ? `${prod.product_name || prod.method_code} (${prod.product_code})` : `产品 #${s.scope_id}`;
      }
      if (s.scope_type === 4) {
        const r = ruleById.get(s.scope_id);
        return r ? `${r.rule_name} (${r.rule_code})` : `路由规则 #${s.scope_id}`;
      }
      return `#${s.scope_id}`;
    },
    [channelById, accountById, productById, ruleById],
  );

  const filteredSchedules = useMemo(() => {
    const q = schedSearch.trim().toLowerCase();
    return schedules.filter((s) => {
      if (schedScopeFilter !== 'all' && String(s.scope_type) !== schedScopeFilter) return false;
      if (schedStatusFilter !== 'all' && String(s.status) !== schedStatusFilter) return false;
      if (q) {
        const obj = describeScheduleScopeObject(s).toLowerCase();
        const hay = `${s.schedule_code} ${s.schedule_name} ${obj} ${s.remark ?? ''}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [schedules, schedScopeFilter, schedStatusFilter, schedSearch, describeScheduleScopeObject]);

  const schedPagination = useClientPagination(filteredSchedules, 10);

  const openCreateScheduleModal = () => {
    setEditingSchedCode('');
    const init = createEmptyScheduleForm();
    if (channels.length > 0) {
      init.scope_id = String(channels[0].id);
    }
    setSchedForm(init);
    setSchedFormError('');
    setSchedModalOpen(true);
  };

  const openEditScheduleModal = (sched: ChannelScheduleInfo) => {
    setEditingSchedCode(sched.schedule_code);
    setSchedForm({
      schedule_code: sched.schedule_code,
      schedule_name: sched.schedule_name,
      scope_type: sched.scope_type || 1,
      scope_id: sched.scope_id ? String(sched.scope_id) : '',
      action_type: sched.action_type || 1,
      target_weight: String(sched.target_weight ?? 10),
      schedule_type: sched.schedule_type || 1,
      timezone: sched.timezone || 'Local',
      weekdays: (sched.weekdays || '1,2,3,4,5')
        .split(',')
        .map((w) => w.trim())
        .filter(Boolean),
      start_time: sched.start_time || '02:00',
      end_time: sched.end_time || '04:00',
      start_at: isoToLocalDatetimeInput(sched.start_at),
      end_at: isoToLocalDatetimeInput(sched.end_at),
      status: sched.status || 1,
      remark: sched.remark || '',
    });
    setSchedFormError('');
    setSchedModalOpen(true);
  };

  const scheduleTargetOptions = useMemo(() => {
    if (schedForm.scope_type === 1) {
      return channels.map((c) => ({ id: c.id, label: `${c.channel_name} (${c.channel_code})` }));
    }
    if (schedForm.scope_type === 2) {
      return accounts.map((a) => ({
        id: a.id,
        label: `${a.account_name} (${a.channel_code} · ${a.account_code})`,
      }));
    }
    if (schedForm.scope_type === 3) {
      return products.map((p) => ({
        id: p.id,
        label: `${p.biz_type === 2 ? '代付' : '代收'} · ${p.method_code} (${p.currency}) - ${p.product_code}`,
      }));
    }
    return rules.map((r) => ({ id: r.id, label: `${r.rule_name} (${r.rule_code})` }));
  }, [schedForm.scope_type, channels, accounts, products, rules]);

  const handleSaveSchedule = async (e: React.FormEvent) => {
    e.preventDefault();
    setSchedFormError('');
    const code = schedForm.schedule_code.trim();
    const name = schedForm.schedule_name.trim();
    const scopeId = Number(schedForm.scope_id) || 0;
    if (!code || !name) {
      setSchedFormError('请填写计划编码和计划名称');
      return;
    }
    if (scopeId <= 0) {
      setSchedFormError('请选择关联的通道、MID、产品或路由规则');
      return;
    }

    let startAtISO = '';
    let endAtISO = '';
    if (schedForm.schedule_type === 3) {
      startAtISO = localDatetimeInputToISO(schedForm.start_at);
      endAtISO = localDatetimeInputToISO(schedForm.end_at);
      if (!startAtISO || !endAtISO || endAtISO <= startAtISO) {
        setSchedFormError('一次性计划请填写合法的起止时间，且结束时间晚于开始时间');
        return;
      }
    } else {
      if (!schedForm.start_time || !schedForm.end_time) {
        setSchedFormError('请填写每日/每周计划的开始与结束时间（HH:mm）');
        return;
      }
      if (schedForm.schedule_type === 2 && schedForm.weekdays.length === 0) {
        setSchedFormError('每周计划请至少勾选一天');
        return;
      }
    }

    setSavingSched(true);
    try {
      await adminApi.upsertChannelSchedule({
        schedule_code: code,
        schedule_name: name,
        scope_type: schedForm.scope_type,
        scope_id: scopeId,
        action_type: schedForm.action_type,
        target_weight:
          schedForm.action_type === 2 ? Math.max(0, Math.floor(Number(schedForm.target_weight) || 0)) : 0,
        schedule_type: schedForm.schedule_type,
        timezone: schedForm.timezone.trim() || 'Local',
        weekdays: schedForm.schedule_type === 2 ? schedForm.weekdays.join(',') : '',
        start_time: schedForm.schedule_type === 3 ? '' : schedForm.start_time,
        end_time: schedForm.schedule_type === 3 ? '' : schedForm.end_time,
        start_at: startAtISO,
        end_at: endAtISO,
        status: schedForm.status,
        remark: schedForm.remark.trim(),
      });
      setSchedModalOpen(false);
      setNotice(`定时切量计划「${name}」(${code}) 已保存并下发至路由引擎`);
      await loadAll();
    } catch (err) {
      setSchedFormError(err instanceof Error ? err.message : '保存切量计划失败');
    } finally {
      setSavingSched(false);
    }
  };

  const handleDeleteSchedule = async (sched: ChannelScheduleInfo) => {
    if (!window.confirm(`确认删除切量计划「${sched.schedule_name}」(${sched.schedule_code})？`)) {
      return;
    }
    setError('');
    try {
      await adminApi.deleteChannelSchedule(sched.schedule_code, '管理后台手动删除');
      setNotice(`已删除切量计划 ${sched.schedule_code}`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除切量计划失败');
    }
  };

  const openCreatePolicyPage = (biz: number) => {
    const ccy = polCcyFilter !== 'ALL' ? polCcyFilter : currencies[0]?.code || 'USD';
    navigate(`/channels/routing/edit?biz=${biz}&currency=${encodeURIComponent(ccy)}`);
  };

  return (
    <div className="space-y-6 py-6">
      <PageHeader
        eyebrow={
          <Badge tone="indigo" dot>
            <GitBranch className="h-3 w-3" />
            trade_channel · 智能调度引擎
          </Badge>
        }
        title="通道路由策略"
        subtitle="统一管理代收与代付分币种策略模板、8 种调度切换算法、上线前路由模拟演练与定时维护切量窗口"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels')}>
              <Layers className="h-3.5 w-3.5" />
              通道列表
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={() => void loadAll()} disabled={loading}>
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
              刷新
            </Button>
            {activeTab === 'schedules' ? (
              <Button type="button" size="sm" onClick={openCreateScheduleModal}>
                <Plus className="h-3.5 w-3.5" />
                新建切量计划
              </Button>
            ) : (
              <Button type="button" size="sm" onClick={() => openCreatePolicyPage(polBizFilter)}>
                <Plus className="h-3.5 w-3.5" />
                新建配置
              </Button>
            )}
          </div>
        }
      />

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      {/* 4 项概览 KPI */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <StatCard
          label="路由策略模板总数"
          value={kpiStats.totalPolicies}
          icon={<GitBranch className="h-4 w-4" />}
          badge={<Badge tone="indigo">代收 {kpiStats.payinPolicies} · 代付 {kpiStats.payoutPolicies}</Badge>}
          footer={
            <span className="text-apple-ink-muted-48">
              共 {kpiStats.enabledPolicies} 套启用 · {kpiStats.totalPolicyRules} 条产品规则
            </span>
          }
        />
        <StatCard
          label="代收默认兜底覆盖"
          value={`${kpiStats.inDefaultCcys.length} 币种`}
          icon={<Layers className="h-4 w-4" />}
          badge={<Badge tone="indigo">PayIn</Badge>}
          footer={
            <span className="text-apple-ink-muted-48 font-mono truncate">
              {kpiStats.inDefaultCcys.length > 0 ? kpiStats.inDefaultCcys.join(' · ') : '尚未设置代收默认模板'}
            </span>
          }
        />
        <StatCard
          label="代付默认兜底覆盖"
          value={`${kpiStats.outDefaultCcys.length} 币种`}
          icon={<Layers className="h-4 w-4" />}
          badge={<Badge tone="green">PayOut</Badge>}
          footer={
            <span className="text-apple-ink-muted-48 font-mono truncate">
              {kpiStats.outDefaultCcys.length > 0 ? kpiStats.outDefaultCcys.join(' · ') : '尚未设置代付默认模板'}
            </span>
          }
        />
        <StatCard
          label="通道熔断异常提醒"
          value={
            <span className={kpiStats.abnormalCircuits > 0 ? 'text-rose-700' : 'text-emerald-700'}>
              {kpiStats.openCircuits} 熔断 · {kpiStats.halfOpenCircuits} 半开
            </span>
          }
          badge={
            kpiStats.abnormalCircuits > 0 ? (
              <Badge tone="red" dot>
                {kpiStats.abnormalCircuits} 异常
              </Badge>
            ) : (
              <Badge tone="green" dot>
                全部正常
              </Badge>
            )
          }
          footer={
            <div className="flex items-center justify-between gap-2">
              <span className="text-apple-ink-muted-48">路由分发自动跳过 OPEN 通道</span>
              <button
                type="button"
                onClick={() => navigate('/channels/circuit')}
                className={cn(
                  'font-semibold hover:underline cursor-pointer shrink-0',
                  kpiStats.abnormalCircuits > 0 ? 'text-rose-700' : 'text-apple-primary',
                )}
              >
                去监控页 →
              </button>
            </div>
          }
        />
      </div>

      {/* 全局 4 级路由裁决优先级总览条 */}
      <Card className="px-4 py-3 bg-apple-surface-pearl flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <span className="font-semibold text-apple-ink">全局路由裁决顺序：</span>
          <Badge tone="slate">① 商户专属指定通道</Badge>
          <span className="text-apple-ink-muted-48">→</span>
          <Badge tone="slate">② 商户组专属产品路由</Badge>
          <span className="text-apple-ink-muted-48">→</span>
          <Badge tone="indigo">③ 路由策略模板（本页管理）</Badge>
          <span className="text-apple-ink-muted-48">→</span>
          <Badge tone="slate">④ 产品默认权重兜底</Badge>
        </div>
        <Button type="button" variant="ghost" size="sm" onClick={() => navigate('/merchants')}>
          去商户分组配置模板 →
        </Button>
      </Card>

      {/* Apple 分段切换栏 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className="inline-flex items-center gap-1 rounded-apple-pill border border-apple-hairline bg-apple-canvas-parchment p-1"
          role="tablist"
          aria-label="通道路由策略视图"
        >
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'policies'}
            onClick={() => handleTabChange('policies')}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-apple-pill px-4 py-1.5 text-xs font-semibold transition-colors cursor-pointer whitespace-nowrap',
              activeTab === 'policies'
                ? 'bg-apple-ink text-apple-on-dark'
                : 'text-apple-ink-muted-80 hover:bg-apple-canvas hover:text-apple-ink',
            )}
          >
            <GitBranch className="h-3.5 w-3.5" />
            路由策略模板 ({policies.length})
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'simulator'}
            onClick={() => handleTabChange('simulator')}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-apple-pill px-4 py-1.5 text-xs font-semibold transition-colors cursor-pointer whitespace-nowrap',
              activeTab === 'simulator'
                ? 'bg-apple-ink text-apple-on-dark'
                : 'text-apple-ink-muted-80 hover:bg-apple-canvas hover:text-apple-ink',
            )}
          >
            <Play className="h-3.5 w-3.5" />
            路由模拟演练
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'schedules'}
            onClick={() => handleTabChange('schedules')}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-apple-pill px-4 py-1.5 text-xs font-semibold transition-colors cursor-pointer whitespace-nowrap',
              activeTab === 'schedules'
                ? 'bg-apple-ink text-apple-on-dark'
                : 'text-apple-ink-muted-80 hover:bg-apple-canvas hover:text-apple-ink',
            )}
          >
            <CalendarClock className="h-3.5 w-3.5" />
            定时维护与切量计划 ({schedules.length})
          </button>
        </div>
        <span className="text-xs text-apple-ink-muted-48">所有策略与绑定变更落库后秒级广播全集群热更新</span>
      </div>

      {/* Tab 1: 路由策略模板列表 */}
      {activeTab === 'policies' && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            {/* 代收 / 代付切换 */}
            <div className="inline-flex items-center gap-1 rounded-apple-md border border-apple-hairline bg-apple-canvas p-1">
              <button
                type="button"
                onClick={() => {
                  setPolBizFilter(1);
                  setPolCcyFilter('ALL');
                  policyPagination.resetPage();
                }}
                className={cn(
                  'rounded-apple-sm px-3 py-1.5 text-xs font-semibold transition-colors cursor-pointer',
                  polBizFilter === 1 ? 'bg-apple-primary text-apple-on-primary' : 'text-apple-ink-muted-80 hover:text-apple-ink',
                )}
              >
                代收策略模板 ({kpiStats.payinPolicies})
              </button>
              <button
                type="button"
                onClick={() => {
                  setPolBizFilter(2);
                  setPolCcyFilter('ALL');
                  policyPagination.resetPage();
                }}
                className={cn(
                  'rounded-apple-sm px-3 py-1.5 text-xs font-semibold transition-colors cursor-pointer',
                  polBizFilter === 2 ? 'bg-emerald-600 text-apple-on-primary' : 'text-apple-ink-muted-80 hover:text-apple-ink',
                )}
              >
                代付策略模板 ({kpiStats.payoutPolicies})
              </button>
            </div>

            {/* 币种胶囊过滤 */}
            <div className="flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                onClick={() => {
                  setPolCcyFilter('ALL');
                  policyPagination.resetPage();
                }}
                className={cn(
                  'rounded-apple-pill border px-3 py-1 text-xs font-medium transition-colors cursor-pointer',
                  polCcyFilter === 'ALL'
                    ? 'border-apple-ink bg-apple-ink text-apple-on-dark'
                    : 'border-apple-hairline bg-apple-canvas text-apple-ink-muted-80 hover:bg-apple-canvas-parchment',
                )}
              >
                全部币种
              </button>
              {availablePolicyCurrencies.map((ccy) => (
                <button
                  key={ccy}
                  type="button"
                  onClick={() => {
                    setPolCcyFilter(ccy);
                    policyPagination.resetPage();
                  }}
                  className={cn(
                    'rounded-apple-pill border px-3 py-1 text-xs font-mono font-medium transition-colors cursor-pointer',
                    polCcyFilter === ccy
                      ? 'border-apple-ink bg-apple-ink text-apple-on-dark'
                      : 'border-apple-hairline bg-apple-canvas text-apple-ink-muted-80 hover:bg-apple-canvas-parchment',
                  )}
                >
                  {ccy}
                </button>
              ))}
            </div>
          </div>

          <Card className="overflow-hidden">
            <div className="p-4 border-b border-apple-divider-soft bg-apple-surface-pearl flex flex-wrap items-center gap-2.5">
              <div className="relative flex-1 min-w-52">
                <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
                <Input
                  value={polSearch}
                  onChange={(e) => {
                    setPolSearch(e.target.value);
                    policyPagination.resetPage();
                  }}
                  placeholder="搜索策略模板名称、编码、支付方式或上游通道..."
                  className="pl-8 h-9 text-xs"
                />
              </div>
              <Select
                value={polStatusFilter}
                onChange={(e) => {
                  setPolStatusFilter(e.target.value);
                  policyPagination.resetPage();
                }}
                className="w-32 h-9 text-xs"
              >
                <option value="all">状态：全部</option>
                <option value="1">启用中</option>
                <option value="2">已停用</option>
              </Select>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => {
                  setPolCcyFilter('ALL');
                  setPolSearch('');
                  setPolStatusFilter('all');
                  policyPagination.resetPage();
                }}
              >
                <RotateCcw className="h-3.5 w-3.5" />
                重置
              </Button>
            </div>

            {filteredPolicies.length === 0 ? (
              <div className="py-12 text-center text-sm text-apple-ink-muted-48">
                {loading
                  ? '正在加载路由策略模板...'
                  : `当前尚未配置${polBizFilter === 2 ? '代付' : '代收'}策略模板，点击右上角「新建配置」即可创建`}
              </div>
            ) : (
              <>
                <div className="overflow-x-auto">
                  <table className="w-full text-left border-collapse text-xs">
                    <thead>
                      <tr className="border-b border-apple-divider-soft bg-apple-canvas-parchment/70 text-apple-ink-muted-48">
                        <th className="py-3 px-4 font-semibold">币种 / 策略模板名称</th>
                        <th className="py-3 px-3 font-semibold">
                          {polBizFilter === 2 ? '代付产品路由规则' : '代收产品路由规则'}
                        </th>
                        <th className="py-3 px-3 font-semibold">准入过滤与容灾能力</th>
                        <th className="py-3 px-3 font-semibold">启用状态</th>
                        <th className="py-3 px-4 font-semibold text-right">操作</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-apple-divider-soft">
                      {policyPagination.pageItems.map((pol) => {
                        const polRules = pol.rules ?? [];
                        return (
                          <tr key={pol.policy_code} className="hover:bg-apple-surface-pearl/70 transition-colors">
                            <td className="py-3.5 px-4 align-top max-w-xs">
                              <div className="flex flex-wrap items-center gap-1.5">
                                <Badge tone="slate" className="font-mono">
                                  {pol.currency}
                                </Badge>
                                <span className="font-semibold text-apple-ink">{pol.policy_name}</span>
                                {pol.is_default && (
                                  <Badge tone="amber">
                                    <Crown className="h-3 w-3" />
                                    {pol.currency} {pol.biz_type === 2 ? '代付' : '代收'}默认
                                  </Badge>
                                )}
                              </div>
                              <div className="font-mono text-xs text-apple-ink-muted-48 mt-0.5">{pol.policy_code}</div>
                              {pol.description && (
                                <p className="text-xs text-apple-ink-muted-80 mt-1 line-clamp-2">{pol.description}</p>
                              )}
                            </td>

                            <td className="py-3.5 px-3 align-top">
                              {polRules.length === 0 ? (
                                <span className="text-apple-ink-muted-48">未配置细分规则（仅应用准入与容灾参数）</span>
                              ) : (
                                <div className="space-y-1.5 min-w-64">
                                  {polRules.map((rl) => {
                                    const stMeta = ROUTE_STRATEGY_MAP[rl.strategy] ?? ROUTE_STRATEGY_MAP[1];
                                    const hasMin = Number(rl.min_amount || 0) > 0;
                                    const hasMax = Number(rl.max_amount || 0) > 0;
                                    const customCbPct = decimalToPercentInput(rl.custom_cb_rate);
                                    const targetSummary = (rl.targets ?? [])
                                      .map((t) => {
                                        const prod = productById.get(t.channel_product_id);
                                        const acc = prod?.channel_account_id ? accountById.get(prod.channel_account_id) : undefined;
                                        const name = acc?.account_name || prod?.account_code || t.channel_code || `#${t.channel_product_id}`;
                                        return `${name}(${rl.strategy === 2 ? t.weight ?? 100 : `P${t.sort ?? 1}`})`;
                                      })
                                      .join(' / ');
                                    return (
                                      <div
                                        key={rl.rule_code}
                                        className="rounded-apple-sm border border-apple-divider-soft bg-apple-surface-pearl px-2.5 py-1.5 space-y-0.5"
                                      >
                                        <div className="flex flex-wrap items-center gap-1.5">
                                          <Badge tone={pol.biz_type === 2 ? 'green' : 'indigo'}>
                                            {pol.biz_type === 2 ? '代付' : '代收'}
                                          </Badge>
                                          <span className="font-mono font-semibold text-apple-ink">{rl.method_code}</span>
                                          {(hasMin || hasMax) && (
                                            <Badge tone="cyan" className="font-mono">
                                              {hasMin ? trimDecimal(rl.min_amount) : '0'}~
                                              {hasMax ? trimDecimal(rl.max_amount) : '∞'}
                                            </Badge>
                                          )}
                                          <Badge tone={stMeta.tone}>{stMeta.shortLabel}</Badge>
                                          {customCbPct && <Badge tone="amber">熔断 &lt;{customCbPct}%</Badge>}
                                        </div>
                                        <div className="text-xs text-apple-ink-muted-80 truncate max-w-md" title={targetSummary}>
                                          {targetSummary || '未绑定通道'}
                                        </div>
                                      </div>
                                    );
                                  })}
                                </div>
                              )}
                            </td>

                            <td className="py-3.5 px-3 align-top">
                              <div className="flex flex-wrap gap-1 max-w-60">
                                {pol.check_product_scope && <Badge tone="slate">能力交集</Badge>}
                                {pol.skip_open_cb && <Badge tone="slate">跳过熔断</Badge>}
                                {pol.skip_limit_exceeded && <Badge tone="slate">限额校验</Badge>}
                                {pol.skip_off_hours && <Badge tone="slate">时段过滤</Badge>}
                                {pol.skip_low_balance && (
                                  <Badge tone={pol.biz_type === 2 ? 'green' : 'cyan'}>
                                    {pol.biz_type === 2 ? '余额与水位' : '水位轮循'}
                                  </Badge>
                                )}
                                {pol.biz_type === 2 && pol.prefer_drain_payout && (
                                  <Badge tone="green">优先消水</Badge>
                                )}
                                <Badge tone={pol.auto_failover ? 'indigo' : 'slate'}>
                                  {pol.auto_failover ? `失败重试×${pol.max_failover_retries}` : '不自动重试'}
                                </Badge>
                              </div>
                            </td>

                            <td className="py-3.5 px-3 align-top">
                              <Badge tone={pol.status === 1 ? 'green' : 'slate'} dot>
                                {pol.status === 1 ? '启用中' : '已停用'}
                              </Badge>
                            </td>

                            <td className="py-3.5 px-4 align-top text-right">
                              <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
                                {!pol.is_default && pol.status === 1 && (
                                  <Button
                                    type="button"
                                    variant="secondary"
                                    size="sm"
                                    onClick={() => void handleSetDefaultPolicy(pol)}
                                  >
                                    <Crown className="h-3 w-3" />
                                    设为默认
                                  </Button>
                                )}
                                <Button
                                  type="button"
                                  variant="secondary"
                                  size="sm"
                                  onClick={() => navigate(`/channels/routing/edit?code=${encodeURIComponent(pol.policy_code)}`)}
                                >
                                  <Edit3 className="h-3 w-3" />
                                  编辑
                                </Button>
                                <Button
                                  type="button"
                                  variant="ghost"
                                  size="sm"
                                  onClick={() => void handleTogglePolicyStatus(pol)}
                                >
                                  {pol.status === 1 ? '停用' : '启用'}
                                </Button>
                                {!pol.is_default && (
                                  <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    onClick={() => void handleDeletePolicy(pol)}
                                  >
                                    <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                                  </Button>
                                )}
                              </div>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
                <PaginationBar
                  total={policyPagination.total}
                  page={policyPagination.page}
                  pageSize={policyPagination.pageSize}
                  loading={loading}
                  unit="套策略模板"
                  onPageChange={policyPagination.setPage}
                  onPageSizeChange={policyPagination.setPageSize}
                />
              </>
            )}
          </Card>
        </div>
      )}

      {/* Tab 2: 路由模拟演练 */}
      {activeTab === 'simulator' && (
        <RouteSimulatorPanel merchants={merchants} methods={methods} currencies={currencies} />
      )}

      {/* Tab 3: 定时维护与切量计划（保留已有治理能力） */}
      {activeTab === 'schedules' && (
        <Card className="overflow-hidden">
          <div className="p-4 border-b border-apple-divider-soft bg-apple-surface-pearl flex flex-wrap items-center gap-2.5">
            <div className="relative flex-1 min-w-52">
              <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
              <Input
                value={schedSearch}
                onChange={(e) => {
                  setSchedSearch(e.target.value);
                  schedPagination.resetPage();
                }}
                placeholder="搜索计划编码、名称、作用通道/MID/产品..."
                className="pl-8 h-9 text-xs"
              />
            </div>
            <Select
              value={schedScopeFilter}
              onChange={(e) => {
                setSchedScopeFilter(e.target.value);
                schedPagination.resetPage();
              }}
              className="w-36 h-9 text-xs"
            >
              <option value="all">作用域：全部</option>
              <option value="1">通道主表</option>
              <option value="2">MID 账户</option>
              <option value="3">通道产品</option>
              <option value="4">路由规则</option>
            </Select>
            <Select
              value={schedStatusFilter}
              onChange={(e) => {
                setSchedStatusFilter(e.target.value);
                schedPagination.resetPage();
              }}
              className="w-28 h-9 text-xs"
            >
              <option value="all">状态：全部</option>
              <option value="1">启用中</option>
              <option value="2">已停用</option>
            </Select>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setSchedSearch('');
                setSchedScopeFilter('all');
                setSchedStatusFilter('all');
                schedPagination.resetPage();
              }}
            >
              <RotateCcw className="h-3.5 w-3.5" />
              重置
            </Button>
          </div>

          {filteredSchedules.length === 0 ? (
            <div className="py-12 text-center text-sm text-apple-ink-muted-48">
              {loading ? '正在加载切量计划...' : '暂无定时维护与切量计划，可点击右上角「新建切量计划」添加'}
            </div>
          ) : (
            <>
              <div className="overflow-x-auto">
                <table className="w-full text-left border-collapse text-xs">
                  <thead>
                    <tr className="border-b border-apple-divider-soft bg-apple-canvas-parchment/70 text-apple-ink-muted-48">
                      <th className="py-3 px-4 font-semibold">计划编码 / 名称</th>
                      <th className="py-3 px-3 font-semibold">作用对象</th>
                      <th className="py-3 px-3 font-semibold">执行动作</th>
                      <th className="py-3 px-3 font-semibold">周期与时段</th>
                      <th className="py-3 px-3 font-semibold">状态</th>
                      <th className="py-3 px-4 font-semibold text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-apple-divider-soft">
                    {schedPagination.pageItems.map((sched) => {
                      const scMeta = SCHEDULE_SCOPE_META[sched.scope_type] ?? SCHEDULE_SCOPE_META[1];
                      const actMeta = SCHEDULE_ACTION_META[sched.action_type] ?? SCHEDULE_ACTION_META[1];
                      return (
                        <tr key={sched.schedule_code} className="hover:bg-apple-surface-pearl/70 transition-colors">
                          <td className="py-3.5 px-4 align-top">
                            <div className="font-semibold text-apple-ink">{sched.schedule_name}</div>
                            <div className="font-mono text-xs text-apple-ink-muted-48 mt-0.5">{sched.schedule_code}</div>
                          </td>
                          <td className="py-3.5 px-3 align-top space-y-1">
                            <Badge tone={scMeta.tone}>{scMeta.label}</Badge>
                            <div className="text-xs text-apple-ink-muted-80 font-medium">
                              {describeScheduleScopeObject(sched)}
                            </div>
                          </td>
                          <td className="py-3.5 px-3 align-top space-y-1">
                            <Badge tone={actMeta.tone}>{actMeta.label}</Badge>
                            {sched.action_type === 2 && (
                              <div className="text-xs font-mono text-apple-ink-muted-48">
                                目标权重: {sched.target_weight ?? 0}
                              </div>
                            )}
                          </td>
                          <td className="py-3.5 px-3 align-top space-y-1">
                            <div className="font-medium text-apple-ink">
                              {SCHEDULE_TYPE_LABEL[sched.schedule_type] ?? '未知'} ·{' '}
                              <span className="font-mono text-xs text-apple-ink-muted-48">
                                {sched.timezone || 'Local'}
                              </span>
                            </div>
                            <div className="font-mono text-xs text-apple-ink-muted-80">
                              {sched.schedule_type === 3
                                ? `${isoToLocalDatetimeInput(sched.start_at)} ~ ${isoToLocalDatetimeInput(sched.end_at)}`
                                : `${sched.start_time || '--:--'} ~ ${sched.end_time || '--:--'}${
                                    sched.schedule_type === 2 && sched.weekdays ? ` (周${sched.weekdays})` : ''
                                  }`}
                            </div>
                          </td>
                          <td className="py-3.5 px-3 align-top">
                            <Badge tone={sched.status === 1 ? 'green' : 'slate'} dot>
                              {sched.status === 1 ? '启用' : '停用'}
                            </Badge>
                          </td>
                          <td className="py-3.5 px-4 align-top text-right">
                            <div className="inline-flex items-center justify-end gap-1.5">
                              <Button
                                type="button"
                                variant="secondary"
                                size="sm"
                                onClick={() => openEditScheduleModal(sched)}
                              >
                                <Edit3 className="h-3 w-3" />
                                编辑
                              </Button>
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={() => void handleDeleteSchedule(sched)}
                              >
                                <Trash2 className="h-3.5 w-3.5 text-rose-600" />
                              </Button>
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
              <PaginationBar
                total={schedPagination.total}
                page={schedPagination.page}
                pageSize={schedPagination.pageSize}
                loading={loading}
                unit="条切量计划"
                onPageChange={schedPagination.setPage}
                onPageSizeChange={schedPagination.setPageSize}
              />
            </>
          )}
        </Card>
      )}

      {/* 新建 / 编辑切量计划弹窗 */}
      <Modal
        open={schedModalOpen}
        onClose={() => setSchedModalOpen(false)}
        size="md"
        title={editingSchedCode ? `编辑切量计划：${editingSchedCode}` : '新建定时维护 / 切量计划'}
        subtitle="用于银行清算维护期自动摘流、夜间低峰降权或限时营业"
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setSchedModalOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="schedule-form" size="sm" disabled={savingSched}>
              {savingSched ? '保存中...' : '保存切量计划'}
            </Button>
          </>
        }
      >
        <form id="schedule-form" onSubmit={handleSaveSchedule} className="space-y-4">
          {schedFormError && <Alert tone="red">{schedFormError}</Alert>}

          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div>
              <Label required>计划编码</Label>
              <Input
                required
                disabled={Boolean(editingSchedCode)}
                value={schedForm.schedule_code}
                onChange={(e) => setSchedForm((p) => ({ ...p, schedule_code: e.target.value }))}
                placeholder="如 SCHED_BANK_MAINT_NIGHT"
                className="font-mono"
              />
            </div>
            <div>
              <Label required>计划名称</Label>
              <Input
                required
                value={schedForm.schedule_name}
                onChange={(e) => setSchedForm((p) => ({ ...p, schedule_name: e.target.value }))}
                placeholder="如 夜间银行例行维护停用"
              />
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div>
              <Label required>作用域类型</Label>
              <Select
                value={String(schedForm.scope_type)}
                onChange={(e) => {
                  const nextType = Number(e.target.value);
                  setSchedForm((p) => ({ ...p, scope_type: nextType, scope_id: '' }));
                }}
              >
                <option value="1">1: 通道主表</option>
                <option value="2">2: MID 账户</option>
                <option value="3">3: 通道产品</option>
                <option value="4">4: 路由规则</option>
              </Select>
            </div>
            <div>
              <Label required>选择作用对象</Label>
              <Select
                value={schedForm.scope_id}
                onChange={(e) => setSchedForm((p) => ({ ...p, scope_id: e.target.value }))}
              >
                <option value="">请选择作用对象</option>
                {scheduleTargetOptions.map((opt) => (
                  <option key={opt.id} value={String(opt.id)}>
                    {opt.label}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div>
              <Label required>执行动作</Label>
              <Select
                value={String(schedForm.action_type)}
                onChange={(e) => setSchedForm((p) => ({ ...p, action_type: Number(e.target.value) }))}
              >
                <option value="1">1: 窗口内停用跳过</option>
                <option value="2">2: 窗口内降权</option>
                <option value="3">3: 仅窗口内生效</option>
              </Select>
            </div>
            {schedForm.action_type === 2 ? (
              <div>
                <Label required>窗口期目标权重</Label>
                <Input
                  type="number"
                  min={0}
                  value={schedForm.target_weight}
                  onChange={(e) => setSchedForm((p) => ({ ...p, target_weight: e.target.value }))}
                  className="font-mono"
                />
              </div>
            ) : (
              <div>
                <Label>启用状态</Label>
                <Select
                  value={String(schedForm.status)}
                  onChange={(e) => setSchedForm((p) => ({ ...p, status: Number(e.target.value) }))}
                >
                  <option value="1">1: 启用</option>
                  <option value="2">2: 停用</option>
                </Select>
              </div>
            )}
            <div>
              <Label required>周期类型</Label>
              <Select
                value={String(schedForm.schedule_type)}
                onChange={(e) => setSchedForm((p) => ({ ...p, schedule_type: Number(e.target.value) }))}
              >
                <option value="1">1: 每日循环</option>
                <option value="2">2: 每周循环</option>
                <option value="3">3: 一次性时间段</option>
              </Select>
            </div>
          </div>

          {schedForm.action_type === 2 && (
            <div>
              <Label>启用状态</Label>
              <Select
                value={String(schedForm.status)}
                onChange={(e) => setSchedForm((p) => ({ ...p, status: Number(e.target.value) }))}
              >
                <option value="1">1: 启用</option>
                <option value="2">2: 停用</option>
              </Select>
            </div>
          )}

          {schedForm.schedule_type === 2 && (
            <div>
              <Label required>每周生效日</Label>
              <div className="flex flex-wrap gap-1.5">
                {WEEKDAY_ITEMS.map((day) => {
                  const checked = schedForm.weekdays.includes(day.value);
                  return (
                    <button
                      key={day.value}
                      type="button"
                      onClick={() =>
                        setSchedForm((p) => ({
                          ...p,
                          weekdays: checked
                            ? p.weekdays.filter((w) => w !== day.value)
                            : [...p.weekdays, day.value].sort(),
                        }))
                      }
                      className={cn(
                        'rounded-apple-pill border px-3 py-1 text-xs font-medium transition-colors cursor-pointer',
                        checked
                          ? 'border-apple-ink bg-apple-ink text-apple-on-dark'
                          : 'border-apple-hairline bg-apple-canvas text-apple-ink-muted-80 hover:bg-apple-canvas-parchment',
                      )}
                    >
                      {day.label}
                    </button>
                  );
                })}
              </div>
            </div>
          )}

          {schedForm.schedule_type === 3 ? (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <Label required>开始时间（本地转换 UTC）</Label>
                <Input
                  type="datetime-local"
                  value={schedForm.start_at}
                  onChange={(e) => setSchedForm((p) => ({ ...p, start_at: e.target.value }))}
                />
              </div>
              <div>
                <Label required>结束时间（本地转换 UTC）</Label>
                <Input
                  type="datetime-local"
                  value={schedForm.end_at}
                  onChange={(e) => setSchedForm((p) => ({ ...p, end_at: e.target.value }))}
                />
              </div>
            </div>
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
              <div>
                <Label required>开始时刻（支持跨午夜）</Label>
                <Input
                  type="time"
                  value={schedForm.start_time}
                  onChange={(e) => setSchedForm((p) => ({ ...p, start_time: e.target.value }))}
                />
              </div>
              <div>
                <Label required>结束时刻</Label>
                <Input
                  type="time"
                  value={schedForm.end_time}
                  onChange={(e) => setSchedForm((p) => ({ ...p, end_time: e.target.value }))}
                />
              </div>
              <div>
                <Label>时间基准</Label>
                <Select
                  value={schedForm.timezone}
                  onChange={(e) => setSchedForm((p) => ({ ...p, timezone: e.target.value }))}
                >
                  <option value="Local">服务器本地时间 (Local)</option>
                  <option value="UTC">UTC</option>
                  <option value="Asia/Shanghai">Asia/Shanghai</option>
                  <option value="America/New_York">America/New_York</option>
                  <option value="America/Sao_Paulo">America/Sao_Paulo</option>
                  <option value="Europe/London">Europe/London</option>
                </Select>
              </div>
            </div>
          )}

          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              value={schedForm.remark}
              onChange={(e) => setSchedForm((p) => ({ ...p, remark: e.target.value }))}
              placeholder="可选：填写上游维护公告编号或说明"
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
