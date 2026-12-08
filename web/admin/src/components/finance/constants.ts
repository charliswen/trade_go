import type { BadgeTone } from '@/components/ui';
import type { AdminProfile } from '@/lib/api';

export interface EnumMeta {
  label: string;
  tone: BadgeTone;
}

export const FINANCE_PERMS = {
  VIEW: 'acquiring.finance.view',
  POLICY_EDIT: 'acquiring.finance.policy_edit',
  WITHDRAW_APPROVE: 'acquiring.finance.withdraw_approve',
  DEPOSIT_APPROVE: 'acquiring.finance.deposit_approve',
  RESERVE_MANAGE: 'acquiring.finance.reserve_manage',
  ADJUST_CREATE: 'acquiring.finance.adjust_create',
  ADJUST_APPROVE: 'acquiring.finance.adjust_approve',
  COMMISSION_MANAGE: 'acquiring.finance.commission_manage',
  COMMISSION_APPROVE: 'acquiring.finance.commission_approve',
  RECONCILE_HANDLE: 'acquiring.finance.reconcile_handle',
} as const;

export function hasAdminPermission(profile: AdminProfile | null, code: string): boolean {
  if (!profile) return false;
  return Boolean(profile.is_super || profile.permissions?.includes(code));
}

export const OWNER_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '商户', tone: 'indigo' },
  2: { label: '代理', tone: 'cyan' },
  3: { label: '平台', tone: 'slate' },
  4: { label: '介绍人', tone: 'amber' },
};

export const ACCOUNT_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '正常', tone: 'green' },
  2: { label: '只进不出', tone: 'amber' },
  3: { label: '全冻结', tone: 'red' },
  4: { label: '已销户', tone: 'slate' },
};

export const POOL_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '可用余额', tone: 'green' },
  2: { label: '待结算', tone: 'cyan' },
  3: { label: '业务冻结', tone: 'amber' },
  4: { label: '滚动保证金', tone: 'indigo' },
  5: { label: '定额保证金', tone: 'indigo' },
  6: { label: '已预支', tone: 'red' },
};

export const SETTLE_CYCLE_META: Record<number, string> = {
  1: 'D+N 自然日',
  2: 'T+N 工作日',
  3: '实时 T+0',
};

export const WITHDRAW_FEE_TYPE_META: Record<number, string> = {
  1: '单笔固定',
  2: '比例费率',
  3: '比例 + 固定',
};

export const FREEZE_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '代付冻结', tone: 'cyan' },
  2: { label: '拒付冻结', tone: 'red' },
  3: { label: '退款冻结', tone: 'amber' },
  4: { label: '风控/人工冻结', tone: 'indigo' },
};

export const FREEZE_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '冻结中', tone: 'amber' },
  2: { label: '部分处理', tone: 'cyan' },
  3: { label: '已全部解冻', tone: 'green' },
  4: { label: '已全部扣减', tone: 'slate' },
  5: { label: '混合完结', tone: 'slate' },
};

export const PENDING_ITEM_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '待结算', tone: 'amber' },
  2: { label: '已结算', tone: 'green' },
  3: { label: '已冲销', tone: 'red' },
  4: { label: '暂停结算', tone: 'slate' },
};

export const RESERVE_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '滚动保证金', tone: 'indigo' },
  2: { label: '定额保证金', tone: 'cyan' },
};

export const RESERVE_SOURCE_META: Record<number, string> = {
  1: '交易计提',
  2: '可用转入',
  3: '线下存入',
  4: '结算缺口补足',
};

export const RESERVE_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '锁定中', tone: 'amber' },
  2: { label: '部分释放', tone: 'cyan' },
  3: { label: '已全部释放', tone: 'green' },
  4: { label: '已扣抵完结', tone: 'slate' },
  5: { label: '暂停释放', tone: 'red' },
};

export const ADVANCE_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '人工预支发放', tone: 'indigo' },
  2: { label: '代付自动透支', tone: 'amber' },
};

export const ADVANCE_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '待归还', tone: 'red' },
  2: { label: '部分归还', tone: 'amber' },
  3: { label: '已结清', tone: 'green' },
  4: { label: '已核销', tone: 'slate' },
};

export const PENDING_DEDUCT_SOURCE_META: Record<number, string> = {
  1: '退款本金',
  2: '退款手续费',
  3: '预拒付费',
  4: '拒付本金',
  5: '拒付手续费',
  6: '退款转争议补扣费',
  7: '其他扣款',
};

export const PENDING_DEDUCT_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '待补扣', tone: 'red' },
  2: { label: '扣款中', tone: 'cyan' },
  3: { label: '部分已扣', tone: 'amber' },
  4: { label: '已全部扣款', tone: 'green' },
  5: { label: '已撤销/核销', tone: 'slate' },
};

export const DEPOSIT_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '待财务审核', tone: 'amber' },
  2: { label: '已入账', tone: 'green' },
  3: { label: '已驳回', tone: 'red' },
  4: { label: '已取消', tone: 'slate' },
};

export const WITHDRAW_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '待审核', tone: 'amber' },
  2: { label: '审核通过待打款', tone: 'cyan' },
  3: { label: '已完成', tone: 'green' },
  4: { label: '已拒绝', tone: 'red' },
  5: { label: '已取消', tone: 'slate' },
};

export const ADJUST_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '待复核', tone: 'amber' },
  2: { label: '已通过并入账', tone: 'green' },
  3: { label: '已驳回', tone: 'red' },
  4: { label: '已撤回', tone: 'slate' },
};

export const ADJUST_TYPE_META: Record<number, string> = {
  1: '线下充值',
  2: '差错调账',
  3: '定额保划转/释放',
  4: '预支发放/核销',
  5: '费用补扣/退费',
};

export const BENEFICIARY_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '代理', tone: 'cyan' },
  2: { label: '介绍人', tone: 'amber' },
};

export const COMMISSION_CALC_MODE_META: Record<number, string> = {
  1: '底价差价',
  2: '交易额比例 + 固定',
  3: '毛利分成',
};

export const COMMISSION_SETTLE_CYCLE_META: Record<number, string> = {
  1: '实时 T+0',
  2: '日结',
  3: '周结',
  4: '双周结',
  5: '月结',
};

export const COMMISSION_PAYOUT_MODE_META: Record<number, string> = {
  1: '入托管可用余额',
  2: '财务线下 / USDT 打款',
};

export const COMMISSION_RECORD_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '待结算', tone: 'amber' },
  2: { label: '已锁定入单', tone: 'cyan' },
  3: { label: '已结算发放', tone: 'green' },
  4: { label: '已作废/冲正', tone: 'slate' },
};

export const COMMISSION_STATEMENT_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '待财务复核', tone: 'amber' },
  2: { label: '已通过待发放', tone: 'cyan' },
  3: { label: '已发放完结', tone: 'green' },
  4: { label: '未达门槛滚存', tone: 'indigo' },
  5: { label: '已驳回作废', tone: 'red' },
};

export const HOLIDAY_DAY_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '法定休市', tone: 'red' },
  2: { label: '调休工作日', tone: 'green' },
};

export const RECONCILE_BATCH_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '对账中', tone: 'cyan' },
  2: { label: '平账', tone: 'green' },
  3: { label: '有差异', tone: 'red' },
  4: { label: '差异已处理', tone: 'indigo' },
  5: { label: '执行失败', tone: 'slate' },
};

export const RECONCILE_DIFF_TYPE_META: Record<number, string> = {
  1: '渠道多单/本地掉单',
  2: '本地多单',
  3: '状态不一致',
  4: '金额不一致',
  5: '手续费不一致',
  6: '本地账务漏记',
};

export const RECONCILE_HANDLE_STATUS_META: Record<number, EnumMeta> = {
  1: { label: '待处理', tone: 'red' },
  2: { label: '补单/调账中', tone: 'amber' },
  3: { label: '已平账', tone: 'green' },
  4: { label: '挂账忽略', tone: 'slate' },
};

/**
 * 纯字符串格式化定点十进制金额，杜绝浮点运算误差；默认至少保留 2 位小数。
 */
export function formatMoneyCell(raw?: string | null): string {
  const s = (raw ?? '').trim();
  if (!s) return '0.00';
  const dotIdx = s.indexOf('.');
  if (dotIdx === -1) return `${s}.00`;
  const intPart = s.slice(0, dotIdx) || '0';
  let fracPart = s.slice(dotIdx + 1).replace(/0+$/, '');
  if (fracPart.length < 2) {
    fracPart = fracPart.padEnd(2, '0');
  }
  return `${intPart}.${fracPart}`;
}

export function generateIdempotencyKey(prefix: string): string {
  const rand = Math.random().toString(36).slice(2, 8).toUpperCase();
  return `${prefix}_${Date.now()}_${rand}`;
}
