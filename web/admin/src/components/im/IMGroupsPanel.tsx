import { useCallback, useEffect, useMemo, useState } from 'react';
import { Edit3, MessageSquarePlus, Plus, RefreshCw, Send, Users } from 'lucide-react';
import {
  adminApi,
  type IMBotInfo,
  type IMGroupInfo,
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
import { IM_COMMON_SCENES, IM_GROUP_TYPE_META, IM_PLATFORM_META } from './constants';

interface GroupFormState {
  group_code: string;
  group_name: string;
  group_type: number;
  im_platform: number;
  bot_id: number;
  external_chat_id: string;
  merchant_id: number;
  channel_code: string;
  locale: string;
  subscribed_scenes: string;
  enable_balance_query: boolean;
  enable_order_query: boolean;
  enable_success_rate: boolean;
  enable_fail_reason: boolean;
  enable_payout_confirm: boolean;
  enable_deposit_cmd: boolean;
  authorized_users: string;
  status: number;
  remark: string;
}

const DEFAULT_GROUP_FORM: GroupFormState = {
  group_code: '',
  group_name: '',
  group_type: 2,
  im_platform: 1,
  bot_id: 0,
  external_chat_id: '',
  merchant_id: 0,
  channel_code: '',
  locale: 'zh-CN',
  subscribed_scenes: '',
  enable_balance_query: false,
  enable_order_query: false,
  enable_success_rate: false,
  enable_fail_reason: false,
  enable_payout_confirm: false,
  enable_deposit_cmd: false,
  authorized_users: '',
  status: 1,
  remark: '',
};

export function IMGroupsPanel({
  bots,
  merchants,
  onChanged,
}: {
  bots: IMBotInfo[];
  merchants: MerchantInfo[];
  onChanged?: () => void;
}) {
  const [groupType, setGroupType] = useState(0);
  const [merchantId, setMerchantId] = useState(0);
  const [statusFilter, setStatusFilter] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const [items, setItems] = useState<IMGroupInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [modalOpen, setModalOpen] = useState(false);
  const [editingCode, setEditingCode] = useState<string | null>(null);
  const [form, setForm] = useState<GroupFormState>(DEFAULT_GROUP_FORM);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  const [sendTarget, setSendTarget] = useState<IMGroupInfo | null>(null);
  const [sendTitle, setSendTitle] = useState('');
  const [sendContent, setSendContent] = useState('');
  const [sendSeverity, setSendSeverity] = useState(1);
  const [sending, setSending] = useState(false);
  const [sendFeedback, setSendFeedback] = useState('');

  const merchantMap = useMemo(() => {
    const m = new Map<number, MerchantInfo>();
    for (const item of merchants) {
      m.set(item.id, item);
    }
    return m;
  }, [merchants]);

  const botMap = useMemo(() => {
    const m = new Map<number, IMBotInfo>();
    for (const b of bots) {
      m.set(b.id, b);
    }
    return m;
  }, [bots]);

  const loadGroups = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listIMGroups({
        page,
        page_size: pageSize,
        group_type: groupType || undefined,
        merchant_id: merchantId || undefined,
        status: statusFilter || undefined,
      });
      setItems(res.items ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载 IM 群配置失败');
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, groupType, merchantId, statusFilter]);

  useEffect(() => {
    void loadGroups();
  }, [loadGroups]);

  const openCreate = () => {
    const defaultBot = bots.find((b) => b.status === 1) ?? bots[0];
    setEditingCode(null);
    setForm({
      ...DEFAULT_GROUP_FORM,
      bot_id: defaultBot?.id ?? 0,
      im_platform: defaultBot?.im_platform ?? 1,
    });
    setFormError('');
    setModalOpen(true);
  };

  const openEdit = (grp: IMGroupInfo) => {
    setEditingCode(grp.group_code);
    setForm({
      group_code: grp.group_code,
      group_name: grp.group_name,
      group_type: grp.group_type,
      im_platform: grp.im_platform,
      bot_id: grp.bot_id,
      external_chat_id: grp.external_chat_id,
      merchant_id: grp.merchant_id,
      channel_code: grp.channel_code,
      locale: grp.locale || 'zh-CN',
      subscribed_scenes: grp.subscribed_scenes,
      enable_balance_query: grp.enable_balance_query,
      enable_order_query: grp.enable_order_query,
      enable_success_rate: grp.enable_success_rate,
      enable_fail_reason: grp.enable_fail_reason,
      enable_payout_confirm: grp.enable_payout_confirm,
      enable_deposit_cmd: grp.enable_deposit_cmd,
      authorized_users: grp.authorized_users,
      status: grp.status,
      remark: grp.remark,
    });
    setFormError('');
    setModalOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!form.group_code.trim() || !form.group_name.trim() || !form.external_chat_id.trim() || !form.bot_id) {
      setFormError('请填写群编码、群名称、关联机器人与外部群 ChatID');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      await adminApi.upsertIMGroup({
        group_code: form.group_code.trim(),
        group_name: form.group_name.trim(),
        group_type: form.group_type,
        im_platform: form.im_platform,
        bot_id: form.bot_id,
        external_chat_id: form.external_chat_id.trim(),
        merchant_id: form.group_type === 2 ? form.merchant_id : 0,
        channel_code: form.group_type === 3 ? form.channel_code.trim() : undefined,
        locale: form.locale.trim() || 'zh-CN',
        subscribed_scenes: form.subscribed_scenes.trim() || undefined,
        enable_balance_query: form.enable_balance_query,
        enable_order_query: form.enable_order_query,
        enable_success_rate: form.enable_success_rate,
        enable_fail_reason: form.enable_fail_reason,
        enable_payout_confirm: form.enable_payout_confirm,
        enable_deposit_cmd: form.enable_deposit_cmd,
        authorized_users: form.authorized_users.trim() || undefined,
        status: form.status,
        remark: form.remark.trim() || undefined,
      });
      setModalOpen(false);
      await loadGroups();
      onChanged?.();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存群配置失败');
    } finally {
      setSaving(false);
    }
  };

  const handleSendDirect = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!sendTarget || !sendContent.trim()) {
      setSendFeedback('请输入消息正文');
      return;
    }
    setSending(true);
    setSendFeedback('');
    try {
      const res = await adminApi.sendIMMessage({
        group_code: sendTarget.group_code,
        scene_code: 'MANUAL_TEST',
        severity: sendSeverity,
        title: sendTitle.trim() || undefined,
        content: sendContent.trim(),
      });
      setSendFeedback(`已提交（单号：${res.msg_no ?? '-'}，状态码：${res.status ?? '-'}）`);
      onChanged?.();
    } catch (err) {
      setSendFeedback(err instanceof Error ? err.message : '发送测试消息失败');
    } finally {
      setSending(false);
    }
  };

  const toggleScene = (code: string) => {
    const existing = form.subscribed_scenes
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    const next = existing.includes(code)
      ? existing.filter((s) => s !== code)
      : [...existing, code];
    setForm((prev) => ({ ...prev, subscribed_scenes: next.join(',') }));
  };

  return (
    <div className="space-y-4">
      <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <Select
            className="w-40"
            value={groupType}
            onChange={(e) => {
              setGroupType(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>群类型：全部</option>
            <option value={1}>内部运营告警群</option>
            <option value={2}>商户专属服务群</option>
            <option value={3}>通道对接群</option>
          </Select>

          <Select
            className="w-52"
            value={merchantId}
            onChange={(e) => {
              setMerchantId(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>绑定商户：全部</option>
            {merchants.map((m) => (
              <option key={m.id} value={m.id}>
                [{m.merchant_no}] {m.merchant_name}
              </option>
            ))}
          </Select>

          <Select
            className="w-32"
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={0}>状态：全部</option>
            <option value={1}>启用</option>
            <option value={2}>停用</option>
          </Select>
        </div>

        <div className="flex items-center gap-2">
          <Button type="button" variant="secondary" size="sm" onClick={() => void loadGroups()} disabled={loading}>
            <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
            刷新
          </Button>
          <Button type="button" size="sm" onClick={openCreate} disabled={bots.length === 0}>
            <Plus className="h-3.5 w-3.5" />
            新增群配置
          </Button>
        </div>
      </Card>

      {bots.length === 0 && (
        <Alert tone="amber">请先在「机器人凭证」页签创建一个 IM 机器人，然后再配置告警群或商户服务群。</Alert>
      )}
      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-500">
                <th className="py-3 px-4 font-medium">群名称 / 编码</th>
                <th className="py-3 px-4 font-medium">类型 / 平台</th>
                <th className="py-3 px-4 font-medium">绑定主体 & ChatID</th>
                <th className="py-3 px-4 font-medium">机器人</th>
                <th className="py-3 px-4 font-medium">指令 & 播报开关</th>
                <th className="py-3 px-4 font-medium">状态</th>
                <th className="py-3 px-4 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading && items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="py-10 text-center text-slate-400">
                    正在加载群配置...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="py-10 text-center text-slate-400">
                    暂无匹配的 IM 群配置。
                  </td>
                </tr>
              ) : (
                items.map((grp) => {
                  const typeMeta = IM_GROUP_TYPE_META[grp.group_type] ?? { label: `类型 ${grp.group_type}`, tone: 'slate' as const };
                  const platMeta = IM_PLATFORM_META[grp.im_platform] ?? { label: `平台 ${grp.im_platform}`, tone: 'slate' as const };
                  const merchant = grp.merchant_id ? merchantMap.get(grp.merchant_id) : undefined;
                  const bot = botMap.get(grp.bot_id);
                  const flags = [
                    grp.enable_balance_query && '查余额',
                    grp.enable_order_query && '查单',
                    grp.enable_payout_confirm && '代付确认',
                    grp.enable_deposit_cmd && '内充指令',
                    grp.enable_success_rate && '成功率',
                    grp.enable_fail_reason && '失败播报',
                  ].filter(Boolean) as string[];
                  return (
                    <tr key={grp.id} className="hover:bg-slate-50/70">
                      <td className="py-3 px-4">
                        <div className="font-medium text-slate-900 flex items-center gap-1.5">
                          <Users className="h-3.5 w-3.5 text-slate-400" />
                          <span>{grp.group_name}</span>
                        </div>
                        <div className="font-mono text-[11px] text-slate-500 mt-0.5">{grp.group_code}</div>
                      </td>
                      <td className="py-3 px-4">
                        <div className="flex flex-wrap gap-1">
                          <Badge tone={typeMeta.tone}>{typeMeta.label}</Badge>
                          <Badge tone={platMeta.tone}>{platMeta.label}</Badge>
                        </div>
                      </td>
                      <td className="py-3 px-4">
                        {grp.group_type === 2 ? (
                          <div className="text-slate-800">
                            {merchant ? `[${merchant.merchant_no}] ${merchant.merchant_name}` : `商户 #${grp.merchant_id}`}
                          </div>
                        ) : grp.group_type === 3 ? (
                          <div className="font-mono text-slate-700">通道: {grp.channel_code || '-'}</div>
                        ) : (
                          <span className="text-slate-500">平台内部运营</span>
                        )}
                        <div className="font-mono text-[11px] text-slate-500 mt-0.5">ChatID: {grp.external_chat_id}</div>
                      </td>
                      <td className="py-3 px-4">
                        {bot ? (
                          <div>
                            <div className="text-slate-800">{bot.bot_name}</div>
                            <div className="font-mono text-[11px] text-slate-400">{bot.bot_code}</div>
                          </div>
                        ) : (
                          <span className="font-mono text-slate-500">Bot #{grp.bot_id}</span>
                        )}
                      </td>
                      <td className="py-3 px-4 max-w-[240px]">
                        {flags.length > 0 ? (
                          <div className="flex flex-wrap gap-1">
                            {flags.map((f) => (
                              <Badge key={f} tone="slate" className="text-[10px] px-1.5 py-0">
                                {f}
                              </Badge>
                            ))}
                          </div>
                        ) : (
                          <span className="text-slate-400">仅推送告警/通知</span>
                        )}
                      </td>
                      <td className="py-3 px-4">
                        <Badge tone={grp.status === 1 ? 'green' : 'slate'} dot>
                          {grp.status === 1 ? '启用' : '停用'}
                        </Badge>
                      </td>
                      <td className="py-3 px-4 text-right whitespace-nowrap">
                        <Button
                          type="button"
                          size="sm"
                          variant="ghost"
                          onClick={() => {
                            setSendTarget(grp);
                            setSendTitle('测试通知');
                            setSendContent('');
                            setSendSeverity(1);
                            setSendFeedback('');
                          }}
                          disabled={grp.status !== 1}
                        >
                          <MessageSquarePlus className="h-3.5 w-3.5" />
                          发消息
                        </Button>
                        <Button type="button" size="sm" variant="ghost" onClick={() => openEdit(grp)}>
                          <Edit3 className="h-3.5 w-3.5" />
                          编辑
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
          total={total}
          page={page}
          pageSize={pageSize}
          loading={loading}
          unit="个群配置"
          onPageChange={setPage}
          onPageSizeChange={(nextSize) => {
            setPageSize(nextSize);
            setPage(1);
          }}
        />
      </Card>

      {/* 新增/编辑群弹窗 */}
      <Modal
        open={modalOpen}
        onClose={() => !saving && setModalOpen(false)}
        title={editingCode ? `编辑群配置 · ${editingCode}` : '新增 IM 群配置'}
        subtitle="支持绑定运营告警群、商户专属服务群（群发通知与自助查单）、或通道对接群"
        size="lg"
        footer={
          <>
            <Button type="button" variant="secondary" disabled={saving} onClick={() => setModalOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="im-group-form" disabled={saving}>
              {saving ? '保存中...' : '保存群配置'}
            </Button>
          </>
        }
      >
        <form id="im-group-form" onSubmit={handleSave} className="space-y-4">
          {formError && <Alert tone="red">{formError}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label required>群分组编码</Label>
              <Input
                value={form.group_code}
                disabled={Boolean(editingCode)}
                placeholder="如 MCH_10001_TG"
                onChange={(e) => setForm((prev) => ({ ...prev, group_code: e.target.value }))}
              />
            </div>
            <div>
              <Label required>群名称</Label>
              <Input
                value={form.group_name}
                placeholder="如 Acme 官方服务群"
                onChange={(e) => setForm((prev) => ({ ...prev, group_name: e.target.value }))}
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label required>群类型</Label>
              <Select
                value={form.group_type}
                onChange={(e) => setForm((prev) => ({ ...prev, group_type: Number(e.target.value) }))}
              >
                <option value={1}>内部运营告警群</option>
                <option value={2}>商户专属服务群</option>
                <option value={3}>通道对接群</option>
              </Select>
            </div>
            <div>
              <Label required>绑定机器人</Label>
              <Select
                value={form.bot_id}
                onChange={(e) => {
                  const id = Number(e.target.value);
                  const chosen = botMap.get(id);
                  setForm((prev) => ({
                    ...prev,
                    bot_id: id,
                    im_platform: chosen ? chosen.im_platform : prev.im_platform,
                  }));
                }}
              >
                <option value={0}>请选择机器人...</option>
                {bots.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.bot_name} ({b.bot_code})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>语言 / 状态</Label>
              <div className="flex gap-2">
                <Select
                  value={form.locale}
                  onChange={(e) => setForm((prev) => ({ ...prev, locale: e.target.value }))}
                >
                  <option value="zh-CN">zh-CN</option>
                  <option value="en-US">en-US</option>
                </Select>
                <Select
                  value={form.status}
                  onChange={(e) => setForm((prev) => ({ ...prev, status: Number(e.target.value) }))}
                >
                  <option value={1}>启用</option>
                  <option value={2}>停用</option>
                </Select>
              </div>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label required>外部群 ChatID / OpenChatID</Label>
              <Input
                value={form.external_chat_id}
                placeholder="Telegram 如 -1001234567890"
                onChange={(e) => setForm((prev) => ({ ...prev, external_chat_id: e.target.value }))}
              />
            </div>

            {form.group_type === 2 ? (
              <div>
                <Label required>绑定商户</Label>
                <Select
                  value={form.merchant_id}
                  onChange={(e) => setForm((prev) => ({ ...prev, merchant_id: Number(e.target.value) }))}
                >
                  <option value={0}>请选择关联商户...</option>
                  {merchants.map((m) => (
                    <option key={m.id} value={m.id}>
                      [{m.merchant_no}] {m.merchant_name} ({m.country_code || '-'})
                    </option>
                  ))}
                </Select>
              </div>
            ) : form.group_type === 3 ? (
              <div>
                <Label>绑定通道编码</Label>
                <Input
                  value={form.channel_code}
                  placeholder="如 PAYBR"
                  onChange={(e) => setForm((prev) => ({ ...prev, channel_code: e.target.value }))}
                />
              </div>
            ) : (
              <div>
                <Label>所属范围</Label>
                <Input value="内部运营团队" disabled />
              </div>
            )}
          </div>

          <div>
            <Label>订阅告警/通知场景（逗号分隔，可点击快捷切换）</Label>
            <Input
              value={form.subscribed_scenes}
              placeholder="ALERT_CREATE_FAIL,ALERT_BALANCE_LOW,PAYOUT_DOUBLE_CONFIRM"
              onChange={(e) => setForm((prev) => ({ ...prev, subscribed_scenes: e.target.value }))}
            />
            <div className="flex flex-wrap gap-1.5 mt-2">
              {IM_COMMON_SCENES.map((sc) => {
                const active = form.subscribed_scenes
                  .split(',')
                  .map((s) => s.trim())
                  .includes(sc.code);
                return (
                  <button
                    key={sc.code}
                    type="button"
                    onClick={() => toggleScene(sc.code)}
                    className={cn(
                      'rounded-md border px-2 py-1 text-[11px] cursor-pointer transition-colors',
                      active
                        ? 'border-slate-900 bg-slate-900 text-white'
                        : 'border-slate-200 bg-slate-50 text-slate-600 hover:bg-slate-100',
                    )}
                  >
                    {sc.label}
                  </button>
                );
              })}
            </div>
          </div>

          <div>
            <Label>群指令与播报权限开关</Label>
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3 text-xs">
              {(
                [
                  ['enable_balance_query', '允许查余额 (/balance)'],
                  ['enable_order_query', '允许查单 (/order)'],
                  ['enable_payout_confirm', '允许群内审批代付确认'],
                  ['enable_deposit_cmd', '允许内充/预支指令'],
                  ['enable_success_rate', '推送成功率播报'],
                  ['enable_fail_reason', '推送失败原因播报'],
                ] as const
              ).map(([field, label]) => (
                <label key={field} className="inline-flex items-center gap-2 cursor-pointer text-slate-700">
                  <input
                    type="checkbox"
                    checked={form[field]}
                    onChange={(e) => setForm((prev) => ({ ...prev, [field]: e.target.checked }))}
                  />
                  <span>{label}</span>
                </label>
              ))}
            </div>
          </div>

          <div>
            <Label>授权操作人白名单（JSON 数组或逗号分隔用户 ID / @username）</Label>
            <Input
              value={form.authorized_users}
              placeholder='["10001", "@ops_lead"]'
              onChange={(e) => setForm((prev) => ({ ...prev, authorized_users: e.target.value }))}
            />
          </div>

          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              value={form.remark}
              onChange={(e) => setForm((prev) => ({ ...prev, remark: e.target.value }))}
            />
          </div>
        </form>
      </Modal>

      {/* 单群快捷发送消息弹窗 */}
      <Modal
        open={Boolean(sendTarget)}
        onClose={() => !sending && setSendTarget(null)}
        title={`向群发送消息 · ${sendTarget?.group_name ?? ''}`}
        subtitle={sendTarget ? `${sendTarget.group_code} · ChatID: ${sendTarget.external_chat_id}` : undefined}
        size="sm"
        footer={
          <>
            <Button type="button" variant="secondary" disabled={sending} onClick={() => setSendTarget(null)}>
              关闭
            </Button>
            <Button type="submit" form="im-send-direct-form" disabled={sending}>
              <Send className="h-3.5 w-3.5" />
              {sending ? '发送中...' : '立即发送'}
            </Button>
          </>
        }
      >
        <form id="im-send-direct-form" onSubmit={handleSendDirect} className="space-y-3">
          {sendFeedback && (
            <Alert tone={sendFeedback.startsWith('已提交') ? 'green' : 'red'}>{sendFeedback}</Alert>
          )}
          <div>
            <Label>消息级别</Label>
            <Select value={sendSeverity} onChange={(e) => setSendSeverity(Number(e.target.value))}>
              <option value={1}>INFO（普通通知）</option>
              <option value={2}>WARN（告警提醒）</option>
              <option value={3}>CRITICAL（严重告警）</option>
            </Select>
          </div>
          <div>
            <Label>标题（可选）</Label>
            <Input value={sendTitle} onChange={(e) => setSendTitle(e.target.value)} />
          </div>
          <div>
            <Label required>消息正文</Label>
            <Textarea
              rows={4}
              value={sendContent}
              placeholder="输入需要发送到该群的消息内容..."
              onChange={(e) => setSendContent(e.target.value)}
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
