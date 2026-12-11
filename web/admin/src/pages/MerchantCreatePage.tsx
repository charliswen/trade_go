import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowLeft,
  CheckCircle2,
  Loader2,
  Plus,
  ShieldCheck,
  Sparkles,
  UserPlus,
  XCircle,
} from 'lucide-react';
import {
  adminApi,
  type CreateMerchantResp,
  type MerchantConfigTemplateInfo,
  type MerchantGroupInfo,
  type MerchantInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CountrySelect,
  Input,
  Label,
  Select,
  Textarea,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { clearAllUnsavedChanges } from '@/lib/unsavedGuard';
import {
  BUSINESS_TYPE_PRESETS,
  COUNTRY_PRESETS,
  FALLBACK_CURRENCIES,
  MERCHANT_TYPE_META,
} from '@/components/merchants/constants';
import {
  CredentialModal,
  type CredentialDisplayItem,
} from '@/components/merchants/CredentialModal';

interface CheckState {
  status: 'idle' | 'checking' | 'available' | 'unavailable';
  message?: string;
}

export function MerchantCreatePage() {
  const navigate = useNavigate();

  const [groups, setGroups] = useState<MerchantGroupInfo[]>([]);
  const [agents, setAgents] = useState<MerchantInfo[]>([]);
  const [currencies, setCurrencies] = useState<string[]>(FALLBACK_CURRENCIES);
  const [templates, setTemplates] = useState<MerchantConfigTemplateInfo[]>([]);
  const [refLoading, setRefLoading] = useState(true);

  const [merchantType, setMerchantType] = useState<number>(2);
  const [merchantNo, setMerchantNo] = useState('');
  const [noCheck, setNoCheck] = useState<CheckState>({ status: 'idle' });
  const [merchantName, setMerchantName] = useState('');
  const [businessType, setBusinessType] = useState('ECOM');
  const [agentId, setAgentId] = useState<string>('');
  const [countryCode, setCountryCode] = useState('BR');
  const [timezone, setTimezone] = useState('America/Sao_Paulo');
  const [locale, setLocale] = useState('pt-BR');
  const [email, setEmail] = useState('');
  const [phoneCode, setPhoneCode] = useState('+55');
  const [phone, setPhone] = useState('');
  const [selectedCurrencies, setSelectedCurrencies] = useState<string[]>(['BRL', 'USD']);
  const [customCurrency, setCustomCurrency] = useState('');
  const [selectedGroupIds, setSelectedGroupIds] = useState<number[]>([]);
  const [payinEnabled, setPayinEnabled] = useState(true);
  const [payoutEnabled, setPayoutEnabled] = useState(true);
  const [withdrawEnabled, setWithdrawEnabled] = useState(true);
  const [createMasterUser, setCreateMasterUser] = useState(true);
  const [enableIpWhitelist, setEnableIpWhitelist] = useState(false);
  const [ipWhitelist, setIpWhitelist] = useState('');
  const [remark, setRemark] = useState('');
  const [selectedTemplateId, setSelectedTemplateId] = useState<string>('');

  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const [credentialModal, setCredentialModal] = useState<{
    open: boolean;
    title: string;
    subtitle?: string;
    items: CredentialDisplayItem[];
  }>({ open: false, title: '', items: [] });

  useEffect(() => {
    let active = true;
    setRefLoading(true);
    void Promise.allSettled([
      adminApi.listMerchantGroups({ page: 1, page_size: 100 }),
      adminApi.listMerchants({ merchant_type: 1, page: 1, page_size: 100 }),
      adminApi.listCurrencies({ status: 1 }),
      adminApi.listMerchantTemplates({ page: 1, page_size: 100, status: 1 }),
    ]).then(([groupRes, agentRes, curRes, tplRes]) => {
      if (!active) return;
      if (groupRes.status === 'fulfilled') {
        setGroups(groupRes.value.items ?? []);
      }
      if (agentRes.status === 'fulfilled') {
        setAgents(agentRes.value.items ?? []);
      }
      if (curRes.status === 'fulfilled') {
        const apiCodes = (curRes.value.items ?? []).map((c) => c.code).filter(Boolean);
        setCurrencies(Array.from(new Set([...apiCodes, ...FALLBACK_CURRENCIES])));
      }
      if (tplRes.status === 'fulfilled') {
        setTemplates(tplRes.value.items ?? []);
      }
      setRefLoading(false);
    });
    return () => {
      active = false;
    };
  }, []);

  const handleApplyTemplate = (rawId: string) => {
    setSelectedTemplateId(rawId);
    const tpl = templates.find((t) => String(t.id) === rawId);
    if (!tpl?.config_payload) return;
    try {
      const cfg = JSON.parse(tpl.config_payload) as Record<string, unknown>;
      if (typeof cfg.merchant_type === 'number' && [1, 2].includes(cfg.merchant_type)) {
        setMerchantType(cfg.merchant_type);
      }
      if (typeof cfg.business_type === 'string' && cfg.business_type.trim()) {
        setBusinessType(cfg.business_type.trim().toUpperCase());
      }
      if (typeof cfg.country_code === 'string' && cfg.country_code.trim()) {
        const cc = cfg.country_code.trim().toUpperCase();
        setCountryCode(cc);
        const preset = COUNTRY_PRESETS.find((p) => p.code === cc);
        if (preset) {
          setPhoneCode(preset.phoneCode);
        }
      }
      if (typeof cfg.timezone === 'string' && cfg.timezone.trim()) {
        setTimezone(cfg.timezone.trim());
      }
      if (typeof cfg.locale === 'string' && cfg.locale.trim()) {
        setLocale(cfg.locale.trim());
      }
      if (Array.isArray(cfg.currencies)) {
        const list = cfg.currencies
          .map((c) => String(c).trim().toUpperCase())
          .filter((c) => /^[A-Z0-9]{2,8}$/.test(c));
        if (list.length > 0) setSelectedCurrencies(Array.from(new Set(list)));
      }
      if (typeof cfg.payin_enabled === 'boolean') setPayinEnabled(cfg.payin_enabled);
      if (typeof cfg.payout_enabled === 'boolean') setPayoutEnabled(cfg.payout_enabled);
      if (typeof cfg.withdraw_enabled === 'boolean') setWithdrawEnabled(cfg.withdraw_enabled);
      if (typeof cfg.remark === 'string' && cfg.remark.trim()) setRemark(cfg.remark.trim());
    } catch {
      // 忽略异常模板体，保留当前手填参数
    }
  };

  const activeGroups = groups.filter((g) => (g.status ?? 1) === 1);
  const allCurrencyChoices = Array.from(new Set([...currencies, ...selectedCurrencies]));

  const handleCheckMerchantNo = async (raw?: string) => {
    const val = (raw ?? merchantNo).trim().toUpperCase();
    if (!val) {
      setNoCheck({ status: 'idle' });
      return;
    }
    setNoCheck({ status: 'checking' });
    try {
      const res = await adminApi.checkMerchantNo(val);
      if (res.available) {
        setNoCheck({ status: 'available', message: '商户号格式合规且未被占用' });
      } else {
        setNoCheck({ status: 'unavailable', message: res.reason || '商户号不可用' });
      }
    } catch (err) {
      setNoCheck({
        status: 'unavailable',
        message: err instanceof Error ? err.message : '校验商户号失败',
      });
    }
  };

  const handleSelectCountryPreset = (code: string) => {
    setCountryCode(code);
    const preset = COUNTRY_PRESETS.find((p) => p.code === code);
    if (!preset) return;
    setTimezone(preset.timezone);
    setLocale(preset.locale);
    setPhoneCode(preset.phoneCode);
    setSelectedCurrencies((prev) =>
      prev.includes(preset.defaultCurrency) ? prev : [preset.defaultCurrency, ...prev],
    );
  };

  const toggleCurrency = (code: string) => {
    setSelectedCurrencies((prev) =>
      prev.includes(code) ? prev.filter((c) => c !== code) : [...prev, code],
    );
  };

  const handleAddCustomCurrency = () => {
    const c = customCurrency.trim().toUpperCase();
    if (!/^[A-Z0-9]{2,8}$/.test(c)) return;
    if (!selectedCurrencies.includes(c)) {
      setSelectedCurrencies((prev) => [...prev, c]);
    }
    setCustomCurrency('');
  };

  const toggleGroup = (id: number) => {
    setSelectedGroupIds((prev) =>
      prev.includes(id) ? prev.filter((g) => g !== id) : [...prev, id],
    );
  };

  const handleCreated = (resp: CreateMerchantResp) => {
    clearAllUnsavedChanges();
    const m = resp.merchant;
    const init = resp.initial_user;
    if (init && (init.user_name || init.login_password || init.funds_password)) {
      setCredentialModal({
        open: true,
        title: '开户成功 · 默认主账号初始凭证',
        subtitle: m ? `${m.merchant_name} (${m.merchant_no})` : undefined,
        items: [
          ...(m ? [{ label: '商户编号', value: m.merchant_no }] : []),
          { label: '门户主账号用户名', value: init.user_name || '-' },
          { label: '初始登录密码（首次登录需强制修改）', value: init.login_password || '-' },
          { label: '初始资金密码', value: init.funds_password || '-' },
        ],
      });
      return;
    }
    navigate('/merchants');
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    const name = merchantName.trim();
    if (!name) {
      setError('请填写商户 / 主体名称');
      return;
    }
    if (enableIpWhitelist && !ipWhitelist.trim()) {
      setError('已启用后台登录 IP 白名单时，请至少填写 1 个 IP 或 CIDR 网段');
      return;
    }
    if (noCheck.status === 'unavailable') {
      setError(noCheck.message || '当前指定的商户号不可用，请调整后再提交');
      return;
    }

    setSubmitting(true);
    try {
      const resp = await adminApi.createMerchant({
        merchant_no: merchantNo.trim() ? merchantNo.trim().toUpperCase() : undefined,
        merchant_name: name,
        merchant_type: merchantType,
        business_type: businessType.trim() || undefined,
        country_code: countryCode.trim().toUpperCase() || undefined,
        timezone: timezone.trim() || undefined,
        locale: locale.trim() || undefined,
        email: email.trim() || undefined,
        phone_code: phoneCode.trim() || undefined,
        phone: phone.trim() || undefined,
        agent_id: agentId ? Number(agentId) : 0,
        payin_enabled: payinEnabled,
        payout_enabled: payoutEnabled,
        withdraw_enabled: withdrawEnabled,
        remark: remark.trim() || undefined,
        currencies: selectedCurrencies,
        group_ids: selectedGroupIds,
        enable_ip_whitelist: enableIpWhitelist,
        ip_whitelist: enableIpWhitelist ? ipWhitelist.trim() : '',
        create_master_user: createMasterUser,
      });
      if (selectedTemplateId) {
        void adminApi.useMerchantTemplate(Number(selectedTemplateId)).catch(() => undefined);
      }
      handleCreated(resp);
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建商户失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <form onSubmit={handleSubmit} className="space-y-6 pt-2 pb-12">
        {/* 吸顶浅色顶栏 */}
        <div className="sticky top-14 z-10 -mx-5 sm:-mx-8 lg:-mx-10 px-5 sm:px-8 lg:px-10 py-3.5 border-b border-apple-hairline bg-apple-canvas-parchment/80 backdrop-blur-xl flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3 min-w-0">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => navigate('/merchants')}
              disabled={submitting}
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              返回
            </Button>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h1 className="text-base sm:text-lg font-semibold text-apple-ink truncate">
                  新增商户 / 代理
                </h1>
                <Badge tone="cyan">Phase 1 · Onboarding</Badge>
              </div>
              <p className="text-xs text-apple-ink-muted-48 truncate mt-0.5">
                配置主体档案、开通币种、所属分组及初始商户门户主账号
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2.5 shrink-0">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => navigate('/merchants')}
              disabled={submitting}
            >
              取消
            </Button>
            <Button type="submit" size="sm" disabled={submitting}>
              {submitting ? '创建中...' : '确认创建'}
            </Button>
          </div>
        </div>

        {error && <Alert tone="red">{error}</Alert>}

        {templates.length > 0 && (
          <Card className="px-5 py-3.5 border-sky-200 bg-sky-50/70 flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="text-xs font-semibold text-sky-900">从商户配置模板快速导入</div>
              <div className="text-[11px] text-sky-700 mt-0.5">
                一键预填国家、币种、行业、时区及默认业务开关，创建成功后自动累计模板引用次数
              </div>
            </div>
            <Select
              value={selectedTemplateId}
              onChange={(e) => handleApplyTemplate(e.target.value)}
              className="w-64 h-8 text-xs bg-white"
            >
              <option value="">-- 不使用模板（手动填写）--</option>
              {templates.map((tpl) => (
                <option key={tpl.id} value={tpl.id}>
                  {tpl.template_name} (v{tpl.version ?? 1})
                </option>
              ))}
            </Select>
          </Card>
        )}

        {/* 1. 主体类型与标识 */}
        <Card className="p-5 sm:p-6 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-apple-divider-soft pb-3.5">
            <div>
              <h2 className="text-sm font-semibold text-apple-ink">1. 主体类型与标识</h2>
              <p className="text-xs text-apple-ink-muted-48 mt-0.5">
                选择入驻主体类型并配置唯一编号与所属代理层级
              </p>
            </div>
            <span className="text-[11px] text-apple-ink-muted-48">商户号留空将由系统自动分配</span>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            {([2, 1] as const).map((t) => {
              const meta = MERCHANT_TYPE_META[t];
              const active = merchantType === t;
              return (
                <button
                  key={t}
                  type="button"
                  onClick={() => setMerchantType(t)}
                  className={cn(
                    'rounded-xl border p-3.5 text-left transition-all cursor-pointer',
                    active
                      ? 'border-slate-900 bg-slate-900 text-white shadow-xs'
                      : 'border-slate-200 bg-white hover:border-slate-300 hover:bg-slate-50/70',
                  )}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-semibold">{meta.label}</span>
                    {active && <span className="h-2 w-2 rounded-full bg-emerald-400" />}
                  </div>
                  <p
                    className={cn(
                      'text-[11px] mt-1 leading-relaxed',
                      active ? 'text-slate-300' : 'text-slate-500',
                    )}
                  >
                    {meta.desc}
                  </p>
                </button>
              );
            })}
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-4 pt-1">
            <div>
              <Label>商户号（选填，不填自动生成）</Label>
              <div className="flex gap-2">
                <Input
                  placeholder="如 M20260001（留空自动生成）"
                  value={merchantNo}
                  onChange={(e) => {
                    setMerchantNo(e.target.value);
                    if (noCheck.status !== 'idle') setNoCheck({ status: 'idle' });
                  }}
                  onBlur={() => void handleCheckMerchantNo()}
                  className="font-mono uppercase"
                />
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => void handleCheckMerchantNo()}
                  disabled={!merchantNo.trim() || noCheck.status === 'checking'}
                  className="h-9 shrink-0"
                >
                  {noCheck.status === 'checking' ? (
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  ) : (
                    <Sparkles className="h-3.5 w-3.5" />
                  )}
                  查重
                </Button>
              </div>
              {noCheck.status === 'available' && (
                <p className="mt-1 flex items-center gap-1 text-[11px] text-emerald-700">
                  <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
                  {noCheck.message}
                </p>
              )}
              {noCheck.status === 'unavailable' && (
                <p className="mt-1 flex items-center gap-1 text-[11px] text-rose-600">
                  <XCircle className="h-3.5 w-3.5 shrink-0" />
                  {noCheck.message}
                </p>
              )}
            </div>

            <div>
              <Label required>商户 / 主体名称</Label>
              <Input
                required
                placeholder="如 Acme CrossBorder Tech"
                value={merchantName}
                onChange={(e) => setMerchantName(e.target.value)}
              />
            </div>

            <div>
              <Label>行业 / 业务类型</Label>
              <Input
                placeholder="如 ECOM / GAMING / DIGITAL"
                value={businessType}
                onChange={(e) => setBusinessType(e.target.value.toUpperCase())}
                className="font-mono"
              />
              <div className="flex flex-wrap gap-1.5 mt-1.5">
                {BUSINESS_TYPE_PRESETS.map((bt) => (
                  <button
                    key={bt}
                    type="button"
                    onClick={() => setBusinessType(bt)}
                    className={cn(
                      'px-2 py-0.5 rounded-md text-[11px] font-mono border transition-colors cursor-pointer',
                      businessType === bt
                        ? 'bg-slate-900 text-white border-slate-900'
                        : 'bg-slate-50 text-slate-600 border-slate-200 hover:bg-slate-100',
                    )}
                  >
                    {bt}
                  </button>
                ))}
              </div>
            </div>

            <div>
              <Label>上级代理（可选，支持代理树继承）</Label>
              <Select value={agentId} onChange={(e) => setAgentId(e.target.value)}>
                <option value="">直属平台（无上级代理）</option>
                {agents.map((ag) => (
                  <option key={ag.id} value={ag.id}>
                    {ag.merchant_no} · {ag.merchant_name}
                  </option>
                ))}
              </Select>
            </div>
          </div>
        </Card>

        {/* 2. 地区与联系信息 */}
        <Card className="p-5 sm:p-6 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-apple-divider-soft pb-3.5">
            <div>
              <h2 className="text-sm font-semibold text-apple-ink">2. 地区与联系信息</h2>
              <p className="text-xs text-apple-ink-muted-48 mt-0.5">
                选择国家/地区后将自动联动默认时区、语言、国际区号与主力交易币种
              </p>
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div>
              <Label>国家 / 地区 (ISO-2)</Label>
              <CountrySelect
                value={countryCode}
                emptyLabel="请选择国家 / 地区"
                onChange={handleSelectCountryPreset}
              />
            </div>
            <div>
              <Label>默认时区 (IANA)</Label>
              <Input
                placeholder="America/Sao_Paulo"
                value={timezone}
                onChange={(e) => setTimezone(e.target.value)}
                className="font-mono"
              />
            </div>
            <div>
              <Label>默认语言</Label>
              <Input
                placeholder="pt-BR / en-US / zh-CN"
                value={locale}
                onChange={(e) => setLocale(e.target.value)}
                className="font-mono"
              />
            </div>
            <div>
              <Label>联系邮箱</Label>
              <Input
                type="email"
                placeholder="ops@merchant.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </div>
            <div className="md:col-span-2">
              <Label>联系电话</Label>
              <div className="flex gap-2">
                <Input
                  placeholder="+55"
                  value={phoneCode}
                  onChange={(e) => setPhoneCode(e.target.value)}
                  className="w-24 font-mono shrink-0"
                />
                <Input
                  placeholder="手机号或座机"
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                  className="font-mono"
                />
              </div>
            </div>
          </div>
        </Card>

        {/* 3. 开通币种与商户分组 */}
        <Card className="p-5 sm:p-6 space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-apple-divider-soft pb-3.5">
            <div>
              <h2 className="text-sm font-semibold text-apple-ink">3. 开通币种与商户分组</h2>
              <p className="text-xs text-apple-ink-muted-48 mt-0.5">
                为商户勾选可交易结算币种，并绑定所属商户分组以便统一配置渠道路由策略
              </p>
            </div>
          </div>

          <div>
            <div className="flex flex-wrap items-center justify-between gap-2 mb-2">
              <Label className="mb-0">开通交易币种（多选，已选 {selectedCurrencies.length} 项）</Label>
              <div className="flex items-center gap-1.5">
                <Input
                  placeholder="补充币种如 ARS"
                  value={customCurrency}
                  onChange={(e) => setCustomCurrency(e.target.value.toUpperCase())}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      handleAddCustomCurrency();
                    }
                  }}
                  className="h-8 w-32 text-xs font-mono uppercase"
                />
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={handleAddCustomCurrency}
                  className="h-8 px-2.5 text-xs"
                >
                  <Plus className="h-3 w-3" />
                  添加
                </Button>
              </div>
            </div>
            <div className="flex flex-wrap gap-1.5 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5">
              {allCurrencyChoices.map((code) => {
                const active = selectedCurrencies.includes(code);
                return (
                  <button
                    key={code}
                    type="button"
                    onClick={() => toggleCurrency(code)}
                    className={cn(
                      'px-2.5 py-1 rounded-lg text-xs font-mono font-medium border transition-colors cursor-pointer',
                      active
                        ? 'bg-sky-600 text-white border-sky-600 shadow-2xs'
                        : 'bg-white text-slate-700 border-slate-200 hover:border-slate-300',
                    )}
                  >
                    {code}
                  </button>
                );
              })}
            </div>
          </div>

          <div>
            <Label>所属商户分组（用于运营归类与批量渠道路由策略，已选 {selectedGroupIds.length} 项）</Label>
            {refLoading ? (
              <div className="rounded-xl border border-dashed border-slate-200 px-4 py-3 text-xs text-slate-400">
                正在加载商户分组列表...
              </div>
            ) : activeGroups.length === 0 ? (
              <div className="rounded-xl border border-dashed border-slate-200 px-4 py-3 text-xs text-slate-500">
                暂无启用的商户分组，可先在「下游商户 / 代理」列表页右上角「商户分组管理」中新建。
              </div>
            ) : (
              <div className="flex flex-wrap gap-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5">
                {activeGroups.map((g) => {
                  const active = selectedGroupIds.includes(g.id);
                  return (
                    <button
                      key={g.id}
                      type="button"
                      onClick={() => toggleGroup(g.id)}
                      className={cn(
                        'inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs border transition-colors cursor-pointer',
                        active
                          ? 'bg-indigo-600 text-white border-indigo-600 shadow-2xs'
                          : 'bg-white text-slate-700 border-slate-200 hover:border-slate-300',
                      )}
                    >
                      <span className="font-mono opacity-80">{g.group_code}</span>
                      <span className="font-medium">{g.group_name}</span>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        </Card>

        {/* 4. 业务能力开关与门户安全 */}
        <Card className="p-5 sm:p-6 space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-apple-divider-soft pb-3.5">
            <div>
              <h2 className="text-sm font-semibold text-apple-ink">4. 业务能力开关与门户安全</h2>
              <p className="text-xs text-apple-ink-muted-48 mt-0.5">
                设置业务开关、是否自动生成初始门户主账号以及登录白名单安全策略
              </p>
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            {[
              {
                key: 'payin',
                label: '开通代收 (PayIn)',
                desc: '允许商户发起收单交易',
                value: payinEnabled,
                toggle: () => setPayinEnabled((v) => !v),
              },
              {
                key: 'payout',
                label: '开通代付 (PayOut)',
                desc: '允许发起单笔/批量出款',
                value: payoutEnabled,
                toggle: () => setPayoutEnabled((v) => !v),
              },
              {
                key: 'withdraw',
                label: '允许后台提现',
                desc: '允许商户门户申请结算提现',
                value: withdrawEnabled,
                toggle: () => setWithdrawEnabled((v) => !v),
              },
            ].map((item) => (
              <button
                key={item.key}
                type="button"
                onClick={item.toggle}
                className={cn(
                  'rounded-xl border p-3.5 text-left transition-all cursor-pointer',
                  item.value
                    ? 'border-emerald-300 bg-emerald-50/70'
                    : 'border-slate-200 bg-slate-50/50',
                )}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs font-semibold text-slate-900">{item.label}</span>
                  <Badge tone={item.value ? 'green' : 'slate'} dot>
                    {item.value ? '开启' : '关闭'}
                  </Badge>
                </div>
                <p className="text-[11px] text-slate-500 mt-1">{item.desc}</p>
              </button>
            ))}
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <button
              type="button"
              onClick={() => setCreateMasterUser((v) => !v)}
              className={cn(
                'rounded-xl border p-3.5 text-left transition-colors cursor-pointer',
                createMasterUser ? 'border-sky-300 bg-sky-50/70' : 'border-slate-200 bg-white',
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-slate-900">
                  <UserPlus className="h-3.5 w-3.5 text-sky-700" />
                  同步生成默认主账号
                </span>
                <Badge tone={createMasterUser ? 'cyan' : 'slate'}>
                  {createMasterUser ? '生成' : '暂不生成'}
                </Badge>
              </div>
              <p className="text-[11px] text-slate-500 mt-1">
                创建后弹窗返回一次性初始登录密码与资金密码（首次登录强制修改）
              </p>
            </button>

            <button
              type="button"
              onClick={() => setEnableIpWhitelist((v) => !v)}
              className={cn(
                'rounded-xl border p-3.5 text-left transition-colors cursor-pointer',
                enableIpWhitelist ? 'border-indigo-300 bg-indigo-50/70' : 'border-slate-200 bg-white',
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-slate-900">
                  <ShieldCheck className="h-3.5 w-3.5 text-indigo-700" />
                  启用门户登录 IP 白名单
                </span>
                <Badge tone={enableIpWhitelist ? 'indigo' : 'slate'}>
                  {enableIpWhitelist ? '已启用' : '不限制'}
                </Badge>
              </div>
              <p className="text-[11px] text-slate-500 mt-1">
                仅限商户控制台 Web 登录校验（与 API 代收/代付白名单相互独立）
              </p>
            </button>
          </div>

          {enableIpWhitelist && (
            <div>
              <Label required>商户门户登录 IP / CIDR 白名单（逗号或换行分隔）</Label>
              <Textarea
                rows={3}
                placeholder={'203.0.113.10\n198.51.100.0/24'}
                value={ipWhitelist}
                onChange={(e) => setIpWhitelist(e.target.value)}
                className="font-mono text-xs"
              />
            </div>
          )}

          <div>
            <Label>运营备注</Label>
            <Textarea
              rows={2}
              placeholder="可选：商务来源、对接群或特别风控说明"
              value={remark}
              onChange={(e) => setRemark(e.target.value)}
            />
          </div>
        </Card>

        <div className="flex items-center justify-end gap-2.5 pt-2">
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => navigate('/merchants')}
            disabled={submitting}
          >
            取消
          </Button>
          <Button type="submit" size="sm" disabled={submitting}>
            {submitting ? '创建中...' : '确认创建'}
          </Button>
        </div>
      </form>

      <CredentialModal
        open={credentialModal.open}
        onClose={() => {
          setCredentialModal((prev) => ({ ...prev, open: false }));
          navigate('/merchants');
        }}
        title={credentialModal.title}
        subtitle={credentialModal.subtitle}
        items={credentialModal.items}
      />
    </>
  );
}
