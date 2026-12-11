import type { BadgeTone } from '@/components/ui';

export const MERCHANT_TYPE_META: Record<number, { label: string; tone: BadgeTone; desc: string }> = {
  1: { label: '代理', tone: 'indigo', desc: '可发展下级商户并按规则结算代理返佣' },
  2: { label: '商户', tone: 'cyan', desc: '直连或通过代理接入收单/代付业务的终端主体' },
  3: { label: '介绍人', tone: 'amber', desc: '推荐商务合作并按绑定方案获得介绍人返佣' },
};

export const MERCHANT_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '正常', tone: 'green' },
  2: { label: '禁用', tone: 'slate' },
  3: { label: '冻结', tone: 'red' },
  4: { label: '注销', tone: 'slate' },
  5: { label: '观察', tone: 'amber' },
  6: { label: '限流', tone: 'amber' },
};

export const GROUP_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '启用', tone: 'green' },
  2: { label: '禁用', tone: 'slate' },
};

export const USER_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '正常', tone: 'green' },
  2: { label: '禁用', tone: 'slate' },
  3: { label: '冻结', tone: 'red' },
};

export const APP_TYPE_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: 'Web 独立站', tone: 'cyan' },
  2: { label: 'iOS App', tone: 'indigo' },
  3: { label: 'Android App', tone: 'green' },
  4: { label: 'API 直连', tone: 'slate' },
};

export const APP_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  1: { label: '正常', tone: 'green' },
  2: { label: '禁用', tone: 'slate' },
  3: { label: '审核中', tone: 'amber' },
};

export const KYB_STATUS_META: Record<number, { label: string; tone: BadgeTone }> = {
  0: { label: '未提交', tone: 'slate' },
  1: { label: '待审核', tone: 'amber' },
  2: { label: '已通过', tone: 'green' },
  3: { label: '已驳回', tone: 'red' },
  4: { label: '待复审', tone: 'indigo' },
};

export const ENTITY_TYPE_META: Record<number, string> = {
  1: '有限责任公司 (LLC / Ltd)',
  2: '股份有限公司 (Corp)',
  3: '个体 / 独资企业',
};

export const COOP_MODE_META: Record<number, string> = {
  1: '底价差价',
  2: '交易额抽佣',
};

export interface CountryPreset {
  code: string;
  name: string;
  timezone: string;
  locale: string;
  phoneCode: string;
  defaultCurrency: string;
}

export const COUNTRY_PRESETS: CountryPreset[] = [
  { code: 'BR', name: '巴西 (BR)', timezone: 'America/Sao_Paulo', locale: 'pt-BR', phoneCode: '+55', defaultCurrency: 'BRL' },
  { code: 'MX', name: '墨西哥 (MX)', timezone: 'America/Mexico_City', locale: 'es-MX', phoneCode: '+52', defaultCurrency: 'MXN' },
  { code: 'CO', name: '哥伦比亚 (CO)', timezone: 'America/Bogota', locale: 'es-CO', phoneCode: '+57', defaultCurrency: 'COP' },
  { code: 'CL', name: '智利 (CL)', timezone: 'America/Santiago', locale: 'es-CL', phoneCode: '+56', defaultCurrency: 'CLP' },
  { code: 'PE', name: '秘鲁 (PE)', timezone: 'America/Lima', locale: 'es-PE', phoneCode: '+51', defaultCurrency: 'PEN' },
  { code: 'US', name: '美国 (US)', timezone: 'America/New_York', locale: 'en-US', phoneCode: '+1', defaultCurrency: 'USD' },
  { code: 'GB', name: '英国 (GB)', timezone: 'Europe/London', locale: 'en-GB', phoneCode: '+44', defaultCurrency: 'GBP' },
  { code: 'DE', name: '德国 (DE)', timezone: 'Europe/Berlin', locale: 'de-DE', phoneCode: '+49', defaultCurrency: 'EUR' },
  { code: 'SG', name: '新加坡 (SG)', timezone: 'Asia/Singapore', locale: 'en-SG', phoneCode: '+65', defaultCurrency: 'SGD' },
  { code: 'HK', name: '中国香港 (HK)', timezone: 'Asia/Hong_Kong', locale: 'zh-HK', phoneCode: '+852', defaultCurrency: 'HKD' },
  { code: 'JP', name: '日本 (JP)', timezone: 'Asia/Tokyo', locale: 'ja-JP', phoneCode: '+81', defaultCurrency: 'JPY' },
  { code: 'MY', name: '马来西亚 (MY)', timezone: 'Asia/Kuala_Lumpur', locale: 'en-MY', phoneCode: '+60', defaultCurrency: 'MYR' },
  { code: 'TH', name: '泰国 (TH)', timezone: 'Asia/Bangkok', locale: 'th-TH', phoneCode: '+66', defaultCurrency: 'THB' },
  { code: 'ID', name: '印度尼西亚 (ID)', timezone: 'Asia/Jakarta', locale: 'id-ID', phoneCode: '+62', defaultCurrency: 'IDR' },
  { code: 'VN', name: '越南 (VN)', timezone: 'Asia/Ho_Chi_Minh', locale: 'vi-VN', phoneCode: '+84', defaultCurrency: 'VND' },
  { code: 'PH', name: '菲律宾 (PH)', timezone: 'Asia/Manila', locale: 'en-PH', phoneCode: '+63', defaultCurrency: 'PHP' },
  { code: 'IN', name: '印度 (IN)', timezone: 'Asia/Kolkata', locale: 'en-IN', phoneCode: '+91', defaultCurrency: 'INR' },
  { code: 'NG', name: '尼日利亚 (NG)', timezone: 'Africa/Lagos', locale: 'en-NG', phoneCode: '+234', defaultCurrency: 'NGN' },
  { code: 'ZA', name: '南非 (ZA)', timezone: 'Africa/Johannesburg', locale: 'en-ZA', phoneCode: '+27', defaultCurrency: 'ZAR' },
  { code: 'AE', name: '阿联酋 (AE)', timezone: 'Asia/Dubai', locale: 'en-AE', phoneCode: '+971', defaultCurrency: 'AED' },
];

export const BUSINESS_TYPE_PRESETS = ['ECOM', 'GAMING', 'DIGITAL', 'TRAVEL', 'GENERAL', 'SAAS'];

export const FALLBACK_CURRENCIES = [
  'USD',
  'BRL',
  'MXN',
  'EUR',
  'GBP',
  'SGD',
  'HKD',
  'JPY',
  'MYR',
  'THB',
  'IDR',
  'VND',
  'PHP',
  'COP',
  'CLP',
  'PEN',
  'INR',
  'NGN',
  'USDT',
];

export async function copyToClipboard(text: string): Promise<boolean> {
  if (!text) return false;
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // 退回到传统 textarea 复制逻辑
  }
  try {
    const el = document.createElement('textarea');
    el.value = text;
    el.style.position = 'fixed';
    el.style.opacity = '0';
    document.body.appendChild(el);
    el.focus();
    el.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(el);
    return ok;
  } catch {
    return false;
  }
}
