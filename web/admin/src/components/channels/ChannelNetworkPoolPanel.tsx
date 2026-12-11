import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { formatDateTime } from '@trade/shared';
import { Globe, Network, Pencil, Plus, RefreshCw, ShieldCheck, Trash2 } from 'lucide-react';
import { adminApi, type ChannelDomainInfo, type ChannelProxyInfo } from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CountrySelect,
  Input,
  Label,
  Modal,
  PaginationBar,
  Select,
  Textarea,
  useClientPagination,
} from '@/components/ui';
import { DOMAIN_TYPE_META } from '@/components/channels/opsConstants';
import { cn } from '@/lib/cn';

type PoolSubTab = 'domains' | 'proxies';

export function ChannelNetworkPoolPanel() {
  const [subTab, setSubTab] = useState<PoolSubTab>('domains');

  // ── 域名池状态 ───────────────────────────────────────────────────────────
  const [domains, setDomains] = useState<ChannelDomainInfo[]>([]);
  const [domainLoading, setDomainLoading] = useState(false);
  const [domainError, setDomainError] = useState('');
  const [domainNotice, setDomainNotice] = useState('');

  const [domainTypeFilter, setDomainTypeFilter] = useState('');
  const [domainCountryFilter, setDomainCountryFilter] = useState('');
  const [domainStatusFilter, setDomainStatusFilter] = useState('');

  const [domainModalOpen, setDomainModalOpen] = useState(false);
  const [editingDomain, setEditingDomain] = useState<ChannelDomainInfo | null>(null);
  const [domainForm, setDomainForm] = useState({
    domain_name: '',
    domain_type: 1,
    domain_url: '',
    country_code: '',
    status: 1,
    remark: '',
  });
  const [domainSaving, setDomainSaving] = useState(false);
  const [domainModalError, setDomainModalError] = useState('');

  // ── 代理池状态 ───────────────────────────────────────────────────────────
  const [proxies, setProxies] = useState<ChannelProxyInfo[]>([]);
  const [proxyLoading, setProxyLoading] = useState(false);
  const [proxyError, setProxyError] = useState('');
  const [proxyNotice, setProxyNotice] = useState('');

  const [proxyTypeFilter, setProxyTypeFilter] = useState('');
  const [proxyStatusFilter, setProxyStatusFilter] = useState('');

  const [proxyModalOpen, setProxyModalOpen] = useState(false);
  const [editingProxy, setEditingProxy] = useState<ChannelProxyInfo | null>(null);
  const [proxyForm, setProxyForm] = useState({
    proxy_name: '',
    proxy_type: 'http',
    endpoint: '',
    auth_plain: '',
    clear_auth: false,
    egress_ip: '',
    status: 1,
    remark: '',
  });
  const [proxySaving, setProxySaving] = useState(false);
  const [proxyModalError, setProxyModalError] = useState('');

  const [deleteProxyTarget, setDeleteProxyTarget] = useState<ChannelProxyInfo | null>(null);
  const [deleteProxyReason, setDeleteProxyReason] = useState('');
  const [deleteProxySaving, setDeleteProxySaving] = useState(false);
  const [deleteProxyError, setDeleteProxyError] = useState('');

  const loadDomains = useCallback(async () => {
    setDomainLoading(true);
    setDomainError('');
    try {
      const res = await adminApi.listChannelDomains({
        domain_type: domainTypeFilter ? Number(domainTypeFilter) : undefined,
        country_code: domainCountryFilter || undefined,
        status: domainStatusFilter ? Number(domainStatusFilter) : undefined,
      });
      setDomains(res.items ?? []);
    } catch (err) {
      setDomainError(err instanceof Error ? err.message : '加载域名池失败');
    } finally {
      setDomainLoading(false);
    }
  }, [domainTypeFilter, domainCountryFilter, domainStatusFilter]);

  const loadProxies = useCallback(async () => {
    setProxyLoading(true);
    setProxyError('');
    try {
      const res = await adminApi.listChannelProxies({
        proxy_type: proxyTypeFilter || undefined,
        status: proxyStatusFilter ? Number(proxyStatusFilter) : undefined,
      });
      setProxies(res.items ?? []);
    } catch (err) {
      setProxyError(err instanceof Error ? err.message : '加载出口代理池失败');
    } finally {
      setProxyLoading(false);
    }
  }, [proxyTypeFilter, proxyStatusFilter]);

  useEffect(() => {
    void loadDomains();
  }, [loadDomains]);

  useEffect(() => {
    void loadProxies();
  }, [loadProxies]);

  const domainPagination = useClientPagination(domains, 20);
  const proxyPagination = useClientPagination(proxies, 20);

  useEffect(() => {
    domainPagination.resetPage();
  }, [domainTypeFilter, domainCountryFilter, domainStatusFilter, domainPagination.resetPage]);

  useEffect(() => {
    proxyPagination.resetPage();
  }, [proxyTypeFilter, proxyStatusFilter, proxyPagination.resetPage]);

  const openDomainModal = (item?: ChannelDomainInfo) => {
    setEditingDomain(item ?? null);
    setDomainForm({
      domain_name: item?.domain_name ?? '',
      domain_type: item?.domain_type ?? 1,
      domain_url: item?.domain_url ?? 'https://',
      country_code: item?.country_code ?? '',
      status: item?.status ?? 1,
      remark: item?.remark ?? '',
    });
    setDomainModalError('');
    setDomainModalOpen(true);
  };

  const handleSaveDomain = async (e: FormEvent) => {
    e.preventDefault();
    setDomainSaving(true);
    setDomainModalError('');
    setDomainNotice('');
    try {
      await adminApi.upsertChannelDomain({
        domain_name: domainForm.domain_name.trim(),
        domain_type: Number(domainForm.domain_type),
        domain_url: domainForm.domain_url.trim(),
        country_code: domainForm.country_code.trim().toUpperCase(),
        status: Number(domainForm.status),
        remark: domainForm.remark.trim() || undefined,
      });
      setDomainModalOpen(false);
      setDomainNotice(`域名配置 ${domainForm.domain_name.trim()} 已保存并触发全集群毫秒级热更新`);
      await loadDomains();
    } catch (err) {
      setDomainModalError(err instanceof Error ? err.message : '保存域名配置失败');
    } finally {
      setDomainSaving(false);
    }
  };

  const openProxyModal = (item?: ChannelProxyInfo) => {
    setEditingProxy(item ?? null);
    setProxyForm({
      proxy_name: item?.proxy_name ?? '',
      proxy_type: item?.proxy_type ?? 'http',
      endpoint: item?.endpoint ?? '',
      auth_plain: '',
      clear_auth: false,
      egress_ip: item?.egress_ip ?? '',
      status: item?.status ?? 1,
      remark: item?.remark ?? '',
    });
    setProxyModalError('');
    setProxyModalOpen(true);
  };

  const handleSaveProxy = async (e: FormEvent) => {
    e.preventDefault();
    setProxySaving(true);
    setProxyModalError('');
    setProxyNotice('');
    try {
      await adminApi.upsertChannelProxy({
        proxy_name: proxyForm.proxy_name.trim(),
        proxy_type: proxyForm.proxy_type,
        endpoint: proxyForm.endpoint.trim(),
        auth_plain: proxyForm.auth_plain.trim() || undefined,
        clear_auth: proxyForm.clear_auth,
        egress_ip: proxyForm.egress_ip.trim() || undefined,
        status: Number(proxyForm.status),
        remark: proxyForm.remark.trim() || undefined,
      });
      setProxyModalOpen(false);
      setProxyNotice(`出口代理 ${proxyForm.proxy_name.trim()} 已加密保存并广播热更新`);
      await loadProxies();
    } catch (err) {
      setProxyModalError(err instanceof Error ? err.message : '保存出口代理失败');
    } finally {
      setProxySaving(false);
    }
  };

  const handleDeleteProxy = async (e: FormEvent) => {
    e.preventDefault();
    if (!deleteProxyTarget?.proxy_name) return;
    setDeleteProxySaving(true);
    setDeleteProxyError('');
    setProxyNotice('');
    try {
      await adminApi.deleteChannelProxy(deleteProxyTarget.proxy_name, deleteProxyReason.trim() || undefined);
      setProxyNotice(`已删除出口代理 ${deleteProxyTarget.proxy_name}`);
      setDeleteProxyTarget(null);
      setDeleteProxyReason('');
      await loadProxies();
    } catch (err) {
      setDeleteProxyError(err instanceof Error ? err.message : '删除出口代理失败');
    } finally {
      setDeleteProxySaving(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="inline-flex rounded-xl border border-slate-200 bg-white p-1 gap-1 shadow-2xs">
        <button
          type="button"
          onClick={() => setSubTab('domains')}
          className={cn(
            'inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-medium cursor-pointer transition-colors',
            subTab === 'domains' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100',
          )}
        >
          <Globe className="h-3.5 w-3.5" />
          域名池 ({domains.length})
        </button>
        <button
          type="button"
          onClick={() => setSubTab('proxies')}
          className={cn(
            'inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg text-xs font-medium cursor-pointer transition-colors',
            subTab === 'proxies' ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100',
          )}
        >
          <Network className="h-3.5 w-3.5" />
          网络出口代理池 ({proxies.length})
        </button>
      </div>

      {subTab === 'domains' ? (
        <>
          {domainError && <Alert tone="red">{domainError}</Alert>}
          {domainNotice && <Alert tone="green">{domainNotice}</Alert>}

          <Card className="p-4">
            <div className="flex flex-wrap items-end justify-between gap-3">
              <div className="flex flex-wrap items-end gap-3">
                <div className="w-48">
                  <Label>域名用途类型</Label>
                  <Select value={domainTypeFilter} onChange={(e) => setDomainTypeFilter(e.target.value)}>
                    <option value="">全部类型</option>
                    {Object.entries(DOMAIN_TYPE_META).map(([k, v]) => (
                      <option key={k} value={k}>
                        {v.label}
                      </option>
                    ))}
                  </Select>
                </div>
                <div className="w-52">
                  <Label>适用国家</Label>
                  <CountrySelect
                    value={domainCountryFilter}
                    onChange={setDomainCountryFilter}
                    emptyLabel="全部国家 / 全局兜底"
                  />
                </div>
                <div className="w-32">
                  <Label>状态</Label>
                  <Select value={domainStatusFilter} onChange={(e) => setDomainStatusFilter(e.target.value)}>
                    <option value="">全部</option>
                    <option value="1">启用</option>
                    <option value="2">停用</option>
                  </Select>
                </div>
              </div>
              <div className="flex items-center gap-2">
                <Button type="button" variant="secondary" size="sm" onClick={() => void loadDomains()} disabled={domainLoading}>
                  <RefreshCw className={`h-3.5 w-3.5${domainLoading ? ' animate-spin' : ''}`} />
                  刷新
                </Button>
                <Button type="button" size="sm" onClick={() => openDomainModal()}>
                  <Plus className="h-3.5 w-3.5" />
                  新增域名
                </Button>
              </div>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                    <th className="py-3 px-4 font-medium">域名标识</th>
                    <th className="py-3 px-4 font-medium">用途类型</th>
                    <th className="py-3 px-4 font-medium">域名 URL</th>
                    <th className="py-3 px-4 font-medium">国家</th>
                    <th className="py-3 px-4 font-medium">状态</th>
                    <th className="py-3 px-4 font-medium">备注</th>
                    <th className="py-3 px-4 font-medium">创建时间</th>
                    <th className="py-3 px-4 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {domainPagination.pageItems.length === 0 ? (
                    <tr>
                      <td colSpan={8} className="py-10 text-center text-slate-400">
                        {domainLoading ? '正在加载域名池...' : '暂无域名配置记录'}
                      </td>
                    </tr>
                  ) : (
                    domainPagination.pageItems.map((row) => {
                      const typeMeta = DOMAIN_TYPE_META[row.domain_type ?? 1] ?? {
                        label: `类型 ${row.domain_type}`,
                        tone: 'slate' as const,
                      };
                      return (
                        <tr key={row.id ?? row.domain_name} className="hover:bg-slate-50/70 transition-colors">
                          <td className="py-3 px-4 font-mono font-medium text-slate-900">{row.domain_name}</td>
                          <td className="py-3 px-4">
                            <Badge tone={typeMeta.tone}>{typeMeta.label}</Badge>
                          </td>
                          <td className="py-3 px-4 font-mono text-slate-700">{row.domain_url}</td>
                          <td className="py-3 px-4">
                            {row.country_code ? (
                              <Badge tone="indigo">{row.country_code}</Badge>
                            ) : (
                              <Badge tone="slate">全局默认兜底</Badge>
                            )}
                          </td>
                          <td className="py-3 px-4">
                            <Badge tone={row.status === 1 ? 'green' : 'slate'}>
                              {row.status === 1 ? '启用' : '停用'}
                            </Badge>
                          </td>
                          <td className="py-3 px-4 text-slate-500 max-w-[200px] truncate" title={row.remark}>
                            {row.remark || '-'}
                          </td>
                          <td className="py-3 px-4 text-slate-500">
                            {row.created_at ? formatDateTime(row.created_at) : '-'}
                          </td>
                          <td className="py-3 px-4 text-right">
                            <Button type="button" variant="secondary" size="sm" onClick={() => openDomainModal(row)}>
                              <Pencil className="h-3 w-3" />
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
              total={domainPagination.total}
              page={domainPagination.page}
              pageSize={domainPagination.pageSize}
              loading={domainLoading}
              unit="条域名"
              onPageChange={domainPagination.setPage}
              onPageSizeChange={domainPagination.setPageSize}
            />
          </Card>

          <Modal
            open={domainModalOpen}
            onClose={() => setDomainModalOpen(false)}
            title={editingDomain ? `编辑域名 · ${editingDomain.domain_name}` : '新增域名池配置'}
            subtitle="落库后自动广播淘汰全集群域名缓存，无需重启即可生效"
            size="sm"
            footer={
              <>
                <Button type="button" variant="secondary" size="sm" onClick={() => setDomainModalOpen(false)}>
                  取消
                </Button>
                <Button type="submit" form="channel-domain-form" size="sm" disabled={domainSaving}>
                  {domainSaving ? '保存中...' : '保存域名'}
                </Button>
              </>
            }
          >
            <form id="channel-domain-form" onSubmit={handleSaveDomain} className="space-y-4">
              {domainModalError && <Alert tone="red">{domainModalError}</Alert>}
              <div>
                <Label required>域名标识 (domain_name)</Label>
                <Input
                  value={domainForm.domain_name}
                  disabled={Boolean(editingDomain)}
                  onChange={(e) => setDomainForm((prev) => ({ ...prev, domain_name: e.target.value }))}
                  placeholder="例如 global-callback-01"
                  required
                />
              </div>
              <div>
                <Label required>用途类型</Label>
                <Select
                  value={domainForm.domain_type}
                  onChange={(e) => setDomainForm((prev) => ({ ...prev, domain_type: Number(e.target.value) }))}
                >
                  {Object.entries(DOMAIN_TYPE_META).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v.label}
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label required>完整域名 URL</Label>
                <Input
                  value={domainForm.domain_url}
                  onChange={(e) => setDomainForm((prev) => ({ ...prev, domain_url: e.target.value }))}
                  placeholder="https://cb.example.com"
                  required
                />
              </div>
              <div>
                <Label>适用国家（留空作为全局默认兜底）</Label>
                <CountrySelect
                  value={domainForm.country_code}
                  onChange={(code) => setDomainForm((prev) => ({ ...prev, country_code: code }))}
                  emptyLabel="全局默认兜底（不限国家）"
                />
              </div>
              <div>
                <Label required>状态</Label>
                <Select
                  value={domainForm.status}
                  onChange={(e) => setDomainForm((prev) => ({ ...prev, status: Number(e.target.value) }))}
                >
                  <option value={1}>启用</option>
                  <option value={2}>停用</option>
                </Select>
              </div>
              <div>
                <Label>备注</Label>
                <Textarea
                  rows={2}
                  value={domainForm.remark}
                  onChange={(e) => setDomainForm((prev) => ({ ...prev, remark: e.target.value }))}
                  placeholder="域名用途或线路说明"
                />
              </div>
            </form>
          </Modal>
        </>
      ) : (
        <>
          {proxyError && <Alert tone="red">{proxyError}</Alert>}
          {proxyNotice && <Alert tone="green">{proxyNotice}</Alert>}

          <Card className="p-4">
            <div className="flex flex-wrap items-end justify-between gap-3">
              <div className="flex flex-wrap items-end gap-3">
                <div className="w-40">
                  <Label>代理协议</Label>
                  <Select value={proxyTypeFilter} onChange={(e) => setProxyTypeFilter(e.target.value)}>
                    <option value="">全部协议</option>
                    <option value="http">HTTP</option>
                    <option value="https">HTTPS</option>
                    <option value="socks5">SOCKS5</option>
                  </Select>
                </div>
                <div className="w-32">
                  <Label>状态</Label>
                  <Select value={proxyStatusFilter} onChange={(e) => setProxyStatusFilter(e.target.value)}>
                    <option value="">全部</option>
                    <option value="1">启用</option>
                    <option value="2">停用</option>
                  </Select>
                </div>
              </div>
              <div className="flex items-center gap-2">
                <Button type="button" variant="secondary" size="sm" onClick={() => void loadProxies()} disabled={proxyLoading}>
                  <RefreshCw className={`h-3.5 w-3.5${proxyLoading ? ' animate-spin' : ''}`} />
                  刷新
                </Button>
                <Button type="button" size="sm" onClick={() => openProxyModal()}>
                  <Plus className="h-3.5 w-3.5" />
                  新增出口代理
                </Button>
              </div>
            </div>
          </Card>

          <Card className="overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                    <th className="py-3 px-4 font-medium">代理名称</th>
                    <th className="py-3 px-4 font-medium">协议</th>
                    <th className="py-3 px-4 font-medium">节点端点 (host:port)</th>
                    <th className="py-3 px-4 font-medium">出口公网 IP</th>
                    <th className="py-3 px-4 font-medium">鉴权凭据</th>
                    <th className="py-3 px-4 font-medium">状态</th>
                    <th className="py-3 px-4 font-medium">备注</th>
                    <th className="py-3 px-4 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {proxyPagination.pageItems.length === 0 ? (
                    <tr>
                      <td colSpan={8} className="py-10 text-center text-slate-400">
                        {proxyLoading ? '正在加载出口代理池...' : '暂无网络出口代理节点'}
                      </td>
                    </tr>
                  ) : (
                    proxyPagination.pageItems.map((row) => (
                      <tr key={row.id ?? row.proxy_name} className="hover:bg-slate-50/70 transition-colors">
                        <td className="py-3 px-4 font-mono font-medium text-slate-900">{row.proxy_name}</td>
                        <td className="py-3 px-4 uppercase">
                          <Badge tone="cyan">{row.proxy_type || 'http'}</Badge>
                        </td>
                        <td className="py-3 px-4 font-mono text-slate-700">{row.endpoint}</td>
                        <td className="py-3 px-4 font-mono text-slate-600">{row.egress_ip || '-'}</td>
                        <td className="py-3 px-4">
                          {row.has_auth ? (
                            <Badge tone="indigo">
                              <ShieldCheck className="h-3 w-3" />
                              AES 加密已配置
                            </Badge>
                          ) : (
                            <Badge tone="slate">无密码认证</Badge>
                          )}
                        </td>
                        <td className="py-3 px-4">
                          <Badge tone={row.status === 1 ? 'green' : 'slate'}>
                            {row.status === 1 ? '启用' : '停用'}
                          </Badge>
                        </td>
                        <td className="py-3 px-4 text-slate-500 max-w-[180px] truncate" title={row.remark}>
                          {row.remark || '-'}
                        </td>
                        <td className="py-3 px-4 text-right">
                          <div className="inline-flex items-center gap-1">
                            <Button type="button" variant="secondary" size="sm" onClick={() => openProxyModal(row)}>
                              <Pencil className="h-3 w-3" />
                              编辑
                            </Button>
                            <Button
                              type="button"
                              variant="ghost"
                              size="sm"
                              onClick={() => {
                                setDeleteProxyTarget(row);
                                setDeleteProxyReason('');
                                setDeleteProxyError('');
                              }}
                            >
                              <Trash2 className="h-3 w-3 text-rose-600" />
                            </Button>
                          </div>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
            <PaginationBar
              total={proxyPagination.total}
              page={proxyPagination.page}
              pageSize={proxyPagination.pageSize}
              loading={proxyLoading}
              unit="个代理节点"
              onPageChange={proxyPagination.setPage}
              onPageSizeChange={proxyPagination.setPageSize}
            />
          </Card>

          <Modal
            open={proxyModalOpen}
            onClose={() => setProxyModalOpen(false)}
            title={editingProxy ? `编辑出口代理 · ${editingProxy.proxy_name}` : '新增出口代理节点'}
            subtitle="认证信息经 AES-256-GCM 加密存储，列表严禁回显明文"
            size="sm"
            footer={
              <>
                <Button type="button" variant="secondary" size="sm" onClick={() => setProxyModalOpen(false)}>
                  取消
                </Button>
                <Button type="submit" form="channel-proxy-form" size="sm" disabled={proxySaving}>
                  {proxySaving ? '保存中...' : '保存代理'}
                </Button>
              </>
            }
          >
            <form id="channel-proxy-form" onSubmit={handleSaveProxy} className="space-y-4">
              {proxyModalError && <Alert tone="red">{proxyModalError}</Alert>}
              <div>
                <Label required>代理名称 (proxy_name)</Label>
                <Input
                  value={proxyForm.proxy_name}
                  disabled={Boolean(editingProxy)}
                  onChange={(e) => setProxyForm((prev) => ({ ...prev, proxy_name: e.target.value }))}
                  placeholder="例如 sg-egress-01"
                  required
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <Label required>协议</Label>
                  <Select
                    value={proxyForm.proxy_type}
                    onChange={(e) => setProxyForm((prev) => ({ ...prev, proxy_type: e.target.value }))}
                  >
                    <option value="http">HTTP</option>
                    <option value="https">HTTPS</option>
                    <option value="socks5">SOCKS5</option>
                  </Select>
                </div>
                <div>
                  <Label required>状态</Label>
                  <Select
                    value={proxyForm.status}
                    onChange={(e) => setProxyForm((prev) => ({ ...prev, status: Number(e.target.value) }))}
                  >
                    <option value={1}>启用</option>
                    <option value={2}>停用</option>
                  </Select>
                </div>
              </div>
              <div>
                <Label required>端点地址（纯 host:port，不含协议前缀）</Label>
                <Input
                  value={proxyForm.endpoint}
                  onChange={(e) => setProxyForm((prev) => ({ ...prev, endpoint: e.target.value }))}
                  placeholder="10.0.1.25:3128"
                  required
                />
              </div>
              <div>
                <Label>固定出口 IP（可选）</Label>
                <Input
                  value={proxyForm.egress_ip}
                  onChange={(e) => setProxyForm((prev) => ({ ...prev, egress_ip: e.target.value }))}
                  placeholder="203.0.113.10"
                />
              </div>
              <div>
                <Label>认证凭据（可选 user:pass）</Label>
                <Input
                  type="password"
                  value={proxyForm.auth_plain}
                  disabled={proxyForm.clear_auth}
                  onChange={(e) => setProxyForm((prev) => ({ ...prev, auth_plain: e.target.value }))}
                  placeholder={editingProxy?.has_auth ? '留空则保留原加密凭据' : '例如 proxyuser:secret'}
                />
                {editingProxy?.has_auth && (
                  <label className="mt-2 inline-flex items-center gap-2 text-xs text-slate-600 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={proxyForm.clear_auth}
                      onChange={(e) =>
                        setProxyForm((prev) => ({
                          ...prev,
                          clear_auth: e.target.checked,
                          auth_plain: e.target.checked ? '' : prev.auth_plain,
                        }))
                      }
                      className="rounded border-slate-300"
                    />
                    清空已保存的认证凭据
                  </label>
                )}
              </div>
              <div>
                <Label>备注</Label>
                <Textarea
                  rows={2}
                  value={proxyForm.remark}
                  onChange={(e) => setProxyForm((prev) => ({ ...prev, remark: e.target.value }))}
                />
              </div>
            </form>
          </Modal>

          <Modal
            open={Boolean(deleteProxyTarget)}
            onClose={() => setDeleteProxyTarget(null)}
            title={`确认删除代理节点 ${deleteProxyTarget?.proxy_name ?? ''}`}
            subtitle="删除后使用该代理的通道账户将无法通过此节点出网"
            size="sm"
            footer={
              <>
                <Button type="button" variant="secondary" size="sm" onClick={() => setDeleteProxyTarget(null)}>
                  取消
                </Button>
                <Button type="submit" form="delete-proxy-form" variant="danger" size="sm" disabled={deleteProxySaving}>
                  {deleteProxySaving ? '删除中...' : '确认删除'}
                </Button>
              </>
            }
          >
            <form id="delete-proxy-form" onSubmit={handleDeleteProxy} className="space-y-3">
              {deleteProxyError && <Alert tone="red">{deleteProxyError}</Alert>}
              <div>
                <Label>删除原因（可选）</Label>
                <Input
                  value={deleteProxyReason}
                  onChange={(e) => setDeleteProxyReason(e.target.value)}
                  placeholder="例如 节点下线迁移"
                />
              </div>
            </form>
          </Modal>
        </>
      )}
    </div>
  );
}
