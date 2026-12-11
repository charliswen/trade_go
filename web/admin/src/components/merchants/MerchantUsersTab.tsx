import { useCallback, useEffect, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import {
  KeyRound,
  Lock,
  Plus,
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
  Input,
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
  onUsersChanged,
}: {
  merchant: MerchantInfo;
  onShowCredential: (payload: {
    title: string;
    subtitle?: string;
    items: CredentialDisplayItem[];
  }) => void;
  onUsersChanged?: () => Promise<void> | void;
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
  const [creating, setCreating] = useState(false);
  const [newUser, setNewUser] = useState<{ name: string; email: string; password: string } | null>(null);
  const [createError, setCreateError] = useState('');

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

  const handleCreate = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!newUser || creating) return;
    const name = newUser.name.trim();
    if (!name) {
      setCreateError('请填写子账号用户名');
      return;
    }
    setCreating(true);
    setCreateError('');
    try {
      // 该接口按用户名 upsert，新增前检查全部账号，避免误更新列表筛选外的已有账号。
      const existing = await adminApi.listMerchantUsers(merchant.id);
      if (existing.items?.some((user) => user.user_name.toLowerCase() === name.toLowerCase())) {
        setCreateError('该用户名已存在，请使用其他用户名');
        return;
      }
      const result = await adminApi.upsertMerchantUser(merchant.id, {
        user_name: name,
        email: newUser.email.trim() || undefined,
        password_plain: newUser.password,
      });
      setNewUser(null);
      setNotice(`门户子账号 ${name} 已创建`);
      onShowCredential({
        title: '门户子账号已创建',
        subtitle: merchant.merchant_name,
        items: [
          { label: '商户编号', value: merchant.merchant_no },
          { label: '子账号用户名', value: result.user?.user_name ?? name },
          { label: '初始登录密码', value: newUser.password },
        ],
      });
      await Promise.all([loadUsers(), onUsersChanged?.()]);
    } catch (err) {
      setCreateError(err instanceof Error ? err.message : '无法创建门户子账号');
    } finally {
      setCreating(false);
    }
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
    <div className="space-y-apple-md">
      <div className="flex flex-wrap items-center justify-between gap-apple-xs">
        <div className="inline-flex rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl p-apple-xxs">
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
                'px-apple-xs py-apple-xxs rounded-apple-sm text-apple-fine-print font-semibold transition-colors cursor-pointer',
                statusFilter === opt.value
                  ? 'bg-apple-canvas text-apple-ink'
                  : 'text-apple-ink-muted-80 hover:text-apple-ink',
              )}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <div className="flex flex-wrap gap-apple-xs">
          <Button variant="secondary" size="sm" onClick={() => void Promise.all([loadUsers(), onUsersChanged?.()])} disabled={loading}>
            <RefreshCw className={cn('size-apple-sm', loading && 'motion-safe:animate-spin')} aria-hidden="true" />
            刷新子账号
          </Button>
          <Button type="button" size="sm" onClick={() => {
            setCreateError('');
            setNewUser({ name: '', email: '', password: '' });
          }}><Plus className="size-apple-sm" aria-hidden="true" />新增门户子账号</Button>
        </div>
      </div>

      {error && <Alert tone="red">{error}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}

      {loading ? (
        <Card className="p-apple-xl text-center text-apple-fine-print text-apple-ink-muted-80">加载商户门户子账号中...</Card>
      ) : users.length === 0 ? (
        <Card className="p-apple-xl text-center text-apple-fine-print text-apple-ink-muted-80 flex flex-col items-center gap-apple-xs">
          <Users className="h-apple-lg w-apple-lg text-apple-ink-muted-48" />
          <span>当前筛选下暂无子账号记录</span>
        </Card>
      ) : (
        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-apple-caption">
              <caption className="sr-only">商户门户账号与 MFA 状态</caption>
              <thead className="bg-apple-surface-pearl">
                <tr>
                  <th scope="col" className="px-apple-md py-apple-sm">门户账号与最近登录</th>
                  <th scope="col" className="px-apple-md py-apple-sm">安全状态</th>
                  <th scope="col" className="px-apple-md py-apple-sm">操作</th>
                </tr>
              </thead>
              <tbody>
                {pagedUsers.map((u) => {
                  const st = u.status ?? 1;
                  const stMeta = USER_STATUS_META[st] ?? { label: `状态 ${st}`, tone: 'slate' as const };
                  const pwdFail = u.pwd_failed ?? 0;
                  const fundsFail = u.funds_pwd_failed ?? 0;
                  const gaFail = u.ga_failed ?? 0;
                  const hasFailures = pwdFail + fundsFail + gaFail > 0;
                  const needsUnlock = st === 3 || hasFailures;

                  return (
                    <tr key={u.id} className="border-t border-apple-divider-soft align-top">
                      <td className="space-y-apple-xs px-apple-md py-apple-sm">
                        <div className="space-y-apple-xxs min-w-0">
                          <div className="flex flex-wrap items-center gap-apple-xs">
                            <span className="font-mono text-apple-caption font-semibold text-apple-ink">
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

                          <div className="flex flex-wrap items-center gap-x-apple-md gap-y-apple-xxs text-apple-fine-print text-apple-ink-muted-80">
                            <span>邮箱：{u.email || '-'}</span>
                            <span className="font-mono">
                              最近登录：{u.login_at ? formatDateTime(u.login_at) : '从未登录'}
                              {u.login_ip ? ` (${u.login_ip})` : ''}
                            </span>
                          </div>
                        </div>

                      </td>
                      <td className="space-y-apple-xs px-apple-md py-apple-sm">
                        {/* 失败计数指示器 */}
                        <div className="flex flex-wrap items-center gap-apple-xxs text-apple-fine-print font-mono">
                          <span
                            className={cn(
                              'px-apple-xs py-apple-xxs rounded-apple-sm border',
                              pwdFail > 0
                                ? 'bg-rose-50 text-rose-700 border-rose-200'
                                : 'bg-apple-surface-pearl text-apple-ink-muted-80 border-apple-divider-soft',
                            )}
                          >
                            登录失败 {pwdFail}
                          </span>
                          <span
                            className={cn(
                              'px-apple-xs py-apple-xxs rounded-apple-sm border',
                              fundsFail > 0
                                ? 'bg-rose-50 text-rose-700 border-rose-200'
                                : 'bg-apple-surface-pearl text-apple-ink-muted-80 border-apple-divider-soft',
                            )}
                          >
                            资金失败 {fundsFail}
                          </span>
                          <span
                            className={cn(
                              'px-apple-xs py-apple-xxs rounded-apple-sm border',
                              gaFail > 0
                                ? 'bg-rose-50 text-rose-700 border-rose-200'
                                : 'bg-apple-surface-pearl text-apple-ink-muted-80 border-apple-divider-soft',
                            )}
                          >
                            GA失败 {gaFail}
                          </span>
                        </div>

                        {u.frozen_reason && (
                          <div className="rounded-apple-md border border-rose-200 bg-rose-50/70 px-apple-sm py-apple-xs text-apple-fine-print text-rose-800">
                            冻结原因：{u.frozen_reason}
                          </div>
                        )}

                      </td>
                      <td className="px-apple-md py-apple-sm">
                        <div className="flex flex-wrap items-center gap-apple-xs">
                          <div className="flex flex-wrap items-center gap-apple-xxs">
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
                                <Unlock className="h-apple-sm w-apple-sm" />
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
                                <ShieldCheck className="h-apple-sm w-apple-sm" />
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
                                <ShieldOff className="h-apple-sm w-apple-sm" />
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
                                <Lock className="h-apple-sm w-apple-sm" />
                                冻结
                              </Button>
                            )}
                          </div>

                          <div className="flex flex-wrap items-center gap-apple-xxs">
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
                              <KeyRound className="h-apple-sm w-apple-sm" />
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
                              <Wallet className="h-apple-sm w-apple-sm" />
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
                              <ShieldOff className="h-apple-sm w-apple-sm" />
                              重置 GA
                            </Button>
                          </div>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          <PaginationBar
            total={total}
            page={page}
            pageSize={pageSize}
            loading={loading}
            unit="个账号"
            onPageChange={setPage}
            onPageSizeChange={setPageSize}
          />
        </Card>
      )}

      <Modal open={newUser !== null} onClose={() => { if (!creating) setNewUser(null); }} size="sm" title="新增门户子账号"
        footer={<Button type="submit" form="create-merchant-user" disabled={creating}>{creating ? '正在创建…' : '创建子账号'}</Button>}>
        {newUser && <form id="create-merchant-user" onSubmit={(event) => void handleCreate(event)} className="space-y-apple-sm">
          {createError && <Alert>{createError}</Alert>}
          <div>
            <Label htmlFor="new-merchant-username" required>用户名</Label>
            <Input id="new-merchant-username" autoComplete="off" required value={newUser.name} disabled={creating}
              onChange={(event) => setNewUser({ ...newUser, name: event.target.value })} />
          </div>
          <div>
            <Label htmlFor="new-merchant-email">联系邮箱</Label>
            <Input id="new-merchant-email" type="email" value={newUser.email} disabled={creating}
              onChange={(event) => setNewUser({ ...newUser, email: event.target.value })} />
          </div>
          <div>
            <Label htmlFor="new-merchant-password" required>初始登录密码（至少 8 个字符）</Label>
            <Input id="new-merchant-password" type="password" autoComplete="new-password" minLength={8} required value={newUser.password} disabled={creating}
              onChange={(event) => setNewUser({ ...newUser, password: event.target.value })} />
          </div>
        </form>}
      </Modal>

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
        <form id="user-security-action-form" onSubmit={handleConfirmAction} className="space-y-apple-sm">
          <Alert tone="amber" className="text-apple-fine-print leading-relaxed">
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
