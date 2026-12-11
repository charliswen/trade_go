import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Activity, Copy, Eye, FileClock, RefreshCw, Search } from 'lucide-react';
import {
  adminApi,
  type ChannelAccountInfo,
  type ChannelAuditLogInfo,
  type ChannelInfo,
  type ChannelTradeLogInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Drawer,
  Input,
  Label,
  PaginationBar,
  Select,
} from '@/components/ui';
import {
  AUDIT_TARGET_TYPE_META,
  AUDIT_TRIGGER_SOURCE_META,
  TRADE_TRIGGER_TYPE_META,
  VERIFY_STATUS_META,
  prettyJson,
} from '@/components/channels/opsConstants';
import { cn } from '@/lib/cn';

type LogSubTab = 'trade' | 'audit';

export function ChannelLogsAuditPanel({
  channels,
  accounts,
}: {
  channels: ChannelInfo[];
  accounts: ChannelAccountInfo[];
}) {
  const [subTab, setSubTab] = useState<LogSubTab>('trade');

  // ── 通道报文日志 ─────────────────────────────────────────────────────────
  const [tradeLogs, setTradeLogs] = useState<ChannelTradeLogInfo[]>([]);
  const [tradeTotal, setTradeTotal] = useState(0);
  const [tradePage, setTradePage] = useState(1);
  const [tradePageSize, setTradePageSize] = useState(20);
  const [tradeLoading, setTradeLoading] = useState(false);
  const [tradeError, setTradeError] = useState('');

  const [tradeFilters, setTradeFilters] = useState({
    biz_type: 1,
    channel_code: '',
    account_code: '',
    action: '',
    order_no: '',
    channel_order_no: '',
    trace_id: '',
    only_timeout: false,
  });
  const [selectedTradeLog, setSelectedTradeLog] = useState<ChannelTradeLogInfo | null>(null);
  const [copiedLabel, setCopiedLabel] = useState('');

  // ── 变更审计日志 ─────────────────────────────────────────────────────────
  const [auditLogs, setAuditLogs] = useState<ChannelAuditLogInfo[]>([]);
  const [auditTotal, setAuditTotal] = useState(0);
  const [auditPage, setAuditPage] = useState(1);
  const [auditPageSize, setAuditPageSize] = useState(20);
  const [auditLoading, setAuditLoading] = useState(false);
  const [auditError, setAuditError] = useState('');

  const [auditFilters, setAuditFilters] = useState({
    target_type: '',
    channel_code: '',
    action: '',
    trigger_source: '',
  });
  const [selectedAuditLog, setSelectedAuditLog] = useState<ChannelAuditLogInfo | null>(null);

  const loadTradeLogs = useCallback(async () => {
    setTradeLoading(true);
    setTradeError('');
    try {
      const res = await adminApi.listChannelTradeLogs({
        biz_type: tradeFilters.biz_type,
        channel_code: tradeFilters.channel_code || undefined,
        account_code: tradeFilters.account_code || undefined,
        action: tradeFilters.action || undefined,
        order_no: tradeFilters.order_no.trim() || undefined,
        channel_order_no: tradeFilters.channel_order_no.trim() || undefined,
        trace_id: tradeFilters.trace_id.trim() || undefined,
        only_timeout: tradeFilters.only_timeout || undefined,
        page: tradePage,
        page_size: tradePageSize,
      });
      setTradeLogs(res.items ?? []);
      setTradeTotal(res.total ?? 0);
    } catch (err) {
      setTradeError(err instanceof Error ? err.message : '加载通道交互报文日志失败');
    } finally {
      setTradeLoading(false);
    }
  }, [tradeFilters, tradePage, tradePageSize]);

  const loadAuditLogs = useCallback(async () => {
    setAuditLoading(true);
    setAuditError('');
    try {
      const res = await adminApi.listChannelAuditLogs({
        target_type: auditFilters.target_type ? Number(auditFilters.target_type) : undefined,
        channel_code: auditFilters.channel_code || undefined,
        action: auditFilters.action || undefined,
        trigger_source: auditFilters.trigger_source ? Number(auditFilters.trigger_source) : undefined,
        page: auditPage,
        page_size: auditPageSize,
      });
      setAuditLogs(res.items ?? []);
      setAuditTotal(res.total ?? 0);
    } catch (err) {
      setAuditError(err instanceof Error ? err.message : '加载通道变更审计日志失败');
    } finally {
      setAuditLoading(false);
    }
  }, [auditFilters, auditPage, auditPageSize]);

  useEffect(() => {
    void loadTradeLogs();
  }, [loadTradeLogs]);

  useEffect(() => {
    void loadAuditLogs();
  }, [loadAuditLogs]);

  const handleCopy = (label: string, text?: string) => {
    if (!text) return;
    void navigator.clipboard?.writeText(text).then(() => {
      setCopiedLabel(label);
      setTimeout(() => setCopiedLabel(''), 1500);
    });
  };

  return (
    <div className="space-y-4">
      <div className="inline-flex rounded-xl border border-slate-200 bg-white p-1 gap-1 shadow-2xs">
        <button
          type="button"
          onClick={() => setSubTab('trade')}
          className={cn(
            'inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-medium cursor-pointer transition-colors',
            subTab === 'trade' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100',
          )}
        >
          <Activity className="h-3.5 w-3.5" />
          通道报文与 T1~T4 耗时日志
        </button>
        <button
          type="button"
          onClick={() => setSubTab('audit')}
          className={cn(
            'inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-medium cursor-pointer transition-colors',
            subTab === 'audit' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100',
          )}
        >
          <FileClock className="h-3.5 w-3.5" />
          治理变更审计日志
        </button>
      </div>

      {subTab === 'trade' ? (
        <>
          {tradeError && <Alert tone="red">{tradeError}</Alert>}

          <Card className="p-4 space-y-3">
            <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
              <div>
                <Label>日志域</Label>
                <Select
                  value={tradeFilters.biz_type}
                  onChange={(e) => {
                    setTradeFilters((prev) => ({ ...prev, biz_type: Number(e.target.value) }));
                    setTradePage(1);
                  }}
                >
                  <option value={1}>代收交互日志 (t_channel_payin_log)</option>
                  <option value={2}>代付交互日志 (t_channel_payout_log)</option>
                </Select>
              </div>
              <div>
                <Label>上游通道</Label>
                <Select
                  value={tradeFilters.channel_code}
                  onChange={(e) => {
                    setTradeFilters((prev) => ({ ...prev, channel_code: e.target.value, account_code: '' }));
                    setTradePage(1);
                  }}
                >
                  <option value="">全部通道</option>
                  {channels.map((c) => (
                    <option key={c.channel_code} value={c.channel_code}>
                      {c.channel_name} ({c.channel_code})
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label>MID 账户</Label>
                <Select
                  value={tradeFilters.account_code}
                  onChange={(e) => {
                    setTradeFilters((prev) => ({ ...prev, account_code: e.target.value }));
                    setTradePage(1);
                  }}
                >
                  <option value="">全部 MID</option>
                  {accounts
                    .filter((a) => !tradeFilters.channel_code || a.channel_code === tradeFilters.channel_code)
                    .map((a) => (
                      <option key={a.account_code} value={a.account_code}>
                        {a.account_code}
                      </option>
                    ))}
                </Select>
              </div>
              <div>
                <Label>交互动作</Label>
                <Select
                  value={tradeFilters.action}
                  onChange={(e) => {
                    setTradeFilters((prev) => ({ ...prev, action: e.target.value }));
                    setTradePage(1);
                  }}
                >
                  <option value="">全部动作</option>
                  <option value="CREATE">CREATE (下单/代付)</option>
                  <option value="QUERY">QUERY (查单)</option>
                  <option value="WEBHOOK">WEBHOOK (异步回调)</option>
                  <option value="REFUND">REFUND (退款)</option>
                  <option value="BALANCE_QUERY">BALANCE_QUERY (余额查询)</option>
                </Select>
              </div>
              <div>
                <Label>平台订单号</Label>
                <Input
                  value={tradeFilters.order_no}
                  onChange={(e) => {
                    setTradeFilters((prev) => ({ ...prev, order_no: e.target.value }));
                    setTradePage(1);
                  }}
                  placeholder="PI / PO / RF 单号"
                />
              </div>
              <div>
                <Label>上游通道单号</Label>
                <Input
                  value={tradeFilters.channel_order_no}
                  onChange={(e) => {
                    setTradeFilters((prev) => ({ ...prev, channel_order_no: e.target.value }));
                    setTradePage(1);
                  }}
                  placeholder="channel_order_no"
                />
              </div>
              <div>
                <Label>全链路 TraceID</Label>
                <Input
                  value={tradeFilters.trace_id}
                  onChange={(e) => {
                    setTradeFilters((prev) => ({ ...prev, trace_id: e.target.value }));
                    setTradePage(1);
                  }}
                  placeholder="trace_id"
                />
              </div>
              <div className="flex items-end justify-between gap-2">
                <label className="inline-flex items-center gap-2 h-10 px-3 rounded-lg border border-slate-200 bg-slate-50 text-xs font-medium text-slate-700 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={tradeFilters.only_timeout}
                    onChange={(e) => {
                      setTradeFilters((prev) => ({ ...prev, only_timeout: e.target.checked }));
                      setTradePage(1);
                    }}
                    className="rounded border-slate-300"
                  />
                  仅看超时
                </label>
                <Button type="button" variant="secondary" size="sm" onClick={() => void loadTradeLogs()} disabled={tradeLoading}>
                  <Search className="h-3.5 w-3.5" />
                  {tradeLoading ? '查询中...' : '查询'}
                </Button>
              </div>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                    <th className="py-3 px-4 font-medium">订单号 / TraceID</th>
                    <th className="py-3 px-4 font-medium">通道 / MID</th>
                    <th className="py-3 px-4 font-medium">动作 / 触发来源</th>
                    <th className="py-3 px-4 font-medium">HTTP / 回调校验</th>
                    <th className="py-3 px-4 font-medium">分段耗时 (pre / up / post / total)</th>
                    <th className="py-3 px-4 font-medium">错误码</th>
                    <th className="py-3 px-4 font-medium">记录时间</th>
                    <th className="py-3 px-4 font-medium text-right">报文详情</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {tradeLogs.length === 0 ? (
                    <tr>
                      <td colSpan={8} className="py-10 text-center text-slate-400">
                        {tradeLoading ? '正在加载交互报文日志...' : '暂无符合条件的交互报文记录'}
                      </td>
                    </tr>
                  ) : (
                    tradeLogs.map((row) => {
                      const trigMeta = TRADE_TRIGGER_TYPE_META[row.trigger_type ?? 1] ?? {
                        label: `来源 ${row.trigger_type}`,
                        tone: 'slate' as const,
                      };
                      const verifyMeta = VERIFY_STATUS_META[row.verify_status ?? 0] ?? {
                        label: `校验 ${row.verify_status}`,
                        tone: 'slate' as const,
                      };
                      return (
                        <tr key={row.id} className="hover:bg-slate-50/70 transition-colors">
                          <td className="py-3 px-4">
                            <div className="font-mono font-medium text-slate-900">{row.order_no || '-'}</div>
                            <div className="text-[11px] font-mono text-slate-400 truncate max-w-[180px]" title={row.trace_id}>
                              {row.trace_id || row.channel_order_no || '-'}
                            </div>
                          </td>
                          <td className="py-3 px-4">
                            <div className="font-medium text-slate-800">{row.channel_code}</div>
                            <div className="text-[11px] font-mono text-slate-500">{row.account_code || '-'}</div>
                          </td>
                          <td className="py-3 px-4 space-y-1">
                            <div className="font-mono font-semibold text-slate-800">{row.action}</div>
                            <div>
                              <Badge tone={trigMeta.tone}>{trigMeta.label}</Badge>
                            </div>
                          </td>
                          <td className="py-3 px-4 space-y-1">
                            <div>
                              <Badge tone={(row.http_status ?? 0) >= 200 && (row.http_status ?? 0) < 300 ? 'green' : 'amber'}>
                                HTTP {row.http_status || 0}
                              </Badge>
                            </div>
                            {(row.verify_status ?? 0) > 0 && (
                              <div>
                                <Badge tone={verifyMeta.tone}>{verifyMeta.label}</Badge>
                              </div>
                            )}
                          </td>
                          <td className="py-3 px-4 font-mono tabular-nums">
                            <div className="flex items-center gap-1.5">
                              <span className={row.is_timeout ? 'text-rose-600 font-semibold' : 'text-slate-900'}>
                                {row.total_ms ?? 0} ms
                              </span>
                              {row.is_timeout && <Badge tone="red">超时</Badge>}
                            </div>
                            <div className="text-[11px] text-slate-400">
                              {row.pre_ms ?? 0} / {row.upstream_ms ?? 0} / {row.post_ms ?? 0} ms
                            </div>
                          </td>
                          <td className="py-3 px-4 font-mono">
                            {row.std_code || row.raw_code ? (
                              <div>
                                <div className="text-slate-900">{row.std_code || '-'}</div>
                                <div className="text-[11px] text-slate-400">{row.raw_code}</div>
                              </div>
                            ) : (
                              <span className="text-slate-400">-</span>
                            )}
                          </td>
                          <td className="py-3 px-4 text-slate-500">
                            {row.created_at ? formatDateTime(row.created_at) : '-'}
                          </td>
                          <td className="py-3 px-4 text-right">
                            <Button type="button" variant="secondary" size="sm" onClick={() => setSelectedTradeLog(row)}>
                              <Eye className="h-3 w-3" />
                              查看报文
                            </Button>
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
            <PaginationBar
              total={tradeTotal}
              page={tradePage}
              pageSize={tradePageSize}
              loading={tradeLoading}
              unit="条报文日志"
              onPageChange={setTradePage}
              onPageSizeChange={(next) => {
                setTradePageSize(next);
                setTradePage(1);
              }}
            />
          </Card>

          <Drawer
            open={Boolean(selectedTradeLog)}
            onClose={() => setSelectedTradeLog(null)}
            title={`通道交互报文 · ${selectedTradeLog?.order_no || selectedTradeLog?.channel_code || ''}`}
            subtitle={`TraceID: ${selectedTradeLog?.trace_id || '-'} · 动作: ${selectedTradeLog?.action || '-'}`}
            size="lg"
          >
            {selectedTradeLog && (
              <div className="space-y-4 text-xs">
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                  <div className="rounded-lg border border-slate-200 bg-slate-50 p-3">
                    <div className="text-slate-500">前置耗时 (T2-T1)</div>
                    <div className="font-mono font-semibold text-slate-900 mt-0.5">{selectedTradeLog.pre_ms ?? 0} ms</div>
                  </div>
                  <div className="rounded-lg border border-slate-200 bg-slate-50 p-3">
                    <div className="text-slate-500">上游耗时 (T3-T2)</div>
                    <div className="font-mono font-semibold text-slate-900 mt-0.5">
                      {selectedTradeLog.upstream_ms ?? 0} ms
                    </div>
                  </div>
                  <div className="rounded-lg border border-slate-200 bg-slate-50 p-3">
                    <div className="text-slate-500">后置耗时 (T4-T3)</div>
                    <div className="font-mono font-semibold text-slate-900 mt-0.5">{selectedTradeLog.post_ms ?? 0} ms</div>
                  </div>
                  <div className="rounded-lg border border-slate-200 bg-slate-50 p-3">
                    <div className="text-slate-500">总耗时 (T4-T1)</div>
                    <div className="font-mono font-semibold text-slate-900 mt-0.5">
                      {selectedTradeLog.total_ms ?? 0} ms
                    </div>
                  </div>
                </div>

                {selectedTradeLog.error_msg && (
                  <Alert tone="red">异常摘要：{selectedTradeLog.error_msg}</Alert>
                )}

                <div>
                  <div className="flex items-center justify-between mb-1.5">
                    <Label className="mb-0">脱敏请求头 (req_headers)</Label>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => handleCopy('headers', selectedTradeLog.req_headers)}
                    >
                      <Copy className="h-3 w-3" />
                      {copiedLabel === 'headers' ? '已复制' : '复制'}
                    </Button>
                  </div>
                  <pre className="rounded-xl border border-slate-200 bg-slate-950 text-slate-100 p-3 overflow-x-auto font-mono text-[11px] leading-relaxed max-h-48">
                    {prettyJson(selectedTradeLog.req_headers)}
                  </pre>
                </div>

                <div>
                  <div className="flex items-center justify-between mb-1.5">
                    <Label className="mb-0">脱敏请求 / 回调入站报文 (req_payload)</Label>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => handleCopy('req', selectedTradeLog.req_payload)}
                    >
                      <Copy className="h-3 w-3" />
                      {copiedLabel === 'req' ? '已复制' : '复制'}
                    </Button>
                  </div>
                  <pre className="rounded-xl border border-slate-200 bg-slate-950 text-slate-100 p-3 overflow-x-auto font-mono text-[11px] leading-relaxed max-h-64">
                    {prettyJson(selectedTradeLog.req_payload)}
                  </pre>
                </div>

                <div>
                  <div className="flex items-center justify-between mb-1.5">
                    <Label className="mb-0">脱敏响应报文 (resp_payload)</Label>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => handleCopy('resp', selectedTradeLog.resp_payload)}
                    >
                      <Copy className="h-3 w-3" />
                      {copiedLabel === 'resp' ? '已复制' : '复制'}
                    </Button>
                  </div>
                  <pre className="rounded-xl border border-slate-200 bg-slate-950 text-slate-100 p-3 overflow-x-auto font-mono text-[11px] leading-relaxed max-h-64">
                    {prettyJson(selectedTradeLog.resp_payload)}
                  </pre>
                </div>
              </div>
            )}
          </Drawer>
        </>
      ) : (
        <>
          {auditError && <Alert tone="red">{auditError}</Alert>}

          <Card className="p-4">
            <div className="flex flex-wrap items-end justify-between gap-3">
              <div className="flex flex-wrap items-end gap-3">
                <div className="w-44">
                  <Label>对象类型</Label>
                  <Select
                    value={auditFilters.target_type}
                    onChange={(e) => {
                      setAuditFilters((prev) => ({ ...prev, target_type: e.target.value }));
                      setAuditPage(1);
                    }}
                  >
                    <option value="">全部对象</option>
                    {Object.entries(AUDIT_TARGET_TYPE_META).map(([k, v]) => (
                      <option key={k} value={k}>
                        {v.label}
                      </option>
                    ))}
                  </Select>
                </div>
                <div className="w-48">
                  <Label>通道</Label>
                  <Select
                    value={auditFilters.channel_code}
                    onChange={(e) => {
                      setAuditFilters((prev) => ({ ...prev, channel_code: e.target.value }));
                      setAuditPage(1);
                    }}
                  >
                    <option value="">全部通道</option>
                    {channels.map((c) => (
                      <option key={c.channel_code} value={c.channel_code}>
                        {c.channel_name} ({c.channel_code})
                      </option>
                    ))}
                  </Select>
                </div>
                <div className="w-40">
                  <Label>操作动作</Label>
                  <Select
                    value={auditFilters.action}
                    onChange={(e) => {
                      setAuditFilters((prev) => ({ ...prev, action: e.target.value }));
                      setAuditPage(1);
                    }}
                  >
                    <option value="">全部动作</option>
                    <option value="CREATE">CREATE</option>
                    <option value="UPDATE">UPDATE</option>
                    <option value="DELETE">DELETE</option>
                    <option value="CIRCUIT_OPEN">CIRCUIT_OPEN</option>
                    <option value="CIRCUIT_RECOVER">CIRCUIT_RECOVER</option>
                    <option value="BALANCE_REFRESH">BALANCE_REFRESH</option>
                  </Select>
                </div>
                <div className="w-36">
                  <Label>触发来源</Label>
                  <Select
                    value={auditFilters.trigger_source}
                    onChange={(e) => {
                      setAuditFilters((prev) => ({ ...prev, trigger_source: e.target.value }));
                      setAuditPage(1);
                    }}
                  >
                    <option value="">全部来源</option>
                    {Object.entries(AUDIT_TRIGGER_SOURCE_META).map(([k, v]) => (
                      <option key={k} value={k}>
                        {v.label}
                      </option>
                    ))}
                  </Select>
                </div>
              </div>

              <Button type="button" variant="secondary" size="sm" onClick={() => void loadAuditLogs()} disabled={auditLoading}>
                <RefreshCw className={`h-3.5 w-3.5${auditLoading ? ' animate-spin' : ''}`} />
                刷新
              </Button>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                    <th className="py-3 px-4 font-medium">时间</th>
                    <th className="py-3 px-4 font-medium">对象类型 / ID</th>
                    <th className="py-3 px-4 font-medium">通道编码</th>
                    <th className="py-3 px-4 font-medium">动作</th>
                    <th className="py-3 px-4 font-medium">触发来源 / 操作人</th>
                    <th className="py-3 px-4 font-medium">变更原因</th>
                    <th className="py-3 px-4 font-medium text-right">快照对比</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {auditLogs.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-10 text-center text-slate-400">
                        {auditLoading ? '正在加载治理变更审计日志...' : '暂无审计日志记录'}
                      </td>
                    </tr>
                  ) : (
                    auditLogs.map((row) => {
                      const tgtMeta = AUDIT_TARGET_TYPE_META[row.target_type ?? 0] ?? {
                        label: `类型 ${row.target_type}`,
                        tone: 'slate' as const,
                      };
                      const srcMeta = AUDIT_TRIGGER_SOURCE_META[row.trigger_source ?? 2] ?? {
                        label: `来源 ${row.trigger_source}`,
                        tone: 'slate' as const,
                      };
                      return (
                        <tr key={row.id} className="hover:bg-slate-50/70 transition-colors">
                          <td className="py-3 px-4 text-slate-500">
                            {row.created_at ? formatDateTime(row.created_at) : '-'}
                          </td>
                          <td className="py-3 px-4">
                            <div className="flex items-center gap-1.5">
                              <Badge tone={tgtMeta.tone}>{tgtMeta.label}</Badge>
                              <span className="font-mono text-slate-500">#{row.target_id ?? 0}</span>
                            </div>
                          </td>
                          <td className="py-3 px-4 font-mono text-slate-800">{row.channel_code || '-'}</td>
                          <td className="py-3 px-4">
                            <Badge tone={row.action === 'DELETE' || row.action === 'CIRCUIT_OPEN' ? 'red' : 'indigo'}>
                              {row.action}
                            </Badge>
                          </td>
                          <td className="py-3 px-4">
                            <div className="flex items-center gap-1.5">
                              <Badge tone={srcMeta.tone}>{srcMeta.label}</Badge>
                              <span className="font-mono text-slate-600">
                                {(row.operator_id ?? 0) > 0 ? `#${row.operator_id}` : '系统'}
                              </span>
                            </div>
                          </td>
                          <td className="py-3 px-4 text-slate-600 max-w-[240px] truncate" title={row.reason}>
                            {row.reason || '-'}
                          </td>
                          <td className="py-3 px-4 text-right">
                            <Button type="button" variant="secondary" size="sm" onClick={() => setSelectedAuditLog(row)}>
                              <Eye className="h-3 w-3" />
                              快照对比
                            </Button>
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
            <PaginationBar
              total={auditTotal}
              page={auditPage}
              pageSize={auditPageSize}
              loading={auditLoading}
              unit="条审计日志"
              onPageChange={setAuditPage}
              onPageSizeChange={(next) => {
                setAuditPageSize(next);
                setAuditPage(1);
              }}
            />
          </Card>

          <Drawer
            open={Boolean(selectedAuditLog)}
            onClose={() => setSelectedAuditLog(null)}
            title={`变更前后快照对比 · ${selectedAuditLog?.action ?? ''} (${selectedAuditLog?.channel_code ?? ''})`}
            subtitle={`日志 #${selectedAuditLog?.id ?? ''} · ${selectedAuditLog?.created_at ? formatDateTime(selectedAuditLog.created_at) : ''}`}
            size="xl"
          >
            {selectedAuditLog && (
              <div className="space-y-4 text-xs">
                {selectedAuditLog.reason && (
                  <Alert tone="indigo">操作原因：{selectedAuditLog.reason}</Alert>
                )}
                <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
                  <div>
                    <Label>变更前快照 (before_data)</Label>
                    <pre className="rounded-xl border border-slate-200 bg-slate-950 text-slate-100 p-3 overflow-x-auto font-mono text-[11px] leading-relaxed max-h-[65vh]">
                      {prettyJson(selectedAuditLog.before_data)}
                    </pre>
                  </div>
                  <div>
                    <Label>变更后快照 (after_data)</Label>
                    <pre className="rounded-xl border border-slate-200 bg-slate-950 text-slate-100 p-3 overflow-x-auto font-mono text-[11px] leading-relaxed max-h-[65vh]">
                      {prettyJson(selectedAuditLog.after_data)}
                    </pre>
                  </div>
                </div>
              </div>
            )}
          </Drawer>
        </>
      )}
    </div>
  );
}
