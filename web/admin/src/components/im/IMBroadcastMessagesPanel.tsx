import { useCallback, useEffect, useMemo, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Megaphone, RefreshCw, Search, Send } from 'lucide-react';
import {
  adminApi,
  type BroadcastIMMessageResp,
  type IMGroupInfo,
  type IMMessageTaskInfo,
  type MerchantInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Label,
  Modal,
  PaginationBar,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { IM_MSG_STATUS_META, IM_PLATFORM_META, IM_SEVERITY_META } from './constants';

export function IMBroadcastMessagesPanel({
  groups,
  merchants,
  refreshKey,
}: {
  groups: IMGroupInfo[];
  merchants: MerchantInfo[];
  refreshKey: number;
}) {
  // 投递记录筛选与分页
  const [groupIdFilter, setGroupIdFilter] = useState(0);
  const [statusFilter, setStatusFilter] = useState(0);
  const [sceneCodeFilter, setSceneCodeFilter] = useState('');
  const [bizRefNoInput, setBizRefNoInput] = useState('');
  const [debouncedBizRef, setDebouncedBizRef] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [tasks, setTasks] = useState<IMMessageTaskInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  // 商户群发弹窗
  const [broadcastOpen, setBroadcastOpen] = useState(false);
  const [selectedGroupIds, setSelectedGroupIds] = useState<number[]>([]);
  const [title, setTitle] = useState('【平台运营通知】');
  const [content, setContent] = useState('');
  const [remark, setRemark] = useState('');
  const [severity, setSeverity] = useState(1);
  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState('');
  const [lastResult, setLastResult] = useState<BroadcastIMMessageResp | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setDebouncedBizRef(bizRefNoInput.trim());
      setPage(1);
    }, 280);
    return () => window.clearTimeout(t);
  }, [bizRefNoInput]);

  const loadTasks = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listIMMessageTasks({
        page,
        page_size: pageSize,
        group_id: groupIdFilter || undefined,
        status: statusFilter || undefined,
        scene_code: sceneCodeFilter || undefined,
        biz_ref_no: debouncedBizRef || undefined,
      });
      setTasks(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载消息投递记录失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, groupIdFilter, statusFilter, sceneCodeFilter, debouncedBizRef, refreshKey]);

  useEffect(() => {
    void loadTasks();
  }, [loadTasks]);

  const merchantMap = useMemo(() => {
    const m = new Map<number, MerchantInfo>();
    for (const item of merchants) {
      m.set(item.id, item);
    }
    return m;
  }, [merchants]);

  const groupMap = useMemo(() => {
    const m = new Map<number, IMGroupInfo>();
    for (const g of groups) {
      m.set(g.id, g);
    }
    return m;
  }, [groups]);

  // 仅取已启用的商户服务群（group_type=2, status=1），按国家分组便于一键全选
  const enabledMerchantGroups = useMemo(
    () => groups.filter((g) => g.group_type === 2 && g.status === 1),
    [groups],
  );

  const groupsByCountry = useMemo(() => {
    const byCountry = new Map<string, { country: string; items: { grp: IMGroupInfo; merchant?: MerchantInfo }[] }>();
    for (const grp of enabledMerchantGroups) {
      const m = grp.merchant_id ? merchantMap.get(grp.merchant_id) : undefined;
      const country = (m?.country_code || '未标注国家').toUpperCase();
      let bucket = byCountry.get(country);
      if (!bucket) {
        bucket = { country, items: [] };
        byCountry.set(country, bucket);
      }
      bucket.items.push({ grp, merchant: m });
    }
    return Array.from(byCountry.values()).sort((a, b) => a.country.localeCompare(b.country));
  }, [enabledMerchantGroups, merchantMap]);

  const toggleGroupSelection = (gid: number) => {
    setSelectedGroupIds((prev) =>
      prev.includes(gid) ? prev.filter((id) => id !== gid) : [...prev, gid],
    );
  };

  const toggleAllGroups = () => {
    if (selectedGroupIds.length === enabledMerchantGroups.length) {
      setSelectedGroupIds([]);
    } else {
      setSelectedGroupIds(enabledMerchantGroups.map((g) => g.id));
    }
  };

  const toggleCountryGroups = (countryItems: { grp: IMGroupInfo }[]) => {
    const ids = countryItems.map((c) => c.grp.id);
    const allSelected = ids.every((id) => selectedGroupIds.includes(id));
    if (allSelected) {
      setSelectedGroupIds((prev) => prev.filter((id) => !ids.includes(id)));
    } else {
      setSelectedGroupIds((prev) => Array.from(new Set([...prev, ...ids])));
    }
  };

  const handleBroadcast = async (e: React.FormEvent) => {
    e.preventDefault();
    if (selectedGroupIds.length === 0) {
      setSendError('请至少选择一个目标商户群');
      return;
    }
    if (!content.trim()) {
      setSendError('请输入通知正文内容');
      return;
    }
    setSending(true);
    setSendError('');
    try {
      const res = await adminApi.broadcastIMMessage({
        group_ids: selectedGroupIds,
        title: title.trim() || undefined,
        content: content.trim(),
        remark: remark.trim() || undefined,
        severity,
      });
      setLastResult(res);
      setBroadcastOpen(false);
      await loadTasks();
    } catch (err) {
      setSendError(err instanceof Error ? err.message : '群发通知失败');
    } finally {
      setSending(false);
    }
  };

  return (
    <div className="space-y-4">
      {lastResult && (
        <Alert tone={lastResult.failed_count > 0 ? 'amber' : 'green'}>
          <div className="font-medium">
            群发完成：匹配 {lastResult.target_groups} 个商户群 · 成功送达 {lastResult.sent_count} 条 · 同群去重跳过{' '}
            {lastResult.deduplicated_count} 条 · 待重试/失败 {lastResult.failed_count} 条
          </div>
          {lastResult.results.some((r) => r.error) && (
            <ul className="mt-1.5 list-disc list-inside text-xs space-y-0.5">
              {lastResult.results
                .filter((r) => r.error)
                .map((r) => (
                  <li key={`${r.group_id}-${r.msg_no}`}>
                    {r.group_name} ({r.external_chat_id}): {r.error}
                  </li>
                ))}
            </ul>
          )}
        </Alert>
      )}

      <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5 flex-1">
          <Select
            className="w-48"
            value={groupIdFilter}
            onChange={(e) => {
              setGroupIdFilter(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>目标群：全部</option>
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.group_name} ({g.group_code})
              </option>
            ))}
          </Select>

          <Select
            className="w-44"
            value={sceneCodeFilter}
            onChange={(e) => {
              setSceneCodeFilter(e.target.value);
              setPage(1);
            }}
          >
            <option value="">场景：全部</option>
            <option value="MERCHANT_BROADCAST">商户群发通知</option>
            <option value="MANUAL_TEST">单群测试消息</option>
            <option value="ALERT_CREATE_FAIL">拉单失败预警</option>
            <option value="ALERT_CHANNEL_LATENCY">通道延迟预警</option>
            <option value="ALERT_REFUND_TO_DISPUTE">退款转争议提醒</option>
            <option value="ALERT_BALANCE_LOW">余额不足预警</option>
            <option value="PAYOUT_DOUBLE_CONFIRM">代付二次确认</option>
          </Select>

          <Select
            className="w-36"
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>投递状态：全部</option>
            <option value={2}>已发送</option>
            <option value={1}>待发送</option>
            <option value={3}>等待重试</option>
            <option value={4}>发送失败</option>
          </Select>

          <div className="relative w-48">
            <Search className="h-3.5 w-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
            <Input
              className="pl-8"
              placeholder="业务单号/备注..."
              value={bizRefNoInput}
              onChange={(e) => setBizRefNoInput(e.target.value)}
            />
          </div>
        </div>

        <div className="flex items-center gap-2">
          <Button type="button" variant="secondary" size="sm" onClick={() => void loadTasks()} disabled={loading}>
            <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
            刷新
          </Button>
          <Button
            type="button"
            size="sm"
            onClick={() => {
              setSendError('');
              setBroadcastOpen(true);
            }}
          >
            <Megaphone className="h-3.5 w-3.5" />
            商户群发通知
          </Button>
        </div>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-500">
                <th className="py-3 px-4 font-medium">消息单号 / 场景</th>
                <th className="py-3 px-4 font-medium">目标群 / 平台</th>
                <th className="py-3 px-4 font-medium">标题与正文</th>
                <th className="py-3 px-4 font-medium">关联单号</th>
                <th className="py-3 px-4 font-medium">状态 / 重试</th>
                <th className="py-3 px-4 font-medium">时间 (创建 / 送达)</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading && tasks.length === 0 ? (
                <tr>
                  <td colSpan={6} className="py-10 text-center text-slate-400">
                    正在加载消息投递记录...
                  </td>
                </tr>
              ) : tasks.length === 0 ? (
                <tr>
                  <td colSpan={6} className="py-10 text-center text-slate-400">
                    暂无消息投递记录。可点击右上角「商户群发通知」发送。
                  </td>
                </tr>
              ) : (
                tasks.map((t) => {
                  const stMeta = IM_MSG_STATUS_META[t.status] ?? { label: `状态 ${t.status}`, tone: 'slate' as const };
                  const sevMeta = IM_SEVERITY_META[t.severity] ?? { label: 'INFO', tone: 'slate' as const };
                  const platMeta = IM_PLATFORM_META[t.im_platform] ?? { label: `平台 ${t.im_platform}`, tone: 'slate' as const };
                  const grp = groupMap.get(t.group_id);
                  return (
                    <tr key={t.id} className="hover:bg-slate-50/70 align-top">
                      <td className="py-3 px-4">
                        <div className="font-mono font-medium text-slate-900">{t.msg_no}</div>
                        <div className="flex items-center gap-1 mt-1">
                          <Badge tone={sevMeta.tone} className="text-[10px] px-1.5 py-0">
                            {sevMeta.label}
                          </Badge>
                          <span className="font-mono text-[11px] text-slate-500">{t.scene_code || '-'}</span>
                        </div>
                      </td>
                      <td className="py-3 px-4">
                        <div className="text-slate-800 font-medium">{grp?.group_name || `群 #${t.group_id}`}</div>
                        <div className="flex items-center gap-1.5 mt-0.5">
                          <Badge tone={platMeta.tone} className="text-[10px] px-1.5 py-0">
                            {platMeta.label}
                          </Badge>
                          <span className="font-mono text-[11px] text-slate-400">{t.external_chat_id || '-'}</span>
                        </div>
                      </td>
                      <td className="py-3 px-4 max-w-[320px]">
                        {t.title && <div className="font-medium text-slate-900 truncate">{t.title}</div>}
                        <div className="text-slate-600 line-clamp-2 whitespace-pre-wrap mt-0.5">{t.content || '-'}</div>
                        {t.last_error && (
                          <div className="mt-1 rounded bg-rose-50 px-2 py-1 text-[11px] text-rose-700 font-mono break-all">
                            {t.last_error}
                          </div>
                        )}
                      </td>
                      <td className="py-3 px-4 font-mono text-[11px] text-slate-600">{t.biz_ref_no || '-'}</td>
                      <td className="py-3 px-4">
                        <Badge tone={stMeta.tone} dot>
                          {stMeta.label}
                        </Badge>
                        {t.retry_count > 0 && (
                          <div className="text-[11px] text-slate-400 mt-0.5">已重试 {t.retry_count} 次</div>
                        )}
                      </td>
                      <td className="py-3 px-4 text-[11px] text-slate-500 whitespace-nowrap">
                        <div>建: {formatDateTime(t.created_at)}</div>
                        {t.sent_at && <div className="text-emerald-700 mt-0.5">达: {formatDateTime(t.sent_at)}</div>}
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
          unit="条投递记录"
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      </Card>

      {/* 商户群发通知弹窗 */}
      <Modal
        open={broadcastOpen}
        onClose={() => !sending && setBroadcastOpen(false)}
        title="商户 Telegram / IM 群发通知"
        subtitle="支持按国家一键勾选商户专属服务群，共用同一 ChatID 的多个商户会自动去重仅发一条"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" disabled={sending} onClick={() => setBroadcastOpen(false)}>
              取消
            </Button>
            <Button
              type="submit"
              form="im-broadcast-form"
              disabled={sending || enabledMerchantGroups.length === 0}
            >
              <Send className="h-3.5 w-3.5" />
              {sending ? '群发中...' : `发送至 ${selectedGroupIds.length} 个商户群`}
            </Button>
          </>
        }
      >
        <form id="im-broadcast-form" onSubmit={handleBroadcast} className="space-y-4">
          {sendError && <Alert tone="red">{sendError}</Alert>}

          <div>
            <div className="flex items-center justify-between mb-1.5">
              <Label required className="mb-0">
                选择接收通知的商户服务群（当前已启用 {enabledMerchantGroups.length} 个）
              </Label>
              <button
                type="button"
                onClick={toggleAllGroups}
                className="text-xs font-medium text-indigo-600 hover:text-indigo-800 cursor-pointer"
              >
                {selectedGroupIds.length === enabledMerchantGroups.length && enabledMerchantGroups.length > 0
                  ? '取消全选'
                  : '全选全部商户群'}
              </button>
            </div>

            {enabledMerchantGroups.length === 0 ? (
              <Alert tone="amber">
                暂无已启用的「商户专属服务群（group_type=2）」。请先在「告警与商户服务群」页签为商户绑定服务群。
              </Alert>
            ) : (
              <div className="max-h-56 overflow-y-auto rounded-xl border border-slate-200 bg-slate-50/70 p-3 space-y-3">
                {groupsByCountry.map((bucket) => {
                  const countryAllSelected = bucket.items.every((c) => selectedGroupIds.includes(c.grp.id));
                  return (
                    <div key={bucket.country} className="space-y-1.5">
                      <label className="inline-flex items-center gap-2 text-xs font-semibold text-slate-800 cursor-pointer">
                        <input
                          type="checkbox"
                          checked={countryAllSelected}
                          onChange={() => toggleCountryGroups(bucket.items)}
                        />
                        <span>{bucket.country}</span>
                        <Badge tone="slate" className="text-[10px] px-1.5 py-0">
                          {bucket.items.length} 个群
                        </Badge>
                      </label>
                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-1.5 pl-5">
                        {bucket.items.map(({ grp, merchant }) => (
                          <label
                            key={grp.id}
                            className="flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs cursor-pointer hover:border-slate-300"
                          >
                            <input
                              type="checkbox"
                              checked={selectedGroupIds.includes(grp.id)}
                              onChange={() => toggleGroupSelection(grp.id)}
                            />
                            <span className="truncate text-slate-800">
                              {merchant ? `${merchant.merchant_no}-${merchant.merchant_name}` : grp.group_name}
                            </span>
                          </label>
                        ))}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div className="sm:col-span-2">
              <Label>通知标题（可选）</Label>
              <Input
                value={title}
                placeholder="如 【重要通知】巴西 PIX 通道例行维护"
                onChange={(e) => setTitle(e.target.value)}
              />
            </div>
            <div>
              <Label>消息级别</Label>
              <Select value={severity} onChange={(e) => setSeverity(Number(e.target.value))}>
                <option value={1}>INFO（普通通知）</option>
                <option value={2}>WARN（重要提醒）</option>
                <option value={3}>CRITICAL（紧急通知）</option>
              </Select>
            </div>
          </div>

          <div>
            <Label required>通知正文内容</Label>
            <Textarea
              rows={4}
              value={content}
              placeholder="输入面向商户群发的公告内容（如通道维护窗口、费率或风控调整提醒等）..."
              onChange={(e) => setContent(e.target.value)}
            />
          </div>

          <div>
            <Label>运营备注（将记入投递审计索引，不发给商户）</Label>
            <Input
              value={remark}
              placeholder="如 20261208-PIX-MAINT"
              onChange={(e) => setRemark(e.target.value)}
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
