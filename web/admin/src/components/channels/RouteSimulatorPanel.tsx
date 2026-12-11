import { useEffect, useMemo, useState } from 'react';
import { CheckCircle2, Play, Sparkles, XCircle } from 'lucide-react';
import {
  adminApi,
  type CurrencyInfo,
  type MerchantInfo,
  type PaymentMethodInfo,
  type SimulateRouteResp,
} from '@/lib/api';
import { Alert, Badge, Button, Card, CountrySelect, Input, Label, Select } from '@/components/ui';
import { getHitSourceMeta, ROUTE_STRATEGY_MAP } from '@/lib/routing';
import { cn } from '@/lib/cn';

interface RouteSimulatorPanelProps {
  merchants: MerchantInfo[];
  methods: PaymentMethodInfo[];
  currencies: CurrencyInfo[];
}

export function RouteSimulatorPanel({ merchants, methods, currencies }: RouteSimulatorPanelProps) {
  const [bizType, setBizType] = useState<number>(1);
  const [merchantId, setMerchantId] = useState<string>('');
  const [methodCode, setMethodCode] = useState<string>('');
  const [countryCode, setCountryCode] = useState<string>('US');
  const [currency, setCurrency] = useState<string>('USD');
  const [amount, setAmount] = useState<string>('150');
  const [simTime, setSimTime] = useState<string>('14:30');
  const [cardBin, setCardBin] = useState<string>('');

  const [running, setRunning] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<SimulateRouteResp | null>(null);

  const scopedMethods = useMemo(() => {
    const matched = methods.filter((m) => (bizType === 1 ? m.support_payin !== false : m.support_payout !== false));
    return matched.length > 0 ? matched : methods;
  }, [methods, bizType]);

  useEffect(() => {
    if (!currency && currencies.length > 0) {
      setCurrency(currencies[0].code);
    }
  }, [currencies, currency]);

  useEffect(() => {
    if (scopedMethods.length > 0 && !scopedMethods.some((m) => m.method_code === methodCode)) {
      setMethodCode(scopedMethods[0].method_code);
    }
  }, [scopedMethods, methodCode]);

  const handleSimulate = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setError('');
    if (!currency) {
      setError('请选择模拟交易币种');
      return;
    }
    setRunning(true);
    try {
      const resp = await adminApi.simulateRoute({
        biz_type: bizType,
        merchant_id: merchantId ? Number(merchantId) : 0,
        method_code: methodCode || undefined,
        country_code: countryCode || undefined,
        currency,
        amount: amount.trim() || '100',
        sim_time: simTime || undefined,
        card_bin: cardBin.trim() || undefined,
      });
      setResult(resp);
    } catch (err) {
      setError(err instanceof Error ? err.message : '路由模拟演练失败');
    } finally {
      setRunning(false);
    }
  };

  const hitMeta = getHitSourceMeta(result?.hit_source);
  const stratMeta = result ? ROUTE_STRATEGY_MAP[result.dispatch_strategy] : undefined;
  const candidates = result?.candidates ?? [];
  const winner = candidates[0];

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
      {/* 左侧：模拟参数表单 */}
      <Card className="lg:col-span-4 p-5 space-y-4">
        <div className="border-b border-apple-divider-soft pb-3">
          <h3 className="text-sm font-semibold text-apple-ink">模拟交易请求参数</h3>
          <p className="text-xs text-apple-ink-muted-48 mt-1">
            无副作用试算真实路由决策链路（含商户/商户组绑定、限额、营业时段与熔断状态，绝不修改线上计数器）
          </p>
        </div>

        <form onSubmit={handleSimulate} className="space-y-3.5">
          <div>
            <Label>模拟商户（可选，自动读取真实分组与黑白名单）</Label>
            <Select
              value={merchantId}
              onChange={(e) => setMerchantId(e.target.value)}
              className="h-9 text-xs"
            >
              <option value="">不指定具体商户（按全局默认测试）</option>
              {merchants.map((m) => (
                <option key={m.id} value={String(m.id)}>
                  {m.merchant_no} · {m.merchant_name}
                </option>
              ))}
            </Select>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <Label required>业务方向</Label>
              <Select
                value={String(bizType)}
                onChange={(e) => setBizType(Number(e.target.value) === 2 ? 2 : 1)}
                className="h-9 text-xs"
              >
                <option value="1">代收 (PayIn)</option>
                <option value="2">代付 (PayOut)</option>
              </Select>
            </div>
            <div>
              <Label>交易方式</Label>
              <Select
                value={methodCode}
                onChange={(e) => setMethodCode(e.target.value)}
                className="h-9 text-xs font-mono"
              >
                <option value="">不限方式</option>
                {scopedMethods.map((m) => (
                  <option key={m.method_code} value={m.method_code}>
                    {m.name} ({m.method_code})
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <Label>用户国家</Label>
              <CountrySelect
                value={countryCode}
                emptyLabel="不限国家"
                onChange={setCountryCode}
                className="h-9 text-xs"
              />
            </div>
            <div>
              <Label required>交易币种</Label>
              <Select
                value={currency}
                onChange={(e) => setCurrency(e.target.value)}
                className="h-9 text-xs font-mono"
              >
                {currencies.map((c) => (
                  <option key={c.code} value={c.code}>
                    {c.code} · {c.name}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <Label>模拟金额</Label>
              <Input
                type="number"
                step="0.01"
                min={0}
                value={amount}
                onChange={(e) => setAmount(e.target.value)}
                className="h-9 text-xs font-mono"
              />
            </div>
            <div>
              <Label>模拟服务器时间</Label>
              <Input
                type="time"
                value={simTime}
                onChange={(e) => setSimTime(e.target.value)}
                className="h-9 text-xs font-mono"
              />
            </div>
          </div>

          <div>
            <Label>卡 BIN 前缀（可选，用于国际卡 BIN 规则测试）</Label>
            <Input
              value={cardBin}
              onChange={(e) => setCardBin(e.target.value)}
              placeholder="如 411111"
              className="h-9 text-xs font-mono"
            />
          </div>

          {error && <Alert tone="red">{error}</Alert>}

          <Button type="submit" size="sm" className="w-full justify-center" disabled={running}>
            <Play className="h-3.5 w-3.5" />
            {running ? '正在执行模拟演练...' : '执行路由模拟演练'}
          </Button>
        </form>
      </Card>

      {/* 右侧：决策链条追踪与结果展示 */}
      <div className="lg:col-span-8 space-y-4">
        {!result ? (
          <Card className="p-10 text-center space-y-2">
            <Sparkles className="h-7 w-7 text-apple-ink-muted-48 mx-auto" />
            <div className="text-sm font-semibold text-apple-ink">填写左侧交易参数后点击「执行路由模拟演练」</div>
            <p className="text-xs text-apple-ink-muted-48">
              系统将实时展示命中了哪一级规则或策略模板、每个环节被筛掉的通道原因以及最终首选与容灾备选链。
            </p>
          </Card>
        ) : (
          <>
            {/* 命中结果总览 */}
            <Card className="p-5 space-y-3 bg-apple-canvas">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone={hitMeta.tone}>{hitMeta.label}</Badge>
                  {result.hit_policy_name && (
                    <Badge tone="indigo">模板：{result.hit_policy_name}</Badge>
                  )}
                  {result.hit_rule_name && (
                    <Badge tone="slate">规则：{result.hit_rule_name}</Badge>
                  )}
                  {stratMeta && <Badge tone={stratMeta.tone}>{stratMeta.shortLabel}</Badge>}
                </div>
                <Badge tone={result.auto_failover ? 'green' : 'slate'}>
                  {result.auto_failover ? `失败切备 最多 ${result.max_failover_retries} 次` : '禁止失败切备'}
                </Badge>
              </div>

              {winner ? (
                <div className="rounded-apple-md border border-emerald-200 bg-emerald-50/70 p-4 flex flex-wrap items-center justify-between gap-3">
                  <div>
                    <div className="text-xs text-emerald-700 font-medium">首选派单通道（第 1 顺位）</div>
                    <div className="text-sm font-semibold text-apple-ink mt-1 font-mono">
                      {winner.channel_code} · {winner.account_code} · {winner.product_code}
                    </div>
                    <div className="text-xs text-apple-ink-muted-80 mt-0.5">{winner.product_name}</div>
                  </div>
                  {candidates.length > 1 && (
                    <div className="text-right">
                      <div className="text-xs text-apple-ink-muted-48">顺位容灾备选 ({candidates.length - 1} 条)</div>
                      <div className="text-xs font-mono text-apple-ink mt-1">
                        {candidates
                          .slice(1)
                          .map((c) => `${c.channel_code}/${c.account_code}`)
                          .join(' → ')}
                      </div>
                    </div>
                  )}
                </div>
              ) : (
                <Alert tone="red">当前条件下没有通过所有筛选的可用通道产品，请检查下方各环节被淘汰原因。</Alert>
              )}
            </Card>

            {/* 5 步追踪过程 */}
            <div className="space-y-3">
              {(result.trace_steps ?? []).map((st) => {
                const cands = st.candidates ?? [];
                return (
                  <Card key={st.step} className="p-4 space-y-2.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <Badge tone="indigo" className="font-mono">
                          步骤 {st.step}
                        </Badge>
                        <span className="text-sm font-semibold text-apple-ink">{st.title}</span>
                      </div>
                      <span className="text-xs text-apple-ink-muted-48">{st.summary}</span>
                    </div>

                    {cands.length > 0 && (
                      <div className="space-y-1.5">
                        {cands.map((c, idx) => (
                          <div
                            key={`${st.step}_${c.product_id}_${idx}`}
                            className={cn(
                              'rounded-apple-sm border px-3 py-2 flex flex-wrap items-center justify-between gap-2 text-xs',
                              c.passed
                                ? 'border-emerald-200 bg-emerald-50/50 text-emerald-900'
                                : 'border-rose-200 bg-rose-50/50 text-rose-900',
                            )}
                          >
                            <div className="flex flex-wrap items-center gap-2 min-w-0">
                              {c.passed ? (
                                <CheckCircle2 className="h-3.5 w-3.5 text-emerald-600 shrink-0" />
                              ) : (
                                <XCircle className="h-3.5 w-3.5 text-rose-600 shrink-0" />
                              )}
                              <span className="font-mono font-semibold">
                                {c.channel_code} · {c.account_code}
                              </span>
                              <span className="text-apple-ink-muted-80 truncate">{c.product_name || c.product_code}</span>
                            </div>
                            <div className="flex flex-wrap items-center gap-2">
                              {c.detail && <span className="font-mono text-apple-ink-muted-48">{c.detail}</span>}
                              <span className="font-medium">{c.reason}</span>
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </Card>
                );
              })}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
