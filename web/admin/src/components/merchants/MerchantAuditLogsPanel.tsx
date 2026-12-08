import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Activity, Eye, KeyRound, RefreshCw, ShieldCheck } from 'lucide-react';
import {
  adminApi,
  type MerchantInfo,
  type MerchantLoginLogInfo,
  type MerchantOperateLogInfo,
  type MerchantStatusLogInfo,
} from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Input,
  Modal,
  PaginationBar,
  Select,
} from '@/components/ui';
import { cn } from '@/lib/cn';

type AuditSubTab = 'login' | 'operate' | 'status';

const TARGET_TYPE_LABEL: Record<number, string> = {
  1: '商户主体',
  2: '商户子账号',
};

const TRIGGER_TYPE_LABEL: Record<number, string> = {
  1: '系统自动',
  2: '运营后台',
  3: '商户门户',
};

export function MerchantAuditLogsPanel({
  merchantId,
  merchants = [],
}: {
  merchantId?: number;
  merchants?: MerchantInfo[];
}) {
  const lockedMerchant = Boolean(merchantId && merchantId > 0);
  const [subTab, setSubTab] = useState<AuditSubTab>('login');

  // 共享筛选
  const [selectedMerchantId, setSelectedMerchantId] = useState<number>(merchantId ?? 0);
  const [startDate, setStartDate] = useState('');
  const [endDate, setEndDate] = useState('');

  // 登录日志筛选与状态
  const [loginUserName, setLoginUserName] = useState('');
  const [loginIP, setLoginIP] = useState('');
  const [loginCode, setLoginCode] = useState('');
  const [loginPage, setLoginPage] = useState(1);
  const [loginPageSize, setLoginPageSize] = useState(20);
  const [loginItems, setLoginItems] = useState<MerchantLoginLogInfo[]>([]);
  const [loginTotal, setLoginTotal] = useState(0);

  // 操作日志筛选与状态
  const [operPermCode, setOperPermCode] = useState('');
  const [operIP, setOperIP] = useState('');
  const [operCode, setOperCode] = useState('');
  const [operPage, setOperPage] = useState(1);
  const [operPageSize, setOperPageSize] = useState(20);
  const [operItems, setOperItems] = useState<MerchantOperateLogInfo[]>([]);
  const [operTotal, setOperTotal] = useState(0);
  const [inspectOperateLog, setInspectOperateLog] = useState<MerchantOperateLogInfo | null>(null);

  // 状态变更日志筛选与状态
  const [statusTargetType, setStatusTargetType] = useState(0);
  const [statusFieldName, setStatusFieldName] = useState('');
  const [statusPage, setStatusPage] = useState(1);
  const [statusPageSize, setStatusPageSize] = useState(20);
  const [statusItems, setStatusItems] = useState<MerchantStatusLogInfo[]>([]);
  const [statusTotal, setStatusTotal] = useState(0);

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (merchantId !== undefined) {
      setSelectedMerchantId(merchantId);
    }
  }, [merchantId]);

  const effectiveMerchantId = lockedMerchant ? merchantId! : selectedMerchantId || undefined;

  const loadData = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      if (subTab === 'login') {
        const res = await adminApi.listMerchantLoginLogs({
          page: loginPage,
          page_size: loginPageSize,
          merchant_id: effectiveMerchantId,
          user_name: loginUserName.trim() || undefined,
          ip: loginIP.trim() || undefined,
          code: loginCode.trim() || undefined,
          start_time: startDate || undefined,
          end_time: endDate || undefined,
        });
        setLoginItems(res.items ?? []);
        setLoginTotal(res.total ?? 0);
      } else if (subTab === 'operate') {
        const res = await adminApi.listMerchantOperateLogs({
          page: operPage,
          page_size: operPageSize,
          merchant_id: effectiveMerchantId,
          permission_code: operPermCode.trim() || undefined,
          ip: operIP.trim() || undefined,
          code: operCode.trim() || undefined,
          start_time: startDate || undefined,
          end_time: endDate || undefined,
        });
        setOperItems(res.items ?? []);
        setOperTotal(res.total ?? 0);
      } else {
        const res = await adminApi.listMerchantStatusLogs({
          page: statusPage,
          page_size: statusPageSize,
          merchant_id: effectiveMerchantId,
          target_type: statusTargetType || undefined,
          field_name: statusFieldName.trim() || undefined,
          start_time: startDate || undefined,
          end_time: endDate || undefined,
        });
        setStatusItems(res.items ?? []);
        setStatusTotal(res.total ?? 0);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载商户审计日志失败');
    } finally {
      setLoading(false);
    }
  }, [
    subTab,
    effectiveMerchantId,
    startDate,
    endDate,
    loginPage,
    loginPageSize,
    loginUserName,
    loginIP,
    loginCode,
    operPage,
    operPageSize,
    operPermCode,
    operIP,
    operCode,
    statusPage,
    statusPageSize,
    statusTargetType,
    statusFieldName,
  ]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const subTabs: { id: AuditSubTab; label: string; icon: typeof KeyRound }[] = [
    { id: 'login', label: '门户登录日志', icon: KeyRound },
    { id: 'operate', label: '门户操作日志', icon: Activity },
    { id: 'status', label: '状态变更审计', icon: ShieldCheck },
  ];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap gap-1 rounded-xl border border-slate-200 bg-slate-50 p-1">
          {subTabs.map((t) => {
            const Icon = t.icon;
            const active = subTab === t.id;
            return (
              <button
                key={t.id}
                type="button"
                onClick={() => setSubTab(t.id)}
                className={cn(
                  'inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium cursor-pointer transition-all',
                  active
                    ? 'bg-white text-slate-900 shadow-xs border border-slate-200/80'
                    : 'text-slate-600 hover:text-slate-900',
                )}
              >
                <Icon className="h-3.5 w-3.5" />
                <span>{t.label}</span>
              </button>
            );
          })}
        </div>

        <Button type="button" size="sm" variant="secondary" onClick={() => void loadData()} disabled={loading}>
          <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
          刷新
        </Button>
      </div>

      {/* 筛选栏 */}
      <Card className="p-3.5">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2.5">
          {!lockedMerchant && (
            <Select
              value={selectedMerchantId}
              onChange={(e) => {
                setSelectedMerchantId(Number(e.target.value));
                setLoginPage(1);
                setOperPage(1);
                setStatusPage(1);
              }}
            >
              <option value={0}>全部商户</option>
              {merchants.map((m) => (
                <option key={m.id} value={m.id}>
                  [{m.merchant_no}] {m.merchant_name}
                </option>
              ))}
            </Select>
          )}

          {subTab === 'login' && (
            <>
              <Input
                placeholder="登录用户名..."
                value={loginUserName}
                onChange={(e) => {
                  setLoginUserName(e.target.value);
                  setLoginPage(1);
                }}
              />
              <Input
                placeholder="登录 IP..."
                value={loginIP}
                onChange={(e) => {
                  setLoginIP(e.target.value);
                  setLoginPage(1);
                }}
              />
              <Select
                value={loginCode}
                onChange={(e) => {
                  setLoginCode(e.target.value);
                  setLoginPage(1);
                }}
              >
                <option value="">结果码：全部</option>
                <option value="200">200（登录成功）</option>
                <option value="401">401（认证失败）</option>
                <option value="403">403（IP/状态拦截）</option>
              </Select>
            </>
          )}

          {subTab === 'operate' && (
            <>
              <Input
                placeholder="权限编码 (如 payin:order)..."
                value={operPermCode}
                onChange={(e) => {
                  setOperPermCode(e.target.value);
                  setOperPage(1);
                }}
              />
              <Input
                placeholder="操作 IP..."
                value={operIP}
                onChange={(e) => {
                  setOperIP(e.target.value);
                  setOperPage(1);
                }}
              />
              <Input
                placeholder="结果码 (如 200)..."
                value={operCode}
                onChange={(e) => {
                  setOperCode(e.target.value);
                  setOperPage(1);
                }}
              />
            </>
          )}

          {subTab === 'status' && (
            <>
              <Select
                value={statusTargetType}
                onChange={(e) => {
                  setStatusTargetType(Number(e.target.value));
                  setStatusPage(1);
                }}
              >
                <option value={0}>目标类型：全部</option>
                <option value={1}>商户主体</option>
                <option value={2}>商户子账号</option>
              </Select>
              <Select
                value={statusFieldName}
                onChange={(e) => {
                  setStatusFieldName(e.target.value);
                  setStatusPage(1);
                }}
              >
                <option value="">变更字段：全部</option>
                <option value="status">status（主状态）</option>
                <option value="risk_level">risk_level（风险等级）</option>
                <option value="withdraw">withdraw（提现开关）</option>
              </Select>
            </>
          )}

          <Input
            type="date"
            aria-label="开始日期"
            value={startDate}
            onChange={(e) => {
              setStartDate(e.target.value);
              setLoginPage(1);
              setOperPage(1);
              setStatusPage(1);
            }}
          />
          <Input
            type="date"
            aria-label="结束日期"
            value={endDate}
            onChange={(e) => {
              setEndDate(e.target.value);
              setLoginPage(1);
              setOperPage(1);
              setStatusPage(1);
            }}
          />
        </div>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      {/* 登录日志表 */}
      {subTab === 'login' && (
        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-500">
                  {!lockedMerchant && <th className="py-3 px-4 font-medium">商户</th>}
                  <th className="py-3 px-4 font-medium">用户名 / 认证方式</th>
                  <th className="py-3 px-4 font-medium">登录 IP / 域名</th>
                  <th className="py-3 px-4 font-medium">结果</th>
                  <th className="py-3 px-4 font-medium">时间</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {loading && loginItems.length === 0 ? (
                  <tr>
                    <td colSpan={lockedMerchant ? 4 : 5} className="py-10 text-center text-slate-400">
                      正在加载登录审计日志...
                    </td>
                  </tr>
                ) : loginItems.length === 0 ? (
                  <tr>
                    <td colSpan={lockedMerchant ? 4 : 5} className="py-10 text-center text-slate-400">
                      暂无门户登录记录。
                    </td>
                  </tr>
                ) : (
                  loginItems.map((row) => {
                    const ok = row.code === '200';
                    return (
                      <tr key={row.id} className="hover:bg-slate-50/70">
                        {!lockedMerchant && (
                          <td className="py-3 px-4">
                            <div className="font-medium text-slate-900">{row.merchant_name || '-'}</div>
                            <div className="font-mono text-[11px] text-slate-500">{row.merchant_no || `#${row.merchant_id}`}</div>
                          </td>
                        )}
                        <td className="py-3 px-4">
                          <div className="font-medium text-slate-900">{row.user_name || '-'}</div>
                          <div className="font-mono text-[11px] text-slate-500">{row.auth_type || 'password'}</div>
                        </td>
                        <td className="py-3 px-4">
                          <div className="font-mono text-slate-800">{row.ip || '-'}</div>
                          <div className="text-[11px] text-slate-400 truncate max-w-[200px]">
                            {row.domain || row.location || '-'}
                          </div>
                        </td>
                        <td className="py-3 px-4">
                          <Badge tone={ok ? 'green' : 'red'} dot>
                            {row.code || '-'}
                          </Badge>
                          {row.response && (
                            <div className="text-[11px] text-slate-500 mt-0.5 truncate max-w-[220px]">
                              {row.response}
                            </div>
                          )}
                        </td>
                        <td className="py-3 px-4 font-mono text-[11px] text-slate-500 whitespace-nowrap">
                          {formatDateTime(row.created_at)}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
          <PaginationBar
            total={loginTotal}
            page={loginPage}
            pageSize={loginPageSize}
            loading={loading}
            unit="条登录记录"
            onPageChange={setLoginPage}
            onPageSizeChange={(next) => {
              setLoginPageSize(next);
              setLoginPage(1);
            }}
          />
        </Card>
      )}

      {/* 操作日志表 */}
      {subTab === 'operate' && (
        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-500">
                  {!lockedMerchant && <th className="py-3 px-4 font-medium">商户</th>}
                  <th className="py-3 px-4 font-medium">操作人 / 权限码</th>
                  <th className="py-3 px-4 font-medium">请求路由</th>
                  <th className="py-3 px-4 font-medium">结果 / 耗时</th>
                  <th className="py-3 px-4 font-medium">IP / 时间</th>
                  <th className="py-3 px-4 font-medium text-right">报文</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {loading && operItems.length === 0 ? (
                  <tr>
                    <td colSpan={lockedMerchant ? 5 : 6} className="py-10 text-center text-slate-400">
                      正在加载操作审计日志...
                    </td>
                  </tr>
                ) : operItems.length === 0 ? (
                  <tr>
                    <td colSpan={lockedMerchant ? 5 : 6} className="py-10 text-center text-slate-400">
                      暂无门户操作记录。
                    </td>
                  </tr>
                ) : (
                  operItems.map((row) => (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      {!lockedMerchant && (
                        <td className="py-3 px-4">
                          <div className="font-medium text-slate-900">{row.merchant_name || '-'}</div>
                          <div className="font-mono text-[11px] text-slate-500">{row.merchant_no || `#${row.merchant_id}`}</div>
                        </td>
                      )}
                      <td className="py-3 px-4">
                        <div className="font-medium text-slate-900">{row.operator_name || `用户 #${row.operator}`}</div>
                        <div className="font-mono text-[11px] text-slate-500">{row.permission_code || '-'}</div>
                      </td>
                      <td className="py-3 px-4">
                        <Badge tone="slate" className="mr-1 text-[10px]">
                          {row.method || 'GET'}
                        </Badge>
                        <span className="font-mono text-[11px] text-slate-700">{row.route || '-'}</span>
                      </td>
                      <td className="py-3 px-4">
                        <Badge tone={row.code === '200' ? 'green' : 'amber'}>{row.code || '-'}</Badge>
                        <span className="ml-1.5 font-mono text-[11px] text-slate-500">{row.consume}ms</span>
                      </td>
                      <td className="py-3 px-4 text-[11px] text-slate-500 whitespace-nowrap">
                        <div className="font-mono text-slate-700">{row.ip || '-'}</div>
                        <div>{formatDateTime(row.created_at)}</div>
                      </td>
                      <td className="py-3 px-4 text-right">
                        <Button
                          type="button"
                          size="sm"
                          variant="ghost"
                          onClick={() => setInspectOperateLog(row)}
                        >
                          <Eye className="h-3.5 w-3.5" />
                          详情
                        </Button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
          <PaginationBar
            total={operTotal}
            page={operPage}
            pageSize={operPageSize}
            loading={loading}
            unit="条操作记录"
            onPageChange={setOperPage}
            onPageSizeChange={(next) => {
              setOperPageSize(next);
              setOperPage(1);
            }}
          />
        </Card>
      )}

      {/* 状态变更日志表 */}
      {subTab === 'status' && (
        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse text-xs">
              <thead>
                <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-500">
                  {!lockedMerchant && <th className="py-3 px-4 font-medium">商户</th>}
                  <th className="py-3 px-4 font-medium">变更对象 / 字段</th>
                  <th className="py-3 px-4 font-medium">变更前后</th>
                  <th className="py-3 px-4 font-medium">触发来源 / 操作员</th>
                  <th className="py-3 px-4 font-medium">原因</th>
                  <th className="py-3 px-4 font-medium">变更时间</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {loading && statusItems.length === 0 ? (
                  <tr>
                    <td colSpan={lockedMerchant ? 5 : 6} className="py-10 text-center text-slate-400">
                      正在加载状态变更审计...
                    </td>
                  </tr>
                ) : statusItems.length === 0 ? (
                  <tr>
                    <td colSpan={lockedMerchant ? 5 : 6} className="py-10 text-center text-slate-400">
                      暂无状态变更审计记录。
                    </td>
                  </tr>
                ) : (
                  statusItems.map((row) => (
                    <tr key={row.id} className="hover:bg-slate-50/70">
                      {!lockedMerchant && (
                        <td className="py-3 px-4">
                          <div className="font-medium text-slate-900">{row.merchant_name || '-'}</div>
                          <div className="font-mono text-[11px] text-slate-500">{row.merchant_no || `#${row.merchant_id}`}</div>
                        </td>
                      )}
                      <td className="py-3 px-4">
                        <Badge tone="indigo">{TARGET_TYPE_LABEL[row.target_type] || `类型 ${row.target_type}`}</Badge>
                        <div className="font-mono text-[11px] text-slate-600 mt-0.5">
                          #{row.target_id} · {row.field_name}
                        </div>
                      </td>
                      <td className="py-3 px-4 font-mono text-xs">
                        <span className="text-slate-500">{row.before_value || '-'}</span>
                        <span className="mx-1.5 text-slate-400">→</span>
                        <span className="font-semibold text-slate-900">{row.after_value || '-'}</span>
                      </td>
                      <td className="py-3 px-4">
                        <Badge tone="slate">{TRIGGER_TYPE_LABEL[row.trigger_type] || `来源 ${row.trigger_type}`}</Badge>
                        <div className="font-mono text-[11px] text-slate-500 mt-0.5">
                          {row.operator_id ? `操作员 #${row.operator_id}` : '系统触发'}
                        </div>
                      </td>
                      <td className="py-3 px-4 max-w-[240px] text-slate-700">{row.reason || '-'}</td>
                      <td className="py-3 px-4 font-mono text-[11px] text-slate-500 whitespace-nowrap">
                        {formatDateTime(row.created_at)}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
          <PaginationBar
            total={statusTotal}
            page={statusPage}
            pageSize={statusPageSize}
            loading={loading}
            unit="条变更记录"
            onPageChange={setStatusPage}
            onPageSizeChange={(next) => {
              setStatusPageSize(next);
              setStatusPage(1);
            }}
          />
        </Card>
      )}

      {/* 操作日志脱敏报文详情弹窗 */}
      <Modal
        open={Boolean(inspectOperateLog)}
        onClose={() => setInspectOperateLog(null)}
        title="操作审计脱敏报文详情"
        subtitle={
          inspectOperateLog
            ? `${inspectOperateLog.method} ${inspectOperateLog.route} · ${formatDateTime(inspectOperateLog.created_at)}`
            : undefined
        }
        size="lg"
        footer={
          <Button type="button" variant="secondary" onClick={() => setInspectOperateLog(null)}>
            关闭
          </Button>
        }
      >
        {inspectOperateLog && (
          <div className="space-y-3 text-xs">
            <div>
              <div className="font-medium text-slate-700 mb-1">操作结果信息</div>
              <div className="rounded-lg border border-slate-200 bg-slate-50 p-2.5 font-mono text-slate-800 break-all">
                {inspectOperateLog.message || '-'}
              </div>
            </div>
            <div>
              <div className="font-medium text-slate-700 mb-1">请求参数（脱敏）</div>
              <pre className="rounded-lg border border-slate-200 bg-slate-900 text-slate-100 p-3 overflow-x-auto max-h-48 text-[11px]">
                {inspectOperateLog.arguments || '-'}
              </pre>
            </div>
            <div>
              <div className="font-medium text-slate-700 mb-1">响应数据（脱敏）</div>
              <pre className="rounded-lg border border-slate-200 bg-slate-900 text-slate-100 p-3 overflow-x-auto max-h-48 text-[11px]">
                {inspectOperateLog.response || '-'}
              </pre>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
