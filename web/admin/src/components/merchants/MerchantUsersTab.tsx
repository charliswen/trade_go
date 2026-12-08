import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  KeyRound,
  Lock,
  RefreshCw,
  ShieldCheck,
  ShieldOff,
  Unlock,
  Users,
  Wallet,
} from 'lucide-react';
import { adminApi, type MerchantInfo, type MerchantUserInfo } from '@/lib/api';
import {
  Alert,
  Badge,
  Button,
  Card,
  Label,
  Modal,
  PaginationBar,
  Textarea,
  useClientPagination,
} from '@/components/ui';
import { cn } from '@/lib/cn';
import { USER_STATUS_META } from './constants';
import type { CredentialDisplayItem } from './CredentialModal';

type PendingAction =
  | {
      type: 'status';
      user: MerchantUserInfo;
      targetStatus: number;
      title: string;
      hint: string;
      buttonLabel: string;
      danger?: boolean;
    }
  | {
      type: 'reset';
      user: MerchantUserInfo;
      kind: 'password' | 'funds-password' | 'ga';
      title: string;
      hint: string;
      buttonLabel: string;
    };

export function MerchantUsersTab({
  merchant,
  onShowCredential,
}: {
  merchant: MerchantInfo;
  onShowCredential: (payload: {
    title: string;
    subtitle?: string;
    items: CredentialDisplayItem[];
  }) => void;
}) {
  const [users, setUsers] = useState<MerchantUserInfo[]>([]);
  const [statusFilter, setStatusFilter] = useState<number>(0);
  const {
    page,
    pageSize,
    total,
    pageItems: pagedUsers,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(users, 10);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // 二次确认与原因弹窗
  const [pendingAction, setPendingAction] = useState<PendingAction | null>(null);
  const [actionReason, setActionReason] = useState('');
  const [acting, setActing] = useState(false);

  const loadUsers = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listMerchantUsers(merchant.id, {
        status: statusFilter || undefined,
      });
      setUsers(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载商户子账号列表失败');
    } finally {
      setLoading(false);
    }
  }, [merchant.id, statusFilter]);

  useEffect(() => {
    resetPage();
  }, [merchant.id, statusFilter, resetPage]);

  useEffect(() => {
    void loadUsers();
  }, [loadUsers]);

  const openActionModal = (act: PendingAction) => {
    setPendingAction(act);
    setActionReason('');
    setError('');
    setNotice('');
  };

  const handleConfirmAction = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!pendingAction) return;
    setActing(true);
    setError('');
    try {
      if (pendingAction.type === 'status') {
        await adminApi.updateMerchantUserStatus(merchant.id, pendingAction.user.id, {
          target_status: pendingAction.targetStatus,
          reason: actionReason.trim() || undefined,
        });
        setNotice(`子账号 ${pendingAction.user.user_name} 状态已更新`);
        setPendingAction(null);
        await loadUsers();
      } else {
        const res = await adminApi.resetMerchantUserCredential(
          merchant.id,
          pendingAction.user.id,
          pendingAction.kind,
          actionReason.trim() || undefined,
        );
        const kind = pendingAction.kind;
        const targetUser = pendingAction.user;
        setPendingAction(null);
        await loadUsers();

        if (kind === 'ga') {
          setNotice(`已清除子账号 ${targetUser.user_name} 的谷歌验证器 (GA) 绑定`);
        } else {
          onShowCredential({
            title: kind === 'password' ? '登录密码已重置' : '资金密码已重置',
            subtitle: `${merchant.merchant_name} (${merchant.merchant_no})`,
            items: [
              { label: '商户编号', value: merchant.merchant_no },
              { label: '子账号用户名', value: res.user_name || targetUser.user_name },
              {
                label:
                  kind === 'password'
                    ? '新临时登录密码（下次登录需强制修改）'
                    : '新初始资金密码',
                value: res.plain_password || '-',
              },
            ],
          });
        }
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '执行子账号安全操作失败');
      setPendingAction(null);
    } finally {
      setActing(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5">
          {[
            { value: 0, label: '全部账号' },
            { value: 1, label: '正常' },
            { value: 3, label: '冻结' },
            { value: 2, label: '禁用' },
          ].map((opt) => (
            <button
              key={opt.value}
              type="button"
              onClick={() => setStatusFilter(opt.value)}
              className={cn(
                'px-2.5 py-1 rounded-md text-xs font-medium transition-colors cursor-pointer',
                statusFilter === opt.value
                  ? 'bg-white text-slate-900 shadow-2xs'
                  : 'text-slate-600 hover:text-slate-900',
              )}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <Button variant="secondary" size="sm" onClick={() => void loadUsers()} disabled={loading}>
          <RefreshCw className={cn('h-3.5 w-3.5', loading && 'animate-spin')} />
          刷新子账号
        </Button>
      </div>

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      {loading ? (
        <Card className="p-10 text-center text-xs text-slate-500">加载商户门户子账号中...</Card>
      ) : users.length === 0 ? (
        <Card className="p-10 text-center text-xs text-slate-500 flex flex-col items-center gap-2">
          <Users className="h-7 w-7 text-slate-300" />
          <span>当前筛选下暂无子账号记录</span>
        </Card>
      ) : (
        <div className="space-y-3">
          {pagedUsers.map((u) => {
            const st = u.status ?? 1;
            const stMeta = USER_STATUS_META[st] ?? { label: `状态 ${st}`, tone: 'slate' as const };
            const pwdFail = u.pwd_failed ?? 0;
            const fundsFail = u.funds_pwd_failed ?? 0;
            const gaFail = u.ga_failed ?? 0;
            const hasFailures = pwdFail + fundsFail + gaFail > 0;
            const needsUnlock = st === 3 || hasFailures;

            return (
              <Card key={u.id} className="p-4 space-y-3">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="space-y-1 min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-mono text-sm font-semibold text-slate-900">
                        {u.user_name}
                      </span>
                      {u.is_master && <Badge tone="cyan">主账号</Badge>}
                      {u.role_name && <Badge tone="slate">{u.role_name}</Badge>}
                      <Badge tone={stMeta.tone} dot>
                        {stMeta.label}
                      </Badge>
                      <Badge tone={u.ga_enabled ? 'green' : 'slate'}>
                        {u.ga_enabled ? 'GA 已绑定' : 'GA 未绑定'}
                      </Badge>
                      {u.must_change_pwd && <Badge tone="amber">首次登录需改密</Badge>}
                    </div>

                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-slate-500">
                      <span>邮箱：{u.email || '-'}</span>
                      <span className="font-mono">
                        最近登录：{u.login_at ? formatDateTime(u.login_at) : '从未登录'}
                        {u.login_ip ? ` (${u.login_ip})` : ''}
                      </span>
                    </div>
                  </div>

                  {/* 失败计数指示器 */}
                  <div className="flex flex-wrap items-center gap-1.5 text-[11px] font-mono">
                    <span
                      className={cn(
                        'px-2 py-0.5 rounded-md border',
                        pwdFail > 0
                          ? 'bg-rose-50 text-rose-700 border-rose-200'
                          : 'bg-slate-50 text-slate-500 border-slate-200',
                      )}
                    >
                      登录失败 {pwdFail}
                    </span>
                    <span
                      className={cn(
                        'px-2 py-0.5 rounded-md border',
                        fundsFail > 0
                          ? 'bg-rose-50 text-rose-700 border-rose-200'
                          : 'bg-slate-50 text-slate-500 border-slate-200',
                      )}
                    >
                      资金失败 {fundsFail}
                    </span>
                    <span
                      className={cn(
                        'px-2 py-0.5 rounded-md border',
                        gaFail > 0
                          ? 'bg-rose-50 text-rose-700 border-rose-200'
                          : 'bg-slate-50 text-slate-500 border-slate-200',
                      )}
                    >
                      GA失败 {gaFail}
                    </span>
                  </div>
                </div>

                {u.frozen_reason && (
                  <div className="rounded-lg border border-rose-200 bg-rose-50/70 px-3 py-2 text-xs text-rose-800">
                    冻结原因：{u.frozen_reason}
                  </div>
                )}

                {/* 运维操作栏 */}
                <div className="pt-2 border-t border-slate-100 flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    {needsUnlock && (
                      <Button
                        type="button"
                        size="sm"
                        onClick={() =>
                          openActionModal({
                            type: 'status',
                            user: u,
                            targetStatus: 1,
                            title: `解冻子账号 · ${u.user_name}`,
                            hint: '将恢复账号为「正常」状态，并自动清零登录/资金密码/GA 失败计数及冻结原因。',
                            buttonLabel: '确认解冻并清零计数',
                          })
                        }
                      >
                        <Unlock className="h-3.5 w-3.5" />
                        解冻并清零计数
                      </Button>
                    )}

                    {st === 2 && !needsUnlock && (
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        onClick={() =>
                          openActionModal({
                            type: 'status',
                            user: u,
                            targetStatus: 1,
                            title: `启用子账号 · ${u.user_name}`,
                            hint: '恢复该子账号正常登录商户端后台的权限。',
                            buttonLabel: '确认启用',
                          })
                        }
                      >
                        <ShieldCheck className="h-3.5 w-3.5" />
                        启用账号
                      </Button>
                    )}

                    {st !== 2 && (
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        onClick={() =>
                          openActionModal({
                            type: 'status',
                            user: u,
                            targetStatus: 2,
                            title: `禁用子账号 · ${u.user_name}`,
                            hint: '禁用后该子账号将无法登录商户后台，直到人工重新启用。',
                            buttonLabel: '确认禁用',
                          })
                        }
                      >
                        <ShieldOff className="h-3.5 w-3.5" />
                        禁用
                      </Button>
                    )}

                    {st !== 3 && (
                      <Button
                        type="button"
                        variant="danger"
                        size="sm"
                        onClick={() =>
                          openActionModal({
                            type: 'status',
                            user: u,
                            targetStatus: 3,
                            title: `冻结子账号 · ${u.user_name}`,
                            hint: '冻结后该账号立即阻断登录，需人工核查后执行「解冻并清零计数」恢复。',
                            buttonLabel: '确认冻结',
                            danger: true,
                          })
                        }
                      >
                        <Lock className="h-3.5 w-3.5" />
                        冻结
                      </Button>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      onClick={() =>
                        openActionModal({
                          type: 'reset',
                          user: u,
                          kind: 'password',
                          title: `重置登录密码 · ${u.user_name}`,
                          hint: '将生成全新强随机登录密码并开启「首次登录强制修改密码」，原密码立即失效。',
                          buttonLabel: '生成新登录密码',
                        })
                      }
                    >
                      <KeyRound className="h-3.5 w-3.5" />
                      重置登录密码
                    </Button>

                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      onClick={() =>
                        openActionModal({
                          type: 'reset',
                          user: u,
                          kind: 'funds-password',
                          title: `重置资金密码 · ${u.user_name}`,
                          hint: '将生成全新随机资金密码（用于提现/敏感确认），并清除资金密码失败计数。',
                          buttonLabel: '生成新资金密码',
                        })
                      }
                    >
                      <Wallet className="h-3.5 w-3.5" />
                      重置资金密码
                    </Button>

                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      onClick={() =>
                        openActionModal({
                          type: 'reset',
                          user: u,
                          kind: 'ga',
                          title: `重置谷歌验证器 (GA) · ${u.user_name}`,
                          hint: '清除当前子账号已绑定的 TOTP 密钥并清零 GA 失败计数，商户下次登录需重新绑定。',
                          buttonLabel: '确认重置 GA',
                        })
                      }
                    >
                      <ShieldOff className="h-3.5 w-3.5" />
                      重置 GA
                    </Button>
                  </div>
                </div>
              </Card>
            );
          })}
          <PaginationBar
            total={total}
            page={page}
            pageSize={pageSize}
            loading={loading}
            unit="个账号"
            onPageChange={setPage}
            onPageSizeChange={setPageSize}
            className="rounded-xl border border-slate-200"
          />
        </div>
      )}

      {/* 安全操作确认弹窗 */}
      <Modal
        open={pendingAction !== null}
        onClose={() => !acting && setPendingAction(null)}
        title={pendingAction?.title || ''}
        size="sm"
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => setPendingAction(null)}
              disabled={acting}
            >
              取消
            </Button>
            <Button
              type="submit"
              form="user-security-action-form"
              variant={
                pendingAction?.type === 'status' && pendingAction.danger ? 'danger' : 'primary'
              }
              size="sm"
              disabled={acting}
            >
              {acting ? '处理中...' : pendingAction?.buttonLabel || '确认'}
            </Button>
          </>
        }
      >
        <form id="user-security-action-form" onSubmit={handleConfirmAction} className="space-y-3">
          <Alert tone="amber" className="text-xs leading-relaxed">
            {pendingAction?.hint}
          </Alert>
          <div>
            <Label>操作说明 / 审计原因（可选，建议填写工单号）</Label>
            <Textarea
              rows={3}
              placeholder="如：商户客服确认身份后申请重置凭证"
              value={actionReason}
              onChange={(e) => setActionReason(e.target.value)}
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
