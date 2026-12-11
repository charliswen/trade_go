export default function App() {
  return (
    <div className="min-h-screen flex items-center justify-center p-6">
      <div className="max-w-md w-full rounded-apple-lg border border-apple-hairline bg-apple-canvas p-apple-lg space-y-2">
        <div className="text-xs font-semibold text-apple-primary uppercase tracking-wider">TradeGo Portal</div>
        <h1 className="text-lg font-semibold tracking-tight text-apple-ink">商户与代理自助后台</h1>
        <p className="text-sm text-apple-ink-muted-48">
          对接 <code className="font-mono text-xs bg-apple-canvas-parchment text-apple-ink px-1.5 py-0.5 rounded-apple-xs">app/portal</code>（余额、代收/代付订单、密钥管理、结算提现与 Webhook 日志）。
        </p>
      </div>
    </div>
  );
}
