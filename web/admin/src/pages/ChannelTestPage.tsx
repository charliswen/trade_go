import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { formatAmount, formatDateTime } from '@trade/shared';
import {
  AlertTriangle,
  ArrowDownLeft,
  ArrowUpRight,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  ExternalLink,
  FlaskConical,
  Play,
  RefreshCw,
  Search,
  Wallet,
  XCircle,
} from 'lucide-react';
import {
  adminApi,
  type AccessMerchantProductInfo,
  type ChannelAccountInfo,
  type ChannelBalanceRefreshResp,
  type ChannelInfo,
  type ChannelPolicyInfo,
  type ChannelProductInfo,
  type ChannelTradeLogInfo,
  type CurrencyInfo,
  type MerchantAppInfo,
  type MerchantInfo,
  type PayinOrderInfo,
  type PaymentMethodInfo,
  type PayoutOrderInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  CountrySelect,
  Input,
  Label,
  Modal,
  PageHeader,
  Select,
} from '@/components/ui';
import { cn } from '@/lib/cn';

type TestMode = 'direct' | 'merchant';
type DirectActionTab = 'balance' | 'payin' | 'payout' | 'query';

const FALLBACK_CURRENCIES = ['USD', 'EUR', 'GBP', 'CAD', 'AUD', 'MXN', 'BRL', 'PHP', 'INR', 'CNY'];

function prettyPayload(raw?: string): string {
  if (!raw) return '（无内容）';
  const trimmed = raw.trim();
  if (!trimmed) return '（无内容）';
  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2);
  } catch {
    return raw;
  }
}

function statusBadgeTone(status?: string): 'green' | 'amber' | 'red' | 'slate' {
  switch ((status || '').toUpperCase()) {
    case 'SUCCESS':
      return 'green';
    case 'PENDING':
    case 'PARTIAL_SUCCESS':
      return 'amber';
    case 'FINAL_FAIL':
      return 'red';
    default:
      return 'slate';
  }
}

function orderStatusMeta(bizType: 1 | 2, status?: number): { label: string; tone: 'green' | 'amber' | 'red' | 'slate' | 'cyan' } {
  if (bizType === 1) {
    switch (status) {
      case 1:
        return { label: '待支付 / CREATED', tone: 'slate' };
      case 2:
        return { label: '支付中 / PENDING', tone: 'amber' };
      case 3:
        return { label: '支付成功 / SUCCESS', tone: 'green' };
      case 4:
        return { label: '支付失败 / FAIL', tone: 'red' };
      case 5:
        return { label: '已关闭 / CLOSED', tone: 'slate' };
      case 6:
        return { label: '已过期 / EXPIRED', tone: 'slate' };
      default:
        return { label: `状态(${status ?? '-'})`, tone: 'slate' };
    }
  }
  switch (status) {
    case 1:
      return { label: '待确认 / CONFIRM_PENDING', tone: 'amber' };
    case 2:
      return { label: '处理中 / PENDING', tone: 'cyan' };
    case 3:
      return { label: '代付成功 / SUCCESS', tone: 'green' };
    case 4:
      return { label: '部分成功 / PARTIAL_SUCCESS', tone: 'amber' };
    case 5:
      return { label: '代付失败 / FAIL', tone: 'red' };
    case 6:
      return { label: '已撤销 / CANCELED', tone: 'slate' };
    default:
      return { label: `状态(${status ?? '-'})`, tone: 'slate' };
  }
}

function TradeLogPanel({ log }: { log?: ChannelTradeLogInfo | null }) {
  const [expanded, setExpanded] = useState(false);
  if (!log) return null;

  return (
    <div className="mt-4 rounded-xl border border-slate-200 bg-slate-50/70">
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        className="w-full flex items-center justify-between px-4 py-2.5 text-left text-xs font-medium text-slate-700 hover:bg-slate-100/80 rounded-xl transition-colors"
      >
        <span className="flex items-center gap-2">
          <span>上游原始报文与耗时追踪</span>
          <Badge tone={log.is_timeout ? 'red' : log.http_status && log.http_status >= 400 ? 'amber' : 'slate'}>
            HTTP {log.http_status ?? '-'} · {log.upstream_ms ?? log.total_ms ?? 0}ms
          </Badge>
          {log.trace_id && <span className="font-mono text-[11px] text-slate-400">trace: {log.trace_id}</span>}
        </span>
        {expanded ? <ChevronUp className="h-4 w-4 text-slate-400" /> : <ChevronDown className="h-4 w-4 text-slate-400" />}
      </button>

      {expanded && (
        <div className="border-t border-slate-200 p-4 space-y-3 text-xs">
          {log.error_msg && (
            <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-700 font-mono break-all">
              error_msg: {log.error_msg}
            </div>
          )}
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div>
              <div className="mb-1 text-[11px] font-medium text-slate-500">请求报文 (req_payload)</div>
              <pre className="max-h-64 overflow-auto rounded-apple-md bg-apple-surface-tile-1 p-3 text-[11px] leading-relaxed text-apple-body-on-dark font-mono">
                {prettyPayload(log.req_payload)}
              </pre>
            </div>
            <div>
              <div className="mb-1 text-[11px] font-medium text-slate-500">响应报文 (resp_payload)</div>
              <pre className="max-h-64 overflow-auto rounded-apple-md bg-apple-surface-tile-1 p-3 text-[11px] leading-relaxed text-emerald-100 font-mono">
                {prettyPayload(log.resp_payload)}
              </pre>
            </div>
          </div>
          {log.req_headers && (
            <div>
              <div className="mb-1 text-[11px] font-medium text-slate-500">请求头 (req_headers)</div>
              <pre className="max-h-36 overflow-auto rounded-lg bg-slate-100 p-2.5 text-[11px] text-slate-700 font-mono">
                {prettyPayload(log.req_headers)}
              </pre>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

export function ChannelTestPage() {
  const [searchParams] = useSearchParams();
  const initialChannelParam = searchParams.get('channel_code') || '';
  const initialAccountParam = searchParams.get('account_code') || '';

  const [mode, setMode] = useState<TestMode>('direct');
  const [loadingBase, setLoadingBase] = useState(true);
  const [baseError, setBaseError] = useState('');

  // 基础字典与通道数据
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [accounts, setAccounts] = useState<ChannelAccountInfo[]>([]);
  const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
  const [paymentMethods, setPaymentMethods] = useState<PaymentMethodInfo[]>([]);
  const [merchants, setMerchants] = useState<MerchantInfo[]>([]);

  // ── 模式 A：通道直连拨测状态 ─────────────────────────────────────────────
  const [directTab, setDirectTab] = useState<DirectActionTab>('balance');
  const [selectedChannelCode, setSelectedChannelCode] = useState(initialChannelParam);
  const [selectedAccountCode, setSelectedAccountCode] = useState(initialAccountParam);
  const [channelProducts, setChannelProducts] = useState<ChannelProductInfo[]>([]);
  const [loadingProducts, setLoadingProducts] = useState(false);

  // 查余额
  const [balanceCurrency, setBalanceCurrency] = useState('USD');
  const [balanceLoading, setBalanceLoading] = useState(false);
  const [balanceError, setBalanceError] = useState('');
  const [balanceResult, setBalanceResult] = useState<ChannelBalanceRefreshResp | null>(null);

  // 代收拨测
  const [directPayinProductId, setDirectPayinProductId] = useState('');
  const [directPayinForm, setDirectPayinForm] = useState({
    method_code: '',
    currency: 'USD',
    country_code: '',
    amount: '10.00',
    order_no: '',
    return_url: '',
    notify_url: '',
  });
  const [directPayinLoading, setDirectPayinLoading] = useState(false);
  const [directPayinError, setDirectPayinError] = useState('');
  const [directPayinResp, setDirectPayinResp] = useState<{
    order_no: string;
    result?: {
      channel_log_id?: number;
      channel_order_no?: string;
      standard_status?: string;
      pay_url?: string;
      raw_code?: string;
      raw_message?: string;
      upstream_ms?: number;
      std_code?: string;
      is_final_fail?: boolean;
    };
    trade_log?: ChannelTradeLogInfo;
  } | null>(null);

  // 代付拨测
  const [directPayoutProductId, setDirectPayoutProductId] = useState('');
  const [directPayoutForm, setDirectPayoutForm] = useState({
    method_code: '',
    currency: 'USD',
    country_code: '',
    amount: '10.00',
    account_no: '6222020000001234',
    account_name: 'Test Receiver',
    bank_code: 'TEST_BANK',
    order_no: '',
    notify_url: '',
  });
  const [directPayoutLoading, setDirectPayoutLoading] = useState(false);
  const [directPayoutError, setDirectPayoutError] = useState('');
  const [directPayoutResp, setDirectPayoutResp] = useState<{
    order_no: string;
    result?: {
      channel_log_id?: number;
      channel_order_no?: string;
      standard_status?: string;
      raw_code?: string;
      raw_message?: string;
      upstream_ms?: number;
      bank_reference_no?: string;
      claim_url?: string;
      std_code?: string;
      mapped_bank_code?: string;
    };
    trade_log?: ChannelTradeLogInfo;
  } | null>(null);

  // 查单拨测
  const [directQueryForm, setDirectQueryForm] = useState({
    biz_type: 1 as 1 | 2,
    order_no: '',
    channel_order_no: '',
    currency: 'USD',
  });
  const [directQueryLoading, setDirectQueryLoading] = useState(false);
  const [directQueryError, setDirectQueryError] = useState('');
  const [directQueryResp, setDirectQueryResp] = useState<{
    biz_type: 1 | 2;
    result?: {
      channel_order_no?: string;
      standard_status?: string;
      success_amount?: string;
      failed_amount?: string;
      raw_code?: string;
      raw_message?: string;
      bank_reference_no?: string;
      claim_url?: string;
      std_code?: string;
    };
    trade_log?: ChannelTradeLogInfo;
  } | null>(null);

  // ── 模式 B：商户全链路测试状态 ───────────────────────────────────────────
  const [merchantKeyword, setMerchantKeyword] = useState('');
  const [selectedMerchantId, setSelectedMerchantId] = useState<number>(0);
  const [merchantBizType, setMerchantBizType] = useState<1 | 2>(1);
  const [merchantApps, setMerchantApps] = useState<MerchantAppInfo[]>([]);
  const [merchantProducts, setMerchantProducts] = useState<AccessMerchantProductInfo[]>([]);
  const [merchantPolicies, setMerchantPolicies] = useState<ChannelPolicyInfo[]>([]);
  const [loadingMerchantDeps, setLoadingMerchantDeps] = useState(false);
  const [selectedMerchantProductId, setSelectedMerchantProductId] = useState('');

  const [mchPayinForm, setMchPayinForm] = useState({
    app_id: 0,
    method_code: '',
    currency: 'USD',
    country_code: '',
    amount: '10.00',
    subject: 'Channel Test Order',
    payer_name: 'Test Payer',
    payer_email: 'test@example.com',
    payer_phone: '13800138000',
    merchant_order_no: '',
    return_url: '',
    notify_url: '',
  });
  const [mchPayoutForm, setMchPayoutForm] = useState({
    app_id: 0,
    method_code: '',
    currency: 'USD',
    country_code: '',
    amount: '10.00',
    account_no: '6222020000001234',
    account_name: 'Test Receiver',
    bank_code: 'TEST_BANK',
    bank_name: 'Test Bank',
    payee_type: 'BANK_ACCOUNT',
    payee_email: 'test@example.com',
    payee_phone: '13800138000',
    merchant_order_no: '',
    notify_url: '',
    remark: '通道全链路测试代付',
  });

  const [mchSubmitLoading, setMchSubmitLoading] = useState(false);
  const [mchSyncLoading, setMchSyncLoading] = useState(false);
  const [mchCallbackLoading, setMchCallbackLoading] = useState(false);
  const [mchError, setMchError] = useState('');
  const [mchSuccessNotice, setMchSuccessNotice] = useState('');
  const [mchPayinOrder, setMchPayinOrder] = useState<PayinOrderInfo | null>(null);
  const [mchPayoutOrder, setMchPayoutOrder] = useState<PayoutOrderInfo | null>(null);
  const [mchPayoutConfirm, setMchPayoutConfirm] = useState<{ require_confirm?: boolean; confirm_no?: string } | null>(null);
  const [mchOrderAdapterCode, setMchOrderAdapterCode] = useState('');
  const [mchTradeLog, setMchTradeLog] = useState<ChannelTradeLogInfo | null>(null);
  const [partialSuccessAmount, setPartialSuccessAmount] = useState('5.00');

  // ── 生产环境二次确认弹窗 ─────────────────────────────────────────────────
  const [prodConfirmOpen, setProdConfirmOpen] = useState(false);
  const [prodConfirmSummary, setProdConfirmSummary] = useState('');
  const [pendingProdAction, setPendingProdAction] = useState<(() => Promise<void>) | null>(null);

  const loadBaseData = useCallback(async () => {
    setLoadingBase(true);
    setBaseError('');
    try {
      const [chRes, accRes, curRes, pmRes, mchRes] = await Promise.all([
        adminApi.listChannels({ page: 1, page_size: 100 }),
        adminApi.listChannelAccounts({}),
        adminApi.listCurrencies({ status: 1 }),
        adminApi.listPaymentMethods({ status: 1 }),
        adminApi.listMerchants({ page: 1, page_size: 100 }),
      ]);
      const chList = chRes.items ?? [];
      const accList = accRes.items ?? [];
      const mchList = mchRes.items ?? [];
      setChannels(chList);
      setAccounts(accList);
      setCurrencies(curRes.items ?? []);
      setPaymentMethods(pmRes.items ?? []);
      setMerchants(mchList);

      // 若通过 URL 传参指定了 account_code 或 channel_code，优先匹配
      let resolvedChannel = initialChannelParam;
      let resolvedAccount = initialAccountParam;
      if (resolvedAccount) {
        const matchedAcc = accList.find((a) => a.account_code === resolvedAccount);
        if (matchedAcc && !resolvedChannel) {
          resolvedChannel = matchedAcc.channel_code;
        }
      }
      if (!resolvedChannel && chList.length > 0) {
        resolvedChannel = chList[0].channel_code;
      }
      if (resolvedChannel) {
        setSelectedChannelCode((prev) => prev || resolvedChannel);
        if (!resolvedAccount) {
          const firstAcc = accList.find((a) => a.channel_code === resolvedChannel);
          if (firstAcc) {
            setSelectedAccountCode((prev) => prev || firstAcc.account_code);
          }
        }
      }
      if (mchList.length > 0) {
        setSelectedMerchantId((prev) => prev || mchList[0].id);
      }
    } catch (err) {
      setBaseError(err instanceof Error ? err.message : '加载通道与商户基础数据失败');
    } finally {
      setLoadingBase(false);
    }
  }, [initialAccountParam, initialChannelParam]);

  useEffect(() => {
    loadBaseData();
  }, [loadBaseData]);

  const selectedChannel = useMemo(
    () => channels.find((c) => c.channel_code === selectedChannelCode) || null,
    [channels, selectedChannelCode],
  );

  const channelAccounts = useMemo(
    () => accounts.filter((a) => !selectedChannelCode || a.channel_code === selectedChannelCode),
    [accounts, selectedChannelCode],
  );

  const selectedAccount = useMemo(
    () => channelAccounts.find((a) => a.account_code === selectedAccountCode) || null,
    [channelAccounts, selectedAccountCode],
  );

  // 切换通道时联动 MID & 默认余额币种
  const handleSelectChannel = (code: string) => {
    setSelectedChannelCode(code);
    const matchedAccounts = accounts.filter((a) => a.channel_code === code);
    const nextAcc = matchedAccounts[0]?.account_code || '';
    setSelectedAccountCode(nextAcc);
    setBalanceResult(null);
    setBalanceError('');
    setDirectPayinResp(null);
    setDirectPayoutResp(null);
    setDirectQueryResp(null);

    const ch = channels.find((c) => c.channel_code === code);
    const chCur = ch?.supported_currencies?.find((c) => c && c !== '*');
    if (chCur) setBalanceCurrency(chCur);
  };

  // 拉取选中 MID 下开通的产品
  useEffect(() => {
    if (!selectedChannelCode || !selectedAccountCode) {
      setChannelProducts([]);
      return;
    }
    let cancelled = false;
    setLoadingProducts(true);
    adminApi
      .listChannelProducts({
        channel_code: selectedChannelCode,
        account_code: selectedAccountCode,
        status: 1,
      })
      .then((res) => {
        if (cancelled) return;
        const list = res.items ?? [];
        setChannelProducts(list);

        const payinProds = list.filter((p) => p.biz_type === 1);
        if (payinProds.length > 0) {
          const p = payinProds[0];
          setDirectPayinProductId(String(p.id));
          setDirectPayinForm((prev) => ({
            ...prev,
            method_code: p.method_code || '',
            currency: p.currency || prev.currency,
            country_code: p.country_code || '',
          }));
        } else {
          setDirectPayinProductId('');
        }

        const payoutProds = list.filter((p) => p.biz_type === 2);
        if (payoutProds.length > 0) {
          const p = payoutProds[0];
          setDirectPayoutProductId(String(p.id));
          setDirectPayoutForm((prev) => ({
            ...prev,
            method_code: p.method_code || '',
            currency: p.currency || prev.currency,
            country_code: p.country_code || '',
          }));
        } else {
          setDirectPayoutProductId('');
        }
      })
      .catch(() => {
        if (!cancelled) setChannelProducts([]);
      })
      .finally(() => {
        if (!cancelled) setLoadingProducts(false);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedChannelCode, selectedAccountCode]);

  const directCurrencyOptions = useMemo(() => {
    const chCurs = (selectedChannel?.supported_currencies ?? []).filter((c) => c && c !== '*');
    if (chCurs.length > 0) return chCurs;
    const dictCurs = currencies.map((c) => c.code);
    return dictCurs.length > 0 ? dictCurs : FALLBACK_CURRENCIES;
  }, [selectedChannel, currencies]);

  const payinProducts = useMemo(() => channelProducts.filter((p) => p.biz_type === 1), [channelProducts]);
  const payoutProducts = useMemo(() => channelProducts.filter((p) => p.biz_type === 2), [channelProducts]);

  // ── 模式 B 联动加载商户应用、开通产品及通道策略 ─────────────────────────
  useEffect(() => {
    if (!selectedMerchantId) {
      setMerchantApps([]);
      setMerchantProducts([]);
      setMerchantPolicies([]);
      return;
    }
    let cancelled = false;
    setLoadingMerchantDeps(true);
    const scope = merchantBizType === 1 ? 'payin' : 'payout';
    Promise.all([
      adminApi.getMerchant(selectedMerchantId),
      adminApi.listAccessProducts(scope, { merchant_id: selectedMerchantId, status: 1 }),
      adminApi.listChannelPolicies({ target_type: 1, target_id: selectedMerchantId, biz_type: merchantBizType, status: 1 }),
    ])
      .then(([mRes, prodRes, polRes]) => {
        if (cancelled) return;
        setMerchantApps(mRes.apps ?? []);
        const prods = prodRes.items ?? [];
        setMerchantProducts(prods);
        setMerchantPolicies(polRes.items ?? []);

        if (prods.length > 0) {
          const first = prods[0];
          setSelectedMerchantProductId(String(first.id));
          if (merchantBizType === 1) {
            setMchPayinForm((prev) => ({
              ...prev,
              app_id: first.app_id || 0,
              method_code: first.method_code,
              currency: first.currency,
              country_code: first.country_code || '',
            }));
          } else {
            setMchPayoutForm((prev) => ({
              ...prev,
              app_id: first.app_id || 0,
              method_code: first.method_code,
              currency: first.currency,
              country_code: first.country_code || '',
            }));
          }
        } else {
          setSelectedMerchantProductId('');
        }
      })
      .catch(() => {
        if (!cancelled) {
          setMerchantApps([]);
          setMerchantProducts([]);
          setMerchantPolicies([]);
        }
      })
      .finally(() => {
        if (!cancelled) setLoadingMerchantDeps(false);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedMerchantId, merchantBizType]);

  const filteredMerchants = useMemo(() => {
    const q = merchantKeyword.trim().toLowerCase();
    if (!q) return merchants;
    return merchants.filter(
      (m) =>
        m.merchant_no.toLowerCase().includes(q) ||
        m.merchant_name.toLowerCase().includes(q) ||
        String(m.id) === q,
    );
  }, [merchants, merchantKeyword]);

  const selectedMerchant = useMemo(
    () => merchants.find((m) => m.id === selectedMerchantId) || null,
    [merchants, selectedMerchantId],
  );

  // 检查商户当前绑定策略中是否包含生产通道
  const merchantBoundProdChannels = useMemo(() => {
    const boundCodes = new Set(merchantPolicies.map((p) => p.channel_code).filter(Boolean) as string[]);
    return channels.filter((c) => c.env === 2 && boundCodes.has(c.channel_code));
  }, [merchantPolicies, channels]);

  const confirmIfProduction = (isProd: boolean, summary: string, action: () => Promise<void>) => {
    if (!isProd) {
      void action();
      return;
    }
    setProdConfirmSummary(summary);
    setPendingProdAction(() => action);
    setProdConfirmOpen(true);
  };

  // ── 模式 A：执行查余额 / 代收 / 代付 / 查单 ───────────────────────────────
  const handleDirectBalance = async () => {
    if (!selectedAccountCode) {
      setBalanceError('请先选择上游商户 (MID)');
      return;
    }
    setBalanceLoading(true);
    setBalanceError('');
    try {
      const res = await adminApi.refreshChannelBalance({
        channel_code: selectedChannelCode,
        account_code: selectedAccountCode,
        currency: balanceCurrency.trim().toUpperCase(),
      });
      setBalanceResult(res);
    } catch (err) {
      setBalanceError(err instanceof Error ? err.message : '查余额失败');
    } finally {
      setBalanceLoading(false);
    }
  };

  const executeDirectPayin = async () => {
    setDirectPayinLoading(true);
    setDirectPayinError('');
    try {
      const res = await adminApi.testChannelPayin({
        channel_code: selectedChannelCode,
        account_code: selectedAccountCode,
        method_code: directPayinForm.method_code.trim().toUpperCase(),
        country_code: directPayinForm.country_code.trim().toUpperCase(),
        currency: directPayinForm.currency.trim().toUpperCase(),
        amount: directPayinForm.amount.trim(),
        order_no: directPayinForm.order_no.trim() || undefined,
        return_url: directPayinForm.return_url.trim() || undefined,
        notify_url: directPayinForm.notify_url.trim() || undefined,
      });
      setDirectPayinResp(res);
      setDirectQueryForm({
        biz_type: 1,
        order_no: res.order_no || '',
        channel_order_no: res.result?.channel_order_no || '',
        currency: directPayinForm.currency.trim().toUpperCase(),
      });
    } catch (err) {
      setDirectPayinError(err instanceof Error ? err.message : '代收直连拨测失败');
    } finally {
      setDirectPayinLoading(false);
    }
  };

  const executeDirectPayout = async () => {
    setDirectPayoutLoading(true);
    setDirectPayoutError('');
    try {
      const res = await adminApi.testChannelPayout({
        channel_code: selectedChannelCode,
        account_code: selectedAccountCode,
        method_code: directPayoutForm.method_code.trim().toUpperCase(),
        country_code: directPayoutForm.country_code.trim().toUpperCase(),
        currency: directPayoutForm.currency.trim().toUpperCase(),
        amount: directPayoutForm.amount.trim(),
        order_no: directPayoutForm.order_no.trim() || undefined,
        bank_code: directPayoutForm.bank_code.trim(),
        account_no: directPayoutForm.account_no.trim(),
        account_name: directPayoutForm.account_name.trim(),
        notify_url: directPayoutForm.notify_url.trim() || undefined,
      });
      setDirectPayoutResp(res);
      setDirectQueryForm({
        biz_type: 2,
        order_no: res.order_no || '',
        channel_order_no: res.result?.channel_order_no || '',
        currency: directPayoutForm.currency.trim().toUpperCase(),
      });
    } catch (err) {
      setDirectPayoutError(err instanceof Error ? err.message : '代付直连拨测失败');
    } finally {
      setDirectPayoutLoading(false);
    }
  };

  const handleDirectQuery = async () => {
    if (!selectedAccountCode && !selectedChannelCode) {
      setDirectQueryError('请先选择上游通道和 MID');
      return;
    }
    if (!directQueryForm.order_no.trim() && !directQueryForm.channel_order_no.trim()) {
      setDirectQueryError('平台测试单号和上游通道单号至少填写一个');
      return;
    }
    setDirectQueryLoading(true);
    setDirectQueryError('');
    try {
      const res = await adminApi.testChannelQuery({
        biz_type: directQueryForm.biz_type,
        channel_code: selectedChannelCode,
        account_code: selectedAccountCode,
        order_no: directQueryForm.order_no.trim() || undefined,
        channel_order_no: directQueryForm.channel_order_no.trim() || undefined,
        currency: directQueryForm.currency.trim().toUpperCase(),
      });
      setDirectQueryResp(res);
    } catch (err) {
      setDirectQueryError(err instanceof Error ? err.message : '查单拨测失败');
    } finally {
      setDirectQueryLoading(false);
    }
  };

  // ── 模式 B：执行商户全链路测试与沙盒回调 ────────────────────────────────
  const executeMerchantTestOrder = async () => {
    setMchSubmitLoading(true);
    setMchError('');
    setMchSuccessNotice('');
    setMchTradeLog(null);
    try {
      if (merchantBizType === 1) {
        const res = await adminApi.testMerchantPayin({
          merchant_id: selectedMerchantId,
          app_id: mchPayinForm.app_id || undefined,
          method_code: mchPayinForm.method_code.trim().toUpperCase(),
          country_code: mchPayinForm.country_code.trim().toUpperCase(),
          currency: mchPayinForm.currency.trim().toUpperCase(),
          amount: mchPayinForm.amount.trim(),
          merchant_order_no: mchPayinForm.merchant_order_no.trim() || undefined,
          subject: mchPayinForm.subject.trim() || undefined,
          payer_name: mchPayinForm.payer_name.trim() || undefined,
          payer_email: mchPayinForm.payer_email.trim() || undefined,
          payer_phone: mchPayinForm.payer_phone.trim() || undefined,
          return_url: mchPayinForm.return_url.trim() || undefined,
          notify_url: mchPayinForm.notify_url.trim() || undefined,
        });
        setMchPayinOrder(res.order ?? null);
        setMchPayoutOrder(null);
        setMchPayoutConfirm(null);
        setMchOrderAdapterCode(res.adapter_code || '');
        setMchTradeLog(res.trade_log ?? null);
        setMchSuccessNotice(`商户全链路代收测试单已创建：${res.order?.order_no ?? '-'}`);
      } else {
        const res = await adminApi.testMerchantPayout({
          merchant_id: selectedMerchantId,
          app_id: mchPayoutForm.app_id || undefined,
          method_code: mchPayoutForm.method_code.trim().toUpperCase(),
          country_code: mchPayoutForm.country_code.trim().toUpperCase(),
          currency: mchPayoutForm.currency.trim().toUpperCase(),
          amount: mchPayoutForm.amount.trim(),
          merchant_order_no: mchPayoutForm.merchant_order_no.trim() || undefined,
          bank_code: mchPayoutForm.bank_code.trim() || undefined,
          bank_name: mchPayoutForm.bank_name.trim() || undefined,
          account_no: mchPayoutForm.account_no.trim(),
          account_name: mchPayoutForm.account_name.trim() || undefined,
          payee_type: mchPayoutForm.payee_type.trim() || undefined,
          payee_email: mchPayoutForm.payee_email.trim() || undefined,
          payee_phone: mchPayoutForm.payee_phone.trim() || undefined,
          notify_url: mchPayoutForm.notify_url.trim() || undefined,
          remark: mchPayoutForm.remark.trim() || undefined,
        });
        setMchPayoutOrder(res.order ?? null);
        setMchPayinOrder(null);
        setMchPayoutConfirm({ require_confirm: res.require_confirm, confirm_no: res.confirm_no });
        setMchOrderAdapterCode(res.adapter_code || '');
        setMchTradeLog(res.trade_log ?? null);
        const half = Number(mchPayoutForm.amount || '10') / 2;
        setPartialSuccessAmount(Number.isFinite(half) && half > 0 ? half.toFixed(2) : '1.00');
        setMchSuccessNotice(`商户全链路代付测试单已创建：${res.order?.order_no ?? '-'}`);
      }
    } catch (err) {
      setMchError(err instanceof Error ? err.message : '发起商户全链路测试失败');
    } finally {
      setMchSubmitLoading(false);
    }
  };

  const handleSyncMerchantOrder = async () => {
    const orderNo = merchantBizType === 1 ? mchPayinOrder?.order_no : mchPayoutOrder?.order_no;
    if (!orderNo) return;
    setMchSyncLoading(true);
    setMchError('');
    try {
      if (merchantBizType === 1) {
        const res = await adminApi.syncPayinOrder(orderNo);
        if (res.order) setMchPayinOrder(res.order);
        setMchSuccessNotice(res.transitioned ? '同步查单成功：订单状态已推进' : '同步查单完成：订单状态无变化');
      } else {
        const res = await adminApi.syncPayoutOrder(orderNo);
        if (res.order) setMchPayoutOrder(res.order);
        setMchSuccessNotice(res.transitioned ? '同步查单成功：订单状态已推进' : '同步查单完成：订单状态无变化');
      }
    } catch (err) {
      setMchError(err instanceof Error ? err.message : '同步查单失败');
    } finally {
      setMchSyncLoading(false);
    }
  };

  const handleSimulateSandbox = async (status: 'SUCCESS' | 'PARTIAL_SUCCESS' | 'FINAL_FAIL') => {
    const orderNo = merchantBizType === 1 ? mchPayinOrder?.order_no : mchPayoutOrder?.order_no;
    if (!orderNo) return;
    setMchCallbackLoading(true);
    setMchError('');
    try {
      const res = await adminApi.simulateSandboxCallback({
        biz_type: merchantBizType,
        order_no: orderNo,
        standard_status: status,
        success_amount: status === 'PARTIAL_SUCCESS' ? partialSuccessAmount.trim() : undefined,
      });
      if (merchantBizType === 1 && res.order) {
        setMchPayinOrder(res.order as PayinOrderInfo);
      } else if (merchantBizType === 2 && res.order) {
        setMchPayoutOrder(res.order as PayoutOrderInfo);
      }
      setMchSuccessNotice(
        res.transitioned
          ? `沙盒模拟回调 [${status}] 已生效，订单状态与账务已完成处理`
          : `模拟回调 [${status}] 已执行（订单可能已处于终态）`,
      );
    } catch (err) {
      setMchError(err instanceof Error ? err.message : '触发沙盒模拟回调失败');
    } finally {
      setMchCallbackLoading(false);
    }
  };

  const currentMchOrder = merchantBizType === 1 ? mchPayinOrder : mchPayoutOrder;
  const showSandboxCallbacks = !!currentMchOrder?.order_no && mchOrderAdapterCode === 'sandbox';

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="渠道与路由 · 联调测试台"
        title="通道测试"
        subtitle="支持不依赖商户的「通道直连拨测」（查余额 / 代收 / 代付 / 查单）与对齐真实业务的「商户全链路测试」（含沙盒一键模拟回调）。"
        actions={
          <Button variant="secondary" size="sm" onClick={loadBaseData} disabled={loadingBase}>
            <RefreshCw className={cn('h-3.5 w-3.5', loadingBase && 'animate-spin')} />
            刷新通道与商户
          </Button>
        }
      />

      {baseError && <Alert tone="red">{baseError}</Alert>}

      {/* 顶部模式切换器 */}
      <Card className="p-2 flex flex-col sm:flex-row gap-2">
        <button
          type="button"
          onClick={() => setMode('direct')}
          className={cn(
            'flex-1 flex items-center justify-between rounded-apple-pill px-5 py-3 text-left transition-colors border cursor-pointer',
            mode === 'direct'
              ? 'border-apple-ink bg-apple-ink text-apple-on-dark'
              : 'border-transparent bg-apple-surface-pearl text-apple-ink-muted-80 hover:bg-apple-canvas-parchment',
          )}
        >
          <div>
            <div className="text-sm font-semibold flex items-center gap-2">
              <FlaskConical className="h-4 w-4" />
              模式 A · 通道直连拨测
            </div>
            <div className={cn('text-xs mt-0.5', mode === 'direct' ? 'text-slate-300' : 'text-slate-500')}>
              直接按 上游通道 → MID 调 channel_rpc 验通，不落业务单、不动商户账本
            </div>
          </div>
          <Badge tone={mode === 'direct' ? 'cyan' : 'slate'}>直连验通</Badge>
        </button>

        <button
          type="button"
          onClick={() => setMode('merchant')}
          className={cn(
            'flex-1 flex items-center justify-between rounded-apple-pill px-5 py-3 text-left transition-colors border cursor-pointer',
            mode === 'merchant'
              ? 'border-apple-ink bg-apple-ink text-apple-on-dark'
              : 'border-transparent bg-apple-surface-pearl text-apple-ink-muted-80 hover:bg-apple-canvas-parchment',
          )}
        >
          <div>
            <div className="text-sm font-semibold flex items-center gap-2">
              <Play className="h-4 w-4" />
              模式 B · 商户全链路测试
            </div>
            <div className={cn('text-xs mt-0.5', mode === 'merchant' ? 'text-slate-300' : 'text-slate-500')}>
              走完整商户策略、路由选路、限额、计费、冻资下单与沙盒闭环回调
            </div>
          </div>
          <Badge tone={mode === 'merchant' ? 'green' : 'slate'}>全链路闭环</Badge>
        </button>
      </Card>

      {/* ═══════════════ 模式 A：通道直连拨测 ═══════════════ */}
      {mode === 'direct' && (
        <div className="space-y-5">
          {/* 1. 通道 & MID 选择区 */}
          <Card className="p-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-sm font-semibold text-slate-900">1. 选择被测上游通道与子商户 (MID)</div>
              {selectedChannel && (
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone={selectedChannel.env === 2 ? 'red' : 'cyan'} dot>
                    {selectedChannel.env === 2 ? 'Production 生产环境' : 'Sandbox 沙盒环境'}
                  </Badge>
                  <Badge tone="indigo">适配器: {selectedChannel.adapter_code}</Badge>
                  {selectedAccount && (
                    <Badge tone={selectedAccount.status === 1 ? 'green' : 'amber'}>
                      MID {selectedAccount.status === 1 ? '已启用' : '非启用状态'}
                    </Badge>
                  )}
                </div>
              )}
            </div>

            {selectedChannel?.env === 2 && (
              <Alert tone="red">
                <div className="flex items-center gap-2 font-medium">
                  <AlertTriangle className="h-4 w-4 shrink-0" />
                  <span>当前选中为 Production 生产通道！代收与代付拨测会真实请求上游生产环境，操作前请务必核对金额与账户。</span>
                </div>
              </Alert>
            )}

            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <Label required>上游通道 (Channel)</Label>
                <Select value={selectedChannelCode} onChange={(e) => handleSelectChannel(e.target.value)}>
                  <option value="">请选择上游通道</option>
                  {channels.map((ch) => (
                    <option key={ch.channel_code} value={ch.channel_code}>
                      {ch.channel_code} · {ch.channel_name} [{ch.env === 2 ? '生产' : '沙盒'} / {ch.adapter_code}]
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label required>上游商户账号 (MID)</Label>
                <Select
                  value={selectedAccountCode}
                  onChange={(e) => {
                    setSelectedAccountCode(e.target.value);
                    setBalanceResult(null);
                  }}
                >
                  <option value="">请选择上游商户 (MID)</option>
                  {channelAccounts.map((acc) => (
                    <option key={acc.account_code} value={acc.account_code}>
                      {acc.account_code} · {acc.account_name} (MID: {acc.mid || '-'})
                    </option>
                  ))}
                </Select>
              </div>
            </div>
          </Card>

          {/* 2. 动作子 Tab */}
          <Card className="p-5 space-y-5">
            <div className="flex flex-wrap items-center gap-2 border-b border-slate-200 pb-3">
              {[
                { key: 'balance', label: '查余额（连通性探测）', icon: Wallet },
                { key: 'payin', label: '代收下单拨测', icon: ArrowDownLeft },
                { key: 'payout', label: '代付下单拨测', icon: ArrowUpRight },
                { key: 'query', label: '主动查单拨测', icon: Search },
              ].map((t) => {
                const Icon = t.icon;
                const active = directTab === t.key;
                return (
                  <Button
                    key={t.key}
                    variant={active ? 'primary' : 'secondary'}
                    size="sm"
                    onClick={() => setDirectTab(t.key as DirectActionTab)}
                  >
                    <Icon className="h-3.5 w-3.5" />
                    {t.label}
                  </Button>
                );
              })}
            </div>

            {/* ── 子 Tab 1: 查余额 ── */}
            {directTab === 'balance' && (
              <div className="space-y-4">
                <div className="grid grid-cols-1 md:grid-cols-3 gap-4 items-end">
                  <div>
                    <Label required>查询币种</Label>
                    <Select value={balanceCurrency} onChange={(e) => setBalanceCurrency(e.target.value)}>
                      {directCurrencyOptions.map((c) => (
                        <option key={c} value={c}>
                          {c}
                        </option>
                      ))}
                    </Select>
                  </div>
                  <div className="md:col-span-2 flex items-center gap-3">
                    <Button onClick={handleDirectBalance} disabled={balanceLoading || !selectedAccountCode}>
                      <RefreshCw className={cn('h-4 w-4', balanceLoading && 'animate-spin')} />
                      {balanceLoading ? '正在请求上游查余额...' : '发起实时查余额'}
                    </Button>
                    <span className="text-xs text-slate-500">最轻量的 API 凭据与出口代理连通性测试</span>
                  </div>
                </div>

                {balanceError && <Alert tone="red">{balanceError}</Alert>}

                {balanceResult && (
                  <div className="rounded-xl border border-emerald-200 bg-emerald-50/40 p-4 space-y-3">
                    <div className="flex items-center justify-between">
                      <div className="flex items-center gap-2 text-sm font-semibold text-emerald-900">
                        <CheckCircle2 className="h-4 w-4 text-emerald-600" />
                        <span>查余额成功（{balanceResult.currency || balanceCurrency}）</span>
                      </div>
                      <div className="flex items-center gap-2">
                        {balanceResult.low_balance_alert && <Badge tone="red">低于告警阈值</Badge>}
                        <span className="text-xs text-slate-500">
                          刷新时间: {balanceResult.refreshed_at ? formatDateTime(balanceResult.refreshed_at) : '-'}
                        </span>
                      </div>
                    </div>
                    <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                      {[
                        { label: '可用余额', value: balanceResult.available },
                        { label: '冻结余额', value: balanceResult.frozen },
                        { label: '在途余额', value: balanceResult.pending },
                        { label: '总余额', value: balanceResult.total },
                      ].map((item) => (
                        <div key={item.label} className="rounded-lg border border-slate-200 bg-white px-3 py-2.5">
                          <div className="text-[11px] text-slate-500">{item.label}</div>
                          <div className="mt-0.5 text-base font-semibold font-mono text-slate-900">
                            {formatAmount(item.value || '0')} {balanceResult.currency || balanceCurrency}
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            )}

            {/* ── 子 Tab 2: 代收下单拨测 ── */}
            {directTab === 'payin' && (
              <div className="space-y-4">
                <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
                  <div className="lg:col-span-2">
                    <Label>已开通代收通道产品（快捷填充）</Label>
                    <Select
                      value={directPayinProductId}
                      onChange={(e) => {
                        const val = e.target.value;
                        setDirectPayinProductId(val);
                        const prod = payinProducts.find((p) => String(p.id) === val);
                        if (prod) {
                          setDirectPayinForm((prev) => ({
                            ...prev,
                            method_code: prod.method_code || '',
                            currency: prod.currency || prev.currency,
                            country_code: prod.country_code || '',
                          }));
                        }
                      }}
                      disabled={loadingProducts}
                    >
                      <option value="">
                        {payinProducts.length === 0 ? '当前 MID 暂无已开通代收产品（可下方手填测试）' : '选择已有代收产品以自动填充'}
                      </option>
                      {payinProducts.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.product_name || p.product_code} · {p.method_code} ({p.currency} / {p.country_code || '全球'})
                        </option>
                      ))}
                    </Select>
                  </div>
                  <div>
                    <Label required>支付方式码</Label>
                    <Input
                      value={directPayinForm.method_code}
                      onChange={(e) => setDirectPayinForm((prev) => ({ ...prev, method_code: e.target.value }))}
                      placeholder="如 APPLE_PAY / CARD / PIX"
                      list="channel-test-payin-methods"
                    />
                    <datalist id="channel-test-payin-methods">
                      {paymentMethods
                        .filter((m) => m.support_payin)
                        .map((m) => (
                          <option key={m.method_code} value={m.method_code}>
                            {m.name}
                          </option>
                        ))}
                    </datalist>
                  </div>
                  <div>
                    <Label required>交易币种</Label>
                    <Input
                      value={directPayinForm.currency}
                      onChange={(e) => setDirectPayinForm((prev) => ({ ...prev, currency: e.target.value.toUpperCase() }))}
                      placeholder="USD"
                      list="channel-test-currencies"
                    />
                    <datalist id="channel-test-currencies">
                      {directCurrencyOptions.map((c) => (
                        <option key={c} value={c} />
                      ))}
                    </datalist>
                  </div>
                  <div>
                    <Label required>测试金额</Label>
                    <Input
                      value={directPayinForm.amount}
                      onChange={(e) => setDirectPayinForm((prev) => ({ ...prev, amount: e.target.value }))}
                      placeholder="10.00"
                    />
                  </div>
                  <div>
                    <Label>国家码</Label>
                    <CountrySelect
                      value={directPayinForm.country_code}
                      onChange={(code) => setDirectPayinForm((prev) => ({ ...prev, country_code: code }))}
                      emptyLabel="默认 / 不限"
                    />
                  </div>
                  <div>
                    <Label>自定义测试单号（留空自动生成）</Label>
                    <Input
                      value={directPayinForm.order_no}
                      onChange={(e) => setDirectPayinForm((prev) => ({ ...prev, order_no: e.target.value }))}
                      placeholder="TEST_PI_..."
                    />
                  </div>
                  <div>
                    <Label>Return URL（可选）</Label>
                    <Input
                      value={directPayinForm.return_url}
                      onChange={(e) => setDirectPayinForm((prev) => ({ ...prev, return_url: e.target.value }))}
                      placeholder="https://example.com/return"
                    />
                  </div>
                </div>

                <div className="flex items-center gap-3">
                  <Button
                    variant={selectedChannel?.env === 2 ? 'danger' : 'primary'}
                    disabled={directPayinLoading || !selectedAccountCode}
                    onClick={() =>
                      confirmIfProduction(
                        selectedChannel?.env === 2,
                        `即将向生产通道 [${selectedChannelCode} / ${selectedAccountCode}] 发起直连代收下单测试：${directPayinForm.amount} ${directPayinForm.currency}（${directPayinForm.method_code}）。`,
                        executeDirectPayin,
                      )
                    }
                  >
                    <Play className="h-4 w-4" />
                    {directPayinLoading ? '正在调上游代收下单...' : '发起代收直连拨测'}
                  </Button>
                </div>

                {directPayinError && <Alert tone="red">{directPayinError}</Alert>}

                {directPayinResp && (
                  <div className="rounded-xl border border-slate-200 bg-white p-4 space-y-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-semibold text-slate-900">代收拨测返回</span>
                        <Badge tone={statusBadgeTone(directPayinResp.result?.standard_status)} dot>
                          {directPayinResp.result?.standard_status || 'UNKNOWN'}
                        </Badge>
                        {directPayinResp.result?.upstream_ms !== undefined && (
                          <Badge tone="slate">{directPayinResp.result.upstream_ms}ms</Badge>
                        )}
                      </div>
                      <div className="flex items-center gap-2">
                        {directPayinResp.result?.pay_url && (
                          <a
                            href={directPayinResp.result.pay_url}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex items-center gap-1.5 rounded-apple-pill bg-apple-primary px-3.5 py-1.5 text-xs font-semibold text-apple-on-primary hover:bg-apple-primary-focus active:scale-95 transition-all"
                          >
                            <ExternalLink className="h-3.5 w-3.5" />
                            打开收银台链接
                          </a>
                        )}
                        <Button variant="secondary" size="sm" onClick={() => setDirectTab('query')}>
                          <Search className="h-3.5 w-3.5" />
                          去查单拨测
                        </Button>
                      </div>
                    </div>

                    <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3 text-xs">
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">平台测试单号</div>
                        <div className="mt-0.5 font-mono font-medium text-slate-900 break-all">{directPayinResp.order_no}</div>
                      </div>
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">上游单号</div>
                        <div className="mt-0.5 font-mono font-medium text-slate-900 break-all">
                          {directPayinResp.result?.channel_order_no || '-'}
                        </div>
                      </div>
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">原始状态码 / 标准码</div>
                        <div className="mt-0.5 font-mono text-slate-800">
                          {directPayinResp.result?.raw_code || '-'} / {directPayinResp.result?.std_code || '-'}
                        </div>
                      </div>
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">上游说明</div>
                        <div className="mt-0.5 text-slate-800 break-all">{directPayinResp.result?.raw_message || '-'}</div>
                      </div>
                    </div>

                    {directPayinResp.result?.pay_url && (
                      <div className="rounded-lg border border-sky-200 bg-sky-50 px-3 py-2 text-xs text-sky-900 break-all">
                        收银台 URL: <span className="font-mono">{directPayinResp.result.pay_url}</span>
                      </div>
                    )}

                    <TradeLogPanel log={directPayinResp.trade_log} />
                  </div>
                )}
              </div>
            )}

            {/* ── 子 Tab 3: 代付下单拨测 ── */}
            {directTab === 'payout' && (
              <div className="space-y-4">
                <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
                  <div className="lg:col-span-2">
                    <Label>已开通代付通道产品（快捷填充）</Label>
                    <Select
                      value={directPayoutProductId}
                      onChange={(e) => {
                        const val = e.target.value;
                        setDirectPayoutProductId(val);
                        const prod = payoutProducts.find((p) => String(p.id) === val);
                        if (prod) {
                          setDirectPayoutForm((prev) => ({
                            ...prev,
                            method_code: prod.method_code || '',
                            currency: prod.currency || prev.currency,
                            country_code: prod.country_code || '',
                          }));
                        }
                      }}
                      disabled={loadingProducts}
                    >
                      <option value="">
                        {payoutProducts.length === 0 ? '当前 MID 暂无已开通代付产品（可下方手填测试）' : '选择已有代付产品以自动填充'}
                      </option>
                      {payoutProducts.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.product_name || p.product_code} · {p.method_code} ({p.currency} / {p.country_code || '全球'})
                        </option>
                      ))}
                    </Select>
                  </div>
                  <div>
                    <Label required>代付方式码</Label>
                    <Input
                      value={directPayoutForm.method_code}
                      onChange={(e) => setDirectPayoutForm((prev) => ({ ...prev, method_code: e.target.value }))}
                      placeholder="如 BANK_TRANSFER / PAYPAL / ACH"
                      list="channel-test-payout-methods"
                    />
                    <datalist id="channel-test-payout-methods">
                      {paymentMethods
                        .filter((m) => m.support_payout)
                        .map((m) => (
                          <option key={m.method_code} value={m.method_code}>
                            {m.name}
                          </option>
                        ))}
                    </datalist>
                  </div>
                  <div>
                    <Label required>代付币种</Label>
                    <Input
                      value={directPayoutForm.currency}
                      onChange={(e) => setDirectPayoutForm((prev) => ({ ...prev, currency: e.target.value.toUpperCase() }))}
                      placeholder="USD"
                      list="channel-test-currencies"
                    />
                  </div>
                  <div>
                    <Label required>代付金额</Label>
                    <Input
                      value={directPayoutForm.amount}
                      onChange={(e) => setDirectPayoutForm((prev) => ({ ...prev, amount: e.target.value }))}
                      placeholder="10.00"
                    />
                  </div>
                  <div>
                    <Label>国家码</Label>
                    <CountrySelect
                      value={directPayoutForm.country_code}
                      onChange={(code) => setDirectPayoutForm((prev) => ({ ...prev, country_code: code }))}
                      emptyLabel="默认 / 不限"
                    />
                  </div>
                  <div>
                    <Label>收款账号 / 卡号 / 邮箱</Label>
                    <Input
                      value={directPayoutForm.account_no}
                      onChange={(e) => setDirectPayoutForm((prev) => ({ ...prev, account_no: e.target.value }))}
                      placeholder="6222020000001234"
                    />
                  </div>
                  <div>
                    <Label>收款人姓名</Label>
                    <Input
                      value={directPayoutForm.account_name}
                      onChange={(e) => setDirectPayoutForm((prev) => ({ ...prev, account_name: e.target.value }))}
                      placeholder="Test Receiver"
                    />
                  </div>
                  <div>
                    <Label>平台标准银行码</Label>
                    <Input
                      value={directPayoutForm.bank_code}
                      onChange={(e) => setDirectPayoutForm((prev) => ({ ...prev, bank_code: e.target.value }))}
                      placeholder="TEST_BANK"
                    />
                  </div>
                  <div>
                    <Label>自定义测试单号（留空自动生成）</Label>
                    <Input
                      value={directPayoutForm.order_no}
                      onChange={(e) => setDirectPayoutForm((prev) => ({ ...prev, order_no: e.target.value }))}
                      placeholder="TEST_PO_..."
                    />
                  </div>
                </div>

                <div className="flex items-center gap-3">
                  <Button
                    variant={selectedChannel?.env === 2 ? 'danger' : 'primary'}
                    disabled={directPayoutLoading || !selectedAccountCode}
                    onClick={() =>
                      confirmIfProduction(
                        selectedChannel?.env === 2,
                        `警告：即将向生产通道 [${selectedChannelCode} / ${selectedAccountCode}] 发起直连代付出款请求：${directPayoutForm.amount} ${directPayoutForm.currency} → ${directPayoutForm.account_no}！`,
                        executeDirectPayout,
                      )
                    }
                  >
                    <Play className="h-4 w-4" />
                    {directPayoutLoading ? '正在调上游代付下单...' : '发起代付直连拨测'}
                  </Button>
                </div>

                {directPayoutError && <Alert tone="red">{directPayoutError}</Alert>}

                {directPayoutResp && (
                  <div className="rounded-xl border border-slate-200 bg-white p-4 space-y-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-semibold text-slate-900">代付拨测返回</span>
                        <Badge tone={statusBadgeTone(directPayoutResp.result?.standard_status)} dot>
                          {directPayoutResp.result?.standard_status || 'UNKNOWN'}
                        </Badge>
                        {directPayoutResp.result?.upstream_ms !== undefined && (
                          <Badge tone="slate">{directPayoutResp.result.upstream_ms}ms</Badge>
                        )}
                      </div>
                      <div className="flex items-center gap-2">
                        {directPayoutResp.result?.claim_url && (
                          <a
                            href={directPayoutResp.result.claim_url}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex items-center gap-1.5 rounded-apple-pill bg-apple-primary px-3.5 py-1.5 text-xs font-semibold text-apple-on-primary hover:bg-apple-primary-focus active:scale-95 transition-all"
                          >
                            <ExternalLink className="h-3.5 w-3.5" />
                            打开领取链接
                          </a>
                        )}
                        <Button variant="secondary" size="sm" onClick={() => setDirectTab('query')}>
                          <Search className="h-3.5 w-3.5" />
                          去查单拨测
                        </Button>
                      </div>
                    </div>

                    <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3 text-xs">
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">平台测试单号</div>
                        <div className="mt-0.5 font-mono font-medium text-slate-900 break-all">{directPayoutResp.order_no}</div>
                      </div>
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">上游单号</div>
                        <div className="mt-0.5 font-mono font-medium text-slate-900 break-all">
                          {directPayoutResp.result?.channel_order_no || '-'}
                        </div>
                      </div>
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">映射银行码 / 参考号</div>
                        <div className="mt-0.5 font-mono text-slate-800">
                          {directPayoutResp.result?.mapped_bank_code || '-'} / {directPayoutResp.result?.bank_reference_no || '-'}
                        </div>
                      </div>
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">原始码 / 说明</div>
                        <div className="mt-0.5 text-slate-800 break-all">
                          {directPayoutResp.result?.raw_code || '-'} {directPayoutResp.result?.raw_message || ''}
                        </div>
                      </div>
                    </div>

                    <TradeLogPanel log={directPayoutResp.trade_log} />
                  </div>
                )}
              </div>
            )}

            {/* ── 子 Tab 4: 主动查单拨测 ── */}
            {directTab === 'query' && (
              <div className="space-y-4">
                <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                  <div>
                    <Label required>业务类型</Label>
                    <Select
                      value={directQueryForm.biz_type}
                      onChange={(e) =>
                        setDirectQueryForm((prev) => ({ ...prev, biz_type: Number(e.target.value) as 1 | 2 }))
                      }
                    >
                      <option value={1}>1 · 代收 (PayIn)</option>
                      <option value={2}>2 · 代付 (PayOut)</option>
                    </Select>
                  </div>
                  <div>
                    <Label>平台测试单号 (order_no)</Label>
                    <Input
                      value={directQueryForm.order_no}
                      onChange={(e) => setDirectQueryForm((prev) => ({ ...prev, order_no: e.target.value }))}
                      placeholder="TEST_PI_... 或实际单号"
                    />
                  </div>
                  <div>
                    <Label>上游单号 (channel_order_no)</Label>
                    <Input
                      value={directQueryForm.channel_order_no}
                      onChange={(e) => setDirectQueryForm((prev) => ({ ...prev, channel_order_no: e.target.value }))}
                      placeholder="SBX_PI_... 或上游返回单号"
                    />
                  </div>
                  <div>
                    <Label>币种（部分通道必填）</Label>
                    <Input
                      value={directQueryForm.currency}
                      onChange={(e) => setDirectQueryForm((prev) => ({ ...prev, currency: e.target.value.toUpperCase() }))}
                      placeholder="USD"
                    />
                  </div>
                </div>

                <Button onClick={handleDirectQuery} disabled={directQueryLoading || !selectedAccountCode}>
                  <Search className="h-4 w-4" />
                  {directQueryLoading ? '正在向上游查单...' : '发起上游查单拨测'}
                </Button>

                {directQueryError && <Alert tone="red">{directQueryError}</Alert>}

                {directQueryResp && (
                  <div className="rounded-xl border border-slate-200 bg-white p-4 space-y-3">
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-semibold text-slate-900">
                        {directQueryResp.biz_type === 1 ? '代收查单结果' : '代付查单结果'}
                      </span>
                      <Badge tone={statusBadgeTone(directQueryResp.result?.standard_status)} dot>
                        {directQueryResp.result?.standard_status || 'UNKNOWN'}
                      </Badge>
                    </div>
                    <div className="grid grid-cols-1 md:grid-cols-3 gap-3 text-xs">
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">上游单号</div>
                        <div className="mt-0.5 font-mono text-slate-900">{directQueryResp.result?.channel_order_no || '-'}</div>
                      </div>
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">成功/失败金额（代付）</div>
                        <div className="mt-0.5 font-mono text-slate-900">
                          {directQueryResp.result?.success_amount || '-'} / {directQueryResp.result?.failed_amount || '-'}
                        </div>
                      </div>
                      <div className="rounded-lg bg-slate-50 p-2.5">
                        <div className="text-slate-500">原始码 / 说明</div>
                        <div className="mt-0.5 text-slate-800 break-all">
                          {directQueryResp.result?.raw_code || '-'} {directQueryResp.result?.raw_message || ''}
                        </div>
                      </div>
                    </div>
                    <TradeLogPanel log={directQueryResp.trade_log} />
                  </div>
                )}
              </div>
            )}
          </Card>
        </div>
      )}

      {/* ═══════════════ 模式 B：商户全链路测试 ═══════════════ */}
      {mode === 'merchant' && (
        <div className="space-y-5">
          <Alert tone="amber">
            <div className="flex items-start gap-2">
              <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" />
              <div>
                <div className="font-medium">建议使用测试商户进行全链路测试</div>
                <div className="text-xs mt-0.5 text-amber-800/90">
                  模式 B 会经过完整的「商户校验 → 通道策略与智能选路 → 产品限额 → 手续费试算 → 真实落单」。代付测试将真实冻结并扣减所选商户余额；测试单均可通过订单列表及下方工具追踪。
                </div>
              </div>
            </div>
          </Alert>

          <Card className="p-5 space-y-5">
            {/* 商户与业务类型选择 */}
            <div className="grid grid-cols-1 md:grid-cols-3 gap-4 items-end">
              <div>
                <Label>筛选商户</Label>
                <Input
                  value={merchantKeyword}
                  onChange={(e) => setMerchantKeyword(e.target.value)}
                  placeholder="输入商户号 / 名称关键字"
                />
              </div>
              <div>
                <Label required>测试商户</Label>
                <Select
                  value={selectedMerchantId || ''}
                  onChange={(e) => setSelectedMerchantId(Number(e.target.value))}
                >
                  <option value="">请选择商户</option>
                  {filteredMerchants.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.merchant_no} · {m.merchant_name} ({m.currencies?.join('/') || '未开币种'})
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label required>测试业务类型</Label>
                <div className="flex gap-2">
                  <Button
                    className="flex-1"
                    variant={merchantBizType === 1 ? 'primary' : 'secondary'}
                    onClick={() => {
                      setMerchantBizType(1);
                      setMchError('');
                      setMchSuccessNotice('');
                    }}
                  >
                    <ArrowDownLeft className="h-4 w-4" />
                    代收 PayIn
                  </Button>
                  <Button
                    className="flex-1"
                    variant={merchantBizType === 2 ? 'primary' : 'secondary'}
                    onClick={() => {
                      setMerchantBizType(2);
                      setMchError('');
                      setMchSuccessNotice('');
                    }}
                  >
                    <ArrowUpRight className="h-4 w-4" />
                    代付 PayOut
                  </Button>
                </div>
              </div>
            </div>

            {selectedMerchant && (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-4 py-2.5 text-xs text-slate-600">
                <div className="flex flex-wrap items-center gap-2">
                  <span>当前商户：{selectedMerchant.merchant_no} · {selectedMerchant.merchant_name}</span>
                  <Badge tone={merchantBizType === 1 ? (selectedMerchant.payin_enabled ? 'green' : 'red') : (selectedMerchant.payout_enabled ? 'green' : 'red')}>
                    {merchantBizType === 1
                      ? selectedMerchant.payin_enabled ? '代收权限已开启' : '代收权限未开启'
                      : selectedMerchant.payout_enabled ? '代付权限已开启' : '代付权限未开启'}
                  </Badge>
                  <Badge tone="slate">已绑应用 {merchantApps.length} 个</Badge>
                  <Badge tone="slate">已绑通道策略 {merchantPolicies.length} 条</Badge>
                  {merchantBoundProdChannels.length > 0 && (
                    <Badge tone="red">含生产通道：{merchantBoundProdChannels.map((c) => c.channel_code).join(', ')}</Badge>
                  )}
                </div>
                <Link to="/access" className="text-sky-700 hover:underline font-medium">
                  前往接入安全与产品配置 →
                </Link>
              </div>
            )}

            {/* 已开通商户产品快捷选择 */}
            <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
              <div className="lg:col-span-2">
                <Label>商户已开通{merchantBizType === 1 ? '代收' : '代付'}产品（快捷填充）</Label>
                <Select
                  value={selectedMerchantProductId}
                  onChange={(e) => {
                    const val = e.target.value;
                    setSelectedMerchantProductId(val);
                    const prod = merchantProducts.find((p) => String(p.id) === val);
                    if (prod) {
                      if (merchantBizType === 1) {
                        setMchPayinForm((prev) => ({
                          ...prev,
                          app_id: prod.app_id || 0,
                          method_code: prod.method_code,
                          currency: prod.currency,
                          country_code: prod.country_code || '',
                        }));
                      } else {
                        setMchPayoutForm((prev) => ({
                          ...prev,
                          app_id: prod.app_id || 0,
                          method_code: prod.method_code,
                          currency: prod.currency,
                          country_code: prod.country_code || '',
                        }));
                      }
                    }
                  }}
                  disabled={loadingMerchantDeps}
                >
                  <option value="">
                    {merchantProducts.length === 0 ? '该商户暂无已开通对应产品（请先在接入安全开通）' : '选择已开通商户产品'}
                  </option>
                  {merchantProducts.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.method_code} · {p.currency} · {p.country_code || '全球不限'} (App ID: {p.app_id || '全部'})
                    </option>
                  ))}
                </Select>
              </div>

              {merchantBizType === 1 ? (
                <>
                  <div>
                    <Label required>支付方式码</Label>
                    <Input
                      value={mchPayinForm.method_code}
                      onChange={(e) => setMchPayinForm((prev) => ({ ...prev, method_code: e.target.value }))}
                      placeholder="APPLE_PAY"
                    />
                  </div>
                  <div>
                    <Label required>交易币种</Label>
                    <Input
                      value={mchPayinForm.currency}
                      onChange={(e) => setMchPayinForm((prev) => ({ ...prev, currency: e.target.value.toUpperCase() }))}
                      placeholder="USD"
                    />
                  </div>
                  <div>
                    <Label required>充值金额</Label>
                    <Input
                      value={mchPayinForm.amount}
                      onChange={(e) => setMchPayinForm((prev) => ({ ...prev, amount: e.target.value }))}
                      placeholder="10.00"
                    />
                  </div>
                  <div>
                    <Label>国家码</Label>
                    <CountrySelect
                      value={mchPayinForm.country_code}
                      onChange={(code) => setMchPayinForm((prev) => ({ ...prev, country_code: code }))}
                      emptyLabel="全球不限 / 默认"
                    />
                  </div>
                  <div>
                    <Label>付款人姓名</Label>
                    <Input
                      value={mchPayinForm.payer_name}
                      onChange={(e) => setMchPayinForm((prev) => ({ ...prev, payer_name: e.target.value }))}
                    />
                  </div>
                  <div>
                    <Label>付款人邮箱</Label>
                    <Input
                      value={mchPayinForm.payer_email}
                      onChange={(e) => setMchPayinForm((prev) => ({ ...prev, payer_email: e.target.value }))}
                    />
                  </div>
                  <div>
                    <Label>付款人电话</Label>
                    <Input
                      value={mchPayinForm.payer_phone}
                      onChange={(e) => setMchPayinForm((prev) => ({ ...prev, payer_phone: e.target.value }))}
                    />
                  </div>
                  <div>
                    <Label>订单标题 (subject)</Label>
                    <Input
                      value={mchPayinForm.subject}
                      onChange={(e) => setMchPayinForm((prev) => ({ ...prev, subject: e.target.value }))}
                    />
                  </div>
                  <div>
                    <Label>商户单号（留空自动生成）</Label>
                    <Input
                      value={mchPayinForm.merchant_order_no}
                      onChange={(e) => setMchPayinForm((prev) => ({ ...prev, merchant_order_no: e.target.value }))}
                      placeholder="TEST_MCH_PI_..."
                    />
                  </div>
                </>
              ) : (
                <>
                  <div>
                    <Label required>代付方式码</Label>
                    <Input
                      value={mchPayoutForm.method_code}
                      onChange={(e) => setMchPayoutForm((prev) => ({ ...prev, method_code: e.target.value }))}
                      placeholder="BANK_TRANSFER"
                    />
                  </div>
                  <div>
                    <Label required>代付币种</Label>
                    <Input
                      value={mchPayoutForm.currency}
                      onChange={(e) => setMchPayoutForm((prev) => ({ ...prev, currency: e.target.value.toUpperCase() }))}
                      placeholder="USD"
                    />
                  </div>
                  <div>
                    <Label required>代付金额</Label>
                    <Input
                      value={mchPayoutForm.amount}
                      onChange={(e) => setMchPayoutForm((prev) => ({ ...prev, amount: e.target.value }))}
                      placeholder="10.00"
                    />
                  </div>
                  <div>
                    <Label>国家码</Label>
                    <CountrySelect
                      value={mchPayoutForm.country_code}
                      onChange={(code) => setMchPayoutForm((prev) => ({ ...prev, country_code: code }))}
                      emptyLabel="全球不限 / 默认"
                    />
                  </div>
                  <div>
                    <Label required>收款账号</Label>
                    <Input
                      value={mchPayoutForm.account_no}
                      onChange={(e) => setMchPayoutForm((prev) => ({ ...prev, account_no: e.target.value }))}
                    />
                  </div>
                  <div>
                    <Label>收款人姓名</Label>
                    <Input
                      value={mchPayoutForm.account_name}
                      onChange={(e) => setMchPayoutForm((prev) => ({ ...prev, account_name: e.target.value }))}
                    />
                  </div>
                  <div>
                    <Label>银行编码</Label>
                    <Input
                      value={mchPayoutForm.bank_code}
                      onChange={(e) => setMchPayoutForm((prev) => ({ ...prev, bank_code: e.target.value }))}
                    />
                  </div>
                  <div>
                    <Label>银行名称</Label>
                    <Input
                      value={mchPayoutForm.bank_name}
                      onChange={(e) => setMchPayoutForm((prev) => ({ ...prev, bank_name: e.target.value }))}
                    />
                  </div>
                  <div>
                    <Label>收款人邮箱</Label>
                    <Input
                      value={mchPayoutForm.payee_email}
                      onChange={(e) => setMchPayoutForm((prev) => ({ ...prev, payee_email: e.target.value }))}
                    />
                  </div>
                  <div>
                    <Label>商户单号（留空自动生成）</Label>
                    <Input
                      value={mchPayoutForm.merchant_order_no}
                      onChange={(e) => setMchPayoutForm((prev) => ({ ...prev, merchant_order_no: e.target.value }))}
                      placeholder="TEST_MCH_PO_..."
                    />
                  </div>
                </>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-3">
              <Button
                variant={merchantBoundProdChannels.length > 0 ? 'danger' : 'primary'}
                disabled={mchSubmitLoading || !selectedMerchantId}
                onClick={() => {
                  const hasProd = merchantBoundProdChannels.length > 0;
                  const form = merchantBizType === 1 ? mchPayinForm : mchPayoutForm;
                  confirmIfProduction(
                    hasProd,
                    `当前商户 [${selectedMerchant?.merchant_no}] 已绑定生产通道（${merchantBoundProdChannels
                      .map((c) => c.channel_code)
                      .join(', ')}），全链路测试可能路由到生产环境并产生真实交易！确认继续：${form.amount} ${form.currency}（${form.method_code}）？`,
                    executeMerchantTestOrder,
                  );
                }}
              >
                <Play className="h-4 w-4" />
                {mchSubmitLoading
                  ? '正在执行全链路下单...'
                  : merchantBizType === 1
                    ? '发起商户代收全链路测试'
                    : '发起商户代付全链路测试'}
              </Button>
            </div>

            {mchError && <Alert tone="red">{mchError}</Alert>}
            {mchSuccessNotice && <Alert tone="green">{mchSuccessNotice}</Alert>}

            {/* 模式 B 测试单结果区 */}
            {currentMchOrder && (
              <div className="rounded-xl border border-slate-200 bg-white p-4 space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-semibold text-slate-900">
                      {merchantBizType === 1 ? '代收全链路测试订单' : '代付全链路测试订单'}
                    </span>
                    <Badge tone={orderStatusMeta(merchantBizType, currentMchOrder.status).tone} dot>
                      {orderStatusMeta(merchantBizType, currentMchOrder.status).label}
                    </Badge>
                    {mchOrderAdapterCode && (
                      <Badge tone={mchOrderAdapterCode === 'sandbox' ? 'cyan' : 'indigo'}>
                        适配器: {mchOrderAdapterCode}
                      </Badge>
                    )}
                    {mchPayoutConfirm?.require_confirm && (
                      <Badge tone="amber">触发二次确认: {mchPayoutConfirm.confirm_no || '-'}</Badge>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    {merchantBizType === 1 && (currentMchOrder as PayinOrderInfo).pay_url && (
                      <a
                        href={(currentMchOrder as PayinOrderInfo).pay_url}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1.5 rounded-apple-pill bg-apple-primary px-3.5 py-1.5 text-xs font-semibold text-apple-on-primary hover:bg-apple-primary-focus active:scale-95 transition-all"
                      >
                        <ExternalLink className="h-3.5 w-3.5" />
                        打开收银台链接
                      </a>
                    )}
                    {merchantBizType === 2 && (currentMchOrder as PayoutOrderInfo).draw_url && (
                      <a
                        href={(currentMchOrder as PayoutOrderInfo).draw_url}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1.5 rounded-apple-pill bg-apple-primary px-3.5 py-1.5 text-xs font-semibold text-apple-on-primary hover:bg-apple-primary-focus active:scale-95 transition-all"
                      >
                        <ExternalLink className="h-3.5 w-3.5" />
                        打开领取链接
                      </a>
                    )}
                    <Button variant="secondary" size="sm" onClick={handleSyncMerchantOrder} disabled={mchSyncLoading}>
                      <RefreshCw className={cn('h-3.5 w-3.5', mchSyncLoading && 'animate-spin')} />
                      同步查单
                    </Button>
                  </div>
                </div>

                <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3 text-xs">
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <div className="text-slate-500">平台订单号</div>
                    <div className="mt-0.5 font-mono font-medium text-slate-900 break-all">{currentMchOrder.order_no}</div>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <div className="text-slate-500">商户订单号</div>
                    <div className="mt-0.5 font-mono text-slate-800 break-all">{currentMchOrder.merchant_order_no}</div>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <div className="text-slate-500">命中通道 / MID</div>
                    <div className="mt-0.5 font-mono text-slate-900 break-all">
                      {currentMchOrder.channel_code || '-'} / {currentMchOrder.account_code || '-'}
                    </div>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <div className="text-slate-500">上游单号</div>
                    <div className="mt-0.5 font-mono text-slate-800 break-all">{currentMchOrder.channel_order_no || '-'}</div>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <div className="text-slate-500">交易金额 / 商户手续费</div>
                    <div className="mt-0.5 font-mono text-slate-900">
                      {merchantBizType === 1
                        ? (currentMchOrder as PayinOrderInfo).amount
                        : (currentMchOrder as PayoutOrderInfo).apply_amount}{' '}
                      {currentMchOrder.currency} / 手续费 {currentMchOrder.merchant_fee || '0'}
                    </div>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5">
                    <div className="text-slate-500">支付方式 / 国家</div>
                    <div className="mt-0.5 font-mono text-slate-800">
                      {currentMchOrder.method_code} · {currentMchOrder.country_code || '全球'}
                    </div>
                  </div>
                  <div className="rounded-lg bg-slate-50 p-2.5 lg:col-span-2">
                    <div className="text-slate-500">错误码 / 失败说明</div>
                    <div className="mt-0.5 text-slate-800 break-all">
                      {currentMchOrder.std_error_code || currentMchOrder.fail_reason
                        ? `${currentMchOrder.std_error_code || ''} ${currentMchOrder.fail_reason || ''}`
                        : '-'}
                    </div>
                  </div>
                </div>

                {/* 沙盒一键模拟回调条（仅 adapter_code === 'sandbox' 展示） */}
                {showSandboxCallbacks && (
                  <div className="rounded-xl border border-sky-200 bg-sky-50/70 p-4 space-y-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div>
                        <div className="text-xs font-semibold text-sky-900">沙盒闭环联调 · 一键模拟上游异步回调</div>
                        <div className="text-[11px] text-sky-700 mt-0.5">
                          直接驱动真实订单状态机与账本结算/解冻/部分成功退回，仅沙盒通道订单可用。
                        </div>
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        <Button
                          size="sm"
                          disabled={mchCallbackLoading}
                          onClick={() => handleSimulateSandbox('SUCCESS')}
                        >
                          <CheckCircle2 className="h-3.5 w-3.5" />
                          模拟{merchantBizType === 1 ? '支付' : '代付'}成功
                        </Button>
                        {merchantBizType === 2 && (
                          <div className="inline-flex items-center gap-1.5 rounded-lg border border-amber-300 bg-white px-2 py-1">
                            <input
                              type="text"
                              value={partialSuccessAmount}
                              onChange={(e) => setPartialSuccessAmount(e.target.value)}
                              className="w-20 text-xs font-mono text-slate-900 focus:outline-none"
                              placeholder="成功金额"
                            />
                            <Button
                              size="sm"
                              variant="secondary"
                              disabled={mchCallbackLoading}
                              onClick={() => handleSimulateSandbox('PARTIAL_SUCCESS')}
                            >
                              模拟部分成功
                            </Button>
                          </div>
                        )}
                        <Button
                          size="sm"
                          variant="danger"
                          disabled={mchCallbackLoading}
                          onClick={() => handleSimulateSandbox('FINAL_FAIL')}
                        >
                          <XCircle className="h-3.5 w-3.5" />
                          模拟失败
                        </Button>
                      </div>
                    </div>
                  </div>
                )}

                <TradeLogPanel log={mchTradeLog} />
              </div>
            )}
          </Card>
        </div>
      )}

      {/* 生产通道安全二次确认弹窗 */}
      <Modal
        open={prodConfirmOpen}
        onClose={() => {
          setProdConfirmOpen(false);
          setPendingProdAction(null);
        }}
        title="生产环境通道测试警告"
        subtitle="请再次确认金额与收付款参数"
        badge={<Badge tone="red">Production 高风险操作</Badge>}
        footer={
          <>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setProdConfirmOpen(false);
                setPendingProdAction(null);
              }}
            >
              取消
            </Button>
            <Button
              variant="danger"
              size="sm"
              onClick={() => {
                const fn = pendingProdAction;
                setProdConfirmOpen(false);
                setPendingProdAction(null);
                if (fn) void fn();
              }}
            >
              确认发起生产测试
            </Button>
          </>
        }
      >
        <Alert tone="red">
          <div className="space-y-1.5">
            <div className="font-semibold">当前涉及 Production（生产）上游通道！</div>
            <div className="text-sm leading-relaxed">{prodConfirmSummary}</div>
          </div>
        </Alert>
      </Modal>
    </div>
  );
}
