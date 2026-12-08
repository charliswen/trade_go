import { useCallback, useEffect, useState } from 'react';
import { Bot, Edit3, Plus, RefreshCw, ShieldCheck } from 'lucide-react';
import { adminApi, type IMBotInfo } from '@/lib/api';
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
  useClientPagination,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { IM_PLATFORM_META } from './constants';

interface BotFormState {
  bot_code: string;
  bot_name: string;
  im_platform: number;
  bot_username: string;
  webhook_url: string;
  secret_plain: string;
  proxy_url: string;
  status: number;
  remark: string;
}

const EMPTY_FORM: BotFormState = {
  bot_code: '',
  bot_name: '',
  im_platform: 1,
  bot_username: '',
  webhook_url: '',
  secret_plain: '',
  proxy_url: '',
  status: 1,
  remark: '',
};

export function IMBotsPanel({ onChanged }: { onChanged?: () => void }) {
  const [platformFilter, setPlatformFilter] = useState(0);
  const [statusFilter, setStatusFilter] = useState(0);
  const [items, setItems] = useState<IMBotInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [modalOpen, setModalOpen] = useState(false);
  const [editingCode, setEditingCode] = useState<string | null>(null);
  const [form, setForm] = useState<BotFormState>(EMPTY_FORM);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  const pagination = useClientPagination(items, 10);

  const loadBots = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listIMBots({
        im_platform: platformFilter || undefined,
        status: statusFilter || undefined,
      });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载 IM 机器人失败');
    } finally {
      setLoading(false);
    }
  }, [platformFilter, statusFilter]);

  useEffect(() => {
    void loadBots();
  }, [loadBots]);

  const openCreate = () => {
    setEditingCode(null);
    setForm(EMPTY_FORM);
    setFormError('');
    setModalOpen(true);
  };

  const openEdit = (bot: IMBotInfo) => {
    setEditingCode(bot.bot_code);
    setForm({
      bot_code: bot.bot_code,
      bot_name: bot.bot_name,
      im_platform: bot.im_platform,
      bot_username: bot.bot_username,
      webhook_url: bot.webhook_url,
      secret_plain: '',
      proxy_url: bot.proxy_url,
      status: bot.status,
      remark: bot.remark,
    });
    setFormError('');
    setModalOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!form.bot_code.trim() || !form.bot_name.trim()) {
      setFormError('请填写机器人编码与名称');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      await adminApi.upsertIMBot({
        bot_code: form.bot_code.trim(),
        bot_name: form.bot_name.trim(),
        im_platform: form.im_platform,
        bot_username: form.bot_username.trim() || undefined,
        webhook_url: form.webhook_url.trim() || undefined,
        secret_plain: form.secret_plain.trim() || undefined,
        proxy_url: form.proxy_url.trim() || undefined,
        status: form.status,
        remark: form.remark.trim() || undefined,
      });
      setModalOpen(false);
      await loadBots();
      onChanged?.();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存机器人配置失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-4">
      <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <Select
            className="w-40"
            value={platformFilter}
            onChange={(e) => {
              setPlatformFilter(Number(e.target.value));
              pagination.resetPage();
            }}
          >
            <option value={0}>平台：全部</option>
            <option value={1}>Telegram</option>
            <option value={2}>飞书 / Lark</option>
            <option value={3}>Slack</option>
            <option value={4}>自定义 Webhook</option>
          </Select>

          <Select
            className="w-32"
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(Number(e.target.value));
              pagination.resetPage();
            }}
          >
            <option value={0}>状态：全部</option>
            <option value={1}>启用</option>
            <option value={2}>停用</option>
          </Select>
        </div>

        <div className="flex items-center gap-2">
          <Button type="button" variant="secondary" size="sm" onClick={() => void loadBots()} disabled={loading}>
            <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
            刷新
          </Button>
          <Button type="button" size="sm" onClick={openCreate}>
            <Plus className="h-3.5 w-3.5" />
            新增机器人
          </Button>
        </div>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-500">
                <th className="py-3 px-4 font-medium">机器人编码 / 名称</th>
                <th className="py-3 px-4 font-medium">IM 平台</th>
                <th className="py-3 px-4 font-medium">推送方式</th>
                <th className="py-3 px-4 font-medium">Bot Token / 密钥</th>
                <th className="py-3 px-4 font-medium">出口代理</th>
                <th className="py-3 px-4 font-medium">状态</th>
                <th className="py-3 px-4 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading && items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="py-10 text-center text-slate-400">
                    正在加载机器人配置...
                  </td>
                </tr>
              ) : pagination.pageItems.length === 0 ? (
                <tr>
                  <td colSpan={7} className="py-10 text-center text-slate-400">
                    暂无机器人配置，请点击「新增机器人」创建 Telegram / 飞书 / Slack Bot。
                  </td>
                </tr>
              ) : (
                pagination.pageItems.map((bot) => {
                  const platMeta = IM_PLATFORM_META[bot.im_platform] ?? { label: `平台 ${bot.im_platform}`, tone: 'slate' as const };
                  return (
                    <tr key={bot.id} className="hover:bg-slate-50/70">
                      <td className="py-3 px-4">
                        <div className="font-medium text-slate-900 flex items-center gap-1.5">
                          <Bot className="h-3.5 w-3.5 text-slate-400" />
                          <span>{bot.bot_name}</span>
                        </div>
                        <div className="font-mono text-[11px] text-slate-500 mt-0.5">
                          {bot.bot_code}
                          {bot.bot_username ? ` · @${bot.bot_username.replace(/^@/, '')}` : ''}
                        </div>
                      </td>
                      <td className="py-3 px-4">
                        <Badge tone={platMeta.tone}>{platMeta.label}</Badge>
                      </td>
                      <td className="py-3 px-4 max-w-[260px]">
                        {bot.webhook_url ? (
                          <div className="font-mono text-[11px] text-slate-700 truncate" title={bot.webhook_url}>
                            Webhook: {bot.webhook_url}
                          </div>
                        ) : bot.im_platform === 1 ? (
                          <Badge tone="cyan">Telegram Bot API 直连</Badge>
                        ) : (
                          <span className="text-slate-400">未配置 Webhook</span>
                        )}
                      </td>
                      <td className="py-3 px-4">
                        {bot.has_secret ? (
                          <Badge tone="green">
                            <ShieldCheck className="h-3 w-3" />
                            AEAD 已加密存储
                          </Badge>
                        ) : (
                          <Badge tone="slate">未配置凭证</Badge>
                        )}
                      </td>
                      <td className="py-3 px-4 font-mono text-[11px] text-slate-600">
                        {bot.proxy_url || <span className="text-slate-400">直连</span>}
                      </td>
                      <td className="py-3 px-4">
                        <Badge tone={bot.status === 1 ? 'green' : 'slate'} dot>
                          {bot.status === 1 ? '启用' : '停用'}
                        </Badge>
                      </td>
                      <td className="py-3 px-4 text-right">
                        <Button type="button" size="sm" variant="ghost" onClick={() => openEdit(bot)}>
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
          total={pagination.total}
          page={pagination.page}
          pageSize={pagination.pageSize}
          loading={loading}
          unit="个机器人"
          onPageChange={pagination.setPage}
          onPageSizeChange={pagination.setPageSize}
        />
      </Card>

      <Modal
        open={modalOpen}
        onClose={() => !saving && setModalOpen(false)}
        title={editingCode ? `编辑机器人 · ${editingCode}` : '新增 IM 机器人'}
        subtitle="Token 与签名密钥采用 AEAD 加密落库，保存后仅显示已加密状态不回显明文"
        size="md"
        footer={
          <>
            <Button type="button" variant="secondary" disabled={saving} onClick={() => setModalOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="im-bot-form" disabled={saving}>
              {saving ? '保存中...' : '保存配置'}
            </Button>
          </>
        }
      >
        <form id="im-bot-form" onSubmit={handleSave} className="space-y-3.5">
          {formError && <Alert tone="red">{formError}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label required>机器人编码</Label>
              <Input
                value={form.bot_code}
                disabled={Boolean(editingCode)}
                placeholder="如 TG_OPS_BOT"
                onChange={(e) => setForm((prev) => ({ ...prev, bot_code: e.target.value }))}
              />
            </div>
            <div>
              <Label required>机器人名称</Label>
              <Input
                value={form.bot_name}
                placeholder="如 商户服务与告警机器人"
                onChange={(e) => setForm((prev) => ({ ...prev, bot_name: e.target.value }))}
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label required>IM 平台</Label>
              <Select
                value={form.im_platform}
                onChange={(e) => setForm((prev) => ({ ...prev, im_platform: Number(e.target.value) }))}
              >
                <option value={1}>Telegram</option>
                <option value={2}>飞书 / Lark</option>
                <option value={3}>Slack</option>
                <option value={4}>自定义 Webhook</option>
              </Select>
            </div>
            <div>
              <Label>用户名 / AppID</Label>
              <Input
                value={form.bot_username}
                placeholder="如 payops_bot"
                onChange={(e) => setForm((prev) => ({ ...prev, bot_username: e.target.value }))}
              />
            </div>
            <div>
              <Label>状态</Label>
              <Select
                value={form.status}
                onChange={(e) => setForm((prev) => ({ ...prev, status: Number(e.target.value) }))}
              >
                <option value={1}>启用</option>
                <option value={2}>停用</option>
              </Select>
            </div>
          </div>

          <div>
            <Label>Bot Token / Webhook Secret{editingCode ? '（留空则保持原凭证不变）' : ''}</Label>
            <Input
              type="password"
              value={form.secret_plain}
              placeholder={form.im_platform === 1 ? '输入 BotFather 下发的 Bot Token' : '输入签名密钥或 Secret'}
              onChange={(e) => setForm((prev) => ({ ...prev, secret_plain: e.target.value }))}
            />
          </div>

          <div>
            <Label>自定义 Webhook 地址（可选）</Label>
            <Input
              value={form.webhook_url}
              placeholder={
                form.im_platform === 1
                  ? '留空则直接使用上面 Bot Token 直连 Telegram API'
                  : 'https://open.feishu.cn/open-apis/bot/v2/hook/...'
              }
              onChange={(e) => setForm((prev) => ({ ...prev, webhook_url: e.target.value }))}
            />
          </div>

          <div>
            <Label>出口网络代理（可选）</Label>
            <Input
              value={form.proxy_url}
              placeholder="如 socks5://127.0.0.1:7890 或 http://127.0.0.1:8080"
              onChange={(e) => setForm((prev) => ({ ...prev, proxy_url: e.target.value }))}
            />
          </div>

          <div>
            <Label>备注</Label>
            <Textarea
              rows={2}
              value={form.remark}
              placeholder="用途或负责人备注"
              onChange={(e) => setForm((prev) => ({ ...prev, remark: e.target.value }))}
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
