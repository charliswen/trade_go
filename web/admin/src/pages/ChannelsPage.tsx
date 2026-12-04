import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Plus, RefreshCw, Settings2 } from 'lucide-react';
import { formatAmount } from '@trade/shared';
import { adminApi, type AdapterMetadata, type ChannelAccountInfo, type ChannelInfo } from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Label, Select } from '@/components/ui';

export function ChannelsPage() {
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [adapters, setAdapters] = useState<AdapterMetadata[]>([]);
  const [selectedChannel, setSelectedChannel] = useState('');
  const [showCreate, setShowCreate] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const [form, setForm] = useState({
    channel_code: '',
    channel_name: '',
    adapter_code: 'payplus',
    env: 1,
    api_base_url: 'https://pay-sandbox.payplus.net',
    supported_countries: 'US,GB,DE,FR,CA,IT,AU',
    supported_currencies: 'USD,GBP,EUR,CAD,AUD',
  });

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

  const handleCreateChannel = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError('');
    try {
      await adminApi.upsertChannel({
        channel_code: form.channel_code.trim(),
        channel_name: form.channel_name.trim(),
        channel_type: 4,
        adapter_code: form.adapter_code,
        env: Number(form.env),
        api_base_url: form.api_base_url.trim(),
        supported_countries: form.supported_countries.split(',').map((s) => s.trim()).filter(Boolean),
        supported_currencies: form.supported_currencies.split(',').map((s) => s.trim()).filter(Boolean),
        status: 1,
      });
      setShowCreate(false);
      setForm((prev) => ({ ...prev, channel_code: '', channel_name: '' }));
      load();
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存通道失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">上游通道与商户（MID）</h1>
          <p className="text-sm text-slate-500 mt-0.5">
            管理上游通道主配置及其名下各商户账号，点击“一页配置”即可一次完成 API 凭据、代收/代付方式与成本设置
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="secondary" size="sm" onClick={load}>
            <RefreshCw className="h-3.5 w-3.5" />
            刷新
          </Button>
          <Button variant="secondary" size="sm" onClick={() => setShowCreate((v) => !v)}>
            <Plus className="h-3.5 w-3.5" />
            新建上游通道
          </Button>
          <Link to={selectedChannel ? `/channels/setup?channel_code=${encodeURIComponent(selectedChannel)}` : '/channels/setup'}>
            <Button size="sm">
              <Settings2 className="h-3.5 w-3.5" />
              新建上游商户
            </Button>
          </Link>
        </div>
      </div>

      {error && <Alert tone="red">{error}</Alert>}

      {showCreate && (
        <Card className="p-5">
          <h2 className="text-sm font-semibold text-slate-900 mb-4">新建上游通道（全平台只需建一次）</h2>
          <form onSubmit={handleCreateChannel} className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div>
              <Label required>通道编码</Label>
              <Input
                required
                placeholder="如 PAYPLUS_SANDBOX"
                value={form.channel_code}
                onChange={(e) => setForm({ ...form, channel_code: e.target.value })}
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
              <Label>支持币种（逗号分隔）</Label>
              <Input
                value={form.supported_currencies}
                onChange={(e) => setForm({ ...form, supported_currencies: e.target.value })}
              />
            </div>
            <div className="md:col-span-3 flex justify-end gap-2 pt-2">
              <Button type="button" variant="secondary" size="sm" onClick={() => setShowCreate(false)}>
                取消
              </Button>
              <Button type="submit" size="sm" disabled={saving}>
                {saving ? '保存中...' : '保存通道'}
              </Button>
            </div>
          </form>
        </Card>
      )}

      {/* 上游通道卡片条 */}
      <div className="flex flex-wrap items-center gap-2">
        <button
          onClick={() => setSelectedChannel('')}
          className={`px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors cursor-pointer ${
            selectedChannel === ''
              ? 'bg-slate-900 text-white border-slate-900'
              : 'bg-white text-slate-600 border-slate-200 hover:bg-slate-50'
          }`}
        >
          全部通道 ({channels.length})
        </button>
        {channels.map((ch) => (
          <button
            key={ch.channel_code}
            onClick={() => setSelectedChannel(ch.channel_code)}
            className={`px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors cursor-pointer flex items-center gap-1.5 ${
              selectedChannel === ch.channel_code
                ? 'bg-indigo-600 text-white border-indigo-600'
                : 'bg-white text-slate-700 border-slate-200 hover:bg-slate-50'
            }`}
          >
            <span>{ch.channel_name}</span>
            <span className="opacity-70 font-mono">{ch.adapter_code}</span>
          </button>
        ))}
      </div>

      {/* 上游商户账号列表 */}
      <Card className="overflow-hidden">
        <table className="w-full text-sm text-left">
          <thead className="bg-slate-50 border-b border-slate-200/80 text-xs font-medium text-slate-500">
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
            {accounts.length === 0 ? (
              <tr>
                <td colSpan={7} className="px-4 py-10 text-center text-slate-400">
                  暂无上游商户账号，点击右上角「新建上游商户」开始配置
                </td>
              </tr>
            ) : (
              accounts.map((acc) => (
                <tr key={acc.account_code} className="hover:bg-slate-50/70">
                  <td className="px-4 py-3 font-mono text-xs text-slate-800">{acc.account_code}</td>
                  <td className="px-4 py-3">
                    <Badge tone="indigo">{acc.channel_code}</Badge>
                  </td>
                  <td className="px-4 py-3">
                    <div className="font-medium text-slate-900">{acc.account_name}</div>
                    {acc.mid && <div className="text-xs text-slate-400 font-mono">MID: {acc.mid}</div>}
                  </td>
                  <td className="px-4 py-3">
                    <Badge tone={acc.has_credentials ? 'green' : 'amber'}>
                      {acc.has_credentials ? '已加密存储' : '未配置'}
                    </Badge>
                  </td>
                  <td className="px-4 py-3 text-xs text-slate-600">
                    <div>日: {formatAmount(acc.daily_limit, acc.limit_currency)}</div>
                    <div className="text-slate-400">月: {formatAmount(acc.monthly_limit, acc.limit_currency)}</div>
                  </td>
                  <td className="px-4 py-3">
                    <Badge tone={acc.status === 1 ? 'green' : acc.status === 2 ? 'amber' : 'slate'}>
                      {acc.status === 1 ? '启用' : acc.status === 2 ? '熔断降级' : '禁用'}
                    </Badge>
                  </td>
                  <td className="px-4 py-3 text-right">
                    <Link to={`/channels/setup?account_code=${encodeURIComponent(acc.account_code)}`}>
                      <Button variant="secondary" size="sm">
                        <Settings2 className="h-3.5 w-3.5" />
                        一页配置
                      </Button>
                    </Link>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </Card>
    </div>
  );
}
