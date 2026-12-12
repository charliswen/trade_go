import { useCallback, useEffect, useMemo, useState } from 'react';

interface CheckoutSession {
  order_no: string;
  merchant_order_no?: string;
  merchant_no?: string;
  subject?: string;
  method_code: string;
  country_code?: string;
  currency: string;
  amount: string;
  trade_mode?: number;
  status: number;
  status_name: string;
  hosted_redirect_url?: string;
  return_url?: string;
  is_sandbox?: boolean;
  expired_at?: string;
  created_at?: string;
  paid_at?: string;
  fail_reason?: string;
}

type Lang = 'zh' | 'en';

const COPY: Record<
  Lang,
  {
    brand: string;
    title: string;
    subtitle: string;
    orderNo: string;
    merchantOrderNo: string;
    method: string;
    tradeMode: string;
    sale: string;
    preauth: string;
    expiresIn: string;
    expired: string;
    proceedHosted: string;
    returnMerchant: string;
    refreshStatus: string;
    pciNoticeTitle: string;
    pciNoticeBody: string;
    missingOrderTitle: string;
    missingOrderBody: string;
    loading: string;
    sandboxTag: string;
    statusLabels: Record<number, string>;
  }
> = {
  zh: {
    brand: 'TradeGo Secure Checkout',
    title: '安全收银台',
    subtitle: '订单摘要核对与 PCI DSS L1 持牌机构托管支付跳转',
    orderNo: '平台订单号',
    merchantOrderNo: '商户订单号',
    method: '支付方式',
    tradeMode: '交易模式',
    sale: '直接扣款 (SALE)',
    preauth: '预授权冻结 (AUTH_ONLY)',
    expiresIn: '剩余支付时间',
    expired: '订单已超时关闭',
    proceedHosted: '前往 PCI L1 托管收银台完成支付',
    returnMerchant: '返回商户页面',
    refreshStatus: '刷新支付状态',
    pciNoticeTitle: '零卡号表单 · 托管安全保障',
    pciNoticeBody:
      '本页面遵循 PCI DSS v4.0.1（Req 6.4.3 / 11.6.1）受严格 CSP 与 SHA-384 SRI 保护，绝不采集银行卡号或安全码；您的支付凭据将直接在持牌收单机构加密环境中完成验证。',
    missingOrderTitle: '未指定有效支付订单',
    missingOrderBody: '请通过商户发起支付后生成的专属收银台链接（如 /pay/PI... 或 ?order_no=PI...）访问本页。',
    loading: '正在安全加载订单会话…',
    sandboxTag: '沙盒测试环境',
    statusLabels: {
      1: '待发起支付',
      2: '支付处理中',
      3: '预授权已冻结（待请款）',
      4: '支付成功',
      5: '支付失败',
      6: '已关闭 / 超时',
      7: '风控拦截',
      8: '预授权已撤销',
    },
  },
  en: {
    brand: 'TradeGo Secure Checkout',
    title: 'Secure Checkout',
    subtitle: 'Order verification & PCI DSS L1 hosted payment redirect',
    orderNo: 'Platform Order',
    merchantOrderNo: 'Merchant Order',
    method: 'Payment Method',
    tradeMode: 'Trade Mode',
    sale: 'Direct Charge (SALE)',
    preauth: 'Pre-Authorization (AUTH_ONLY)',
    expiresIn: 'Expires in',
    expired: 'Order expired',
    proceedHosted: 'Continue to PCI L1 Hosted Checkout',
    returnMerchant: 'Return to Merchant',
    refreshStatus: 'Refresh Status',
    pciNoticeTitle: 'Zero Card Form · Hosted Isolation',
    pciNoticeBody:
      'Protected by strict CSP and SHA-384 SRI (PCI DSS v4.0.1 Req 6.4.3 & 11.6.1). This page never collects card PAN or CVV; payment credentials are verified exclusively on the certified PSP hosted page.',
    missingOrderTitle: 'No Active Checkout Session',
    missingOrderBody:
      'Open this page from the merchant checkout link (e.g. /pay/PI... or ?order_no=PI...) to view your order.',
    loading: 'Loading secure checkout session…',
    sandboxTag: 'Sandbox Environment',
    statusLabels: {
      1: 'Initialized',
      2: 'Payment Pending',
      3: 'Authorized (Pending Capture)',
      4: 'Payment Succeeded',
      5: 'Payment Failed',
      6: 'Closed / Expired',
      7: 'Risk Declined',
      8: 'Authorization Voided',
    },
  },
};

function resolveOrderNoFromURL(): string {
  const params = new URLSearchParams(window.location.search);
  const fromQuery = (params.get('order_no') || '').trim();
  if (fromQuery) return fromQuery;

  const segments = window.location.pathname.split('/').filter(Boolean);
  // 支持 /pay/:order_no、/checkout/:order_no、/sandbox/payin/:order_no
  if (segments.length >= 2) {
    const last = decodeURIComponent(segments[segments.length - 1]).trim();
    if (/^[A-Za-z0-9_-]{6,64}$/.test(last)) return last;
  }
  return '';
}

function isSafeRedirectURL(raw?: string): boolean {
  if (!raw) return false;
  const trimmed = raw.trim();
  if (trimmed.startsWith('/')) return true;
  try {
    const parsed = new URL(trimmed);
    return parsed.protocol === 'https:' || (parsed.protocol === 'http:' && parsed.hostname === 'localhost');
  } catch {
    return false;
  }
}

function formatCountdown(expiredAt?: string, nowMs?: number): { text: string; expired: boolean } {
  if (!expiredAt) return { text: '—', expired: false };
  const target = Date.parse(expiredAt);
  if (Number.isNaN(target)) return { text: '—', expired: false };
  const diffSec = Math.floor((target - (nowMs ?? Date.now())) / 1000);
  if (diffSec <= 0) return { text: '00:00', expired: true };
  const mins = Math.floor(diffSec / 60);
  const secs = diffSec % 60;
  return {
    text: `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`,
    expired: false,
  };
}

export default function App() {
  const [lang, setLang] = useState<Lang>('zh');
  const [session, setSession] = useState<CheckoutSession | null>(null);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [nowMs, setNowMs] = useState(() => Date.now());

  const orderNo = useMemo(() => resolveOrderNoFromURL(), []);
  const t = COPY[lang];

  const loadSession = useCallback(async () => {
    if (!orderNo) return;
    setLoading(true);
    setErrorMsg('');
    try {
      const res = await fetch(`/api/v1/checkout/sessions/${encodeURIComponent(orderNo)}`, {
        method: 'GET',
        headers: { Accept: 'application/json' },
        credentials: 'omit',
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body?.message || `HTTP ${res.status}`);
      }
      const data = (await res.json()) as CheckoutSession;
      setSession(data);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to load checkout session');
    } finally {
      setLoading(false);
    }
  }, [orderNo]);

  useEffect(() => {
    void loadSession();
  }, [loadSession]);

  // 倒计时每秒刷新 + 待支付状态每 5 秒轮询同步最新结果
  useEffect(() => {
    const clock = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(clock);
  }, []);

  useEffect(() => {
    if (!session || (session.status !== 1 && session.status !== 2)) return;
    const poller = window.setInterval(() => {
      void loadSession();
    }, 5000);
    return () => window.clearInterval(poller);
  }, [session, loadSession]);

  const countdown = formatCountdown(session?.expired_at, nowMs);
  const isActionable = session !== null && (session.status === 1 || session.status === 2) && !countdown.expired;
  const canRedirect = isActionable && isSafeRedirectURL(session?.hosted_redirect_url);
  const canReturn = isSafeRedirectURL(session?.return_url);

  const handleOpenHostedCheckout = () => {
    if (!canRedirect || !session?.hosted_redirect_url) return;
    window.location.assign(session.hosted_redirect_url);
  };

  return (
    <div className="min-h-screen bg-apple-canvas-parchment text-apple-ink flex flex-col items-center justify-center p-apple-md">
      <div className="w-full max-w-2xl space-y-apple-sm">
        {/* 顶栏品牌与语言切换 */}
        <div className="flex items-center justify-between px-apple-xxs">
          <div className="flex items-center gap-apple-xs">
            <span className="inline-block h-2.5 w-2.5 rounded-apple-full bg-apple-primary" />
            <span className="text-apple-caption-strong font-semibold tracking-tight text-apple-ink">
              {t.brand}
            </span>
            {session?.is_sandbox && (
              <span className="rounded-apple-pill bg-apple-surface-chip-translucent px-apple-xs py-apple-xxs text-apple-micro-legal font-medium text-apple-ink-muted-80">
                {t.sandboxTag}
              </span>
            )}
          </div>
          <div className="inline-flex rounded-apple-pill border border-apple-hairline bg-apple-canvas p-apple-xxs">
            {(['zh', 'en'] as const).map((code) => (
              <button
                key={code}
                type="button"
                onClick={() => setLang(code)}
                className={`rounded-apple-pill px-apple-xs py-apple-xxs text-apple-fine-print font-medium transition-colors cursor-pointer ${
                  lang === code
                    ? 'bg-apple-primary text-apple-on-primary'
                    : 'text-apple-ink-muted-48 hover:text-apple-ink'
                }`}
              >
                {code === 'zh' ? '中文' : 'EN'}
              </button>
            ))}
          </div>
        </div>

        {/* 主卡片 */}
        <div className="rounded-apple-lg border border-apple-hairline bg-apple-canvas overflow-hidden">
          {!orderNo ? (
            <div className="p-apple-xl text-center space-y-apple-xs">
              <div className="text-apple-fine-print font-semibold uppercase tracking-wider text-apple-primary">
                {t.brand}
              </div>
              <h1 className="text-apple-tagline font-semibold text-apple-ink">{t.missingOrderTitle}</h1>
              <p className="text-apple-caption text-apple-ink-muted-48 max-w-md mx-auto">
                {t.missingOrderBody}
              </p>
            </div>
          ) : loading && !session ? (
            <div className="p-apple-xl text-center text-apple-caption text-apple-ink-muted-48">
              {t.loading}
            </div>
          ) : errorMsg && !session ? (
            <div className="p-apple-xl text-center space-y-apple-sm">
              <div className="text-apple-body-strong font-semibold text-apple-ink">{errorMsg}</div>
              <button
                type="button"
                onClick={() => void loadSession()}
                className="rounded-apple-pill border border-apple-hairline bg-apple-surface-pearl px-apple-md py-apple-xs text-apple-button-utility text-apple-ink hover:border-apple-primary cursor-pointer"
              >
                {t.refreshStatus}
              </button>
            </div>
          ) : session ? (
            <div className="grid grid-cols-1 md:grid-cols-12">
              {/* 左侧深色订单摘要面板（严格采用 DESIGN.md surface-tile-1 与 on-dark 令牌） */}
              <div className="md:col-span-5 bg-apple-surface-tile-1 text-apple-on-dark p-apple-lg flex flex-col justify-between gap-apple-lg">
                <div className="space-y-apple-sm">
                  <div className="text-apple-fine-print text-apple-body-muted uppercase tracking-wider">
                    {session.merchant_no || t.title}
                  </div>
                  <div className="space-y-apple-xxs">
                    <div className="text-apple-display-md font-semibold tabular-nums tracking-tight text-apple-on-dark">
                      {session.amount}{' '}
                      <span className="text-apple-body font-normal text-apple-body-muted">
                        {session.currency}
                      </span>
                    </div>
                    {session.subject && (
                      <div className="text-apple-caption text-apple-body-muted break-words">
                        {session.subject}
                      </div>
                    )}
                  </div>
                </div>

                <div className="space-y-apple-xs border-t border-apple-surface-tile-2 pt-apple-sm text-apple-fine-print">
                  <div className="flex items-center justify-between gap-apple-xs">
                    <span className="text-apple-body-muted">{t.orderNo}</span>
                    <span className="font-mono text-apple-on-dark truncate">{session.order_no}</span>
                  </div>
                  {session.merchant_order_no && (
                    <div className="flex items-center justify-between gap-apple-xs">
                      <span className="text-apple-body-muted">{t.merchantOrderNo}</span>
                      <span className="font-mono text-apple-on-dark truncate">
                        {session.merchant_order_no}
                      </span>
                    </div>
                  )}
                  <div className="flex items-center justify-between gap-apple-xs">
                    <span className="text-apple-body-muted">{t.method}</span>
                    <span className="font-mono text-apple-on-dark">{session.method_code}</span>
                  </div>
                  <div className="flex items-center justify-between gap-apple-xs">
                    <span className="text-apple-body-muted">{t.tradeMode}</span>
                    <span className="text-apple-on-dark">
                      {session.trade_mode === 2 ? t.preauth : t.sale}
                    </span>
                  </div>
                </div>
              </div>

              {/* 右侧状态与托管安全跳转操作区（严禁渲染任何卡号/有效期/CVV 输入表单） */}
              <div className="md:col-span-7 p-apple-lg flex flex-col justify-between gap-apple-md bg-apple-canvas">
                <div className="space-y-apple-sm">
                  <div className="flex items-center justify-between gap-apple-xs">
                    <h1 className="text-apple-tagline font-semibold text-apple-ink">{t.title}</h1>
                    <span className="rounded-apple-pill bg-apple-surface-pearl border border-apple-hairline px-apple-sm py-apple-xxs text-apple-fine-print font-medium text-apple-ink">
                      {t.statusLabels[session.status] ?? session.status_name}
                    </span>
                  </div>
                  <p className="text-apple-caption text-apple-ink-muted-48">{t.subtitle}</p>

                  {isActionable && session.expired_at && (
                    <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl px-apple-sm py-apple-xs flex items-center justify-between text-apple-caption">
                      <span className="text-apple-ink-muted-48">{t.expiresIn}</span>
                      <span className="font-mono font-semibold text-apple-primary tabular-nums">
                        {countdown.text}
                      </span>
                    </div>
                  )}

                  {countdown.expired && (session.status === 1 || session.status === 2) && (
                    <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-apple-sm py-apple-xs text-apple-caption text-apple-ink-muted-80">
                      {t.expired}
                    </div>
                  )}

                  {session.fail_reason && (session.status === 5 || session.status === 6 || session.status === 7) && (
                    <div className="rounded-apple-md border border-apple-hairline bg-apple-surface-pearl px-apple-sm py-apple-xs text-apple-caption text-apple-ink-muted-80">
                      {session.fail_reason}
                    </div>
                  )}

                  <div className="space-y-apple-xs pt-apple-xs">
                    {canRedirect && (
                      <button
                        type="button"
                        onClick={handleOpenHostedCheckout}
                        className="w-full rounded-apple-pill bg-apple-primary hover:bg-apple-primary-focus text-apple-on-primary py-apple-sm px-apple-md text-apple-caption-strong font-semibold transition-colors cursor-pointer"
                      >
                        {t.proceedHosted}
                      </button>
                    )}

                    <div className="flex flex-wrap items-center gap-apple-xs">
                      <button
                        type="button"
                        onClick={() => void loadSession()}
                        className="flex-1 rounded-apple-pill border border-apple-hairline bg-apple-canvas hover:bg-apple-surface-pearl py-apple-xs px-apple-sm text-apple-button-utility text-apple-ink transition-colors cursor-pointer"
                      >
                        {t.refreshStatus}
                      </button>
                      {canReturn && (
                        <a
                          href={session.return_url}
                          rel="noreferrer"
                          className="flex-1 text-center rounded-apple-pill border border-apple-primary text-apple-primary hover:bg-apple-surface-pearl py-apple-xs px-apple-sm text-apple-button-utility font-medium transition-colors"
                        >
                          {t.returnMerchant}
                        </a>
                      )}
                    </div>
                  </div>
                </div>

                {/* PCI DSS Req 6.4.3 合规声明区 */}
                <div className="rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-apple-sm space-y-apple-xxs">
                  <div className="text-apple-fine-print font-semibold text-apple-ink">
                    {t.pciNoticeTitle}
                  </div>
                  <p className="text-apple-micro-legal text-apple-ink-muted-48 leading-relaxed">
                    {t.pciNoticeBody}
                  </p>
                </div>
              </div>
            </div>
          ) : null}
        </div>
      </div>
    </div>
  );
}
