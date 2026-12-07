import { useEffect, useState } from 'react';
import { Save, ShieldAlert, ShieldCheck } from 'lucide-react';
import { adminApi, type MerchantInfo } from '@/lib/api';
import { Alert, Badge, Button, Card, Label, Textarea } from '@/components/ui';
import { cn } from '@/lib/cn';

export function MerchantPortalIPTab({
  merchant,
  onSaved,
}: {
  merchant: MerchantInfo;
  onSaved: () => Promise<void> | void;
}) {
  const [enabled, setEnabled] = useState(Boolean(merchant.enable_ip_whitelist));
  const [ipWhitelist, setIpWhitelist] = useState(merchant.ip_whitelist || '');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  useEffect(() => {
    setEnabled(Boolean(merchant.enable_ip_whitelist));
    setIpWhitelist(merchant.ip_whitelist || '');
    setError('');
    setNotice('');
  }, [merchant]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');

    if (enabled && !ipWhitelist.trim()) {
      setError('启用门户登录 IP 白名单时，必须至少填写 1 个有效的 IP 或 CIDR 网段');
      return;
    }

    setSaving(true);
    try {
      const res = await adminApi.updateMerchantPortalIP(merchant.id, {
        enable_ip_whitelist: enabled,
        ip_whitelist: ipWhitelist.trim(),
      });
      setEnabled(Boolean(res.enable_ip_whitelist));
      setIpWhitelist(res.ip_whitelist ?? '');
      setNotice(enabled ? '门户登录 IP 白名单已启用并保存' : '已关闭门户登录 IP 白名单限制');
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存门户登录 IP 白名单失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <Alert tone="cyan" className="text-xs leading-relaxed">
        此白名单<strong>仅校验商户 Web 控制台门户登录来源 IP</strong>（对应权限{' '}
        <code className="font-mono px-1 py-0.5 rounded bg-sky-100/80">
          acquiring.access.portal_ip_manage
        </code>
        ）。代收 / 代付 OpenAPI 密钥与 API IP 白名单按架构隔离归属二期「接入安全」。
      </Alert>

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      <Card className="p-4 space-y-4">
        <button
          type="button"
          onClick={() => setEnabled((v) => !v)}
          className={cn(
            'w-full rounded-xl border p-3.5 text-left flex items-center justify-between gap-3 transition-colors cursor-pointer',
            enabled
              ? 'border-indigo-300 bg-indigo-50/70'
              : 'border-slate-200 bg-slate-50/60',
          )}
        >
          <div className="flex items-start gap-2.5">
            {enabled ? (
              <ShieldCheck className="h-4 w-4 text-indigo-700 mt-0.5 shrink-0" />
            ) : (
              <ShieldAlert className="h-4 w-4 text-slate-400 mt-0.5 shrink-0" />
            )}
            <div>
              <div className="text-xs font-semibold text-slate-900">
                强制校验商户门户登录 IP 白名单
              </div>
              <p className="text-[11px] text-slate-500 mt-0.5">
                开启后，仅命中下方 IP / CIDR 网段的终端允许登录商户端后台；支持 IPv4、IPv6 及 CIDR。
              </p>
            </div>
          </div>
          <Badge tone={enabled ? 'indigo' : 'slate'} dot>
            {enabled ? '已启用' : '未限制'}
          </Badge>
        </button>

        <div>
          <Label required={enabled}>允许登录的 IP / CIDR 列表（每行一个或英文逗号分隔）</Label>
          <Textarea
            rows={6}
            placeholder={'203.0.113.10\n198.51.100.0/24\n2001:db8::/32'}
            value={ipWhitelist}
            onChange={(e) => setIpWhitelist(e.target.value)}
            className="font-mono text-xs leading-relaxed"
          />
          <p className="text-[11px] text-slate-400 mt-1.5">
            提交时服务端会自动去重并按标准 CIDR 规范化校验（不允许 0.0.0.0/0 覆盖校验之外的非法格式）。
          </p>
        </div>

        <div className="flex justify-end">
          <Button type="submit" size="sm" disabled={saving}>
            <Save className="h-3.5 w-3.5" />
            {saving ? '保存中...' : '保存登录白名单'}
          </Button>
        </div>
      </Card>
    </form>
  );
}
