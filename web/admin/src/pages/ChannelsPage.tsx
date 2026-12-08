import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { formatAmount, formatDateTime } from '@trade/shared';
import { Eye, FlaskConical, Pencil, Plus, RefreshCw, Search, Settings2, ShieldCheck } from 'lucide-react';
import { adminApi, type AdapterMetadata, type ChannelAccountInfo, type ChannelInfo, type CurrencyInfo } from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CurrencyMultiSelect,
  type CurrencyOption,
  Drawer,
  Input,
  Label,
  Modal,
  PageHeader,
  PaginationBar,
  Select,
  useClientPagination,
} from '@/components/ui';
import { FALLBACK_CURRENCIES } from '@/components/merchants/constants';
import { cn } from '@/lib/cn';

export function ChannelsPage() {
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [adapters, setAdapters] = useState<AdapterMetadata[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [selectedChannel, setSelectedChannel] = useState('');
  const [searchQuery, setSearchQuery] = useState('');
  const [drawerAccount, setDrawerAccount] = useState<ChannelAccountInfo | null>(null);
  const [channelModalOpen, setChannelModalOpen] = useState(false);
  const [editingChannel, setEditingChannel] = useState<ChannelInfo | null>(null);
  const [channelModalError, setChannelModalError] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const [form, setForm] = useState({
    channel_code: '',
    channel_name: '',
    adapter_code: 'payplus',
    env: 1,
    api_base_url: 'https://pay-sandbox.payplus.net',
    supported_countries: 'US,GB,DE,FR,CA,IT,AU',
    supported_currencies: [] as string[],
  });

  useEffect(() => {
    adminApi
      .listCurrencies({ status: 1 })
      .then((res) => setCurrencies(res.items ?? []))
      .catch(() => setCurrencies([]));
  }, []);

  const currencyOptions = useMemo<CurrencyOption[]>(() => {
    if (currencies.length > 0) {
      return currencies
        .filter((c) => Boolean(c.code))
        .map((c) => ({ code: c.code, name: c.name, symbol: c.symbol }));
    }
    return FALLBACK_CURRENCIES.map((code) => ({ code }));
  }, [currencies]);

  const load = () => {
    setError('');
    Promise.all([
      adminApi.listChannels({ page: 1, page_size: 100 }),
      adminApi.listChannelAccounts({ channel_code: selectedChannel || undefined }),
      adminApi.listAdapters(),
    ])
      .then(([cRes, aRes, adpRes]) => {
        setChannels(cRes.items ?? []);
        setAccounts(aRes.items ?? []);
        setAdapters(adpRes.items ?? []);
      })
      .catch((err) => setError(err instanceof Error ? err.message : '加载通道失败'));
  };

  useEffect(() => {
    load();
  }, [selectedChannel]);

  const filteredAccounts = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return accounts;
    return accounts.filter(
      (a) =>
        a.account_code.toLowerCase().includes(q) ||
        a.account_name.toLowerCase().includes(q) ||
        (a.mid || '').toLowerCase().includes(q) ||
        a.channel_code.toLowerCase().includes(q),
    );
  }, [accounts, searchQuery]);

  const {
    page,
    pageSize,
    total: accountTotal,
    pageItems: pagedAccounts,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(filteredAccounts, 20);

  useEffect(() => {
    resetPage();
  }, [selectedChannel, searchQuery, resetPage]);

  const openCreateChannel = () => {
    setEditingChannel(null);
    setChannelModalError('');
    setForm({
      channel_code: '',
      channel_name: '',
      adapter_code: adapters[0]?.code || 'payplus',
      env: 1,
      api_base_url: 'https://pay-sandbox.payplus.net',
      supported_countries: 'US,GB,DE,FR,CA,IT,AU',
      supported_currencies: [],
    });
    setChannelModalOpen(true);
  };

  const openEditChannel = (ch: ChannelInfo) => {
    setEditingChannel(ch);
    setChannelModalError('');
    setForm({
      channel_code: ch.channel_code,
      channel_name: ch.channel_name,
      adapter_code: ch.adapter_code || adapters[0]?.code || 'payplus',
      env: ch.env || 1,
      api_base_url: ch.api_base_url || '',
      supported_countries: (ch.supported_countries ?? []).join(','),
      supported_currencies: [...(ch.supported_currencies ?? [])],
    });
    setChannelModalOpen(true);
  };

  const handleSaveChannel = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setChannelModalError('');
    try {
      await adminApi.upsertChannel({
        channel_code: form.channel_code.trim(),
        channel_name: form.channel_name.trim(),
        channel_type: editingChannel?.channel_type || 4,
        adapter_code: form.adapter_code,
        env: Number(form.env),
        api_base_url: form.api_base_url.trim(),
        supported_countries: form.supported_countries.split(',').map((s) => s.trim()).filter(Boolean),
        supported_currencies: form.supported_currencies,
        status: editingChannel?.status || 1,
      });
      setChannelModalOpen(false);
      setEditingChannel(null);
      load();
    } catch (err) {
      setChannelModalError(err instanceof Error ? err.message : '保存通道失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-6 py-6">
      <PageHeader
        eyebrow={<Badge tone="cyan" dot>PSP Channels &amp; MIDs</Badge>}
        title="上游通道与商户（MID）"
        subtitle="管理上游通道主配置及其名下商户账号；点击任意行可打开详情抽屉，或进入「上游商户配置」一次完成凭据与费率设置"
        actions={
          <>
            <Button variant="secondary" size="sm" onClick={load}>
              <RefreshCw className="h-3.5 w-3.5" />
              刷新
            </Button>
            <Button variant="secondary" size="sm" onClick={openCreateChannel}>
              <Plus className="h-3.5 w-3.5" />
              新建上游通道
            </Button>
            <Link to={selectedChannel ? `/channels/setup?channel_code=${encodeURIComponent(selectedChannel)}` : '/channels/setup'}>
              <Button size="sm">
                <Settings2 className="h-3.5 w-3.5" />
                新建上游商户
              </Button>
            </Link>
          </>
        }
      />

      {error && <Alert tone="red">{error}</Alert>}

      {/* 通道筛选条 + 搜索框 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => setSelectedChannel('')}
            className={cn(
              'px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors cursor-pointer',
              selectedChannel === ''
                ? 'bg-slate-900 text-white border-slate-900 shadow-xs'
                : 'bg-white text-slate-600 border-slate-200 hover:bg-slate-50 hover:text-slate-900',
            )}
          >
            全部通道 ({channels.length})
          </button>
          {channels.map((ch) => (
            <div
              key={ch.channel_code}
              className={cn(
                'inline-flex items-center rounded-lg text-xs font-medium border transition-colors',
                selectedChannel === ch.channel_code
                  ? 'bg-slate-900 text-white border-slate-900 shadow-xs'
                  : 'bg-white text-slate-600 border-slate-200 hover:bg-slate-50 hover:text-slate-900',
              )}
            >
              <button
                type="button"
                onClick={() => setSelectedChannel(ch.channel_code)}
                className="px-3 py-1.5 flex items-center gap-2 cursor-pointer"
              >
                <span>{ch.channel_name}</span>
                <span className="opacity-75 font-mono">{ch.adapter_code}</span>
                <span
                  className={cn(
                    'rounded px-1.5 py-0.5 text-[10px] font-mono',
                    selectedChannel === ch.channel_code
                      ? 'bg-white/15 text-white'
                      : ch.env === 2
                        ? 'bg-emerald-50 text-emerald-700'
                        : 'bg-indigo-50 text-indigo-700',
                  )}
                >
                  {ch.env === 2 ? 'PROD' : 'SBX'}
                </span>
              </button>
              <button
                type="button"
                onClick={() => openEditChannel(ch)}
                title="编辑通道（支持币种等）"
                aria-label={`编辑通道 ${ch.channel_name}`}
                className={cn(
                  'pr-2.5 pl-1.5 py-1.5 border-l cursor-pointer transition-colors',
                  selectedChannel === ch.channel_code
                    ? 'border-white/20 text-white/80 hover:text-white'
                    : 'border-slate-200 text-slate-400 hover:text-slate-700',
                )}
              >
                <Pencil className="h-3 w-3" />
              </button>
            </div>
          ))}
        </div>

        <div className="relative w-full sm:w-64">
          <Search className="h-3.5 w-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
          <Input
            placeholder="搜索账号编码 / 名称 / MID..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="pl-8"
          />
        </div>
      </div>

      {/* 上游商户账号表格 */}
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">商户账号编码</th>
                <th className="px-4 py-3">所属通道</th>
                <th className="px-4 py-3">名称 / MID</th>
                <th className="px-4 py-3">API 凭据</th>
                <th className="px-4 py-3">日 / 月限额</th>
                <th className="px-4 py-3">状态</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filteredAccounts.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-12 text-center text-slate-500 text-sm">
                    {accounts.length === 0
                      ? '暂无上游商户账号，点击右上角「新建上游商户」开始配置'
                      : '没有匹配筛选条件的商户账号'}
                  </td>
                </tr>
              ) : (
                pagedAccounts.map((acc) => (
                  <tr
                    key={acc.account_code}
                    onClick={() => setDrawerAccount(acc)}
                    className="hover:bg-slate-50/80 transition-colors cursor-pointer"
                  >
                    <td className="px-4 py-3.5 font-mono text-xs font-medium text-sky-700">{acc.account_code}</td>
                    <td className="px-4 py-3.5">
                      <Badge tone="indigo">{acc.channel_code}</Badge>
                    </td>
                    <td className="px-4 py-3.5">
                      <div className="font-medium text-slate-900">{acc.account_name}</div>
                      {acc.mid && <div className="text-xs text-slate-500 font-mono">MID: {acc.mid}</div>}
                    </td>
                    <td className="px-4 py-3.5">
                      <Badge tone={acc.has_credentials ? 'green' : 'amber'} dot>
                        {acc.has_credentials ? '已加密存储' : '未配置'}
                      </Badge>
                    </td>
                    <td className="px-4 py-3.5 text-xs font-mono tabular-nums text-slate-700">
                      <div>日: {formatAmount(acc.daily_limit, acc.limit_currency)}</div>
                      <div className="text-slate-500">月: {formatAmount(acc.monthly_limit, acc.limit_currency)}</div>
                    </td>
                    <td className="px-4 py-3.5">
                      <Badge tone={acc.status === 1 ? 'green' : acc.status === 2 ? 'amber' : 'slate'} dot>
                        {acc.status === 1 ? '启用' : acc.status === 2 ? '熔断降级' : '禁用'}
                      </Badge>
                    </td>
                    <td className="px-4 py-3.5 text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
                        <Button variant="ghost" size="sm" onClick={() => setDrawerAccount(acc)}>
                          <Eye className="h-3.5 w-3.5" />
                          详情
                        </Button>
                        <Link
                          to={`/channels/test?channel_code=${encodeURIComponent(acc.channel_code)}&account_code=${encodeURIComponent(acc.account_code)}`}
                        >
                          <Button variant="secondary" size="sm">
                            <FlaskConical className="h-3.5 w-3.5" />
                            测试
                          </Button>
                        </Link>
                        <Link to={`/channels/setup?account_code=${encodeURIComponent(acc.account_code)}`}>
                          <Button variant="secondary" size="sm">
                            <Settings2 className="h-3.5 w-3.5" />
                            上游商户配置
                          </Button>
                        </Link>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <PaginationBar
          total={accountTotal}
          page={page}
          pageSize={pageSize}
          unit="个上游商户"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      {/* 右侧 MID 详情抽屉 */}
      <Drawer
        open={!!drawerAccount}
        onClose={() => setDrawerAccount(null)}
        title={drawerAccount?.account_code}
        subtitle={drawerAccount?.account_name}
        badge={
          drawerAccount && (
            <Badge tone={drawerAccount.status === 1 ? 'green' : drawerAccount.status === 2 ? 'amber' : 'slate'} dot>
              {drawerAccount.status === 1 ? '启用' : drawerAccount.status === 2 ? '熔断降级' : '禁用'}
            </Badge>
          )
        }
        footer={
          drawerAccount && (
            <>
              <Button variant="secondary" size="sm" onClick={() => setDrawerAccount(null)}>
                关闭
              </Button>
              <Link
                to={`/channels/test?channel_code=${encodeURIComponent(drawerAccount.channel_code)}&account_code=${encodeURIComponent(drawerAccount.account_code)}`}
              >
                <Button variant="secondary" size="sm">
                  <FlaskConical className="h-3.5 w-3.5" />
                  通道测试
                </Button>
              </Link>
              <Link to={`/channels/setup?account_code=${encodeURIComponent(drawerAccount.account_code)}`}>
                <Button size="sm">
                  <Settings2 className="h-3.5 w-3.5" />
                  进入上游商户配置
                </Button>
              </Link>
            </>
          )
        }
      >
        {drawerAccount && (
          <div className="space-y-4">
            <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 flex items-center justify-between">
              <div className="flex items-center gap-2.5">
                <ShieldCheck className="h-4 w-4 text-sky-600" />
                <span className="text-xs font-medium text-slate-700">API 凭据安全状态</span>
              </div>
              <Badge tone={drawerAccount.has_credentials ? 'green' : 'amber'} dot>
                {drawerAccount.has_credentials ? 'AES-256-GCM 已加密' : '未配置密钥'}
              </Badge>
            </div>

            <div className="rounded-xl border border-slate-200 bg-white divide-y divide-slate-100 text-xs">
              {[
                ['所属通道', drawerAccount.channel_code],
                ['上游 MID', drawerAccount.mid || '-'],
                ['默认路由权重', String(drawerAccount.weight ?? 100)],
                ['日累计限额', formatAmount(drawerAccount.daily_limit, drawerAccount.limit_currency)],
                ['月累计限额', formatAmount(drawerAccount.monthly_limit, drawerAccount.limit_currency)],
                ['结算币种', drawerAccount.settlement_currency || drawerAccount.limit_currency || '-'],
                ['出口代理', drawerAccount.egress_proxy || '直连（默认）'],
                ['创建时间', formatDateTime(drawerAccount.created_at)],
              ].map(([k, v]) => (
                <div key={k} className="px-4 py-2.5 flex items-center justify-between gap-4">
                  <span className="text-slate-500 shrink-0">{k}</span>
                  <span className="font-mono text-slate-900 text-right break-all">{v}</span>
                </div>
              ))}
            </div>

            {drawerAccount.remark && (
              <div className="rounded-xl border border-slate-200 bg-slate-50 p-3.5 space-y-1">
                <div className="text-xs font-medium text-slate-500">备注说明</div>
                <p className="text-xs text-slate-700 leading-relaxed">{drawerAccount.remark}</p>
              </div>
            )}
          </div>
        )}
      </Drawer>
      {/* 新建 / 编辑上游通道弹窗 */}
      <Modal
        open={channelModalOpen}
        onClose={() => !saving && setChannelModalOpen(false)}
        size="lg"
        title={editingChannel ? `编辑上游通道：${editingChannel.channel_code}` : '新建上游通道'}
        subtitle={
          editingChannel
            ? '修改通道名称、网关地址或支持币种，保存后立即生效'
            : '全平台只需建一次；绑定适配器、环境及支持币种后即可配置商户 MID'
        }
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => setChannelModalOpen(false)}
              disabled={saving}
            >
              取消
            </Button>
            <Button type="submit" form="channel-upsert-form" size="sm" disabled={saving}>
              {saving ? '保存中...' : editingChannel ? '保存修改' : '保存通道'}
            </Button>
          </>
        }
      >
        <form id="channel-upsert-form" onSubmit={handleSaveChannel} className="space-y-4">
          {channelModalError && <Alert tone="red">{channelModalError}</Alert>}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <Label required>通道编码</Label>
              <Input
                required
                disabled={!!editingChannel}
                placeholder="如 PAYPLUS_SANDBOX"
                value={form.channel_code}
                onChange={(e) => setForm({ ...form, channel_code: e.target.value })}
                className="font-mono"
              />
            </div>
            <div>
              <Label required>通道名称</Label>
              <Input
                required
                placeholder="如 PayPlus 沙盒环境"
                value={form.channel_name}
                onChange={(e) => setForm({ ...form, channel_name: e.target.value })}
              />
            </div>
            <div>
              <Label required>绑定适配器</Label>
              <Select
                value={form.adapter_code}
                onChange={(e) => setForm({ ...form, adapter_code: e.target.value })}
              >
                {adapters.map((a) => (
                  <option key={a.code} value={a.code}>
                    {a.name} ({a.code})
                  </option>
                ))}
                {adapters.length === 0 && <option value="payplus">payplus</option>}
              </Select>
            </div>
            <div>
              <Label>环境</Label>
              <Select value={form.env} onChange={(e) => setForm({ ...form, env: Number(e.target.value) })}>
                <option value={1}>Sandbox（沙盒）</option>
                <option value={2}>Production（生产）</option>
              </Select>
            </div>
            <div>
              <Label>默认 API 网关地址</Label>
              <Input
                value={form.api_base_url}
                onChange={(e) => setForm({ ...form, api_base_url: e.target.value })}
              />
            </div>
            <div>
              <Label>支持国家（逗号分隔）</Label>
              <Input
                placeholder="US,GB,DE..."
                value={form.supported_countries}
                onChange={(e) => setForm({ ...form, supported_countries: e.target.value })}
                className="font-mono"
              />
            </div>
            <div className="sm:col-span-2">
              <Label>支持币种</Label>
              <CurrencyMultiSelect
                value={form.supported_currencies}
                options={currencyOptions}
                onChange={(next) => setForm((prev) => ({ ...prev, supported_currencies: next }))}
                placeholder="请选择支持币种"
              />
            </div>
          </div>
        </form>
      </Modal>
    </div>
  );
}
