import type { BadgeTone } from '@/components/ui';

export const IM_PLATFORM_META: Record<number, { label: string; tone: BadgeTone }> = {
  0: { label: '通用文本', tone: 'slate' },
  1: { label: 'Telegram', tone: 'cyan' },
  2: { label: '飞书 / Lark', tone: 'indigo' },
  3: { label: 'Slack', tone: 'amber' },
  4: { label: '自定义 Webhook', tone: 'slate' },
};

export const IM_GROUP_TYPE_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '内部运营告警群', tone: 'amber' },
  2: { label: '商户专属服务群', tone: 'indigo' },
  3: { label: '通道对接群', tone: 'cyan' },
};

export const IM_MSG_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '待发送', tone: 'slate' },
  2: { label: '已发送', tone: 'green' },
  3: { label: '等待重试', tone: 'amber' },
  4: { label: '发送失败', tone: 'red' },
  5: { label: '静默 / 去重跳过', tone: 'slate' },
};

export const IM_SEVERITY_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: 'INFO', tone: 'slate' },
  2: { label: 'WARN', tone: 'amber' },
  3: { label: 'CRITICAL', tone: 'red' },
};

export const IM_CMD_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '执行成功', tone: 'green' },
  2: { label: '鉴权/开关拒绝', tone: 'red' },
  3: { label: '参数错误', tone: 'amber' },
  4: { label: '下游失败', tone: 'red' },
  5: { label: '重复忽略', tone: 'slate' },
};

export const IM_COMMON_SCENES: { code: string; label: string }[] = [
  { code: 'ALERT_CREATE_FAIL', label: '通道连续拉单失败预警' },
  { code: 'ALERT_CHANNEL_LATENCY', label: '通道耗时超时预警' },
  { code: 'ALERT_REFUND_TO_DISPUTE', label: '退款后转争议提醒' },
  { code: 'ALERT_BALANCE_LOW', label: '账户余额低于预警线' },
  { code: 'PAYOUT_DOUBLE_CONFIRM', label: '大额/突发代付二次确认' },
  { code: 'MERCHANT_BROADCAST', label: '商户群发运营通知' },
];
