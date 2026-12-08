import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Check, Copy, Eye, KeyRound, Plus, RefreshCw, ShieldAlert } from 'lucide-react';
import {
  adminApi,
  type AccessMerchantKeyInfo,
  type AccessScope,
  type MerchantAppInfo,
} from '@/lib/api';
import { Alert, Badge, Button, Card, Input, Label, Modal, PaginationBar, Select, Textarea, useClientPagination } from '@/components/ui';
import { copyToClipboard } from '@/components/merchants/constants';
import type { CredentialDisplayItem } from '@/components/merchants/CredentialModal';
import { formatAppScopeLabel, KEY_ENV_META, KEY_STATUS_META } from './constants';

export function AccessKeysPanel({
  scope,
  merchantId,
  merchantLabel,
  apps,
  onShowCredential,
}: {
  scope: AccessScope;
  merchantId: number;
  merchantLabel: string;
  apps: MerchantAppInfo[];
  onShowCredential: (payload: {
    title: string;
    subtitle?: string;
    items: CredentialDisplayItem[];
  }) => void;
}) {
  const [items, setItems] = useState<AccessMerchantKeyInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [envFilter, setEnvFilter] = useState<number>(0);
  const [statusFilter, setStatusFilter] = useState<number>(0);
  const [copiedKeyNo, setCopiedKeyNo] = useState('');

  const {
    page,
    pageSize,
    total,
    pageItems: pagedItems,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(items, 20);

  // 新建密钥弹窗
  const [createOpen, setCreateOpen] = useState(false);
  const [appId, setAppId] = useState<number>(0);
  const [env, setEnv] = useState<number>(2);
  const [keyName, setKeyName] = useState('');
  const [signAlg, setSignAlg] = useState<'RSA2' | 'HMAC-SHA256'>('RSA2');
  const [publicKey, setPublicKey] = useState('');
  const [platformKeyVer, setPlatformKeyVer] = useState('');
  const [expiredAt, setExpiredAt] = useState('');
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  // 查看公钥弹窗 & 停用二次确认弹窗
  const [viewingKey, setViewingKey] = useState<AccessMerchantKeyInfo | null>(null);
  const [disablingKey, setDisablingKey] = useState<AccessMerchantKeyInfo | null>(null);
  const [mutatingId, setMutatingId] = useState<number | null>(null);

  const loadKeys = useCallback(async () => {
    if (!merchantId) return;
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listAccessKeys(scope, {
        merchant_id: merchantId,
        env: envFilter || undefined,
        status: statusFilter || undefined,
      });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载 API 密钥列表失败');
    } finally {
      setLoading(false);
    }
  }, [scope, merchantId, envFilter, statusFilter]);

  useEffect(() => {
    resetPage();
  }, [scope, merchantId, envFilter, statusFilter, resetPage]);

  useEffect(() => {
    void loadKeys();
  }, [loadKeys]);

  const handleCopy = async (text: string) => {
    if (await copyToClipboard(text)) {
      setCopiedKeyNo(text);
      window.setTimeout(() => setCopiedKeyNo((prev) => (prev === text ? '' : prev)), 1500);
    }
  };

  const openCreateModal = () => {
    setAppId(0);
    setEnv(2);
    setKeyName('');
    setSignAlg('RSA2');
    setPublicKey('');
    setPlatformKeyVer('');
    setExpiredAt('');
    setFormError('');
    setCreateOpen(true);
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (signAlg === 'RSA2' && !publicKey.trim()) {
      setFormError('RSA2 模式下请粘贴商户公钥 PEM 或裸 Base64');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      const expiredISO = expiredAt ? new Date(expiredAt).toISOString() : undefined;
      const resp = await adminApi.createAccessKey(scope, {
        merchant_id: merchantId,
        app_id: appId,
        env,
        key_name: keyName.trim() || undefined,
        sign_alg: signAlg,
        public_key: signAlg === 'RSA2' ? publicKey.trim() : undefined,
        platform_key_ver: platformKeyVer.trim() || undefined,
        expired_at: expiredISO,
      });
      setCreateOpen(false);
      await loadKeys();

      if (signAlg === 'HMAC-SHA256' && resp.hmac_secret && resp.key) {
        onShowCredential({
          title: `${scope === 'payin' ? '代收 (PayIn)' : '代付 (PayOut)'} HMAC-SHA256 密钥已签发`,
          subtitle: `${merchantLabel} · ${resp.key.key_no}`,
          items: [
            { label: '密钥编号 (key_no)', value: resp.key.key_no },
            { label: '所属业务域', value: scope === 'payin' ? '代收 PayIn' : '代付 PayOut', mono: false },
            { label: '应用范围', value: formatAppScopeLabel(resp.key.app_id, apps), mono: false },
            { label: 'HMAC-SHA256 对称密钥（一次性明文）', value: resp.hmac_secret },
          ],
        });
      }
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '签发 API 密钥失败');
    } finally {
      setSaving(false);
    }
  };

  const handleStatusChange = async (item: AccessMerchantKeyInfo, targetStatus: number) => {
    setMutatingId(item.id);
    setError('');
    try {
      await adminApi.updateAccessKeyStatus(scope, item.id, targetStatus);
      setDisablingKey(null);
      await loadKeys();
    } catch (err) {
      setError(err instanceof Error ? err.message : '更新密钥状态失败');
    } finally {
      setMutatingId(null);
    }
  };

  return (
    <div className="space-y-4">
      <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <Select
            value={envFilter}
            onChange={(e) => setEnvFilter(Number(e.target.value))}
            className="h-8 w-40 text-xs"
          >
            <option value={0}>全部环境</option>
            <option value={2}>Production 生产</option>
            <option value={1}>Sandbox 沙盒</option>
          </Select>
          <Select
            value={statusFilter}
            onChange={(e) => setStatusFilter(Number(e.target.value))}
            className="h-8 w-36 text-xs"
          >
            <option value={0}>全部状态</option>
            <option value={1}>生效中</option>
            <option value={2}>轮换宽限期</option>
            <option value={3}>已停用</option>
          </Select>
          <Button type="button" variant="secondary" size="sm" onClick={() => void loadKeys()} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
        </div>

        <Button type="button" size="sm" onClick={openCreateModal}>
          <Plus className="h-3.5 w-3.5" />
          签发 / 登记 {scope === 'payin' ? '代收' : '代付'}密钥
        </Button>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">密钥编号 / 名称</th>
                <th className="px-4 py-3">生效范围</th>
                <th className="px-4 py-3">环境</th>
                <th className="px-4 py-3">签名协议与凭据</th>
                <th className="px-4 py-3">状态</th>
                <th className="px-4 py-3">过期 / 创建时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={7} className="px-4 py-10 text-center text-slate-500">
                    加载密钥列表...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-12 text-center text-slate-500">
                    <div className="flex flex-col items-center gap-2">
                      <KeyRound className="h-6 w-6 text-slate-300" />
                      <span>当前商户尚未配置{scope === 'payin' ? '代收' : '代付'} API 密钥</span>
                    </div>
                  </td>
                </tr>
              ) : (
                pagedItems.map((k) => {
                  const st = k.status ?? 1;
                  const stMeta = KEY_STATUS_META[st] ?? { label: `状态 ${st}`, tone: 'slate' as const };
                  const envMeta = KEY_ENV_META[k.env ?? 2] ?? { label: 'Production', tone: 'indigo' as const };
                  const isRSA = (k.sign_alg ?? 'RSA2') === 'RSA2';

                  return (
                    <tr key={k.id} className="hover:bg-slate-50/80 transition-colors">
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5">
                          <span className="font-mono text-xs font-semibold text-slate-900">{k.key_no}</span>
                          <button
                            type="button"
                            onClick={() => void handleCopy(k.key_no)}
                            className="p-1 rounded text-slate-400 hover:text-slate-800 hover:bg-slate-100 cursor-pointer"
                            title="复制密钥编号"
                          >
                            {copiedKeyNo === k.key_no ? (
                              <Check className="h-3.5 w-3.5 text-emerald-600" />
                            ) : (
                              <Copy className="h-3.5 w-3.5" />
                            )}
                          </button>
                        </div>
                        <div className="text-xs text-slate-500 mt-0.5">{k.key_name || '-'}</div>
                      </td>

                      <td className="px-4 py-3 text-xs text-slate-700">
                        {formatAppScopeLabel(k.app_id, apps)}
                      </td>

                      <td className="px-4 py-3">
                        <Badge tone={envMeta.tone}>{envMeta.label}</Badge>
                      </td>

                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5">
                          <Badge tone={isRSA ? 'cyan' : 'indigo'}>{k.sign_alg}</Badge>
                          <span className="text-xs font-mono text-slate-500">{k.key_bits || 0} bits</span>
                        </div>
                        <div className="text-[11px] text-slate-500 mt-1">
                          {isRSA ? (
                            <button
                              type="button"
                              onClick={() => setViewingKey(k)}
                              className="inline-flex items-center gap-1 text-sky-700 hover:underline cursor-pointer"
                            >
                              <Eye className="h-3 w-3" />
                              查看公钥 PEM
                            </button>
                          ) : k.has_secret ? (
                            <span className="text-emerald-700">HMAC 密钥已加密托管（密文不透出）</span>
                          ) : (
                            <span className="text-slate-400">未托管密文</span>
                          )}
                        </div>
                      </td>

                      <td className="px-4 py-3">
                        <Badge tone={stMeta.tone} dot>
                          {stMeta.label}
                        </Badge>
                      </td>

                      <td className="px-4 py-3 text-xs font-mono text-slate-500">
                        <div>{k.expired_at ? `过期: ${formatDateTime(k.expired_at)}` : '长期有效'}</div>
                        <div className="text-[11px] text-slate-400 mt-0.5">{formatDateTime(k.created_at)}</div>
                      </td>

                      <td className="px-4 py-3 text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1.5">
                          {st === 1 && (
                            <Button
                              type="button"
                              variant="secondary"
                              size="sm"
                              disabled={mutatingId === k.id}
                              onClick={() => void handleStatusChange(k, 2)}
                            >
                              转宽限期
                            </Button>
                          )}
                          {st === 2 && (
                            <Button
                              type="button"
                              variant="secondary"
                              size="sm"
                              disabled={mutatingId === k.id}
                              onClick={() => void handleStatusChange(k, 1)}
                            >
                              恢复生效
                            </Button>
                          )}
                          {st !== 3 && (
                            <Button
                              type="button"
                              variant="ghost"
                              size="sm"
                              disabled={mutatingId === k.id}
                              onClick={() => setDisablingKey(k)}
                              className="text-rose-600 hover:text-rose-700 hover:bg-rose-50"
                            >
                              停用
                            </Button>
                          )}
                        </div>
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
          unit="把密钥"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      {/* 签发/登记密钥弹窗 */}
      <Modal
        open={createOpen}
        onClose={() => !saving && setCreateOpen(false)}
        closeOnBackdrop={false}
        size="lg"
        title={`签发 / 登记${scope === 'payin' ? '代收 (PayIn)' : '代付 (PayOut)'} API 密钥`}
        subtitle={`${merchantLabel} · 仅支持 RSA2 与 HMAC-SHA256 标准协议`}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setCreateOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="create-access-key-form" size="sm" disabled={saving}>
              {saving ? '提交中...' : signAlg === 'HMAC-SHA256' ? '生成并获取一次性密钥' : '保存 RSA 公钥'}
            </Button>
          </>
        }
      >
        <form id="create-access-key-form" onSubmit={handleCreate} className="space-y-4">
          {formError && <Alert tone="red">{formError}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div>
              <Label>签名协议</Label>
              <Select
                value={signAlg}
                onChange={(e) => setSignAlg(e.target.value as 'RSA2' | 'HMAC-SHA256')}
              >
                <option value="RSA2">RSA2（商户上传公钥 ≥2048 位）</option>
                <option value="HMAC-SHA256">HMAC-SHA256（系统自动生成对称密钥）</option>
              </Select>
            </div>
            <div>
              <Label>所属环境</Label>
              <Select value={env} onChange={(e) => setEnv(Number(e.target.value))}>
                <option value={2}>Production 生产环境</option>
                <option value={1}>Sandbox 沙盒环境</option>
              </Select>
            </div>
            <div>
              <Label>生效应用维度</Label>
              <Select value={appId} onChange={(e) => setAppId(Number(e.target.value))}>
                <option value={0}>商户全局默认 (app_id=0)</option>
                {apps.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.app_name} ({a.app_no})
                  </option>
                ))}
              </Select>
            </div>
            <div>
              <Label>密钥备注名称</Label>
              <Input
                value={keyName}
                onChange={(e) => setKeyName(e.target.value)}
                placeholder="例如：prod-gateway-primary"
              />
            </div>
            <div>
              <Label>平台回签密钥版本（可选）</Label>
              <Input
                value={platformKeyVer}
                onChange={(e) => setPlatformKeyVer(e.target.value)}
                placeholder="例如：v1"
              />
            </div>
            <div>
              <Label>过期时间（可选，留空长期有效）</Label>
              <Input
                type="datetime-local"
                value={expiredAt}
                onChange={(e) => setExpiredAt(e.target.value)}
              />
            </div>
          </div>

          {signAlg === 'RSA2' ? (
            <div>
              <Label required>商户 RSA 公钥（PEM 或裸 Base64，至少 2048 位）</Label>
              <Textarea
                rows={5}
                value={publicKey}
                onChange={(e) => setPublicKey(e.target.value)}
                placeholder={'-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A...\n-----END PUBLIC KEY-----'}
                className="font-mono text-xs"
              />
            </div>
          ) : (
            <Alert tone="cyan" className="text-xs">
              选择 HMAC-SHA256 时，服务端将自动生成 256 位随机密钥并用 AES-256-GCM 加密存库；明文仅在创建成功弹窗中展示一次。
            </Alert>
          )}
        </form>
      </Modal>

      {/* 查看 RSA 公钥弹窗 */}
      <Modal
        open={viewingKey !== null}
        onClose={() => setViewingKey(null)}
        size="lg"
        title={`RSA2 公钥详情 · ${viewingKey?.key_no ?? ''}`}
        subtitle={viewingKey?.key_name}
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => viewingKey?.public_key && void handleCopy(viewingKey.public_key)}
            >
              <Copy className="h-3.5 w-3.5" />
              复制公钥
            </Button>
            <Button type="button" size="sm" onClick={() => setViewingKey(null)}>
              关闭
            </Button>
          </>
        }
      >
        <pre className="rounded-xl border border-slate-200 bg-slate-50 p-3.5 text-xs font-mono text-slate-800 whitespace-pre-wrap break-all select-all">
          {viewingKey?.public_key || '-'}
        </pre>
      </Modal>

      {/* 停用密钥二次确认 */}
      <Modal
        open={disablingKey !== null}
        onClose={() => !mutatingId && setDisablingKey(null)}
        size="md"
        title="确认停用 API 密钥？"
        subtitle={disablingKey ? `${disablingKey.key_no} · ${disablingKey.key_name || '-'}` : ''}
        badge={<Badge tone="red">不可逆操作</Badge>}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setDisablingKey(null)}>
              取消
            </Button>
            <Button
              type="button"
              variant="danger"
              size="sm"
              disabled={!disablingKey || mutatingId === disablingKey.id}
              onClick={() => disablingKey && void handleStatusChange(disablingKey, 3)}
            >
              {mutatingId === disablingKey?.id ? '处理中...' : '确认永久停用'}
            </Button>
          </>
        }
      >
        <Alert tone="red" className="flex items-start gap-2.5 text-xs">
          <ShieldAlert className="h-4 w-4 text-rose-700 shrink-0 mt-0.5" />
          <div>
            密钥停用后将<strong>无法恢复启用</strong>，且网关会立即拒绝该密钥的所有新请求。如需平滑过渡，请先将状态切换为「轮换宽限期」。
          </div>
        </Alert>
      </Modal>
    </div>
  );
}
