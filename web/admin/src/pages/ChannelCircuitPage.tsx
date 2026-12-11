import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { Activity, Edit3, GitBranch, History, Plus, RefreshCw, RotateCcw, ShieldAlert } from 'lucide-react';
import {
  adminApi, type ChannelAccountInfo, type ChannelAuditLogInfo, type ChannelInfo,
  type CircuitRuleInfo, type GlobalCircuitConfig,
} from '@/lib/api';
import {
  Alert, Badge, Button, Card, Input, Label, Modal, PageHeader, PaginationBar, PercentInput,
  Select, Textarea, useClientPagination, type BadgeTone,
} from '@/components/ui';
import { CircuitMonitor, type CircuitSnapshot } from '@/components/channels/CircuitMonitor';
import { CircuitLogs } from '@/components/channels/CircuitLogs';
import { GlobalCircuitConfigCard } from '@/components/channels/GlobalCircuitConfigCard';
import { GLOBAL_CIRCUIT_RULE_CODE } from '@/components/channels/circuitView';
import { cn } from '@/lib/cn';
import { decimalToPercentInput, isValidPercentInput, percentInputToDecimal } from '@/lib/percent';

const TABS = [
  { key: 'monitor', label: '实时熔断监控', icon: Activity },
  { key: 'rules', label: '自定义熔断规则', icon: ShieldAlert },
  { key: 'logs', label: '熔断与切换日志', icon: History },
] as const;
type CircuitTab = (typeof TABS)[number]['key'];

function parseCircuitTab(raw: string | null): CircuitTab {
  return raw === 'rules' || raw === 'logs' ? raw : 'monitor';
}

const AUDIT_LOG_LIMIT = 200;
async function loadCircuitAuditLogs() {
  const query = { target_type: 5, page_size: AUDIT_LOG_LIMIT };
  const first = await adminApi.listChannelAuditLogs({ ...query, page: 1 });
  const firstItems = first.items ?? [];
  const total = first.total ?? firstItems.length;
  // 当前接口将单页上限截为 100，取后一页补足最近 200 条。
  if (firstItems.length > 0 && firstItems.length < Math.min(total, AUDIT_LOG_LIMIT)) {
    const second = await adminApi.listChannelAuditLogs({ ...query, page: 2 });
    const firstIds = new Set(firstItems.map((log) => log.id).filter((id) => id !== undefined));
    const nextItems = (second.items ?? []).filter((log) => log.id === undefined || !firstIds.has(log.id));
    return { items: [...firstItems, ...nextItems].slice(0, AUDIT_LOG_LIMIT), total };
  }
  return { items: firstItems, total };
}

const CIRCUIT_ACTION_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '1: 全量熔断', tone: 'red' },
  2: { label: '2: 降权切量', tone: 'amber' },
  3: { label: '3: 仅告警', tone: 'cyan' },
};

interface CircuitRuleFormState {
  rule_code: string;
  rule_name: string;
  biz_type: number;
  channel_code: string;
  channel_account_id: string;
  window_seconds: string;
  min_requests: string;
  min_success_rate_pct: string;
  max_consec_fails: string;
  max_avg_latency_ms: string;
  timeout_threshold_ms: string;
  recover_rate_pct: string;
  trigger_mode: number;
  action_type: number;
  degrade_weight: string;
  cooldown_seconds: string;
  half_open_probes: string;
  auto_recover: boolean;
  notify_enabled: boolean;
  status: number;
  remark: string;
}

function createEmptyCircuitRuleForm(): CircuitRuleFormState {
  return {
    rule_code: '',
    rule_name: '',
    biz_type: 1,
    channel_code: '',
    channel_account_id: '0',
    window_seconds: '300',
    min_requests: '20',
    min_success_rate_pct: '60',
    max_consec_fails: '5',
    max_avg_latency_ms: '5000',
    timeout_threshold_ms: '0',
    recover_rate_pct: '0',
    trigger_mode: 1,
    action_type: 1,
    degrade_weight: '10',
    cooldown_seconds: '300',
    half_open_probes: '3',
    auto_recover: true,
    notify_enabled: true,
    status: 1,
    remark: '',
  };
}

function formatRuleThresholdSummary(r: CircuitRuleInfo): string {
  const parts: string[] = [];
  const ratePct = decimalToPercentInput(r.min_success_rate, true);
  if (Number(ratePct) > 0) parts.push(`成功率<${ratePct}%`);
  if ((r.max_consec_fails ?? 0) > 0) parts.push(`连败>=${r.max_consec_fails}`);
  if ((r.max_avg_latency_ms ?? 0) > 0) parts.push(`耗时>${r.max_avg_latency_ms}ms`);
  parts.push((r.timeout_threshold_ms ?? 0) > 0 ? `单笔超时 ${r.timeout_threshold_ms}ms` : '未设单笔超时');
  const recoverPct = decimalToPercentInput(r.recover_rate, true) || '0';
  parts.push(Number(recoverPct) === 0 ? '半开全部成功后恢复' : `半开恢复≥${recoverPct}%`);
  return parts.join(' / ');
}

export function ChannelCircuitPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const activeTab = parseCircuitTab(searchParams.get('tab'));
  const [globalJump, setGlobalJump] = useState(false);
  const globalConfigRef = useRef<HTMLDivElement>(null);

  const [snapshot, setSnapshot] = useState<CircuitSnapshot>();
  const [config, setConfig] = useState<GlobalCircuitConfig>();
  const [rules, setRules] = useState<CircuitRuleInfo[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [audit, setAudit] = useState<{ items: ChannelAuditLogInfo[]; total: number }>();
  const loadSequence = useRef(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // Tab 2: 规则筛选
  const [ruleBizFilter, setRuleBizFilter] = useState('all');
  const [ruleChannelFilter, setRuleChannelFilter] = useState('all');
  const [ruleStatusFilter, setRuleStatusFilter] = useState('all');

  // 新建 / 编辑熔断规则弹窗
  const [ruleModalOpen, setRuleModalOpen] = useState(false);
  const [editingRuleCode, setEditingRuleCode] = useState('');
  const [ruleForm, setRuleForm] = useState<CircuitRuleFormState>(() =>
    createEmptyCircuitRuleForm(),
  );
  const [savingRule, setSavingRule] = useState(false);
  const [ruleFormError, setRuleFormError] = useState('');

  useEffect(() => {
    if (searchParams.get('tab') !== 'health') return;
    const next = new URLSearchParams(searchParams);
    next.set('tab', 'monitor');
    setSearchParams(next, { replace: true });
  }, [searchParams, setSearchParams]);

  function handleTabChange(tab: CircuitTab) {
    if (tab === activeTab) return;
    const next = new URLSearchParams(searchParams);
    next.set('tab', tab);
    setSearchParams(next);
  }

  function openGlobalConfig() {
    setGlobalJump(true);
    handleTabChange('monitor');
  }

  useEffect(() => {
    if (activeTab !== 'monitor' || !globalJump) return;
    const section = globalConfigRef.current;
    section?.scrollIntoView({ block: 'start' });
    section?.querySelector('h2')?.focus({ preventScroll: true });
    setGlobalJump(false);
  }, [activeTab, globalJump]);

  const loadAll = useCallback(async () => {
    const sequence = ++loadSequence.current;
    setLoading(true);
    setError('');
    const results = await Promise.allSettled([
      adminApi.listCircuitStates().then((data) => ({ data, receivedAt: Date.now() })),
      adminApi.listCircuitRules(),
      adminApi.listChannels({ page: 1, page_size: 200 }),
      adminApi.listChannelAccounts(),
      loadCircuitAuditLogs(),
    ] as const);
    if (sequence !== loadSequence.current) return;
    const [monitor, ruleResponse, channelResponse, accountResponse, auditResponse] = results;

    if (monitor.status === 'fulfilled') {
      setSnapshot(monitor.value);
      setConfig(monitor.value.data.global_config);
    } else {
      // 监控接口暂不可用时，阈值仍可独立查看和维护。
      try {
        const response = await adminApi.getGlobalCircuitConfig();
        if (sequence !== loadSequence.current) return;
        setConfig(response.config);
      } catch {
        if (sequence !== loadSequence.current) return;
      }
    }
    if (ruleResponse.status === 'fulfilled') setRules(ruleResponse.value.items ?? []);
    if (channelResponse.status === 'fulfilled') setChannels(channelResponse.value.items ?? []);
    if (accountResponse.status === 'fulfilled') setAccounts(accountResponse.value.items ?? []);
    if (auditResponse.status === 'fulfilled') setAudit(auditResponse.value);

    const labels = ['实时指标', '熔断规则', '通道选项', 'MID 选项', '熔断与切换日志'];
    const failures = results.flatMap((result, index) => result.status === 'rejected' ? [
      `${labels[index]}：${result.reason instanceof Error ? result.reason.message : '加载失败'}`,
    ] : []);
    setError(failures.join('；'));
    setLoading(false);
  }, []);

  useEffect(() => {
    void loadAll();
    return () => { loadSequence.current += 1; };
  }, [loadAll]);

  const accountById = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);

  // Tab 2 过滤
  const filteredRules = useMemo(() => {
    return rules.filter((r) => {
      if (ruleBizFilter !== 'all' && String(r.biz_type ?? 0) !== ruleBizFilter) return false;
      if (ruleChannelFilter === '__global__' && (r.channel_code ?? '').trim() !== '') {
        return false;
      }
      if (
        ruleChannelFilter !== 'all' &&
        ruleChannelFilter !== '__global__' &&
        (r.channel_code ?? '').trim() !== ruleChannelFilter
      ) {
        return false;
      }
      if (ruleStatusFilter !== 'all' && String(r.status) !== ruleStatusFilter) return false;
      return true;
    });
  }, [rules, ruleBizFilter, ruleChannelFilter, ruleStatusFilter]);

  const rulePagination = useClientPagination(filteredRules, 10);

  // 弹窗操作
  const openCreateRuleModal = () => {
    setEditingRuleCode('');
    setRuleForm(createEmptyCircuitRuleForm());
    setRuleFormError('');
    setRuleModalOpen(true);
  };

  const openEditRuleModal = (rule: CircuitRuleInfo) => {
    setEditingRuleCode(rule.rule_code);
    setRuleForm({
      rule_code: rule.rule_code,
      rule_name: rule.rule_name,
      biz_type: rule.biz_type ?? 0,
      channel_code: rule.channel_code || '',
      channel_account_id: String(rule.channel_account_id ?? 0),
      window_seconds: String(rule.window_seconds || 300),
      min_requests: String(rule.min_requests || 20),
      min_success_rate_pct: decimalToPercentInput(rule.min_success_rate, true) || '0',
      max_consec_fails: String(rule.max_consec_fails ?? 0),
      max_avg_latency_ms: String(rule.max_avg_latency_ms ?? 0),
      timeout_threshold_ms: String(rule.timeout_threshold_ms ?? 0),
      recover_rate_pct: decimalToPercentInput(rule.recover_rate, true) || '0',
      trigger_mode: rule.trigger_mode || 1,
      action_type: rule.action_type || 1,
      degrade_weight: String(rule.degrade_weight ?? 10),
      cooldown_seconds: String(rule.cooldown_seconds || 300),
      half_open_probes: String(rule.half_open_probes || 3),
      auto_recover: rule.auto_recover ?? false,
      notify_enabled: rule.notify_enabled ?? false,
      status: rule.status || 1,
      remark: rule.remark || '',
    });
    setRuleFormError('');
    setRuleModalOpen(true);
  };

  const modalAccountsForChannel = useMemo(() => {
    if (!ruleForm.channel_code) return [];
    return accounts.filter((a) => a.channel_code === ruleForm.channel_code);
  }, [accounts, ruleForm.channel_code]);

  const handleSaveRule = async (e: React.FormEvent) => {
    e.preventDefault();
    setRuleFormError('');
    const ruleCode = ruleForm.rule_code.trim();
    const ruleName = ruleForm.rule_name.trim();
    if (!ruleCode || !ruleName) {
      setRuleFormError('请填写规则编码与规则名称');
      return;
    }
    if (ruleCode.toUpperCase() === GLOBAL_CIRCUIT_RULE_CODE) {
      setRuleFormError('该编码保留给全局配置，请在实时监控页维护全局阈值。');
      return;
    }
    if (ruleForm.biz_type === 0 && ruleForm.channel_code) {
      setRuleFormError('通用规则只能作用于全局，请清除通道选择。');
      return;
    }
    const timeout = Number(ruleForm.timeout_threshold_ms);
    if (!Number.isInteger(timeout) || timeout < 0 || timeout > 2_147_483_647) {
      setRuleFormError('单笔超时判定须为 0–2147483647 之间的整数。');
      return;
    }
    if (!isValidPercentInput(ruleForm.recover_rate_pct, { min: 0, max: 100 })) {
      setRuleFormError('半开自动恢复成功率须为 0–100 之间的百分比。');
      return;
    }
    const winSec = Math.floor(Number(ruleForm.window_seconds) || 0);
    const minReq = Math.floor(Number(ruleForm.min_requests) || 0);
    const cooldown = Math.floor(Number(ruleForm.cooldown_seconds) || 0);
    const probes = Math.floor(Number(ruleForm.half_open_probes) || 0);
    if (winSec <= 0 || cooldown <= 0) {
      setRuleFormError('统计窗口与冷却时间必须大于 0 秒');
      return;
    }
    if (!isValidPercentInput(ruleForm.min_success_rate_pct, { min: 0, max: 100 })) {
      setRuleFormError('最低成功率阈值需在 0 ~ 100 之间（如填 60 即 60%）');
      return;
    }

    setSavingRule(true);
    try {
      await adminApi.upsertCircuitRule({
        rule_code: ruleCode,
        rule_name: ruleName,
        biz_type: ruleForm.biz_type,
        channel_code: ruleForm.channel_code.trim(),
        channel_account_id: ruleForm.channel_code ? Number(ruleForm.channel_account_id) || 0 : 0,
        window_seconds: winSec,
        min_requests: Math.max(1, minReq),
        min_success_rate: percentInputToDecimal(ruleForm.min_success_rate_pct, '0'),
        max_consec_fails: Math.max(0, Math.floor(Number(ruleForm.max_consec_fails) || 0)),
        max_avg_latency_ms: Math.max(0, Math.floor(Number(ruleForm.max_avg_latency_ms) || 0)),
        timeout_threshold_ms: timeout,
        recover_rate: percentInputToDecimal(ruleForm.recover_rate_pct, '0'),
        trigger_mode: ruleForm.trigger_mode,
        action_type: ruleForm.action_type,
        degrade_weight:
          ruleForm.action_type === 2 ? Math.max(0, Math.floor(Number(ruleForm.degrade_weight) || 0)) : 0,
        cooldown_seconds: cooldown,
        half_open_probes: Math.max(1, probes),
        auto_recover: ruleForm.auto_recover,
        notify_enabled: ruleForm.notify_enabled,
        status: ruleForm.status,
        remark: ruleForm.remark.trim(),
      });
      setRuleModalOpen(false);
      setNotice(`熔断规则「${ruleName}」(${ruleCode}) 已保存并广播全集群热更新`);
      await loadAll();
    } catch (err) {
      setRuleFormError(err instanceof Error ? err.message : '保存熔断规则失败');
    } finally {
      setSavingRule(false);
    }
  };

  const handleToggleRuleStatus = async (rule: CircuitRuleInfo) => {
    const nextStatus = rule.status === 1 ? 2 : 1;
    setError('');
    try {
      await adminApi.upsertCircuitRule({
        rule_code: rule.rule_code,
        rule_name: rule.rule_name,
        biz_type: rule.biz_type ?? 0,
        channel_code: rule.channel_code ?? '',
        channel_account_id: rule.channel_account_id ?? 0,
        window_seconds: rule.window_seconds,
        min_requests: rule.min_requests,
        min_success_rate: rule.min_success_rate || '0',
        max_consec_fails: rule.max_consec_fails ?? 0,
        max_avg_latency_ms: rule.max_avg_latency_ms ?? 0,
        timeout_threshold_ms: rule.timeout_threshold_ms ?? 0,
        recover_rate: rule.recover_rate ?? '0',
        trigger_mode: rule.trigger_mode,
        action_type: rule.action_type,
        degrade_weight: rule.degrade_weight ?? 0,
        cooldown_seconds: rule.cooldown_seconds,
        half_open_probes: rule.half_open_probes,
        auto_recover: rule.auto_recover ?? false,
        notify_enabled: rule.notify_enabled ?? false,
        status: nextStatus,
        remark: rule.remark ?? '',
      });
      setNotice(`已${nextStatus === 1 ? '启用' : '禁用'}熔断规则 ${rule.rule_code}`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : '切换熔断规则状态失败');
    }
  };

  return (
    <div className="space-y-apple-lg py-apple-lg">
      <PageHeader
        eyebrow={<Badge tone="red" dot>trade_channel · 稳定性与熔断治理</Badge>}
        title="通道熔断监控"
        subtitle="按方向、MID、支付方式和币种实时监控各上游通道的滑窗成功率、连败数与延迟，支持手动熔断、半开探测和强制恢复，并维护全局默认阈值与自定义规则。"
        actions={
          <div className="flex flex-wrap items-center gap-apple-xs">
            <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels/routing')}>
              <GitBranch className="size-4" aria-hidden="true" />智能路由策略
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={() => handleTabChange('logs')}>
              <History className="size-4" aria-hidden="true" />熔断与切换日志
            </Button>
            <Button type="button" variant="secondary" size="sm" disabled={loading} onClick={() => void loadAll()}>
              <RefreshCw className={cn('size-4', loading && 'motion-safe:animate-spin')} aria-hidden="true" />刷新实时指标
            </Button>
            <Button type="button" size="sm" onClick={openCreateRuleModal}>
              <Plus className="size-4" aria-hidden="true" />新建熔断规则
            </Button>
          </div>
        }
      />

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      <div className="inline-flex flex-wrap items-center gap-apple-xxs rounded-apple-pill bg-apple-canvas-parchment p-apple-xxs"
        role="group" aria-label="熔断监控视图">
        {TABS.map(({ key, label, icon: Icon }) => (
          <Button key={key} type="button" size="sm" variant={key === activeTab ? 'primary' : 'ghost'}
            aria-pressed={key === activeTab} onClick={() => handleTabChange(key)}>
            <Icon className="size-4" aria-hidden="true" />{label}
          </Button>
        ))}
      </div>

      <div hidden={activeTab !== 'monitor'} className="space-y-apple-lg">
        <CircuitMonitor snapshot={snapshot} config={config} loading={loading} active={activeTab === 'monitor'}
          onTransition={async (message) => {
            setNotice(message);
            await loadAll();
          }} />
        <div ref={globalConfigRef}>
          <GlobalCircuitConfigCard config={config} loading={loading}
            onSave={async (saved) => {
              setConfig(saved);
              setNotice('全局熔断阈值已保存');
              await loadAll();
            }} />
        </div>
      </div>

      <div hidden={activeTab !== 'logs'}>
        <CircuitLogs logs={audit?.items ?? []} total={audit?.total} loading={loading} />
      </div>

      <div hidden={activeTab !== 'rules'}>
        <Card className="overflow-hidden">
          <div className="p-apple-md border-b border-apple-divider-soft bg-apple-surface-pearl flex flex-wrap items-center gap-apple-xs">
            <Select
              aria-label="规则业务方向" value={ruleBizFilter}
              onChange={(e) => {
                setRuleBizFilter(e.target.value);
                rulePagination.resetPage();
              }}
              className="w-32 h-9 text-apple-fine-print"
            >
              <option value="all">方向：全部</option>
              <option value="0">通用</option>
              <option value="1">代收 PayIn</option>
              <option value="2">代付 PayOut</option>
            </Select>
            <Select
              aria-label="规则作用通道" value={ruleChannelFilter}
              onChange={(e) => {
                setRuleChannelFilter(e.target.value);
                rulePagination.resetPage();
              }}
              className="w-48 h-9 text-apple-fine-print"
            >
              <option value="all">作用通道：全部</option>
              <option value="__global__">仅全局默认规则</option>
              {channels.map((ch) => (
                <option key={ch.channel_code} value={ch.channel_code}>
                  {ch.channel_name} ({ch.channel_code})
                </option>
              ))}
            </Select>
            <Select
              aria-label="规则状态" value={ruleStatusFilter}
              onChange={(e) => {
                setRuleStatusFilter(e.target.value);
                rulePagination.resetPage();
              }}
              className="w-28 h-9 text-apple-fine-print"
            >
              <option value="all">状态：全部</option>
              <option value="1">启用中</option>
              <option value="2">已禁用</option>
            </Select>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setRuleBizFilter('all');
                setRuleChannelFilter('all');
                setRuleStatusFilter('all');
                rulePagination.resetPage();
              }}
            >
              <RotateCcw className="h-3.5 w-3.5" />
              重置
            </Button>
          </div>

          {filteredRules.length === 0 ? (
            <div className="py-apple-xxl text-center text-apple-caption text-apple-ink-muted-48">
              {loading ? '正在加载熔断规则...' : '暂无符合筛选条件的熔断规则，点击右上角「新建熔断规则」创建'}
            </div>
          ) : (
            <>
              <div className="overflow-x-auto" tabIndex={0} role="region" aria-label="自定义熔断规则表">
                <table className="w-full text-left border-collapse text-apple-fine-print">
                  <thead>
                    <tr className="border-b border-apple-divider-soft bg-apple-canvas-parchment/70 text-apple-ink-muted-48">
                      <th className="py-apple-sm px-apple-md font-semibold">规则编码 / 名称</th>
                      <th className="py-apple-sm px-apple-sm font-semibold">方向与范围</th>
                      <th className="py-apple-sm px-apple-sm font-semibold">滑窗阈值</th>
                      <th className="py-apple-sm px-apple-sm font-semibold">处置与恢复策略</th>
                      <th className="py-apple-sm px-apple-sm font-semibold">状态</th>
                      <th className="py-apple-sm px-apple-md font-semibold text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-apple-divider-soft">
                    {rulePagination.pageItems.map((rule) => {
                      const isGlobalDefault = rule.rule_code === GLOBAL_CIRCUIT_RULE_CODE;
                      const bizType = rule.biz_type ?? 0;
                      const actMeta = CIRCUIT_ACTION_META[rule.action_type] ?? CIRCUIT_ACTION_META[1];
                      const accMeta = rule.channel_account_id
                        ? accountById.get(rule.channel_account_id)
                        : undefined;
                      const scopeText = rule.channel_account_id
                        ? accMeta
                          ? `${accMeta.account_name} (${accMeta.account_code})`
                          : `MID #${rule.channel_account_id}`
                        : rule.channel_code
                          ? `通道 ${rule.channel_code}`
                          : isGlobalDefault ? '全局默认兜底' : '全局自定义规则';

                      return (
                        <tr key={rule.rule_code} className="hover:bg-apple-surface-pearl/70 transition-colors">
                          <td className="py-apple-sm px-apple-md align-top">
                            <div className="font-semibold text-apple-ink">{rule.rule_name}</div>
                            <div className="font-mono text-apple-fine-print text-apple-ink-muted-48 mt-apple-xxs">
                              {rule.rule_code}
                            </div>
                          </td>
                          <td className="py-apple-sm px-apple-sm align-top space-y-apple-xxs">
                            <Badge tone={bizType === 0 ? 'slate' : bizType === 2 ? 'indigo' : 'cyan'} dot>
                              {bizType === 0 ? '通用' : bizType === 2 ? '代付 PayOut' : '代收 PayIn'}
                            </Badge>
                            <div className="text-apple-fine-print font-semibold text-apple-ink-muted-80">{scopeText}</div>
                          </td>
                          <td className="py-apple-sm px-apple-sm align-top space-y-apple-xxs font-mono text-apple-fine-print">
                            <div className="text-apple-ink">{formatRuleThresholdSummary(rule)}</div>
                            <div className="text-apple-ink-muted-48">
                              窗口 {rule.window_seconds}s · 最小样本 {rule.min_requests} ·{' '}
                              {rule.trigger_mode === 2 ? '全部满足触发' : '任一满足触发'}
                            </div>
                          </td>
                          <td className="py-apple-sm px-apple-sm align-top space-y-apple-xxs">
                            <div className="flex flex-wrap items-center gap-apple-xxs">
                              <Badge tone={actMeta.tone}>{actMeta.label}</Badge>
                              {rule.action_type === 2 && (
                                <Badge tone="slate">目标权重 {rule.degrade_weight ?? 0}</Badge>
                              )}
                            </div>
                            <div className="font-mono text-apple-fine-print text-apple-ink-muted-48">
                              冷却 {rule.cooldown_seconds}s · 探活 {rule.half_open_probes} 次 ·{' '}
                              {rule.auto_recover ? '自动半开恢复' : '仅人工恢复'}
                            </div>
                          </td>
                          <td className="py-apple-sm px-apple-sm align-top">
                            <Badge tone={rule.status === 1 ? 'green' : 'slate'} dot>
                              {rule.status === 1 ? '启用' : '禁用'}
                            </Badge>
                          </td>
                          <td className="py-apple-sm px-apple-md align-top text-right">
                            {isGlobalDefault ? (
                              <Button type="button" variant="secondary" size="sm" onClick={openGlobalConfig}>前往全局配置</Button>
                            ) : (
                              <div className="inline-flex flex-wrap justify-end gap-apple-xxs">
                                <Button type="button" variant="secondary" size="sm" onClick={() => openEditRuleModal(rule)}>
                                  <Edit3 className="size-4" aria-hidden="true" />编辑
                                </Button>
                                <Button type="button" variant="ghost" size="sm" disabled={loading}
                                  onClick={() => void handleToggleRuleStatus(rule)}>
                                  {rule.status === 1 ? '禁用' : '启用'}
                                </Button>
                              </div>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
              <PaginationBar
                total={rulePagination.total}
                page={rulePagination.page}
                pageSize={rulePagination.pageSize}
                loading={loading}
                unit="条熔断规则"
                onPageChange={rulePagination.setPage}
                onPageSizeChange={rulePagination.setPageSize}
              />
            </>
          )}
        </Card>
      </div>

      {/* 新建 / 编辑熔断规则弹窗 */}
      <Modal
        open={ruleModalOpen}
        onClose={() => { if (!savingRule) setRuleModalOpen(false); }}
        closeOnBackdrop={!savingRule}
        size="lg"
        title={editingRuleCode ? `编辑熔断规则：${editingRuleCode}` : '新建自动熔断规则'}
        subtitle="基于滑动时间窗的成功率、连续失败或平均耗时阈值自动触发全量熔断、降权切量或告警"
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" disabled={savingRule} onClick={() => setRuleModalOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="circuit-rule-form" size="sm" disabled={savingRule}>
              {savingRule ? '保存中...' : '保存熔断规则'}
            </Button>
          </>
        }
      >
        <form id="circuit-rule-form" onSubmit={handleSaveRule} className="space-y-apple-lg">
          {ruleFormError && <Alert tone="red">{ruleFormError}</Alert>}

          <div className="grid grid-cols-1 md:grid-cols-3 gap-apple-md">
            <div>
              <Label required>规则编码</Label>
              <Input
                required
                disabled={Boolean(editingRuleCode)}
                value={ruleForm.rule_code}
                onChange={(e) => setRuleForm((p) => ({ ...p, rule_code: e.target.value }))}
                placeholder="如 CB_GLOBAL_PAYIN_DEFAULT"
                className="font-mono"
              />
            </div>
            <div>
              <Label required>规则名称</Label>
              <Input
                required
                value={ruleForm.rule_name}
                onChange={(e) => setRuleForm((p) => ({ ...p, rule_name: e.target.value }))}
                placeholder="如 代收通道全局默认熔断策略"
              />
            </div>
            <div>
              <Label required>业务方向</Label>
              <Select
                value={String(ruleForm.biz_type)}
                onChange={(e) => {
                  const bizType = Number(e.target.value);
                  setRuleForm((p) => ({
                    ...p, biz_type: bizType,
                    ...(bizType === 0 && { channel_code: '', channel_account_id: '0' }),
                  }));
                }}
              >
                <option value="0">通用（仅全局规则）</option>
                <option value="1">1: 代收 PayIn</option>
                <option value="2">2: 代付 PayOut</option>
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-apple-md">
            <div>
              <Label>作用通道（空=全局默认）</Label>
              <Select
                disabled={ruleForm.biz_type === 0}
                value={ruleForm.channel_code}
                onChange={(e) =>
                  setRuleForm((p) => ({
                    ...p,
                    channel_code: e.target.value,
                    channel_account_id: '0',
                  }))
                }
              >
                <option value="">全局默认（所有通道）</option>
                {channels.map((ch) => (
                  <option key={ch.channel_code} value={ch.channel_code}>
                    {ch.channel_name} ({ch.channel_code})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>作用 MID 账号（0=整个通道）</Label>
              <Select
                disabled={!ruleForm.channel_code}
                value={ruleForm.channel_account_id}
                onChange={(e) => setRuleForm((p) => ({ ...p, channel_account_id: e.target.value }))}
              >
                <option value="0">通道级（覆盖该通道下全部 MID）</option>
                {modalAccountsForChannel.map((acc) => (
                  <option key={acc.id} value={String(acc.id)}>
                    {acc.account_name} ({acc.account_code})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>规则状态</Label>
              <Select
                value={String(ruleForm.status)}
                onChange={(e) => setRuleForm((p) => ({ ...p, status: Number(e.target.value) }))}
              >
                <option value="1">1: 启用</option>
                <option value="2">2: 禁用</option>
              </Select>
            </div>
          </div>

          <div className="rounded-apple-md border border-apple-hairline bg-apple-canvas-parchment/60 p-apple-md space-y-apple-sm">
            <div className="text-apple-fine-print font-semibold text-apple-ink">滑动窗口触发阈值</div>
            <div className="grid grid-cols-2 md:grid-cols-3 gap-apple-sm">
              <div>
                <Label required>统计时间窗（秒）</Label>
                <Input
                  required
                  type="number"
                  min={10}
                  value={ruleForm.window_seconds}
                  onChange={(e) => setRuleForm((p) => ({ ...p, window_seconds: e.target.value }))}
                  className="font-mono"
                />
              </div>
              <div>
                <Label required>最小统计样本数</Label>
                <Input
                  required
                  type="number"
                  min={1}
                  value={ruleForm.min_requests}
                  onChange={(e) => setRuleForm((p) => ({ ...p, min_requests: e.target.value }))}
                  className="font-mono"
                />
              </div>
              <div>
                <Label>最低成功率阈值（填 60 即 60%）</Label>
                <PercentInput
                  value={ruleForm.min_success_rate_pct}
                  onChange={(e) =>
                    setRuleForm((p) => ({ ...p, min_success_rate_pct: e.target.value }))
                  }
                  placeholder="0 表示不按成功率触发"
                />
              </div>
              <div>
                <Label>最大连续失败次数（0=不限）</Label>
                <Input
                  type="number"
                  min={0}
                  value={ruleForm.max_consec_fails}
                  onChange={(e) => setRuleForm((p) => ({ ...p, max_consec_fails: e.target.value }))}
                  className="font-mono"
                />
              </div>
              <div>
                <Label>最大平均耗时 ms（0=不限）</Label>
                <Input
                  type="number"
                  min={0}
                  value={ruleForm.max_avg_latency_ms}
                  onChange={(e) => setRuleForm((p) => ({ ...p, max_avg_latency_ms: e.target.value }))}
                  className="font-mono"
                />
              </div>
              <div>
                <Label htmlFor="rule-timeout">单笔超时失败判定（ms）</Label>
                <Input id="rule-timeout" type="number" min={0} max={2_147_483_647} step={1}
                  value={ruleForm.timeout_threshold_ms} className="font-mono"
                  onChange={(e) => setRuleForm((p) => ({ ...p, timeout_threshold_ms: e.target.value }))} />
              </div>
              <div>
                <Label required>多指标触发模式</Label>
                <Select
                  value={String(ruleForm.trigger_mode)}
                  onChange={(e) => setRuleForm((p) => ({ ...p, trigger_mode: Number(e.target.value) }))}
                >
                  <option value="1">1: 任一启用阈值满足即触发</option>
                  <option value="2">2: 全部启用阈值同时满足触发</option>
                </Select>
              </div>
            </div>
          </div>

          <div className="rounded-apple-md border border-apple-hairline p-apple-md space-y-apple-sm">
            <div className="text-apple-fine-print font-semibold text-apple-ink">熔断动作与半开自动恢复</div>
            <div className="grid grid-cols-1 md:grid-cols-4 gap-apple-sm">
              <div>
                <Label required>触发处置动作</Label>
                <Select
                  value={String(ruleForm.action_type)}
                  onChange={(e) => setRuleForm((p) => ({ ...p, action_type: Number(e.target.value) }))}
                >
                  <option value="1">1: 全量熔断切备通道</option>
                  <option value="2">2: 降权切量</option>
                  <option value="3">3: 仅告警不切量</option>
                </Select>
              </div>
              {ruleForm.action_type === 2 && (
                <div>
                  <Label required>降权目标权重</Label>
                  <Input
                    type="number"
                    min={0}
                    value={ruleForm.degrade_weight}
                    onChange={(e) => setRuleForm((p) => ({ ...p, degrade_weight: e.target.value }))}
                    className="font-mono"
                  />
                </div>
              )}
              <div>
                <Label required>冷却等待时间（秒）</Label>
                <Input
                  required
                  type="number"
                  min={1}
                  value={ruleForm.cooldown_seconds}
                  onChange={(e) => setRuleForm((p) => ({ ...p, cooldown_seconds: e.target.value }))}
                  className="font-mono"
                />
              </div>
              <div>
                <Label required>半开成功探活次数</Label>
                <Input
                  required
                  type="number"
                  min={1}
                  value={ruleForm.half_open_probes}
                  onChange={(e) => setRuleForm((p) => ({ ...p, half_open_probes: e.target.value }))}
                  className="font-mono"
                />
              </div>
              <div>
                <Label htmlFor="rule-recover-rate">半开自动恢复成功率</Label>
                <PercentInput id="rule-recover-rate" type="number" inputMode="decimal" min={0} max={100} step="any"
                  value={ruleForm.recover_rate_pct}
                  onChange={(e) => setRuleForm((p) => ({ ...p, recover_rate_pct: e.target.value }))} />
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-apple-lg pt-apple-xxs">
              <label className="inline-flex items-center gap-apple-xs text-apple-fine-print font-semibold text-apple-ink cursor-pointer">
                <input
                  type="checkbox"
                  checked={ruleForm.auto_recover}
                  onChange={(e) => setRuleForm((p) => ({ ...p, auto_recover: e.target.checked }))}
                  className="rounded-apple-xs border-apple-hairline accent-apple-primary"
                />
                冷却结束后进入半开状态自动探活恢复
              </label>
              <label className="inline-flex items-center gap-apple-xs text-apple-fine-print font-semibold text-apple-ink cursor-pointer">
                <input
                  type="checkbox"
                  checked={ruleForm.notify_enabled}
                  onChange={(e) => setRuleForm((p) => ({ ...p, notify_enabled: e.target.checked }))}
                  className="rounded-apple-xs border-apple-hairline accent-apple-primary"
                />
                触发熔断时推送运维告警通知
              </label>
            </div>
          </div>

          <div>
            <Label>规则备注</Label>
            <Textarea
              rows={2}
              value={ruleForm.remark}
              onChange={(e) => setRuleForm((p) => ({ ...p, remark: e.target.value }))}
              placeholder="可选：说明阈值设定依据"
            />
          </div>
        </form>
      </Modal>

    </div>
  );
}
