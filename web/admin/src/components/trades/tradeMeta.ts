import type { BadgeTone } from '@/components/ui';

export interface StatusMeta {
  label: string;
  tone: BadgeTone;
}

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

export const PAYOUT_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '初始化', tone: 'slate' },
  2: { label: '待二次确认', tone: 'amber' },
  3: { label: '打款处理中', tone: 'cyan' },
  4: { label: '待收款人领取', tone: 'indigo' },
  5: { label: '打款成功', tone: 'green' },
  6: { label: '部分成功', tone: 'amber' },
  7: { label: '打款失败', tone: 'red' },
  8: { label: '已撤销', tone: 'slate' },
  9: { label: '风控拒绝', tone: 'red' },
};

export const REFUND_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '待处理', tone: 'slate' },
  2: { label: '退款中', tone: 'cyan' },
  3: { label: '退款成功', tone: 'green' },
  4: { label: '退款失败', tone: 'red' },
};

export const PRE_DISPUTE_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '待处理', tone: 'amber' },
  2: { label: '自动退款中', tone: 'cyan' },
  3: { label: '退款失败待跟进', tone: 'red' },
  4: { label: '已解决 (不计拒付率)', tone: 'green' },
  5: { label: '已转正式拒付', tone: 'red' },
  6: { label: '已关闭', tone: 'slate' },
};

export const DISPUTE_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '待处理', tone: 'amber' },
  2: { label: '举证抗辩中', tone: 'indigo' },
  3: { label: '胜诉', tone: 'green' },
  4: { label: '败诉', tone: 'red' },
  5: { label: '商户接受', tone: 'slate' },
  6: { label: '已撤销', tone: 'green' },
};

export const DEDUCT_STATUS_MAP: Record<number, StatusMeta> = {
  0: { label: '无需扣款', tone: 'slate' },
  1: { label: '待扣款', tone: 'amber' },
  2: { label: '扣款中', tone: 'cyan' },
  3: { label: '已扣款', tone: 'green' },
  4: { label: '扣款失败', tone: 'red' },
  5: { label: '余额不足待补扣', tone: 'amber' },
  6: { label: '胜诉已退回', tone: 'indigo' },
};

export const EVIDENCE_STATUS_MAP: Record<number, StatusMeta> = {
  0: { label: '不支持举证', tone: 'slate' },
  1: { label: '待提交证据', tone: 'amber' },
  2: { label: '已提交抗辩', tone: 'indigo' },
  3: { label: '举证已逾期', tone: 'red' },
};

export const MATCH_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '自动匹配', tone: 'green' },
  2: { label: '待人工匹配', tone: 'amber' },
  3: { label: '人工已匹配', tone: 'cyan' },
};

export const RISK_DECISION_MAP: Record<number, StatusMeta> = {
  0: { label: '未检/降级', tone: 'slate' },
  1: { label: '放行', tone: 'green' },
  2: { label: '强 3DS', tone: 'indigo' },
  3: { label: '人工复核', tone: 'amber' },
  4: { label: '风控拦截', tone: 'red' },
};

export const NOTIFY_STATUS_MAP: Record<number, StatusMeta> = {
  0: { label: '未通知', tone: 'slate' },
  1: { label: '通知中', tone: 'cyan' },
  2: { label: '已送达', tone: 'green' },
  3: { label: '通知失败', tone: 'red' },
};

export const REFUND_REASON_OPTIONS = [
  { value: 1, label: '1 - 上游要求退款' },
  { value: 2, label: '2 - 消费者拒付风险' },
  { value: 3, label: '3 - 商户与消费者协商退款' },
  { value: 4, label: '4 - 预拒付自动退款' },
] as const;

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

export const PAYOUT_CONFIRM_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '待审批', tone: 'amber' },
  2: { label: '已通过', tone: 'green' },
  3: { label: '已拒绝', tone: 'red' },
  4: { label: '已超时撤单', tone: 'slate' },
};

export const PARTIAL_REFUND_STATUS_MAP: Record<number, StatusMeta> = {
  1: { label: '待人工核实', tone: 'amber' },
  2: { label: '已退回商户', tone: 'green' },
  3: { label: '已取消', tone: 'slate' },
};

export function formatUtcTime(raw?: string): string {
  if (!raw) return '—';
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return raw;
  return d.toLocaleString('zh-CN', { hour12: false });
}

export function getStatusMeta(map: Record<number, StatusMeta>, val?: number): StatusMeta {
  if (val === undefined || val === null) return { label: '—', tone: 'slate' };
  return map[val] ?? { label: `状态(${val})`, tone: 'slate' };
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
