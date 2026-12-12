import type { BadgeTone } from '@/components/ui';

export interface StatusMeta {
  label: string;
  tone: BadgeTone;
}

/** 代收主订单状态（对齐 app/payin/statemachine/state.go: 1~8） */
export const PAYIN_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '初始化', tone: 'slate' },
  2: { label: '支付中 / 待3DS', tone: 'cyan' },
  3: { label: '预授权待请款', tone: 'indigo' },
  4: { label: '交易成功', tone: 'green' },
  5: { label: '交易失败', tone: 'red' },
  6: { label: '已关闭 / 超时', tone: 'slate' },
  7: { label: '风控拒绝', tone: 'red' },
  8: { label: '预授权已撤销', tone: 'amber' },
};

/** 代付主订单状态（对齐 app/payout/statemachine/state.go: 1~9） */
export const PAYOUT_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '待二次确认', tone: 'amber' },
  2: { label: '待出款排队', tone: 'slate' },
  3: { label: '出款中', tone: 'cyan' },
  4: { label: '全额成功', tone: 'green' },
  5: { label: '部分成功', tone: 'amber' },
  6: { label: '全额失败', tone: 'red' },
  7: { label: '已拒绝 / 取消', tone: 'slate' },
  8: { label: '待收款人领取', tone: 'indigo' },
  9: { label: '待确认资金冻结', tone: 'amber' },
};

/** 代收退款单状态（t_payin_refund.status） */
export const REFUND_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '待处理', tone: 'slate' },
  2: { label: '退款中', tone: 'cyan' },
  3: { label: '退款成功', tone: 'green' },
  4: { label: '退款失败', tone: 'red' },
};

/** 预拒付案件状态（t_payin_pre_dispute.status） */
export const PRE_DISPUTE_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '待处理', tone: 'amber' },
  2: { label: '自动退款中', tone: 'cyan' },
  3: { label: '退款失败待跟进', tone: 'red' },
  4: { label: '已解决（免计拒付率）', tone: 'green' },
  5: { label: '已转正式拒付', tone: 'red' },
  6: { label: '已关闭', tone: 'slate' },
};

/** 正式拒付案件状态（t_payin_dispute.status） */
export const DISPUTE_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '待处理', tone: 'amber' },
  2: { label: '举证抗辩中', tone: 'indigo' },
  3: { label: '胜诉（已退回）', tone: 'green' },
  4: { label: '败诉', tone: 'red' },
  5: { label: '商户接受不抗辩', tone: 'slate' },
  6: { label: '已撤销', tone: 'green' },
};

/** 售后扣款状态（deduct_status） */
export const DEDUCT_STATUS_MAP: Record<number, StatusMeta> = {
  0: { label: '无需扣款', tone: 'slate' },
  1: { label: '待扣款', tone: 'amber' },
  2: { label: '扣款中', tone: 'cyan' },
  3: { label: '已扣款', tone: 'green' },
  4: { label: '扣款失败', tone: 'red' },
  5: { label: '余额不足待补扣', tone: 'amber' },
  6: { label: '胜诉已反向退还', tone: 'indigo' },
};

/** 正式拒付举证状态（evidence_status） */
export const EVIDENCE_STATUS_MAP: Record<number, StatusMeta> = {
  0: { label: '不支持举证', tone: 'slate' },
  1: { label: '待提交证据', tone: 'amber' },
  2: { label: '已提交抗辩', tone: 'indigo' },
  3: { label: '举证已逾期', tone: 'red' },
};

/** 原单匹配状态（match_status） */
export const MATCH_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '自动匹配', tone: 'green' },
  2: { label: '待人工匹配', tone: 'amber' },
  3: { label: '人工已匹配', tone: 'cyan' },
};

/** 风控决策枚举 */
export const RISK_DECISION_MAP: Record<number, StatusMeta> = {
  0: { label: '未检 / 降级', tone: 'slate' },
  1: { label: '放行', tone: 'green' },
  2: { label: '强 3DS', tone: 'indigo' },
  3: { label: '人工复核', tone: 'amber' },
  4: { label: '风控拦截', tone: 'red' },
};

/** 商户异步回调状态 */
export const NOTIFY_STATUS_MAP: Record<number, StatusMeta> = {
  0: { label: '未通知', tone: 'slate' },
  1: { label: '通知中', tone: 'cyan' },
  2: { label: '已送达', tone: 'green' },
  3: { label: '通知失败', tone: 'red' },
};

/** 账务入账状态 */
export const LEDGER_STATUS_MAP: Record<number, StatusMeta> = {
  0: { label: '未入账', tone: 'slate' },
  1: { label: '已入账', tone: 'green' },
  2: { label: '已冲销', tone: 'amber' },
};

/** 退款原因下拉与文案映射 */
export const REFUND_REASON_OPTIONS = [
  { value: 1, label: '1 - 上游要求退款' },
  { value: 2, label: '2 - 消费者拒付风险' },
  { value: 3, label: '3 - 商户与消费者协商退款' },
  { value: 4, label: '4 - 预拒付自动退款' },
] as const;

export const REFUND_REASON_LABELS: Record<number, string> = {
  1: '上游要求退款',
  2: '消费者拒付风险',
  3: '商户协商退款',
  4: '预拒付自动退款',
};

/** 代收下单失败阶段（t_payin_create_fail.fail_stage: 1~8） */
export const FAIL_STAGE_LABELS: Record<number, string> = {
  1: '请求接收',
  2: '参数校验',
  3: '商户权限/配置校验',
  4: '风控拦截',
  5: '渠道路由',
  6: '上游请求',
  7: '上游响应解析',
  8: '平台落库',
};

/** 代付下单失败阶段（t_payout_create_fail.fail_stage: 1~9） */
export const PAYOUT_FAIL_STAGE_LABELS: Record<number, string> = {
  1: '请求接收',
  2: '参数校验',
  3: '商户权限/配置校验',
  4: '余额/冻结校验',
  5: '风控/防重复拦截',
  6: '渠道路由',
  7: '上游请求',
  8: '上游响应解析',
  9: '平台落库',
};

/** 代付二次确认状态（t_payout_confirm.status: 0~4） */
export const PAYOUT_CONFIRM_STATUS_MAP: Record<number, StatusMeta> = {
  0: { label: '待确认资金冻结', tone: 'slate' },
  1: { label: '待确认', tone: 'amber' },
  2: { label: '已通过', tone: 'green' },
  3: { label: '已拒绝', tone: 'red' },
  4: { label: '超时自动取消', tone: 'slate' },
};

/** 代付二次确认触发原因（t_payout_confirm.confirm_reason: 1~3） */
export const PAYOUT_CONFIRM_REASON_MAP: Record<number, StatusMeta> = {
  1: { label: '单笔金额超阈值', tone: 'amber' },
  2: { label: '短时订单量突发 (Burst)', tone: 'red' },
  3: { label: '风控人工复核', tone: 'indigo' },
};

/** 代付部分成功退回状态（t_payout_partial_refund.status: 0~4） */
export const PARTIAL_REFUND_STATUS_MAP: Record<number, StatusMeta> = {
  0: { label: '无需退回', tone: 'slate' },
  1: { label: '待人工核实', tone: 'amber' },
  2: { label: '退回处理中', tone: 'cyan' },
  3: { label: '已退回商户', tone: 'green' },
  4: { label: '退回失败', tone: 'red' },
};

/** 代收状态流转事件文案（t_payin_order_log.event_type: 1~8） */
export const PAYIN_EVENT_LABELS: Record<number, string> = {
  1: '下单创建',
  2: '上游提交响应',
  3: '上游异步回调',
  4: '定时同步状态',
  5: '运营手动同步',
  6: '超时/人工关单',
  7: '商户回调回写',
  8: '预授权请款/撤销',
};

/** 代付状态流转事件文案（t_payout_order_log.event_type: 1~9） */
export const PAYOUT_EVENT_LABELS: Record<number, string> = {
  1: '下单创建',
  2: '二次确认审批',
  3: '提交上游出款',
  4: '上游异步回调',
  5: '定时同步状态',
  6: '运营手动同步',
  7: '部分成功退回',
  8: '商户回调回写',
  9: '人工关单/取消',
};

/** 轨迹操作来源枚举 */
export const ORDER_LOG_OPERATOR_LABELS: Record<number, string> = {
  1: '系统 / 定时任务',
  2: '上游回调',
  3: '运营人员',
  4: '商户 API',
  5: 'IM 群审批',
};

export function formatUtcTime(raw?: string): string {
  if (!raw) return '—';
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return raw;
  return d.toLocaleString('zh-CN', { hour12: false });
}

export function formatMoney(raw?: string | number | null, currency?: string): string {
  if (raw === undefined || raw === null || raw === '') return currency ? `${currency} 0.00` : '0.00';
  const num = Number(raw);
  const formatted = Number.isFinite(num)
    ? num.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
    : String(raw);
  return currency ? `${currency} ${formatted}` : formatted;
}

export function getStatusMeta(map: Record<number, StatusMeta>, val?: number): StatusMeta {
  if (val === undefined || val === null) return { label: '—', tone: 'slate' };
  return map[val] ?? { label: `状态(${val})`, tone: 'slate' };
}

export type QuickTimeRange = 'all' | 'today' | '7d';

/** 按快捷时间区间或自定义起止时间过滤当前列表（对齐原型“服务器时间快捷范围”交互） */
export function matchesTimeRange(
  rawTime: string | undefined,
  quickRange: QuickTimeRange,
  startAt: string,
  endAt: string,
): boolean {
  if (quickRange === 'all' && !startAt && !endAt) return true;
  if (!rawTime) return false;
  const ts = new Date(rawTime).getTime();
  if (Number.isNaN(ts)) return true;

  if (quickRange === 'today') {
    const startOfToday = new Date();
    startOfToday.setHours(0, 0, 0, 0);
    if (ts < startOfToday.getTime()) return false;
  } else if (quickRange === '7d') {
    const sevenDaysAgo = Date.now() - 7 * 24 * 60 * 60 * 1000;
    if (ts < sevenDaysAgo) return false;
  }

  if (startAt) {
    const s = new Date(startAt).getTime();
    if (!Number.isNaN(s) && ts < s) return false;
  }
  if (endAt) {
    const e = new Date(endAt).getTime();
    if (!Number.isNaN(e) && ts > e) return false;
  }
  return true;
}

/**
 * 解析简单 CSV 文本（支持表头行、引号包裹字段与逗号/制表符分隔），返回字段字典数组。
 */
export function parseCsvRows(raw: string): Record<string, string>[] {
  const lines = raw
    .replace(/\r\n/g, '\n')
    .replace(/\r/g, '\n')
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l.length > 0 && !l.startsWith('#'));
  if (lines.length < 2) return [];

  const delimiter = lines[0].includes('\t') ? '\t' : ',';
  const splitLine = (line: string): string[] => {
    const out: string[] = [];
    let cur = '';
    let inQuotes = false;
    for (let i = 0; i < line.length; i++) {
      const ch = line[i];
      if (ch === '"') {
        if (inQuotes && line[i + 1] === '"') {
          cur += '"';
          i++;
        } else {
          inQuotes = !inQuotes;
        }
      } else if (ch === delimiter && !inQuotes) {
        out.push(cur.trim());
        cur = '';
      } else {
        cur += ch;
      }
    }
    out.push(cur.trim());
    return out;
  };

  const headers = splitLine(lines[0]).map((h) => h.toLowerCase());
  const rows: Record<string, string>[] = [];
  for (let i = 1; i < lines.length; i++) {
    const cols = splitLine(lines[i]);
    const rec: Record<string, string> = {};
    headers.forEach((h, idx) => {
      if (h) rec[h] = cols[idx] ?? '';
    });
    rows.push(rec);
  }
  return rows;
}

export function downloadTextFile(filename: string, content: string) {
  const blob = new Blob(['\uFEFF' + content], { type: 'text/csv;charset=utf-8;' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

/** 将结构化数据导出为带 UTF-8 BOM 的 CSV 文件（兼容 Excel 直接打开中文不乱码） */
export function exportRowsToCsv(
  filename: string,
  headers: string[],
  rows: (string | number | boolean | null | undefined)[][],
) {
  const escapeCell = (val: string | number | boolean | null | undefined) => {
    const str = val === null || val === undefined ? '' : String(val);
    if (/[",\n\r]/.test(str)) {
      return `"${str.replace(/"/g, '""')}"`;
    }
    return str;
  };
  const csv = [headers.map(escapeCell).join(','), ...rows.map((r) => r.map(escapeCell).join(','))].join(
    '\n',
  );
  downloadTextFile(filename, csv);
}
