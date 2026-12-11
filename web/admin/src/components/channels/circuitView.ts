import type { ChannelAuditLogInfo, CircuitMonitorItem, CircuitState } from '@/lib/api';

export const GLOBAL_CIRCUIT_RULE_CODE = 'CB_GLOBAL_DEFAULT';

const STATE_ORDER: Record<CircuitState, number> = { OPEN: 0, HALF_OPEN: 1, CLOSED: 2 };

export function filterMonitorRows(items: readonly CircuitMonitorItem[], filters: {
  keyword: string;
  currency: string;
  bizType: string;
}) {
  const query = filters.keyword.trim().toLowerCase();
  const rows = items.filter((item) =>
    (!filters.currency || item.currency === filters.currency) &&
    (!filters.bizType || String(item.biz_type) === filters.bizType) &&
    (!query || [
      item.channel_name, item.channel_code, item.account_name, item.account_code,
      item.adapter_code, item.mid, item.method_code, item.currency,
    ].some((field) => field?.toLowerCase().includes(query))),
  );
  const counts = { CLOSED: 0, OPEN: 0, HALF_OPEN: 0 };
  for (const item of rows) counts[item.state] += 1;
  rows.sort((a, b) => STATE_ORDER[a.state] - STATE_ORDER[b.state]);
  return { rows, counts };
}

export function cooldownRemaining(seconds: number | undefined, receivedAt: number, now: number) {
  return Math.max(0, (seconds ?? 0) - Math.floor(Math.max(0, now - receivedAt) / 1000));
}

const AUDIT_ACTIONS = {
  CIRCUIT_OPEN: { kind: 'TRIP', label: '熔断跳闸' },
  CIRCUIT_DEGRADE: { kind: 'TRIP', label: '熔断降权' },
  CIRCUIT_HALF_OPEN: { kind: 'HALF', label: '半开探测' },
  CIRCUIT_RECOVER: { kind: 'RECOVER', label: '恢复闭合' },
  CREATE: { kind: 'POLICY', label: '新建配置' },
  UPDATE: { kind: 'POLICY', label: '更新配置' },
  DELETE: { kind: 'POLICY', label: '删除配置' },
} as const;

export type CircuitEventKind = 'TRIP' | 'HALF' | 'RECOVER' | 'POLICY' | 'OTHER';
type CircuitEventSource = 'SYSTEM' | 'MANUAL' | 'UNKNOWN';

function parseAuditData(raw?: string): Record<string, unknown> {
  if (!raw) return {};
  try {
    const parsed: unknown = JSON.parse(raw);
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      return parsed as Record<string, unknown>;
    }
  } catch {
    // 旧日志可能包含非 JSON 说明，搜索时仍保留原文。
  }
  return {};
}

function auditField(data: Record<string, unknown>, ...keys: string[]): string {
  for (const key of keys) {
    const value = data[key];
    if (typeof value === 'string' && value.trim()) return value.trim();
    if (typeof value === 'number') return String(value);
    if (value && typeof value === 'object' && 'String' in value && typeof value.String === 'string') {
      if (!('Valid' in value) || value.Valid === true) return value.String.trim();
    }
  }
  return '';
}

export const LOCAL_TIME = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
});

export function parseCircuitAuditEvent(log: ChannelAuditLogInfo) {
  const after = parseAuditData(log.after_data);
  const before = parseAuditData(log.before_data);
  const field = (...keys: string[]) => auditField(after, ...keys) || auditField(before, ...keys);
  const action = (log.action ?? '').trim().toUpperCase();
  const meta = AUDIT_ACTIONS[action as keyof typeof AUDIT_ACTIONS];
  const isPolicy = /POLIC(Y|IES)|RULE|ROUT(E|ING)|SCHEDULE|SWITCH|THRESHOLD/.test(action);
  const kind: CircuitEventKind = meta?.kind ?? (isPolicy ? 'POLICY' : 'OTHER');
  const label = meta?.label ?? (isPolicy ? '策略调整' : action || '未知事件');
  const source: CircuitEventSource = log.trigger_source === 1
    ? 'SYSTEM' : log.trigger_source === 2 ? 'MANUAL' : 'UNKNOWN';
  const sourceLabel = source === 'SYSTEM' ? '系统自动'
    : source === 'MANUAL' ? '运营人工' : '未知执行方';
  const channel = field('channel_code', 'ChannelCode') || log.channel_code || '';
  const account = field('account_code', 'AccountCode');
  const method = field('method_code', 'MethodCode');
  const currency = field('currency', 'Currency').toUpperCase();
  const ruleCode = field('rule_code', 'RuleCode', 'policy_code', 'PolicyCode', 'schedule_code', 'ScheduleCode');
  const ruleName = field('rule_name', 'RuleName', 'policy_name', 'PolicyName', 'schedule_name', 'ScheduleName');
  const globalConfig = kind === 'POLICY' && field('window_minutes') !== '';
  const target = account
    ? [account, method].filter(Boolean).join(' · ')
    : ruleName || ruleCode || field('target_label', 'channel_name', 'ChannelName')
      || channel || (globalConfig ? '全局默认熔断阈值' : log.target_id ? `对象 #${log.target_id}` : '全局');
  const previous = auditField(after, 'previous_state');
  const current = auditField(after, 'current_state');
  const transition = current ? [previous, current].filter(Boolean).join(' → ') : '';
  const details = [
    log.reason?.trim() || field('reason'),
    transition,
    after.recover_account_status === true ? '同步恢复 MID 启用' : '',
    ruleCode && ruleCode !== target ? ruleCode : '',
  ].filter(Boolean);
  const detail = [...new Set(details)].join(' · ') || '—';
  const timestamp = Date.parse(log.created_at ?? '');
  return {
    log, kind, label, source, sourceLabel, currency, channel, target, detail, timestamp,
    searchText: [target, channel, currency, method, detail, label, action, sourceLabel, log.after_data, log.before_data]
      .join(' ').toLowerCase(),
  };
}

export type CircuitAuditEvent = ReturnType<typeof parseCircuitAuditEvent>;
export interface CircuitAuditFilters {
  keyword: string;
  currency: string;
  kind: CircuitEventKind | '';
  source: CircuitEventSource | '';
  from: string;
  to: string;
}

export function matchesCircuitAuditEvent(event: CircuitAuditEvent, filters: CircuitAuditFilters) {
  const from = filters.from ? Date.parse(filters.from) : -Infinity;
  const to = filters.to ? Date.parse(filters.to) + 59_999 : Infinity;
  return (!filters.currency || event.currency === filters.currency)
    && (!filters.kind || event.kind === filters.kind)
    && (!filters.source || event.source === filters.source)
    && (!filters.keyword || event.searchText.includes(filters.keyword.trim().toLowerCase()))
    && ((!filters.from && !filters.to) || (event.timestamp >= from && event.timestamp <= to));
}

export function formatCircuitCsv(rows: readonly (readonly string[])[]) {
  const escape = (cell: string) => {
    const safe = /^[\t\r\n]|^\s*[=+\-@＝＋－＠]/u.test(cell) ? "'" + cell : cell;
    return '"' + safe.replace(/"/g, '""') + '"';
  };
  return '\uFEFF' + rows.map((row) => row.map(escape).join(',')).join('\r\n');
}
