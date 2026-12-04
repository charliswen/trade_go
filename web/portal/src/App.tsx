export default function App() {
  return (
    <div className="min-h-screen flex items-center justify-center p-6">
      <div className="max-w-md w-full rounded-xl border border-slate-200 bg-white p-6 shadow-2xs space-y-2">
        <div className="text-xs font-medium text-indigo-600 uppercase tracking-wider">TradeGo Portal</div>
        <h1 className="text-lg font-semibold text-slate-900">商户与代理自助后台</h1>
        <p className="text-sm text-slate-500">
          对接 <code className="font-mono text-xs bg-slate-100 px-1.5 py-0.5 rounded">app/portal</code>（余额、代收/代付订单、密钥管理、结算提现与 Webhook 日志）。
        </p>
      </div>
    </div>
  );
}
