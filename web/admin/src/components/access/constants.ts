import type { BadgeTone } from '@/components/ui';
import type { AccessScope, MerchantAppInfo } from '@/lib/api';

export const KEY_ENV_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: 'Sandbox 沙盒', tone: 'amber' },
  2: { label: 'Production 生产', tone: 'indigo' },
};

export const KEY_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '生效中', tone: 'green' },
  2: { label: '轮换宽限期', tone: 'amber' },
  3: { label: '已停用', tone: 'red' },
};

export const RULE_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '启用', tone: 'green' },
  2: { label: '停用', tone: 'slate' },
};

export const WEBHOOK_VERIFY_META: Record<number, { label: string; tone: BadgeTone }> = {
  0: { label: '未测试', tone: 'slate' },
  1: { label: '验通正常', tone: 'green' },
  2: { label: '验通失败', tone: 'red' },
};

export const PAYIN_WEBHOOK_EVENTS = [
  { code: 'PAYIN_SUCCESS', label: '代收成功 (PAYIN_SUCCESS)' },
  { code: 'PAYIN_FAIL', label: '代收失败 (PAYIN_FAIL)' },
  { code: 'REFUND', label: '退款通知 (REFUND)' },
  { code: 'PRE_DISPUTE', label: '预拒付拦截 (PRE_DISPUTE)' },
  { code: 'DISPUTE', label: '正式拒付 (DISPUTE)' },
] as const;

export const PAYOUT_WEBHOOK_EVENTS = [
  { code: 'PAYOUT_SUCCESS', label: '代付全额成功 (PAYOUT_SUCCESS)' },
  { code: 'PAYOUT_PARTIAL', label: '代付部分成功 (PAYOUT_PARTIAL)' },
  { code: 'PAYOUT_FAIL', label: '代付失败 (PAYOUT_FAIL)' },
] as const;

export function getWebhookEventOptions(scope: AccessScope) {
  return scope === 'payin' ? PAYIN_WEBHOOK_EVENTS : PAYOUT_WEBHOOK_EVENTS;
}

export const FEE_TARGET_TYPE_OPTIONS = [
  { value: 1, label: '全局默认 (Global)' },
  { value: 2, label: '行业类型 (Business Type)' },
  { value: 3, label: '商户分组 (Group)' },
  { value: 4, label: '指定商户 (Merchant)' },
  { value: 5, label: '指定应用 (App)' },
] as const;

export const PAYIN_FEE_SCENE_LABELS: Record<number, string> = {
  1: '代收成功手续费',
  2: '代收失败手续费',
  3: '退款处理费',
  4: '预拒付处理费',
  5: '正式拒付处理费',
  6: '3DS 验证费',
};

export const PAYOUT_FEE_SCENE_LABELS: Record<number, string> = {
  1: '代付成功手续费',
  2: '代付失败手续费',
  3: '部分成功退回处理费',
};

export const FEE_CALC_MODE_LABELS: Record<number, string> = {
  1: '纯比例',
  2: '单笔固定',
  3: '比例 + 固定',
  4: '上游实费透传',
};

export const PAYOUT_TIER_TYPE_LABELS: Record<number, string> = {
  0: '不限阶梯',
  1: '按单笔金额',
  2: '按日累计量',
  3: '按月累计量',
};

export const PAYOUT_DEDUCT_MODE_LABELS: Record<number, string> = {
  1: '外扣（扣余额 [金额+费]，收款人足额）',
  2: '内扣（扣余额 [金额]，收款人实收 [金额-费]）',
};

export const CHANNEL_POLICY_TYPE_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '白名单池', tone: 'green' },
  2: { label: '黑名单禁用', tone: 'red' },
  3: { label: '权重覆盖', tone: 'indigo' },
  4: { label: '锁定禁切', tone: 'amber' },
};

export function formatAppScopeLabel(appId: number | undefined, apps: MerchantAppInfo[]): string {
  const id = appId ?? 0;
  if (id === 0) return '商户全局默认 (app_id=0)';
  const found = apps.find((a) => a.id === id);
  return found ? `${found.app_name} (${found.app_no})` : `应用 #${id}`;
}
