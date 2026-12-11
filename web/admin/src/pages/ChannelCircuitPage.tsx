import { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  Activity,
  AlertTriangle,
  CheckCircle2,
  Edit3,
  GitBranch,
  History,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldAlert,
  ShieldCheck,
} from 'lucide-react';
import {
  adminApi,
  type ChannelAccountInfo,
  type ChannelAuditLogInfo,
  type ChannelInfo,
  type CircuitRuleInfo,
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
  PercentInput,
  Select,
  StatCard,
  Textarea,
  useClientPagination,
  type BadgeTone,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import {
  decimalToPercentInput,
  isValidPercentInput,
  percentInputToDecimal,
} from '@/lib/percent';

type CircuitTab = 'health' | 'rules' | 'logs';

function parseCircuitTab(raw: string | null): CircuitTab {
  if (raw === 'rules' || raw === 'logs') return raw;
  return 'health';
}

const CIRCUIT_ACTION_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '1: 全量熔断', tone: 'red' },
  2: { label: '2: 降权切量', tone: 'amber' },
  3: { label: '3: 仅告警', tone: 'cyan' },
};

const ACCOUNT_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '正常服务', tone: 'green' },
  2: { label: '熔断降级', tone: 'amber' },
  3: { label: '已禁用', tone: 'red' },
};

const AUDIT_ACTION_META: Record<string, { label: string; tone: BadgeTone }> = {
  CREATE: { label: '新建规则', tone: 'cyan' },
  UPDATE: { label: '修改规则', tone: 'indigo' },
  CIRCUIT_RECOVER: { label: '人工复位恢复', tone: 'green' },
  CIRCUIT_OPEN: { label: '触发熔断', tone: 'red' },
  CIRCUIT_DEGRADE: { label: '触发降权', tone: 'amber' },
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

/** 按后端 MatchCircuitRule 同款优先级（指定 MID > 指定通道 > 全局默认）匹配生效规则。 */
function matchEffectiveCircuitRule(
  rules: readonly CircuitRuleInfo[],
  bizType: number,
  channelCode: string,
  accountId: number,
): CircuitRuleInfo | null {
  const ch = channelCode.trim().toUpperCase();
  let best: CircuitRuleInfo | null = null;
  let bestScore = -1;
  for (const r of rules) {
    if (r.status !== 1 || r.biz_type !== bizType) continue;
    const rCh = (r.channel_code ?? '').trim().toUpperCase();
    const rAccId = r.channel_account_id ?? 0;
    let score = -1;
    if (rAccId > 0 && accountId > 0 && rAccId === accountId && (!rCh || rCh === ch)) {
      score = 3;
    } else if (rAccId === 0 && rCh !== '' && rCh === ch) {
      score = 2;
    } else if (rAccId === 0 && rCh === '') {
      score = 1;
    }
    if (score > bestScore) {
      bestScore = score;
      best = r;
    }
  }
  return best;
}

function formatRuleThresholdSummary(r: CircuitRuleInfo): string {
  const parts: string[] = [];
  const ratePct = decimalToPercentInput(r.min_success_rate, true);
  if (Number(ratePct) > 0) parts.push(`成功率<${ratePct}%`);
  if ((r.max_consec_fails ?? 0) > 0) parts.push(`连败>=${r.max_consec_fails}`);
  if ((r.max_avg_latency_ms ?? 0) > 0) parts.push(`耗时>${r.max_avg_latency_ms}ms`);
  return parts.length > 0 ? parts.join(' / ') : '仅统计窗口观察';
}

function formatAuditSummary(raw?: string): string {
  if (!raw) return '-';
  try {
    const obj = JSON.parse(raw) as Record<string, unknown>;
    if (typeof obj.current_state === 'string') {
      const prev = typeof obj.previous_state === 'string' ? obj.previous_state : '-';
      return `${prev} -> ${obj.current_state}${obj.recover_account_status ? '（同步恢复 MID 启用）' : ''}`;
    }
    if (typeof obj.rule_code === 'string' || typeof obj.RuleCode === 'string') {
      const code = String(obj.rule_code ?? obj.RuleCode ?? '');
      const name = String(obj.rule_name ?? obj.RuleName ?? '');
      return name ? `${name} (${code})` : code;
    }
    return raw;
  } catch {
    return raw;
  }
}

export function ChannelCircuitPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [activeTab, setActiveTab] = useState<CircuitTab>(() =>
    parseCircuitTab(searchParams.get('tab')),
  );

  const [rules, setRules] = useState<CircuitRuleInfo[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [auditLogs, setAuditLogs] = useState<ChannelAuditLogInfo[]>([]);

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // Tab 1: MID 健康状态筛选
  const [healthSearch, setHealthSearch] = useState('');
  const [healthStatusFilter, setHealthStatusFilter] = useState('all');

  // Tab 2: 规则筛选
  const [ruleBizFilter, setRuleBizFilter] = useState('all');
  const [ruleChannelFilter, setRuleChannelFilter] = useState('all');
  const [ruleStatusFilter, setRuleStatusFilter] = useState('all');

  // Tab 3: 日志筛选
  const [logSearch, setLogSearch] = useState('');

  // 新建 / 编辑熔断规则弹窗
  const [ruleModalOpen, setRuleModalOpen] = useState(false);
  const [editingRuleCode, setEditingRuleCode] = useState('');
  const [ruleForm, setRuleForm] = useState<CircuitRuleFormState>(() =>
    createEmptyCircuitRuleForm(),
  );
  const [savingRule, setSavingRule] = useState(false);
  const [ruleFormError, setRuleFormError] = useState('');

  // 人工复位熔断弹窗
  const [resetTarget, setResetTarget] = useState<ChannelAccountInfo | null>(null);
  const [resetBizType, setResetBizType] = useState(1);
  const [resetRecoverStatus, setResetRecoverStatus] = useState(true);
  const [resetReason, setResetReason] = useState('');
  const [resetting, setResetting] = useState(false);
  const [resetError, setResetError] = useState('');

  useEffect(() => {
    setActiveTab(parseCircuitTab(searchParams.get('tab')));
  }, [searchParams]);

  const handleTabChange = (nextTab: CircuitTab) => {
    setActiveTab(nextTab);
    const next = new URLSearchParams(searchParams);
    next.set('tab', nextTab);
    setSearchParams(next, { replace: true });
  };

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [ruleRes, chRes, accRes, logRes] = await Promise.allSettled([
        adminApi.listCircuitRules(),
        adminApi.listChannels({ page: 1, page_size: 200 }),
        adminApi.listChannelAccounts(),
        adminApi.listChannelAuditLogs({ target_type: 5, page: 1, page_size: 50 }),
      ]);

      if (ruleRes.status === 'fulfilled') setRules(ruleRes.value.items ?? []);
      else throw ruleRes.reason;

      if (chRes.status === 'fulfilled') setChannels(chRes.value.items ?? []);
      if (accRes.status === 'fulfilled') setAccounts(accRes.value.items ?? []);
      if (logRes.status === 'fulfilled') setAuditLogs(logRes.value.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载通道熔断监控数据失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const channelNameByCode = useMemo(
    () => new Map(channels.map((c) => [c.channel_code, c.channel_name])),
    [channels],
  );
  const accountById = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);

  const kpiStats = useMemo(() => {
    const enabledRules = rules.filter((r) => r.status === 1).length;
    const degradedMids = accounts.filter((a) => a.status === 2).length;
    const healthyMids = accounts.filter((a) => a.status === 1).length;
    return {
      enabledRules,
      totalRules: rules.length,
      degradedMids,
      healthyMids,
      totalMids: accounts.length,
      recentEvents: auditLogs.length,
    };
  }, [rules, accounts, auditLogs]);

  // Tab 1 过滤
  const filteredAccounts = useMemo(() => {
    const q = healthSearch.trim().toLowerCase();
    return accounts
      .filter((acc) => {
        if (healthStatusFilter !== 'all' && String(acc.status) !== healthStatusFilter) {
          return false;
        }
        if (!q) return true;
        const chName = channelNameByCode.get(acc.channel_code) ?? '';
        return (
          acc.channel_code.toLowerCase().includes(q) ||
          chName.toLowerCase().includes(q) ||
          acc.account_code.toLowerCase().includes(q) ||
          acc.account_name.toLowerCase().includes(q) ||
          (acc.mid ?? '').toLowerCase().includes(q)
        );
      })
      .sort((a, b) => {
        // 熔断降级优先置顶展示
        const aDegraded = a.status === 2 ? 0 : 1;
        const bDegraded = b.status === 2 ? 0 : 1;
        if (aDegraded !== bDegraded) return aDegraded - bDegraded;
        return b.id - a.id;
      });
  }, [accounts, healthSearch, healthStatusFilter, channelNameByCode]);

  const healthPagination = useClientPagination(filteredAccounts, 10);

  // Tab 2 过滤
  const filteredRules = useMemo(() => {
    return rules.filter((r) => {
      if (ruleBizFilter !== 'all' && String(r.biz_type) !== ruleBizFilter) return false;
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

  // Tab 3 过滤
  const filteredLogs = useMemo(() => {
    const q = logSearch.trim().toLowerCase();
    if (!q) return auditLogs;
    return auditLogs.filter(
      (log) =>
        (log.channel_code ?? '').toLowerCase().includes(q) ||
        (log.action ?? '').toLowerCase().includes(q) ||
        (log.reason ?? '').toLowerCase().includes(q) ||
        formatAuditSummary(log.after_data).toLowerCase().includes(q),
    );
  }, [auditLogs, logSearch]);

  const logPagination = useClientPagination(filteredLogs, 10);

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
      biz_type: rule.biz_type || 1,
      channel_code: rule.channel_code || '',
      channel_account_id: String(rule.channel_account_id ?? 0),
      window_seconds: String(rule.window_seconds || 300),
      min_requests: String(rule.min_requests || 20),
      min_success_rate_pct: decimalToPercentInput(rule.min_success_rate, true) || '0',
      max_consec_fails: String(rule.max_consec_fails ?? 0),
      max_avg_latency_ms: String(rule.max_avg_latency_ms ?? 0),
      trigger_mode: rule.trigger_mode || 1,
      action_type: rule.action_type || 1,
      degrade_weight: String(rule.degrade_weight ?? 10),
      cooldown_seconds: String(rule.cooldown_seconds || 300),
      half_open_probes: String(rule.half_open_probes || 3),
      auto_recover: rule.auto_recover ?? true,
      notify_enabled: rule.notify_enabled ?? true,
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
        biz_type: rule.biz_type,
        channel_code: rule.channel_code ?? '',
        channel_account_id: rule.channel_account_id ?? 0,
        window_seconds: rule.window_seconds,
        min_requests: rule.min_requests,
        min_success_rate: rule.min_success_rate || '0',
        max_consec_fails: rule.max_consec_fails ?? 0,
        max_avg_latency_ms: rule.max_avg_latency_ms ?? 0,
        trigger_mode: rule.trigger_mode,
        action_type: rule.action_type,
        degrade_weight: rule.degrade_weight ?? 0,
        cooldown_seconds: rule.cooldown_seconds,
        half_open_probes: rule.half_open_probes,
        auto_recover: rule.auto_recover ?? true,
        notify_enabled: rule.notify_enabled ?? true,
        status: nextStatus,
        remark: rule.remark ?? '',
      });
      setNotice(`已${nextStatus === 1 ? '启用' : '禁用'}熔断规则 ${rule.rule_code}`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : '切换熔断规则状态失败');
    }
  };

  const openResetModal = (acc: ChannelAccountInfo) => {
    setResetTarget(acc);
    setResetBizType(1);
    setResetRecoverStatus(acc.status === 2);
    setResetReason('人工确认上游恢复，清除熔断状态');
    setResetError('');
  };

  const handleConfirmReset = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!resetTarget) return;
    setResetError('');
    setResetting(true);
    try {
      const res = await adminApi.resetCircuitState({
        biz_type: resetBizType,
        channel_code: resetTarget.channel_code,
        channel_account_id: resetTarget.id,
        recover_account_status: resetRecoverStatus,
        reason: resetReason.trim() || '后台人工复位熔断器',
      });
      setNotice(
        `已完成 ${resetTarget.account_name} (${resetTarget.account_code}) 的${
          resetBizType === 2 ? '代付' : '代收'
        }熔断复位（${res.previous_state || '-'} -> ${res.current_state || 'CLOSED'}）`,
      );
      setResetTarget(null);
      await loadAll();
    } catch (err) {
      setResetError(err instanceof Error ? err.message : '复位熔断状态失败');
    } finally {
      setResetting(false);
    }
  };

  return (
    <div className="space-y-6 py-6">
      <PageHeader
        eyebrow={
          <Badge tone="red" dot>
            <ShieldAlert className="h-3 w-3" />
            trade_channel · 稳定性与熔断治理
          </Badge>
        }
        title="通道熔断监控"
        subtitle="实时观测上游 MID 健康状态与降级风险，配置成功率/连败/延迟自动熔断规则，并支持人工一键复位恢复"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="secondary" size="sm" onClick={() => navigate('/channels/routing')}>
              <GitBranch className="h-3.5 w-3.5" />
              通道路由策略
            </Button>
            <Button type="button" variant="secondary" size="sm" onClick={() => void loadAll()} disabled={loading}>
              <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
              刷新
            </Button>
            <Button type="button" size="sm" onClick={openCreateRuleModal}>
              <Plus className="h-3.5 w-3.5" />
              新建熔断规则
            </Button>
          </div>
        }
      />

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      {kpiStats.degradedMids > 0 && (
        <Alert tone="amber">
          当前检测到 <strong>{kpiStats.degradedMids}</strong> 个上游 MID 账号处于「熔断降级」状态，请在下方确认上游通道恢复后点击「人工复位熔断」切回流量。
        </Alert>
      )}

      {/* KPI 卡片 */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <StatCard
          label="熔断降级 MID"
          value={kpiStats.degradedMids}
          icon={<AlertTriangle className="h-4 w-4" />}
          badge={
            kpiStats.degradedMids > 0 ? (
              <Badge tone="amber" dot>
                需关注
              </Badge>
            ) : (
              <Badge tone="green">全部健康</Badge>
            )
          }
          footer={
            <span className="text-apple-ink-muted-48">
              共纳管 {kpiStats.totalMids} 个上游商户账号
            </span>
          }
        />
        <StatCard
          label="正常服务 MID"
          value={kpiStats.healthyMids}
          icon={<CheckCircle2 className="h-4 w-4" />}
          badge={<Badge tone="green">CLOSED</Badge>}
          footer={
            <span className="text-apple-ink-muted-48">
              已人工禁用 {Math.max(0, kpiStats.totalMids - kpiStats.healthyMids - kpiStats.degradedMids)} 个
            </span>
          }
        />
        <StatCard
          label="启用中熔断规则"
          value={kpiStats.enabledRules}
          icon={<ShieldCheck className="h-4 w-4" />}
          footer={
            <span className="text-apple-ink-muted-48">
              规则库共 {kpiStats.totalRules} 条（含全局/通道/MID级）
            </span>
          }
        />
        <StatCard
          label="近期熔断与恢复事件"
          value={kpiStats.recentEvents}
          icon={<History className="h-4 w-4" />}
          footer={
            <span className="text-apple-ink-muted-48">
              来自通道审计日志（TargetType=5）
            </span>
          }
        />
      </div>

      {/* Apple 分段切换栏 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className="inline-flex items-center gap-1 rounded-apple-pill border border-apple-hairline bg-apple-canvas-parchment p-1"
          role="tablist"
          aria-label="通道熔断监控视图"
        >
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'health'}
            onClick={() => handleTabChange('health')}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-apple-pill px-4 py-1.5 text-xs font-semibold transition-colors cursor-pointer whitespace-nowrap',
              activeTab === 'health'
                ? 'bg-apple-ink text-apple-on-dark'
                : 'text-apple-ink-muted-80 hover:bg-apple-canvas hover:text-apple-ink',
            )}
          >
            <Activity className="h-3.5 w-3.5" />
            MID 健康与复位 ({accounts.length})
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'rules'}
            onClick={() => handleTabChange('rules')}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-apple-pill px-4 py-1.5 text-xs font-semibold transition-colors cursor-pointer whitespace-nowrap',
              activeTab === 'rules'
                ? 'bg-apple-ink text-apple-on-dark'
                : 'text-apple-ink-muted-80 hover:bg-apple-canvas hover:text-apple-ink',
            )}
          >
            <ShieldAlert className="h-3.5 w-3.5" />
            自动熔断规则 ({rules.length})
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'logs'}
            onClick={() => handleTabChange('logs')}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-apple-pill px-4 py-1.5 text-xs font-semibold transition-colors cursor-pointer whitespace-nowrap',
              activeTab === 'logs'
                ? 'bg-apple-ink text-apple-on-dark'
                : 'text-apple-ink-muted-80 hover:bg-apple-canvas hover:text-apple-ink',
            )}
          >
            <History className="h-3.5 w-3.5" />
            熔断与恢复日志 ({auditLogs.length})
          </button>
        </div>
        <span className="text-xs text-apple-ink-muted-48">
          匹配优先级：指定 MID 规则 &gt; 指定通道规则 &gt; 全局默认规则
        </span>
      </div>

      {/* Tab 1: MID 健康状态与一键恢复 */}
      {activeTab === 'health' && (
        <Card className="overflow-hidden">
          <div className="p-4 border-b border-apple-divider-soft bg-apple-surface-pearl flex flex-wrap items-center gap-2.5">
            <div className="relative flex-1 min-w-52">
              <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
              <Input
                value={healthSearch}
                onChange={(e) => {
                  setHealthSearch(e.target.value);
                  healthPagination.resetPage();
                }}
                placeholder="搜索通道编码、账号名称、account_code 或上游 MID..."
                className="pl-8 h-9 text-xs"
              />
            </div>
            <Select
              value={healthStatusFilter}
              onChange={(e) => {
                setHealthStatusFilter(e.target.value);
                healthPagination.resetPage();
              }}
              className="w-40 h-9 text-xs"
            >
              <option value="all">状态：全部</option>
              <option value="2">仅看熔断降级</option>
              <option value="1">正常服务中</option>
              <option value="3">已人工禁用</option>
            </Select>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setHealthSearch('');
                setHealthStatusFilter('all');
                healthPagination.resetPage();
              }}
            >
              <RotateCcw className="h-3.5 w-3.5" />
              重置
            </Button>
          </div>

          {filteredAccounts.length === 0 ? (
            <div className="py-12 text-center text-sm text-apple-ink-muted-48">
              {loading ? '正在加载上游 MID 监控列表...' : '暂无符合筛选条件的 MID 账号'}
            </div>
          ) : (
            <>
              <div className="overflow-x-auto">
                <table className="w-full text-left border-collapse text-xs">
                  <thead>
                    <tr className="border-b border-apple-divider-soft bg-apple-canvas-parchment/70 text-apple-ink-muted-48">
                      <th className="py-3 px-4 font-semibold">所属通道</th>
                      <th className="py-3 px-3 font-semibold">上游商户账号 / MID</th>
                      <th className="py-3 px-3 font-semibold">当前状态</th>
                      <th className="py-3 px-3 font-semibold">命中代收熔断规则</th>
                      <th className="py-3 px-3 font-semibold">命中代付熔断规则</th>
                      <th className="py-3 px-4 font-semibold text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-apple-divider-soft">
                    {healthPagination.pageItems.map((acc) => {
                      const stMeta = ACCOUNT_STATUS_META[acc.status] ?? ACCOUNT_STATUS_META[1];
                      const payinRule = matchEffectiveCircuitRule(rules, 1, acc.channel_code, acc.id);
                      const payoutRule = matchEffectiveCircuitRule(rules, 2, acc.channel_code, acc.id);
                      const chName = channelNameByCode.get(acc.channel_code);

                      return (
                        <tr
                          key={acc.id}
                          className={cn(
                            'hover:bg-apple-surface-pearl/70 transition-colors',
                            acc.status === 2 && 'bg-amber-50/35',
                          )}
                        >
                          <td className="py-3.5 px-4 align-top">
                            <div className="font-mono font-semibold text-apple-ink">{acc.channel_code}</div>
                            {chName && (
                              <div className="text-[11px] text-apple-ink-muted-48 mt-0.5">{chName}</div>
                            )}
                          </td>
                          <td className="py-3.5 px-3 align-top">
                            <div className="font-semibold text-apple-ink">{acc.account_name}</div>
                            <div className="font-mono text-[11px] text-apple-ink-muted-48 mt-0.5">
                              {acc.account_code}
                              {acc.mid ? ` · MID:${acc.mid}` : ''}
                            </div>
                          </td>
                          <td className="py-3.5 px-3 align-top">
                            <Badge tone={stMeta.tone} dot>
                              {stMeta.label}
                            </Badge>
                          </td>
                          <td className="py-3.5 px-3 align-top">
                            {payinRule ? (
                              <div className="space-y-0.5">
                                <div className="font-medium text-apple-ink">{payinRule.rule_name}</div>
                                <div className="font-mono text-[11px] text-apple-ink-muted-48">
                                  {formatRuleThresholdSummary(payinRule)}
                                </div>
                              </div>
                            ) : (
                              <span className="text-apple-ink-muted-48">未命中启用规则（不触发）</span>
                            )}
                          </td>
                          <td className="py-3.5 px-3 align-top">
                            {payoutRule ? (
                              <div className="space-y-0.5">
                                <div className="font-medium text-apple-ink">{payoutRule.rule_name}</div>
                                <div className="font-mono text-[11px] text-apple-ink-muted-48">
                                  {formatRuleThresholdSummary(payoutRule)}
                                </div>
                              </div>
                            ) : (
                              <span className="text-apple-ink-muted-48">未命中启用规则（不触发）</span>
                            )}
                          </td>
                          <td className="py-3.5 px-4 align-top text-right">
                            <div className="inline-flex items-center justify-end gap-1.5">
                              <Button
                                type="button"
                                variant={acc.status === 2 ? 'primary' : 'secondary'}
                                size="sm"
                                onClick={() => openResetModal(acc)}
                              >
                                <RotateCcw className="h-3 w-3" />
                                人工复位熔断
                              </Button>
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={() =>
                                  navigate(
                                    `/channels/setup?account_code=${encodeURIComponent(acc.account_code)}`,
                                  )
                                }
                              >
                                配置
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
                total={healthPagination.total}
                page={healthPagination.page}
                pageSize={healthPagination.pageSize}
                loading={loading}
                unit="个 MID 账号"
                onPageChange={healthPagination.setPage}
                onPageSizeChange={healthPagination.setPageSize}
              />
            </>
          )}
        </Card>
      )}

      {/* Tab 2: 自动熔断规则配置 */}
      {activeTab === 'rules' && (
        <Card className="overflow-hidden">
          <div className="p-4 border-b border-apple-divider-soft bg-apple-surface-pearl flex flex-wrap items-center gap-2.5">
            <Select
              value={ruleBizFilter}
              onChange={(e) => {
                setRuleBizFilter(e.target.value);
                rulePagination.resetPage();
              }}
              className="w-32 h-9 text-xs"
            >
              <option value="all">方向：全部</option>
              <option value="1">代收 PayIn</option>
              <option value="2">代付 PayOut</option>
            </Select>
            <Select
              value={ruleChannelFilter}
              onChange={(e) => {
                setRuleChannelFilter(e.target.value);
                rulePagination.resetPage();
              }}
              className="w-48 h-9 text-xs"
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
              value={ruleStatusFilter}
              onChange={(e) => {
                setRuleStatusFilter(e.target.value);
                rulePagination.resetPage();
              }}
              className="w-28 h-9 text-xs"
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
            <div className="py-12 text-center text-sm text-apple-ink-muted-48">
              {loading ? '正在加载熔断规则...' : '暂无符合筛选条件的熔断规则，点击右上角「新建熔断规则」创建'}
            </div>
          ) : (
            <>
              <div className="overflow-x-auto">
                <table className="w-full text-left border-collapse text-xs">
                  <thead>
                    <tr className="border-b border-apple-divider-soft bg-apple-canvas-parchment/70 text-apple-ink-muted-48">
                      <th className="py-3 px-4 font-semibold">规则编码 / 名称</th>
                      <th className="py-3 px-3 font-semibold">方向与范围</th>
                      <th className="py-3 px-3 font-semibold">滑窗阈值</th>
                      <th className="py-3 px-3 font-semibold">处置与恢复策略</th>
                      <th className="py-3 px-3 font-semibold">状态</th>
                      <th className="py-3 px-4 font-semibold text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-apple-divider-soft">
                    {rulePagination.pageItems.map((rule) => {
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
                          : '全局默认规则';

                      return (
                        <tr key={rule.rule_code} className="hover:bg-apple-surface-pearl/70 transition-colors">
                          <td className="py-3.5 px-4 align-top">
                            <div className="font-semibold text-apple-ink">{rule.rule_name}</div>
                            <div className="font-mono text-[11px] text-apple-ink-muted-48 mt-0.5">
                              {rule.rule_code}
                            </div>
                          </td>
                          <td className="py-3.5 px-3 align-top space-y-1">
                            <Badge tone={rule.biz_type === 2 ? 'green' : 'cyan'} dot>
                              {rule.biz_type === 2 ? '代付 PayOut' : '代收 PayIn'}
                            </Badge>
                            <div className="text-[11px] font-medium text-apple-ink-muted-80">{scopeText}</div>
                          </td>
                          <td className="py-3.5 px-3 align-top space-y-1 font-mono text-[11px]">
                            <div className="text-apple-ink">{formatRuleThresholdSummary(rule)}</div>
                            <div className="text-apple-ink-muted-48">
                              窗口 {rule.window_seconds}s · 最小样本 {rule.min_requests} ·{' '}
                              {rule.trigger_mode === 2 ? '全部满足触发' : '任一满足触发'}
                            </div>
                          </td>
                          <td className="py-3.5 px-3 align-top space-y-1">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <Badge tone={actMeta.tone}>{actMeta.label}</Badge>
                              {rule.action_type === 2 && (
                                <Badge tone="slate">目标权重 {rule.degrade_weight ?? 0}</Badge>
                              )}
                            </div>
                            <div className="font-mono text-[11px] text-apple-ink-muted-48">
                              冷却 {rule.cooldown_seconds}s · 探活 {rule.half_open_probes} 次 ·{' '}
                              {rule.auto_recover ? '自动半开恢复' : '仅人工恢复'}
                            </div>
                          </td>
                          <td className="py-3.5 px-3 align-top">
                            <Badge tone={rule.status === 1 ? 'green' : 'slate'} dot>
                              {rule.status === 1 ? '启用' : '禁用'}
                            </Badge>
                          </td>
                          <td className="py-3.5 px-4 align-top text-right">
                            <div className="inline-flex items-center justify-end gap-1.5">
                              <Button
                                type="button"
                                variant="secondary"
                                size="sm"
                                onClick={() => openEditRuleModal(rule)}
                              >
                                <Edit3 className="h-3 w-3" />
                                编辑
                              </Button>
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                onClick={() => void handleToggleRuleStatus(rule)}
                              >
                                {rule.status === 1 ? '禁用' : '启用'}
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
      )}

      {/* Tab 3: 熔断与恢复日志 */}
      {activeTab === 'logs' && (
        <Card className="overflow-hidden">
          <div className="p-4 border-b border-apple-divider-soft bg-apple-surface-pearl flex flex-wrap items-center gap-2.5">
            <div className="relative flex-1 min-w-52">
              <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
              <Input
                value={logSearch}
                onChange={(e) => {
                  setLogSearch(e.target.value);
                  logPagination.resetPage();
                }}
                placeholder="搜索通道编码、动作、原因或规则变更内容..."
                className="pl-8 h-9 text-xs"
              />
            </div>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setLogSearch('');
                logPagination.resetPage();
              }}
            >
              <RotateCcw className="h-3.5 w-3.5" />
              重置
            </Button>
          </div>

          {filteredLogs.length === 0 ? (
            <div className="py-12 text-center text-sm text-apple-ink-muted-48">
              {loading ? '正在加载熔断与恢复审计日志...' : '暂无熔断与恢复审计记录'}
            </div>
          ) : (
            <>
              <div className="overflow-x-auto">
                <table className="w-full text-left border-collapse text-xs">
                  <thead>
                    <tr className="border-b border-apple-divider-soft bg-apple-canvas-parchment/70 text-apple-ink-muted-48">
                      <th className="py-3 px-4 font-semibold">发生时间</th>
                      <th className="py-3 px-3 font-semibold">通道编码</th>
                      <th className="py-3 px-3 font-semibold">动作类型</th>
                      <th className="py-3 px-3 font-semibold">触发来源</th>
                      <th className="py-3 px-3 font-semibold">变更摘要</th>
                      <th className="py-3 px-4 font-semibold">操作说明 / 原因</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-apple-divider-soft">
                    {logPagination.pageItems.map((log, idx) => {
                      const actKey = (log.action ?? '').toUpperCase();
                      const actMeta = AUDIT_ACTION_META[actKey] ?? {
                        label: log.action || '-',
                        tone: 'slate' as BadgeTone,
                      };
                      return (
                        <tr key={log.id ?? idx} className="hover:bg-apple-surface-pearl/70 transition-colors">
                          <td className="py-3 px-4 font-mono text-[11px] text-apple-ink-muted-80 whitespace-nowrap">
                            {log.created_at || '-'}
                          </td>
                          <td className="py-3 px-3 font-mono font-semibold text-apple-ink">
                            {log.channel_code || '全局'}
                          </td>
                          <td className="py-3 px-3">
                            <Badge tone={actMeta.tone}>{actMeta.label}</Badge>
                          </td>
                          <td className="py-3 px-3">
                            <Badge tone={log.trigger_source === 2 ? 'indigo' : 'amber'}>
                              {log.trigger_source === 2 ? '运营人工' : '系统自动'}
                            </Badge>
                          </td>
                          <td className="py-3 px-3 font-mono text-[11px] text-apple-ink-muted-80 max-w-80 truncate" title={formatAuditSummary(log.after_data)}>
                            {formatAuditSummary(log.after_data)}
                          </td>
                          <td className="py-3 px-4 text-apple-ink-muted-80">{log.reason || '-'}</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
              <PaginationBar
                total={logPagination.total}
                page={logPagination.page}
                pageSize={logPagination.pageSize}
                loading={loading}
                unit="条日志"
                onPageChange={logPagination.setPage}
                onPageSizeChange={logPagination.setPageSize}
              />
            </>
          )}
        </Card>
      )}

      {/* 新建 / 编辑熔断规则弹窗 */}
      <Modal
        open={ruleModalOpen}
        onClose={() => setRuleModalOpen(false)}
        size="lg"
        title={editingRuleCode ? `编辑熔断规则：${editingRuleCode}` : '新建自动熔断规则'}
        subtitle="基于滑动时间窗的成功率、连续失败或平均耗时阈值自动触发全量熔断、降权切量或告警"
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setRuleModalOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="circuit-rule-form" size="sm" disabled={savingRule}>
              {savingRule ? '保存中...' : '保存熔断规则'}
            </Button>
          </>
        }
      >
        <form id="circuit-rule-form" onSubmit={handleSaveRule} className="space-y-5">
          {ruleFormError && <Alert tone="red">{ruleFormError}</Alert>}

          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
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
                onChange={(e) => setRuleForm((p) => ({ ...p, biz_type: Number(e.target.value) }))}
              >
                <option value="1">1: 代收 PayIn</option>
                <option value="2">2: 代付 PayOut</option>
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div>
              <Label>作用通道（空=全局默认）</Label>
              <Select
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

          <div className="rounded-apple-md border border-apple-hairline bg-apple-canvas-parchment/60 p-4 space-y-3">
            <div className="text-xs font-semibold text-apple-ink">滑动窗口触发阈值</div>
            <div className="grid grid-cols-2 md:grid-cols-3 gap-3">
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

          <div className="rounded-apple-md border border-apple-hairline p-4 space-y-3">
            <div className="text-xs font-semibold text-apple-ink">熔断动作与半开自动恢复</div>
            <div className="grid grid-cols-1 md:grid-cols-4 gap-3">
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
            </div>

            <div className="flex flex-wrap items-center gap-6 pt-1">
              <label className="inline-flex items-center gap-2 text-xs font-medium text-apple-ink cursor-pointer">
                <input
                  type="checkbox"
                  checked={ruleForm.auto_recover}
                  onChange={(e) => setRuleForm((p) => ({ ...p, auto_recover: e.target.checked }))}
                  className="rounded border-apple-hairline accent-apple-primary"
                />
                冷却结束后进入半开状态自动探活恢复
              </label>
              <label className="inline-flex items-center gap-2 text-xs font-medium text-apple-ink cursor-pointer">
                <input
                  type="checkbox"
                  checked={ruleForm.notify_enabled}
                  onChange={(e) => setRuleForm((p) => ({ ...p, notify_enabled: e.target.checked }))}
                  className="rounded border-apple-hairline accent-apple-primary"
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

      {/* 人工复位熔断确认弹窗 */}
      <Modal
        open={Boolean(resetTarget)}
        onClose={() => setResetTarget(null)}
        size="sm"
        title="人工复位通道熔断状态"
        subtitle={
          resetTarget
            ? `${resetTarget.channel_code} · ${resetTarget.account_name} (${resetTarget.account_code})`
            : undefined
        }
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setResetTarget(null)}>
              取消
            </Button>
            <Button type="submit" form="reset-circuit-form" size="sm" disabled={resetting}>
              {resetting ? '复位中...' : '确认复位为 CLOSED'}
            </Button>
          </>
        }
      >
        <form id="reset-circuit-form" onSubmit={handleConfirmReset} className="space-y-4">
          {resetError && <Alert tone="red">{resetError}</Alert>}

          <div>
            <Label required>复位业务方向</Label>
            <Select
              value={String(resetBizType)}
              onChange={(e) => setResetBizType(Number(e.target.value))}
            >
              <option value="1">1: 代收 PayIn 熔断器</option>
              <option value="2">2: 代付 PayOut 熔断器</option>
            </Select>
          </div>

          <label className="inline-flex items-center gap-2 text-xs font-medium text-apple-ink cursor-pointer">
            <input
              type="checkbox"
              checked={resetRecoverStatus}
              onChange={(e) => setResetRecoverStatus(e.target.checked)}
              className="rounded border-apple-hairline accent-apple-primary"
            />
            若该 MID 当前处于数据库「熔断降级 (status=2)」，同步恢复为「启用 (1)」并刷新缓存
          </label>

          <div>
            <Label>人工恢复原因</Label>
            <Textarea
              rows={2}
              value={resetReason}
              onChange={(e) => setResetReason(e.target.value)}
              placeholder="记录本次恢复原因以便审计留痕"
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
